package model_test

import (
	"strings"
	"testing"

	"washer-api/internal/model"
)

func TestPushSubscriptionValidate(t *testing.T) {
	p256dh, auth := strings.Repeat("A", 87), strings.Repeat("A", 22)
	tests := []struct {
		name     string
		endpoint string
		p256dh   string
		ok       bool
	}{
		{"chrome", "https://fcm.googleapis.com/fcm/send/abc", p256dh, true},
		{"firefox", "https://updates.push.services.mozilla.com/wpush/v2/abc", p256dh, true},
		{"safari", "https://web.push.apple.com/abc", p256dh, true},
		{"not https", "http://fcm.googleapis.com/fcm/send/abc", p256dh, false},
		{"other host", "https://example.com/abc", p256dh, false},
		{"lookalike host", "https://fcm.googleapis.com.example.com/abc", p256dh, false},
		{"internal address", "https://localhost:8080/abc", p256dh, false},
		{"bad key", "https://web.push.apple.com/abc", "short", false},
	}
	for _, tt := range tests {
		p := model.PushSubscription{Endpoint: tt.endpoint, P256dh: tt.p256dh, Auth: auth}
		if msg := p.Validate(); (msg == "") != tt.ok {
			t.Errorf("%s: got %q", tt.name, msg)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"+33 6 12-34.56 78", "+33612345678", true},
		{"0612345678", "0612345678", false},
		{"+0612345678", "+0612345678", false},
		{"+33abc", "+33abc", false},
		{"", "", false},
	}
	for _, tt := range tests {
		if got, ok := model.NormalizePhone(tt.in); got != tt.want || ok != tt.ok {
			t.Errorf("%q: got %q %v", tt.in, got, ok)
		}
	}
}
