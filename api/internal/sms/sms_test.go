package sms_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"washer-api/internal/sms"
)

func TestSend(t *testing.T) {
	for status, wantErr := range map[int]bool{http.StatusCreated: false, http.StatusUnauthorized: true} {
		twilio := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, password, _ := r.BasicAuth()
			if r.URL.Path != "/2010-04-01/Accounts/sid/Messages.json" || user != "sid" || password != "token" ||
				r.FormValue("To") != "+33612345678" || r.FormValue("From") != "+15550000000" || r.FormValue("Body") != "done" {
				t.Errorf("unexpected request %s %v", r.URL.Path, r.Form)
			}
			w.WriteHeader(status)
		}))
		sender := sms.Sender{AccountSID: "sid", AuthToken: "token", From: "+15550000000", BaseURL: twilio.URL}

		if err := sender.Send("+33612345678", "done"); (err != nil) != wantErr {
			t.Errorf("status %d: got error %v", status, err)
		}
		twilio.Close()
	}
}
