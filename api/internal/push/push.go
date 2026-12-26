// Package push sends Web Push notifications to customers' browsers.
package push

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"washer-api/internal/model"
)

// How long the push service keeps trying to reach a phone that is offline when the cycle ends.
const ttl = time.Hour

var client = &http.Client{Timeout: 10 * time.Second}

type Sender struct {
	PublicKey  string // VAPID key pair; without it notifications are off
	PrivateKey string
	Subject    string // contact email (or https URL) given to the push service
}

func (s Sender) Enabled() bool { return s.PublicKey != "" && s.PrivateKey != "" }

// Send shows "<machine> is done" on the subscribed browser (see ui/public/sw.js).
func (s Sender) Send(sub model.PushSubscription) error {
	message, err := json.Marshal(map[string]string{
		"title": sub.MachineName + " is done",
		"body":  "Your cycle is finished. Your laundry is ready.",
		"url":   fmt.Sprintf("/?scan=%d", sub.MachineID),
	})
	if err != nil {
		return err
	}
	res, err := webpush.SendNotification(message,
		&webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth}},
		&webpush.Options{
			HTTPClient:      client,
			Subscriber:      s.Subject,
			VAPIDPublicKey:  s.PublicKey,
			VAPIDPrivateKey: s.PrivateKey,
			TTL:             int(ttl.Seconds()),
			Urgency:         webpush.UrgencyHigh, // wake a sleeping phone
		})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("push service answered %s", res.Status)
	}
	return nil
}
