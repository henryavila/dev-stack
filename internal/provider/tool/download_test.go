package tool

import (
	"context"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// dropper é o curl que cai drops vezes, com um pedaço do pacote no stdout.
type dropper struct {
	*box
	drops  int
	limits []time.Duration
	stop   func() // roda em cada queda
}

func (d *dropper) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	if c.Argv[0] != "curl" {
		return d.box.Run(ctx, c)
	}
	d.limits = append(d.limits, c.Limit)
	if len(d.limits) <= d.drops {
		time.Sleep(dropAfter)
		d.stop()
		return host.Result{Code: 56, Stdout: d.pkg[:len(d.pkg)/2], Stderr: []byte("curl: (56) unexpected eof")}, nil
	}
	return d.box.Run(ctx, c)
}

const dropAfter = 2 * time.Millisecond

// A conexão que cai é tentada de novo, até três vezes ao todo e num prazo só. O
// pedaço nunca se junta ao pacote inteiro, nem é gravado; cancelado, não insiste.
func TestDownloadQueCai(t *testing.T) {
	for _, c := range []struct {
		drops, runs int
		cancel      bool
		want        string
	}{{0, 1, false, ""}, {1, 2, false, ""}, {2, 3, false, ""}, {9, 3, false, "unexpected eof"}, {9, 1, true, "unexpected eof"}} {
		ctx, cancel := context.WithCancel(context.Background())
		d := &dropper{box: newBox(t), drops: c.drops, stop: func() {}}
		if c.cancel {
			d.stop = cancel
		}
		a := NewApplier(host.Ports{FS: d, Exec: d, Data: data, Home: home}).(applier)
		a.rel = d.rel
		err := a.Apply(ctx, domain.Action{Effect: domain.EffectCreate, Resource: node22()})
		cancel()
		if c.want != "" {
			refused(t, err, c.want)
		} else if err != nil || d.text(data+"/bin/mise") != exe {
			t.Errorf("%+v: %v", c, err)
		}
		if len(d.limits) != c.runs || c.want != "" && d.writes != nil {
			t.Errorf("%+v: %d chamadas, e mudou %q", c, len(d.limits), d.writes)
		}
		for i, limit := range d.limits {
			if most := fetchLimit - time.Duration(i)*dropAfter; limit > most || limit < fetchLimit-time.Minute {
				t.Errorf("%+v: limite %v na chamada %d, quer até %v", c, limit, i+1, most)
			}
		}
	}
}
