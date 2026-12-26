package config

import (
	"testing"
	"time"
)

func TestLoadCycleSeconds(t *testing.T) {
	// A missing or nonsense value falls back to 10 seconds.
	for value, want := range map[string]time.Duration{
		"45":  45 * time.Second,
		"":    10 * time.Second,
		"0":   10 * time.Second,
		"abc": 10 * time.Second,
	} {
		t.Setenv("CYCLE_SECONDS", value)
		if got := Load().Cycle; got != want {
			t.Errorf("CYCLE_SECONDS=%q: got %v, want %v", value, got, want)
		}
	}
}
