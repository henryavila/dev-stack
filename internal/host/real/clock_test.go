package real_test

import (
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// TestClockContrato roda a mesma tabela contra o fake e o real (ADR 0026).
func TestClockContrato(t *testing.T) {
	const step = 2 * time.Millisecond
	begin := time.Now()
	fake := testkit.NewClock(begin)
	cases := []struct {
		name  string
		clock host.Clock
		pass  func()
	}{
		{"testkit", fake, func() { fake.Advance(step) }},
		{"real", real.NewClock(), func() { time.Sleep(step) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			first := c.clock.Now()
			c.pass()
			second := c.clock.Now()
			if first.Before(begin) || second.Sub(first) < step || second.After(time.Now().Add(step)) {
				t.Errorf("Now = %v e, %v depois, %v; o teste começou em %v", first, step, second, begin)
			}
		})
	}
}
