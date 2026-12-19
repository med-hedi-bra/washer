package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"washer-api/internal/config"
	"washer-api/internal/handler"
	"washer-api/internal/repository"
)

func main() {
	cfg := config.Load()

	db, err := openWithRetry(cfg.DatabaseURL, 10, 2*time.Second)
	if err != nil {
		slog.Error("open db", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.New(db),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown", "err", err)
	}
}

func openWithRetry(dsn string, attempts int, wait time.Duration) (*repository.DB, error) {
	var err error
	for i := 1; i <= attempts; i++ {
		var db *repository.DB
		if db, err = repository.Open(dsn); err == nil {
			return db, nil
		}
		slog.Warn("db not ready", "attempt", i, "err", err)
		time.Sleep(wait)
	}
	return nil, err
}
