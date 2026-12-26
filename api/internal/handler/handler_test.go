// These tests call the real routes against a real Postgres (`make test` provides one).
package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"washer-api/internal/handler"
	"washer-api/internal/mailer"
	"washer-api/internal/push"
	"washer-api/internal/repository"
	"washer-api/internal/sms"
)

func newAPI(t *testing.T) http.Handler {
	t.Helper()
	return handler.New(newDB(t), "http://localhost:5173", time.Minute, "", mailer.Mailer{}, push.Sender{}, sms.Sender{})
}

func newDB(t *testing.T) *repository.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set: run `make test`")
	}
	db, err := repository.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// call sends one request, checks the status code and returns the decoded JSON object (nil for none).
func call(t *testing.T, api http.Handler, method, path, token, body string, want int) map[string]any {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res := httptest.NewRecorder()
	api.ServeHTTP(res, req)
	if res.Code != want {
		t.Fatalf("%s %s: got %d, want %d (%s)", method, path, res.Code, want, res.Body)
	}
	var out map[string]any
	_ = json.Unmarshal(res.Body.Bytes(), &out)
	return out
}

// register creates a new account and returns its session token.
func register(t *testing.T, api http.Handler) string {
	t.Helper()
	email := "user" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@example.com"
	out := call(t, api, "POST", "/auth/register", "", `{"email":"`+email+`","password":"password123"}`, http.StatusCreated)
	return out["token"].(string)
}

func id(out map[string]any) string { return strconv.Itoa(int(out["id"].(float64))) }

// newMachine creates a laundromat with one washer and returns their paths.
func newMachine(t *testing.T, api http.Handler, token string) (laundromat, machine string) {
	t.Helper()
	l := call(t, api, "POST", "/laundromats", token, `{"name":"Wash","address":"1 rue A","city":"Paris"}`, http.StatusCreated)
	laundromat = "/laundromats/" + id(l)
	m := call(t, api, "POST", laundromat+"/machines", token, `{"name":"W1","type":"washer"}`, http.StatusCreated)
	return laundromat, "/machines/" + id(m)
}

func TestLoginAndLogout(t *testing.T) {
	api := newAPI(t)
	call(t, api, "GET", "/laundromats", "", "", http.StatusUnauthorized)

	token := register(t, api)
	call(t, api, "POST", "/auth/logout", token, "", http.StatusNoContent)
	call(t, api, "GET", "/laundromats", token, "", http.StatusUnauthorized)
}

func TestOtherUsersDataIsNotFound(t *testing.T) {
	api := newAPI(t)
	laundromat, machine := newMachine(t, api, register(t, api))
	other := register(t, api)

	call(t, api, "GET", laundromat, other, "", http.StatusNotFound)
	call(t, api, "GET", machine, other, "", http.StatusNotFound)
	call(t, api, "PATCH", machine+"/status", other, `{"status":"out_of_service"}`, http.StatusNotFound)
	call(t, api, "DELETE", laundromat, other, "", http.StatusNotFound)
}

func TestStartMachine(t *testing.T) {
	api := newAPI(t)
	_, machine := newMachine(t, api, register(t, api))

	// No token: customers are anonymous.
	call(t, api, "POST", machine+"/start", "", "", http.StatusOK)
	call(t, api, "POST", machine+"/start", "", "", http.StatusConflict)

	out := call(t, api, "GET", machine+"/status", "", "", http.StatusOK)
	if out["status"] != "in_use" || out["seconds_left"].(float64) <= 0 {
		t.Errorf("after start: got %v", out)
	}
}

func TestNotificationsNotConfigured(t *testing.T) {
	api := newAPI(t)
	_, machine := newMachine(t, api, register(t, api))

	out := call(t, api, "GET", "/notification-options", "", "", http.StatusOK)
	if out["push_key"] != "" || out["sms"] != false {
		t.Errorf("options: got %v", out)
	}
	call(t, api, "POST", machine+"/push", "", "{}", http.StatusServiceUnavailable)
	call(t, api, "POST", machine+"/sms", "", "{}", http.StatusServiceUnavailable)
}

// A valid subscription body for the browser behind `endpoint`.
func subscription(endpoint string) string {
	p256dh := strings.Repeat("A", 87) // 65 bytes
	auth := strings.Repeat("A", 22)   // 16 bytes
	return `{"endpoint":"` + endpoint + `","p256dh":"` + p256dh + `","auth":"` + auth + `"}`
}

