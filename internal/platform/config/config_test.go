package config

import (
	"testing"
	"time"
)

func TestDuration(t *testing.T) {
	t.Setenv("TEST_DURATION", "")
	got, err := Duration("TEST_DURATION", 30*time.Second)
	if err != nil || got != 30*time.Second {
		t.Fatalf("fallback = %v, %v; want 30s, nil", got, err)
	}

	t.Setenv("TEST_DURATION", "45s")
	got, err = Duration("TEST_DURATION", 30*time.Second)
	if err != nil || got != 45*time.Second {
		t.Fatalf("parsed = %v, %v; want 45s, nil", got, err)
	}

	t.Setenv("TEST_DURATION", "bad")
	if _, err := Duration("TEST_DURATION", 30*time.Second); err == nil {
		t.Fatal("expected error for invalid duration")
	}

	t.Setenv("TEST_DURATION", "0s")
	if _, err := Duration("TEST_DURATION", 30*time.Second); err == nil {
		t.Fatal("expected error for non-positive duration")
	}
}
