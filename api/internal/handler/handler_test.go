// These tests call the real routes against a real Postgres (`make test` provides one).
package handler_test

import (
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
	"washer-api/internal/repository"
)

func newAPI(t *testing.T) http.Handler {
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
	return handler.New(db, "http://localhost:5173", time.Minute, "", mailer.Mailer{})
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
