// Command djangogo is the benchmark blog in djangogo, the counterpart of the
// Django project in ../django. It runs the management commands of the
// project, as manage.py does there:
//
//	go run ./examples/benchmark/djangogo migrate
//	go run ./examples/benchmark/djangogo seed
//	go run ./examples/benchmark/djangogo serve --addr :8000
package main

import (
	"fmt"
	"os"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/contrib/admin"
	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/contrib/contenttypes"
	"github.com/oliverhaas/djangogo/contrib/sessions"

	"github.com/oliverhaas/djangogo/examples/benchmark/djangogo/blog"

	// Importing the migrations of an app registers them with migrate.
	_ "github.com/oliverhaas/djangogo/examples/benchmark/djangogo/migrations/admin"
	_ "github.com/oliverhaas/djangogo/examples/benchmark/djangogo/migrations/auth"
	_ "github.com/oliverhaas/djangogo/examples/benchmark/djangogo/migrations/blog"
	_ "github.com/oliverhaas/djangogo/examples/benchmark/djangogo/migrations/contenttypes"
	_ "github.com/oliverhaas/djangogo/examples/benchmark/djangogo/migrations/sessions"
)

func main() {
	os.Exit(run())
}

// run builds the application and runs the command the arguments name. It
// returns the exit code instead of calling os.Exit, so that the deferred
// Close runs.
func run() int {
	s, err := settings()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	app, err := djangogo.New(s,
		&blog.App{},
		admin.App{},
		auth.App{},
		contenttypes.App{},
		sessions.App{},
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = app.Close() }()
	if err := app.Commands.Register(&serveCommand{app: app}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return app.Run(os.Args[1:])
}
