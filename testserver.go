package djangogo

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/oliverhaas/djangogo/conf"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm/backends/postgres"
	"github.com/oliverhaas/djangogo/orm/backends/sqlite"
	"github.com/oliverhaas/djangogo/validators"
)

// testserverCommand runs the development server on a test database that
// holds the data of fixtures (Django's testserver). It creates the test
// database of the default alias, moves the application onto it, migrates it
// with --run-syncdb, loads the fixtures with loaddata and runs runserver
// without the auto-reloader. The test database stays when the server stops.
//
// The other aliases stay on their databases, as Django moves only the
// default connection.
type testserverCommand struct {
	app *Application

	noInput   bool
	addrport  string
	useIPv6   bool
	verbosity verbosityValue

	// style is the style of the output, which runserver gets.
	style manage.Style

	// ctx, ready and now are the test hooks of the runserver that the
	// command runs, see runserverCommand.
	ctx   context.Context
	ready func(addr net.Addr)
	now   func() time.Time

	// The hooks below replace a step of the command in a test, as Django's
	// tests mock the handle methods of the commands.
	//
	// handle replaces the whole command; it gets the parsed options in c.
	handle func(c *testserverCommand, fixtures []string) error
	// createTestDB replaces the creation of the test database and returns
	// its name.
	createTestDB func() (string, error)
	// loaddata replaces the run of loaddata with the fixture labels.
	loaddata func(fixtures []string) error
	// runserver replaces the run of rs with args.
	runserver func(rs *runserverCommand, args []string) error
}

// Name returns "testserver".
func (*testserverCommand) Name() string { return "testserver" }

// Help returns Django's help text of the command.
func (*testserverCommand) Help() string {
	return "Runs a development server with data from the given fixture(s)."
}

// Usage names the positional arguments.
func (*testserverCommand) Usage() string { return "[fixture ...]" }

// SkipSystemChecks reports that the registry runs no checks before
// testserver, Django's requires_system_checks = [].
func (*testserverCommand) SkipSystemChecks() bool { return true }

// SetStyle takes the style of the command output for runserver.
func (c *testserverCommand) SetStyle(s manage.Style) { c.style = s }

// Flags declares Django's options of testserver. It resets the values of an
// earlier run first.
func (c *testserverCommand) Flags(fs *flag.FlagSet) {
	c.verbosity = 1
	const noInputHelp = "Tells Django to NOT prompt the user for input of any kind."
	fs.BoolVar(&c.noInput, "noinput", false, noInputHelp)
	fs.BoolVar(&c.noInput, "no-input", false, noInputHelp)
	fs.StringVar(&c.addrport, "addrport", "", "Port number or ipaddr:port to run the server on.")
	const ipv6Help = "Tells Djan-Go-Go to use an IPv6 address."
	fs.BoolVar(&c.useIPv6, "ipv6", false, ipv6Help)
	fs.BoolVar(&c.useIPv6, "6", false, ipv6Help)
	c.verbosity.declare(fs)
}

// Run creates the test database, loads the fixtures and serves until
// stopped.
func (c *testserverCommand) Run(fixtures []string) error {
	if c.handle != nil {
		return c.handle(c, fixtures)
	}
	a := c.app
	if a.DB == nil {
		return errNoDatabase
	}
	createTestDB := c.createTestDatabase
	if c.createTestDB != nil {
		createTestDB = c.createTestDB
	}
	name, err := createTestDB()
	if err != nil {
		return err
	}
	if err := c.loadFixtures(fixtures); err != nil {
		return err
	}

	driver, _ := conf.NormalizeDriver(a.Settings.DefaultDatabase().Driver)
	rs := &runserverCommand{
		app:     a,
		useIPv6: c.useIPv6,
		// The auto-reloader would run the command again in a child process,
		// which would create another test database.
		noReload: true,
		// Django's call_command skips the checks of the command it calls.
		skipChecks: true,
		// Django's use_threading is test_db_allows_multiple_connections,
		// false on SQLite.
		noThreading: driver == conf.DriverSQLite,
		style:       c.style,
		shutdownMessage: "\nServer stopped.\nNote that the test database, " + validators.PyRepr(name) +
			", has not been deleted. You can explore it on your own.",
		ctx:   c.ctx,
		ready: c.ready,
		now:   c.now,
	}
	var args []string
	if c.addrport != "" {
		args = []string{c.addrport}
	}
	if c.runserver != nil {
		return c.runserver(rs, args)
	}
	return rs.Run(args)
}

