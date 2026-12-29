package testkit

import (
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

func TestClock(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c := NewClock(start)
	var port host.Clock = c
	if got := port.Now(); !got.Equal(start) {
		t.Errorf("Now = %v, quer %v", got, start)
	}
	c.Advance(time.Minute)
	c.Advance(time.Second)
	if got, want := port.Now(), start.Add(61*time.Second); !got.Equal(want) {
		t.Errorf("Now = %v, quer %v", got, want)
	}
}
