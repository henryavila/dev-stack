package real

import (
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

type clock struct{}

// NewClock devolve o relógio do host.
func NewClock() host.Clock {
	return clock{}
}

func (clock) Now() time.Time {
	return time.Now()
}
