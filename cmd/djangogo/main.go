// Command djangogo is the Djan-Go-Go command line, the counterpart of
// django-admin: "djangogo startproject mysite" creates a project, and the
// main package of the project then runs its management commands.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/oliverhaas/djangogo"
	"github.com/oliverhaas/djangogo/conf"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run builds an application without apps or database and runs the command
// args name, with stdout and stderr as the streams of the commands. It
// returns the exit code instead of calling os.Exit, so that the deferred
// Close runs, and it takes the streams so that the tests can read them.
func run(args []string, stdout, stderr io.Writer) int {
	app, err := djangogo.New(conf.Settings{
		Debug:     true,
		SecretKey: "djangogo-command-line",
	})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	defer func() { _ = app.Close() }()
	app.Out, app.Err = stdout, stderr
	return app.Run(args)
}
