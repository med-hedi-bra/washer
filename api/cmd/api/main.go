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
	"washer-api/internal/model"
	"washer-api/internal/push"
	"washer-api/internal/repository"
	"washer-api/internal/sms"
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

	if !cfg.Push.Enabled() {
		slog.Warn("VAPID keys are not set: push notifications are disabled")
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.New(db, cfg.PublicURL, cfg.Cycle, cfg.GoogleClientID, cfg.SMTP, cfg.Push, cfg.SMS),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go releaseLoop(ctx, db, cfg.Push, cfg.SMS)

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

// releaseLoop frees machines whose cycle is over, once per second until ctx is cancelled,
// and notifies the customers who asked for it.
// The state lives in the DB (in_use_until), so a restart just catches up on the next tick.
func releaseLoop(ctx context.Context, db *repository.DB, pusher push.Sender, texter sms.Sender) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, subs, err := db.ReleaseExpired(ctx)
			if err != nil {
				slog.Error("release expired", "err", err)
				continue
			}
			if n > 0 {
				slog.Info("machines released", "count", n)
			}
			for _, sub := range subs {
				go notify(pusher, texter, sub) // a slow push or SMS service must not delay the next releases
			}
		}
	}
}

// notify is best effort: a failed notification is logged, not retried.
func notify(pusher push.Sender, texter sms.Sender, sub model.PushSubscription) {
	var err error
	if sub.Phone != "" {
		err = texter.Send(sub.Phone, "Washer: "+sub.MachineName+" is done. Your laundry is ready.")
	} else {
		err = pusher.Send(sub)
	}
	if err != nil {
		slog.Warn("notification", "machine", sub.MachineID, "err", err)
	}
}
