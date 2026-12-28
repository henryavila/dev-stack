package testkit

import (
	"sync"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// Clock é o fake de host.Clock: a hora só anda por Advance. É seguro para uso
// concorrente.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

var _ host.Clock = (*Clock)(nil)

func NewClock(now time.Time) *Clock {
	return &Clock{now: now}
}

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
