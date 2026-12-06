package application_test

import (
	"testing"
	"time"

	"github.com/cryptrx/bit/internal/contexts/cases/application"
)

func TestNewClock_ReturnsUTCTime(t *testing.T) {
	t.Parallel()
	c := application.NewClock()
	before := time.Now().UTC().Add(-time.Minute)
	got := c.Now()
	after := time.Now().UTC().Add(time.Minute)

	if got.Before(before) || got.After(after) {
		t.Fatalf("saat aralık dışı: %v", got)
	}
	if got.Location() != time.UTC {
		t.Fatalf("UTC bekleniyordu: %v", got.Location())
	}
}