func TestPushSubscription(t *testing.T) {
	db := newDB(t)
	// The keys are only handed out here, nothing is sent.
	api := handler.New(db, "http://localhost:5173", time.Second, "", mailer.Mailer{}, push.Sender{PublicKey: "public", PrivateKey: "private"}, sms.Sender{})
	_, machine := newMachine(t, api, register(t, api)) // a 1 s cycle
	mine := subscription("https://fcm.googleapis.com/fcm/send/mine")

	if out := call(t, api, "GET", "/notification-options", "", "", http.StatusOK); out["push_key"] != "public" {
		t.Errorf("public key: got %v", out)
	}
	call(t, api, "POST", "/machines/999999999/push", "", mine, http.StatusNotFound)
	call(t, api, "POST", machine+"/push", "", subscription("https://evil.example.com/x"), http.StatusUnprocessableEntity)
	call(t, api, "POST", machine+"/push", "", mine, http.StatusConflict) // not running yet

	call(t, api, "POST", machine+"/start", "", "", http.StatusOK)
	call(t, api, "POST", machine+"/push", "", mine, http.StatusNoContent)
	call(t, api, "POST", machine+"/push", "", mine, http.StatusNoContent) // asking again is fine
	call(t, api, "POST", machine+"/push", "", subscription("https://fcm.googleapis.com/fcm/send/other"), http.StatusConflict)

	time.Sleep(1100 * time.Millisecond)
	if got := release(t, db, machine); got != 1 {
		t.Errorf("end of cycle: got %d subscriptions, want 1", got)
	}
}

func TestStoppedCycleIsNotNotified(t *testing.T) {
	db := newDB(t)
	api := handler.New(db, "http://localhost:5173", time.Second, "", mailer.Mailer{}, push.Sender{PublicKey: "public", PrivateKey: "private"}, sms.Sender{})
	token := register(t, api)
	_, machine := newMachine(t, api, token)

	call(t, api, "POST", machine+"/start", "", "", http.StatusOK)
	call(t, api, "POST", machine+"/push", "", subscription("https://web.push.apple.com/x"), http.StatusNoContent)
	call(t, api, "PATCH", machine+"/status", token, `{"status":"available"}`, http.StatusOK)

	// A new cycle does not inherit the old subscription.
	call(t, api, "POST", machine+"/start", "", "", http.StatusOK)
	time.Sleep(1100 * time.Millisecond)
	if got := release(t, db, machine); got != 0 {
		t.Errorf("got %d subscriptions, want 0", got)
	}
}

func TestSMSSubscription(t *testing.T) {
	db := newDB(t)
	api := handler.New(db, "http://localhost:5173", time.Second, "", mailer.Mailer{}, push.Sender{}, sms.Sender{LogOnly: true})
	token := register(t, api)
	_, machine := newMachine(t, api, token)
	const mine = `{"phone":"+33 6 12 34 56 78"}`

	call(t, api, "POST", machine+"/sms", "", `{"phone":"0612345678"}`, http.StatusUnprocessableEntity)
	call(t, api, "POST", machine+"/sms", "", mine, http.StatusConflict) // not running yet

	call(t, api, "POST", machine+"/start", "", "", http.StatusOK)
	call(t, api, "POST", machine+"/sms", "", mine, http.StatusNoContent)
	call(t, api, "POST", machine+"/sms", "", mine, http.StatusNoContent) // asking again is fine, and not counted
	call(t, api, "POST", machine+"/sms", "", `{"phone":"+33700000000"}`, http.StatusConflict)

	time.Sleep(1100 * time.Millisecond)
	if got := release(t, db, machine); got != 1 {
		t.Errorf("end of cycle: got %d subscriptions, want 1", got)
	}

	// Three SMS a day per number.
	for _, want := range []int{http.StatusNoContent, http.StatusNoContent, http.StatusTooManyRequests} {
		call(t, api, "PATCH", machine+"/status", token, `{"status":"available"}`, http.StatusOK)
		call(t, api, "POST", machine+"/start", "", "", http.StatusOK)
		call(t, api, "POST", machine+"/sms", "", mine, want)
	}
}

// release runs the auto-release job once and counts the subscriptions of this machine.
func release(t *testing.T, db *repository.DB, machine string) (n int) {
	t.Helper()
	_, subs, err := db.ReleaseExpired(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range subs {
		if "/machines/"+strconv.FormatInt(s.MachineID, 10) == machine {
			n++
		}
	}
	return n
}
