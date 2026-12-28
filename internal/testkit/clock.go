package testkit

import (
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// Clock é o fake de host.Clock: a hora só anda por Advance.
type Clock struct {
	now time.Time
}

var _ host.Clock = (*Clock)(nil)

func NewClock(now time.Time) *Clock {
	return &Clock{now: now}
}

func (c *Clock) Now() time.Time { return c.now }

func (c *Clock) Advance(d time.Duration) { c.now = c.now.Add(d) }
