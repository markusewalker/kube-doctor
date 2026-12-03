package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
)

// ServeOption customizes Serve.
type ServeOption func(*serveConfig)

type serveConfig struct {
	onListening func(net.Addr)
}

// WithOnListening is a function that calls fn, in its own goroutine, once the server is accepting
// connections. It receives the address actually bound, which differs from the requested one when the
// port is 0.
func WithOnListening(fn func(net.Addr)) ServeOption {
	return func(c *serveConfig) { c.onListening = fn }
}

// Serve is a function that listens on address and serves handler until ctx is cancelled, then shuts
// down gracefully.
func Serve(ctx context.Context, address string, handler http.Handler, announce io.Writer, opts ...ServeOption) error {
	var config serveConfig

	for _, opt := range opts {
		opt(&config)
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}

	srv := &http.Server{
		Handler:           handler,
		IdleTimeout:       time.Minute,
		ReadHeaderTimeout: timeout.TenSecondTimeout,
		WriteTimeout:      timeout.FourtySecondTimeout,
	}

	_, _ = fmt.Fprintf(announce, "KubeDoctor API listening on http://%s\n", listener.Addr())

	errs := make(chan error, 1)

	go func() { errs <- srv.Serve(listener) }()

	if config.onListening != nil {
		go config.onListening(listener.Addr())
	}

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout.FiveSecondTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	if err := <-errs; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}
