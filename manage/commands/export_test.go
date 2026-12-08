package commands

import (
	"context"
	"io"
	"net"
	"time"

	"github.com/oliverhaas/djangogo/contrib/sessions"
	"github.com/oliverhaas/djangogo/internal/autoreload"
	"github.com/oliverhaas/djangogo/manage"
	"github.com/oliverhaas/djangogo/orm"
)

// DBShellArgs exposes dbshellArgs to the external tests, the counterpart of
// Django's DatabaseClient.settings_to_cmd_args_env.
var DBShellArgs = dbshellArgs

// RunserverAddr returns the host and the port runserver of r listens on
// for the addrport argument, with --ipv6 set as given: the address Django's
// runserver stores in self.addr and self.port.
func RunserverAddr(r *manage.Registry, addrport string, ipv6 bool) (host, port string, err error) {
	c := &runserverCommand{app: runserverOf(r).app, useIPv6: ipv6}
	return c.listenAddr(addrport)
}

// SetRunserverHooks sets the test hooks of the runserver command of r: the
// server stops when ctx is done, ready is called with the address once the
// server serves, and now gives the time of the banner. A nil hook keeps the
// default.
func SetRunserverHooks(ctx context.Context, r *manage.Registry, ready func(net.Addr), now func() time.Time) {
	cmd, _ := r.Get("runserver")
	c := cmd.(*runserverCommand)
	c.ctx, c.ready, c.now = ctx, ready, now
}

// SetRunserverSupervisor makes runserver of r take its auto-reloader from
// newSupervisor instead of autoreload.NewSupervisor, which refuses to run in
// a test binary.
func SetRunserverSupervisor(r *manage.Registry, newSupervisor func() (*autoreload.Supervisor, error)) {
	cmd, _ := r.Get("runserver")
	cmd.(*runserverCommand).newSupervisor = newSupervisor
}

// CheckMigrations runs the unapplied-migrations notice of runserver of r.
func CheckMigrations(ctx context.Context, r *manage.Registry) {
	runserverOf(r).checkMigrations(ctx)
}

// runserverOf returns the runserver command of r.
func runserverOf(r *manage.Registry) *runserverCommand {
	cmd, _ := r.Get("runserver")
	return cmd.(*runserverCommand)
}

// testserverOf returns the testserver command of r.
func testserverOf(r *manage.Registry) *testserverCommand {
	cmd, _ := r.Get("testserver")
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

// SetTestserverHandle makes testserver of r call handle with the fixtures
// and its options in place of its work, as Django's tests mock its handle.
func SetTestserverHandle(r *manage.Registry, handle func(fixtures []string, opts TestserverOptions) error) {
	testserverOf(r).handle = func(c *testserverCommand, fixtures []string) error {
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

// SetTestserverSteps replaces the steps of testserver of r, as Django's
// tests mock them: createTestDB gives the name of the test database in
// place of its creation, loaddata gets the fixtures in place of loading
// them, and runserver gets the options of runserver in place of serving.
func SetTestserverSteps(r *manage.Registry, createTestDB func() (string, error),
	loaddata func(fixtures []string) error, runserver func(RunserverOptions) error,
) {
	c := testserverOf(r)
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
func SetTestserverHooks(ctx context.Context, r *manage.Registry, ready func(net.Addr), now func() time.Time) {
	c := testserverOf(r)
	c.ctx, c.ready, c.now = ctx, ready, now
}

// The command types of the tests that build them with test hooks.
type (
	CreatesuperuserCommand = createsuperuserCommand
	ChangepasswordCommand  = changepasswordCommand
	ClearsessionsCommand   = clearsessionsCommand
)

// ErrNoDatabase is the error of a command that needs a database when none is
// configured.
var ErrNoDatabase = errNoDatabase

// hostOf returns the host of the commands of r, nil for a nil r.
func hostOf(r *manage.Registry) Host {
	if r == nil {
		return nil
	}
	return runserverOf(r).app
}

// NewCreatesuperuser returns createsuperuser in the host of the commands of
// r, with the prompt errors going to stderr.
func NewCreatesuperuser(r *manage.Registry, stderr io.Writer) *CreatesuperuserCommand {
	return &createsuperuserCommand{app: hostOf(r), stderr: stderr}
}

// SetPrompts replaces the line input, the password input and the system
// username of c, the mock_inputs and the patched get_system_username of
// Django's tests. A nil function keeps the default.
func (c *createsuperuserCommand) SetPrompts(input, getpass func(string) (string, error), systemUsername func() string) {
	c.input, c.getpass, c.systemUsername = input, getpass, systemUsername
}

// NewChangepassword returns changepassword in the host of the commands of
// r, with the validator messages going to stderr and getpass in place of the
// password input when it is not nil.
func NewChangepassword(r *manage.Registry, stderr io.Writer, getpass func(string) (string, error)) *ChangepasswordCommand {
	return &changepasswordCommand{app: hostOf(r), stderr: stderr, getpass: getpass}
}

// SetSystemUsername replaces auth.SystemUsername in c.
func (c *changepasswordCommand) SetSystemUsername(f func() string) { c.systemUsername = f }

// NewClearsessions returns clearsessions in the host of the commands of r,
// cleaning store.
func NewClearsessions(r *manage.Registry, store sessions.Store) *ClearsessionsCommand {
	return &clearsessionsCommand{app: hostOf(r), store: store}
}

// DefaultUsername exposes the default username that the username prompt of
// c offers for the user model m.
func (c *createsuperuserCommand) DefaultUsername(ctx context.Context, m *orm.Model) (string, error) {
	return c.defaultUsername(ctx, m)
}
