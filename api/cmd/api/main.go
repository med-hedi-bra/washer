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
	_ "time/tzdata" // the Docker image has no time zone database; /stats needs it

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

	if cfg.GoogleClientID == "" {
		slog.Warn("GOOGLE_CLIENT_ID is not set: Google login is disabled")
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.New(db, cfg.PublicURL, cfg.Cycle, cfg.GoogleClientID, cfg.SMTP),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go releaseLoop(ctx, db)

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

// releaseLoop frees machines whose cycle is over, once per second until ctx is cancelled.
// The state lives in the DB (in_use_until), so a restart just catches up on the next tick.
func releaseLoop(ctx context.Context, db *repository.DB) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := db.ReleaseExpired(ctx); err != nil {
				slog.Error("release expired", "err", err)
			} else if n > 0 {
				slog.Info("machines released", "count", n)
			}
		}
	}
}
