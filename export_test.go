package djangogo

import (
	"context"
	"net"
	"time"

	"github.com/oliverhaas/djangogo/internal/autoreload"
)

// DBShellArgs exposes dbshellArgs to the external tests, the counterpart of
// Django's DatabaseClient.settings_to_cmd_args_env.
var DBShellArgs = dbshellArgs

// RunserverAddr returns the host and the port runserver of app listens on
// for the addrport argument, with --ipv6 set as given: the address Django's
// runserver stores in self.addr and self.port.
func RunserverAddr(app *Application, addrport string, ipv6 bool) (host, port string, err error) {
	c := &runserverCommand{app: app, useIPv6: ipv6}
	return c.listenAddr(addrport)
}

// SetRunserverHooks sets the test hooks of the runserver command of app: the
// server stops when ctx is done, ready is called with the address once the
// server serves, and now gives the time of the banner. A nil hook keeps the
// default.
func SetRunserverHooks(ctx context.Context, app *Application, ready func(net.Addr), now func() time.Time) {
	cmd, _ := app.Commands.Get("runserver")
	c := cmd.(*runserverCommand)
	c.ctx, c.ready, c.now = ctx, ready, now
}

// SetRunserverSupervisor makes runserver of app take its auto-reloader from
// newSupervisor instead of autoreload.NewSupervisor, which refuses to run in
// a test binary.
func SetRunserverSupervisor(app *Application, newSupervisor func() (*autoreload.Supervisor, error)) {
	cmd, _ := app.Commands.Get("runserver")
	cmd.(*runserverCommand).newSupervisor = newSupervisor
}

// CheckMigrations runs the unapplied-migrations notice of runserver of app.
func CheckMigrations(ctx context.Context, app *Application) {
	(&runserverCommand{app: app}).checkMigrations(ctx)
}

// testserverOf returns the testserver command of app.
func testserverOf(app *Application) *testserverCommand {
	cmd, _ := app.Commands.Get("testserver")
	return cmd.(*testserverCommand)
}

// TestserverOptions are the options testserver runs with, the keyword
// arguments that Django's tests find in the call of its handle.
type TestserverOptions struct {
	Verbosity   int
	Interactive bool
	Addrport    string
	UseIPv6     bool
}

// SetTestserverHandle makes testserver of app call handle with the fixtures
// and its options in place of its work, as Django's tests mock its handle.
func SetTestserverHandle(app *Application, handle func(fixtures []string, opts TestserverOptions) error) {
	testserverOf(app).handle = func(c *testserverCommand, fixtures []string) error {
		return handle(fixtures, TestserverOptions{
			Verbosity:   int(c.verbosity),
			Interactive: !c.noInput,
			Addrport:    c.addrport,
			UseIPv6:     c.useIPv6,
		})
	}
}

// RunserverOptions are the options of the runserver that testserver runs,
// the keyword arguments that Django's tests find in the call of the handle
// of runserver.
type RunserverOptions struct {
	Addrport         string
	ShutdownMessage  string
	SkipChecks       bool
	UseIPv6          bool
	UseReloader      bool
	UseStaticHandler bool
	InsecureServing  bool
	UseThreading     bool
}

// SetTestserverSteps replaces the steps of testserver of app, as Django's
// tests mock them: createTestDB gives the name of the test database in
// place of its creation, loaddata gets the fixtures in place of loading
// them, and runserver gets the options of runserver in place of serving.
func SetTestserverSteps(app *Application, createTestDB func() (string, error),
	loaddata func(fixtures []string) error, runserver func(RunserverOptions) error,
) {
	c := testserverOf(app)
	c.createTestDB, c.loaddata = createTestDB, loaddata
	c.runserver = func(rs *runserverCommand, args []string) error {
		opts := RunserverOptions{
			ShutdownMessage:  rs.shutdownMessage,
			SkipChecks:       rs.skipChecks,
			UseIPv6:          rs.useIPv6,
			UseReloader:      !rs.noReload,
			UseStaticHandler: !rs.noStatic,
			InsecureServing:  rs.insecure,
			UseThreading:     !rs.noThreading,
		}
		if len(args) > 0 {
			opts.Addrport = args[0]
		}
		return runserver(opts)
	}
}

// SetTestserverHooks sets the test hooks of the runserver that testserver of
// app runs, as SetRunserverHooks does for runserver.
func SetTestserverHooks(ctx context.Context, app *Application, ready func(net.Addr), now func() time.Time) {
	c := testserverOf(app)
	c.ctx, c.ready, c.now = ctx, ready, now
}