// loadFixtures loads the fixtures into the test database with loaddata.
// Django's loaddata needs a label, so Django's testserver without fixtures
// stops with an error after it created the test database; here the server
// runs on the empty test database instead.
func (c *testserverCommand) loadFixtures(fixtures []string) error {
	if len(fixtures) == 0 {
		return nil
	}
	if c.loaddata != nil {
		return c.loaddata(fixtures)
	}
	load := &loaddataCommand{app: c.app, database: conf.DefaultDatabaseAlias, verbosity: c.verbosity}
	return load.Run(fixtures)
}

// createTestDatabase is Django's create_test_db for the default alias: it
// creates the test database, moves the application onto it, migrates it
// with --run-syncdb and returns its name.
//
// The settings keep the DSN of the project, where Django sets the NAME of
// the test database: nothing that runs after this reads it.
func (c *testserverCommand) createTestDatabase() (string, error) {
	a := c.app
	ctx := a.cmdContext()
	settings := a.Settings.DefaultDatabase()
	driver, _ := conf.NormalizeDriver(settings.Driver)
	name, dsn, err := testDatabase(settings, driver)
	if err != nil {
		return "", err
	}
	if c.verbosity >= 1 {
		c.log("Creating test database for alias " + c.aliasDisplay(name) + "...")
	}

	open := sqlite.Open
	if driver == conf.DriverPostgres {
		open = postgres.Open
		err = c.createPostgresDatabase(ctx, name)
	} else {
		err = c.removeSQLiteDatabase(name)
	}
	if err != nil {
		return "", err
	}
	sqlDB, err := open(dsn)
	if err != nil {
		return "", fmt.Errorf("djangogo: open test database %q: %w", name, err)
	}
	// Every holder of the handle of the default database, such as the apps
	// and the session store, works on the test database from now on.
	if old := a.DB.Reconnect(sqlDB); old != nil {
		_ = old.Close()
	}

	// Django reports the messages of migrate one level lower than those of
	// the command.
	migrate := &migrateCommand{
		app:       a,
		database:  conf.DefaultDatabaseAlias,
		runSyncdb: true,
		noInput:   true,
		verbosity: max(c.verbosity-1, 0),
	}
	if err := migrate.Run(nil); err != nil {
		return "", err
	}
	return name, nil
}

// testDatabase returns the name of the test database of db and the DSN that
// reaches it, Django's _get_test_db_name: TestName, or else on PostgreSQL
// "test_" and the name of the database and on SQLite a database in memory
// that the connections of the process share.
func testDatabase(db conf.Database, driver string) (name, dsn string, err error) {
	if driver != conf.DriverPostgres {
		name = cmp.Or(db.TestName, ":memory:")
		if name == ":memory:" {
			name = "file:memorydb_" + conf.DefaultDatabaseAlias + "?mode=memory&cache=shared"
		}
		return name, name, nil
	}
	params, err := parsePostgresDSN(db.DSN)
	if err != nil {
		return "", "", err
	}
	name = db.TestName
	if name == "" {
		dbName := cmp.Or(params["dbname"], params["database"])
		if dbName == "" {
			return "", "", errors.New("djangogo: the DSN of the default database names no database, " +
				"so the test database has no name (set TestName of the database)")
		}
		name = "test_" + dbName
	}
	dsn, err = postgresDSNWithName(db.DSN, name)
	return name, dsn, err
}

// postgresDSNWithName returns dsn with the database name replaced: in the
// path of a URL, or by a dbname keyword at the end of a keyword/value
// string, where the last value of a keyword counts.
func postgresDSNWithName(dsn, name string) (string, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return "", errMalformedDSN
		}
		u.Path, u.RawPath = "/"+name, ""
		return u.String(), nil
	}
	quoted := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(name)
	return strings.TrimSpace(dsn) + " dbname='" + quoted + "'", nil
}

