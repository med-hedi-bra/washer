package config

import (
	"os"
	"strconv"
	"time"

	"washer-api/internal/mailer"
)

type Config struct {
	Port        string
	DatabaseURL string
	PublicURL   string        // base URL of the UI, encoded in QR codes (phones must be able to reach it)
	Cycle       time.Duration // how long a machine stays in_use after a scan

	GoogleClientID string // OAuth "Web application" client ID; the Google ID token must be issued for it

	SMTP mailer.Mailer // where password reset emails are sent from
}

func Load() Config {
	secs, err := strconv.Atoi(getenv("CYCLE_SECONDS", "10"))
	if err != nil || secs <= 0 {
		secs = 10
	}
	return Config{
		Port:        getenv("PORT", "8080"),
		DatabaseURL: getenv("DATABASE_URL", "postgres://washer:washer@localhost:5432/washer?sslmode=disable"),
		PublicURL:   getenv("PUBLIC_URL", "http://localhost:5173"),
		Cycle:       time.Duration(secs) * time.Second,

		GoogleClientID: os.Getenv("GOOGLE_CLIENT_ID"),

		SMTP: mailer.Mailer{
			Addr:     getenv("SMTP_ADDR", "localhost:1025"),
			User:     os.Getenv("SMTP_USER"),
			Password: os.Getenv("SMTP_PASSWORD"),
			From:     getenv("SMTP_FROM", "no-reply@washer.local"),
		},
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
