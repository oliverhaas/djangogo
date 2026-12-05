package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/oliverhaas/djangogo"
)

// serveCommand serves the project with net/http, the counterpart of
// gunicorn on the Django side. It stops on SIGINT or SIGTERM and lets the
// open requests finish.
type serveCommand struct {
	app  *djangogo.Application
	addr string
}

// Name returns the name of the command.
func (*serveCommand) Name() string { return "serve" }

// Help returns the help text of the command.
func (*serveCommand) Help() string { return "Serve the project with net/http." }

// Flags declares --addr.
func (c *serveCommand) Flags(fs *flag.FlagSet) {
	fs.StringVar(&c.addr, "addr", ":8000", "address to listen on")
}

// Run serves until the process gets SIGINT or SIGTERM.
func (c *serveCommand) Run([]string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr:              c.addr,
		Handler:           c.app.Handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
