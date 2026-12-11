// test-fixture starts the API with disposable synthetic data for browser tests.
package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cbt-platform/apps/api/internal/config"
	"cbt-platform/apps/api/internal/platform/httpserver"
	"cbt-platform/apps/api/internal/testfixture"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dsn := os.Getenv("CBT_TEST_DATABASE_URL")
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
		(parsed.Hostname() != "127.0.0.1" && parsed.Hostname() != "::1" && parsed.Hostname() != "localhost") ||
		parsed.Path == "" || parsed.Path == "/" {
		return errors.New("CBT_TEST_DATABASE_URL must identify a disposable database on loopback")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	pool, cleanup, err := testfixture.Open(ctx, dsn, 12)
	if err != nil {
		return err
	}
	defer cleanup()
	if _, err := testfixture.Seed(ctx, pool, 2); err != nil {
		return err
	}
	app := &http.Server{
		Addr: "127.0.0.1:18080",
		Handler: httpserver.New(pool, config.Config{
			WebOrigin:  "http://127.0.0.1:13000",
			SessionTTL: time.Hour,
		}, slog.Default()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errs := make(chan error, 1)
	go func() { errs <- app.ListenAndServe() }()
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		return app.Shutdown(closeCtx)
	}
}