// duplicateDatabase is the SQLSTATE of PostgreSQL for CREATE DATABASE of a
// name that is taken.
const duplicateDatabase = "42P04"

// createPostgresDatabase creates the test database name, Django's
// _create_test_db of PostgreSQL. When a database of the name exists, it
// asks whether to drop it first, unless --noinput is given. The statements
// run on the database of the project, where Django connects to the database
// "postgres": CREATE DATABASE works from any database outside a
// transaction.
func (c *testserverCommand) createPostgresDatabase(ctx context.Context, name string) error {
	db := c.app.DB
	quoted := db.Dialect().Quote(name)
	_, err := db.SQL().ExecContext(ctx, "CREATE DATABASE "+quoted)
	if err == nil {
		return nil
	}
	c.log("Got an error creating the test database: " + err.Error())
	// Django's backend gives up on any other error.
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != duplicateDatabase {
		return &testDatabaseExit{msg: err.Error(), code: 2}
	}
	if err := c.confirmClobber(name); err != nil {
		return err
	}
	if c.verbosity >= 1 {
		c.log("Destroying old test database for alias " + c.aliasDisplay(name) + "...")
	}
	_, err = db.SQL().ExecContext(ctx, "DROP DATABASE "+quoted)
	if err == nil {
		_, err = db.SQL().ExecContext(ctx, "CREATE DATABASE "+quoted)
	}
	if err != nil {
		c.log("Got an error recreating the test database: " + err.Error())
		return &testDatabaseExit{msg: err.Error(), code: 2}
	}
	return nil
}

// removeSQLiteDatabase removes the file of the test database name that an
// earlier run left, Django's _create_test_db of SQLite. It asks first,
// unless --noinput is given. A database in memory has no file.
func (c *testserverCommand) removeSQLiteDatabase(name string) error {
	if name == ":memory:" || strings.Contains(name, "mode=memory") {
		return nil
	}
	if c.verbosity >= 1 {
		c.log("Destroying old test database for alias " + c.aliasDisplay(name) + "...")
	}
	if _, err := os.Stat(name); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := c.confirmClobber(name); err != nil {
		return err
	}
	if err := os.Remove(name); err != nil {
		c.log("Got an error deleting the old test database: " + err.Error())
		return &testDatabaseExit{msg: err.Error(), code: 2}
	}
	return nil
}

// confirmClobber asks whether to delete the test database name that exists,
// unless --noinput is given, and returns the error that ends the command
// when the answer is not "yes".
func (c *testserverCommand) confirmClobber(name string) error {
	if c.noInput {
		return nil
	}
	a := c.app
	_, _ = fmt.Fprintf(a.out(), "Type 'yes' if you would like to try deleting the test database '%s', "+
		"or 'no' to cancel: ", name)
	answer, err := bufio.NewReader(a.in()).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("djangogo: read answer: %w", err)
	}
	if strings.TrimRight(answer, "\r\n") == "yes" {
		return nil
	}
	c.log("Tests cancelled.")
	return &testDatabaseExit{msg: "Tests cancelled.", code: 1}
}

// aliasDisplay names the default alias in the log lines about the test
// database, with the name of the database at verbosity 2 and more, Django's
// _get_database_display_str.
func (c *testserverCommand) aliasDisplay(name string) string {
	s := "'" + conf.DefaultDatabaseAlias + "'"
	if c.verbosity >= 2 {
		s += " ('" + name + "')"
	}
	return s
}

// log writes a line about the test database to Err, as Django's
// BaseDatabaseCreation.log writes to sys.stderr.
func (c *testserverCommand) log(line string) {
	_, _ = io.WriteString(c.app.errOut(), line+"\n")
}

// testDatabaseExit ends testserver where Django's create_test_db calls
// sys.exit, after it logged the reason to Err.
type testDatabaseExit struct {
	msg  string
	code int
}

// Error returns the reason.
func (e *testDatabaseExit) Error() string { return e.msg }

// Quiet reports that the reason is printed already.
func (*testDatabaseExit) Quiet() bool { return true }

// ExitCode returns the status of Django's sys.exit.
func (e *testDatabaseExit) ExitCode() int { return e.code }
