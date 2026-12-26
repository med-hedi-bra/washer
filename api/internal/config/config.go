package config

import (
	"os"
	"strconv"
	"time"

	"washer-api/internal/mailer"
	"washer-api/internal/push"
	"washer-api/internal/sms"
)

type Config struct {
	Port        string
	DatabaseURL string
	PublicURL   string        // base URL of the UI, encoded in QR codes (phones must be able to reach it)
	Cycle       time.Duration // how long a machine stays in_use after a scan

	GoogleClientID string // OAuth "Web application" client ID; the Google ID token must be issued for it

	SMTP mailer.Mailer // where password reset emails are sent from
	Push push.Sender   // "your machine is done" notifications; off without VAPID keys
	SMS  sms.Sender    // the same by text message; off without Twilio credentials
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

		Push: push.Sender{
			PublicKey:  os.Getenv("VAPID_PUBLIC_KEY"),
			PrivateKey: os.Getenv("VAPID_PRIVATE_KEY"),
			Subject:    getenv("VAPID_SUBJECT", "no-reply@washer.local"),
		},

		SMS: sms.Sender{
			AccountSID: os.Getenv("TWILIO_ACCOUNT_SID"),
			AuthToken:  os.Getenv("TWILIO_AUTH_TOKEN"),
			From:       os.Getenv("TWILIO_FROM"),
			LogOnly:    os.Getenv("SMS_LOG_ONLY") == "true",
			BaseURL:    "https://api.twilio.com",
		},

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
