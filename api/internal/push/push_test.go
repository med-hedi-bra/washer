package push_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"

	"washer-api/internal/model"
	"washer-api/internal/push"
)

func TestSend(t *testing.T) {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	sender := push.Sender{PublicKey: public, PrivateKey: private, Subject: "test@example.com"}

	for status, wantErr := range map[int]bool{http.StatusCreated: false, http.StatusGone: true} {
		var got *http.Request
		service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r
			w.WriteHeader(status)
		}))

		err := sender.Send(model.PushSubscription{
			Endpoint:    service.URL,
			P256dh:      public, // any valid P-256 public key will do
			Auth:        "AAAAAAAAAAAAAAAAAAAAAA",
			MachineName: "W1",
		})
		service.Close()

		if (err != nil) != wantErr {
			t.Errorf("status %d: got error %v", status, err)
		}
		if got == nil || got.Header.Get("Authorization") == "" || got.Header.Get("TTL") != "3600" {
			t.Errorf("status %d: unexpected request %v", status, got)
		}
	}
}
