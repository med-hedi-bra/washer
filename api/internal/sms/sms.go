// Package sms sends text messages through Twilio's HTTP API.
package sms

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 10 * time.Second}

type Sender struct {
	AccountSID string // Twilio credentials; without them (and without LogOnly) SMS are off
	AuthToken  string
	From       string // the Twilio number that sends
	LogOnly    bool   // dev: write the message in the API logs instead of sending it
	BaseURL    string // Twilio's API; tests point it elsewhere
}

func (s Sender) Enabled() bool {
	return s.LogOnly || (s.AccountSID != "" && s.AuthToken != "" && s.From != "")
}

func (s Sender) Send(to, text string) error {
	if s.LogOnly {
		slog.Info("SMS not sent (SMS_LOG_ONLY)", "to", to, "text", text)
		return nil
	}
	form := url.Values{"To": {to}, "From": {s.From}, "Body": {text}}
	req, err := http.NewRequest("POST", s.BaseURL+"/2010-04-01/Accounts/"+s.AccountSID+"/Messages.json", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(s.AccountSID, s.AuthToken)
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("twilio answered %s", res.Status)
	}
	return nil
}
