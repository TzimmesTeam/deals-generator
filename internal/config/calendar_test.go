package config

import (
	"testing"
	"time"
)

// Term boundaries use normalized calendar arithmetic, unlike coupon dates.
func TestTermCalendarNormalization(t *testing.T) {
	d := time.Date(2025, 1, 31, 0, 0, 0, 0, time.UTC)
	if got := (Term{N: 1, Unit: 'm'}).Add(d, 1).Format(DateLayout); got != "2025-03-03" {
		t.Fatalf("bucket boundary %s", got)
	}
}
