// Unit tests of the handler helpers: no database needed.
package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"washer-api/internal/model"
	"washer-api/internal/repository"
)

func TestStatsParams(t *testing.T) {
	tests := []struct {
		query string
		days  int
		tz    string
		valid bool
	}{
		{"", 7, "UTC", true},
		{"?days=30&tz=Europe/Paris", 30, "Europe/Paris", true},
		{"?days=90", 90, "UTC", true},
		{"?days=0", 0, "", false},
		{"?days=91", 0, "", false},
		{"?days=abc", 0, "", false},
		{"?tz=Mars/Base", 0, "", false},
		{"?tz=Local", 0, "", false},
	}
	for _, tt := range tests {
		days, loc, msg := statsParams(httptest.NewRequest("GET", "/stats"+tt.query, nil))
		if (msg == "") != tt.valid {
			t.Errorf("%q: got message %q", tt.query, msg)
			continue
		}
		if tt.valid && (days != tt.days || loc.String() != tt.tz) {
			t.Errorf("%q: got %d days in %s", tt.query, days, loc)
		}
	}
}

func TestFillDays(t *testing.T) {
	since := time.Date(2026, 2, 27, 0, 0, 0, 0, time.UTC)
	got := fillDays([]model.DailyStats{{Date: "2026-02-28", Cycles: 3, RevenueCents: 900}}, since, 3)

	want := []model.DailyStats{
		{Date: "2026-02-27"},
		{Date: "2026-02-28", Cycles: 3, RevenueCents: 900},
		{Date: "2026-03-01"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d days, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("day %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestPathID(t *testing.T) {
	for value, valid := range map[string]bool{"12": true, "0": false, "-1": false, "abc": false, "": false} {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("id", value)
		w := httptest.NewRecorder()
		if _, ok := pathID(w, r); ok != valid {
			t.Errorf("%q: got ok=%v", value, ok)
		}
		if !valid && w.Code != http.StatusBadRequest {
			t.Errorf("%q: got status %d", value, w.Code)
		}
	}
}

func TestDecode(t *testing.T) {
	for body, valid := range map[string]bool{`{"name":"W1"}`: true, `{"nope":1}`: false, `{`: false} {
		w := httptest.NewRecorder()
		var in model.NewMachine
		if ok := decode(w, httptest.NewRequest("POST", "/", strings.NewReader(body)), &in); ok != valid {
			t.Errorf("%s: got ok=%v", body, ok)
		}
		if !valid && w.Code != http.StatusBadRequest {
			t.Errorf("%s: got status %d", body, w.Code)
		}
	}
}

func TestFail(t *testing.T) {
	for err, want := range map[error]int{
		repository.ErrNotFound:  http.StatusNotFound,
		repository.ErrDuplicate: http.StatusConflict,
		errors.New("boom"):      http.StatusInternalServerError,
	} {
		w := httptest.NewRecorder()
		fail(w, err)
		if w.Code != want {
			t.Errorf("%v: got %d, want %d", err, w.Code, want)
		}
		if strings.Contains(w.Body.String(), "boom") {
			t.Errorf("internal error leaked to the client: %s", w.Body)
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("preflight reached the handler") })
	w := httptest.NewRecorder()
	cors(next).ServeHTTP(w, httptest.NewRequest(http.MethodOptions, "/laundromats", nil))

	if w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("got %d %v", w.Code, w.Header())
	}
}
