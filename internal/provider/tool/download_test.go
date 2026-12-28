package tool

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// cut é uma tentativa que não dá certo: leva took e sai com code, ou é encerrada
// no limite, se took passa dele.
type cut struct {
	took time.Duration
	code int
}

// dropper é o curl que falha como em cuts, com um pedaço do pacote no stdout.
type dropper struct {
	*box
	cuts   []cut
	begin  time.Time
	starts []time.Duration // de cada chamada, desde begin
	limits []time.Duration
}

func (d *dropper) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if err := ctx.Err(); err != nil {
		return host.Result{}, err
	}
	if c.Argv[0] != "curl" {
		return d.box.Run(ctx, c)
	}
	n := len(d.starts)
	d.starts, d.limits = append(d.starts, time.Since(d.begin)), append(d.limits, c.Limit)
	if n >= len(d.cuts) {
		return d.box.Run(ctx, c)
	}
	time.Sleep(min(d.cuts[n].took, c.Limit))
	if d.cuts[n].took > c.Limit {
		return host.Result{}, host.ErrLimit
	}
	return host.Result{Code: d.cuts[n].code, Stdout: d.pkg[:len(d.pkg)/2], Stderr: []byte("motivo do curl")}, nil
}

// A conexão que cai é tentada de novo, até três vezes ao todo, com 2 s entre uma e
// outra e num prazo só. O pedaço nunca se junta ao pacote inteiro, nem é gravado. O
// relógio é o do synctest.
func TestDownloadQueCai(t *testing.T) {
	const second = time.Second
	drop, almost := cut{second, 56}, fetchLimit-second
	for name, c := range map[string]struct {
		cuts   []cut
		cancel time.Duration // zero é nunca
		starts []time.Duration
		ends   time.Duration // quando o Apply volta
		want   string
	}{
		"de primeira":             {nil, 0, []time.Duration{0}, 0, ""},
		"uma queda":               {[]cut{drop}, 0, []time.Duration{0, 3 * second}, 3 * second, ""},
		"duas quedas":             {[]cut{drop, {second, 18}}, 0, []time.Duration{0, 3 * second, 6 * second}, 6 * second, ""},
		"três quedas":             {[]cut{drop, drop, drop}, 0, []time.Duration{0, 3 * second, 6 * second}, 7 * second, "código 56"},
		"erro do HTTP":            {[]cut{{second, 22}}, 0, []time.Duration{0}, second, "código 22"},
		"queda e erro do HTTP":    {[]cut{drop, {second, 22}}, 0, []time.Duration{0, 3 * second}, 4 * second, "código 22"},
		"no limite":               {[]cut{{fetchLimit + second, 56}}, 0, []time.Duration{0}, fetchLimit, host.ErrLimit.Error()},
		"sem prazo para outra":    {[]cut{{almost, 56}}, 0, []time.Duration{0}, fetchLimit, "código 56"},
		"o prazo é de todas":      {[]cut{{almost - 9*second, 56}, {fetchLimit, 56}}, 0, []time.Duration{0, almost - 7*second}, fetchLimit, host.ErrLimit.Error()},
		"cancelado entre as duas": {[]cut{drop}, 2 * second, []time.Duration{0}, 2 * second, "código 56"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if c.cancel != 0 {
					time.AfterFunc(c.cancel, cancel)
				}
				d := &dropper{box: newBox(t), cuts: c.cuts, begin: time.Now()}
				a := NewApplier(host.Ports{FS: d, Exec: d, Data: data, Home: home}).(applier)
				a.rel = d.rel
				err := a.Apply(ctx, domain.Action{Effect: domain.EffectCreate, Resource: node22()})
				if took := time.Since(d.begin); took != c.ends {
					t.Errorf("voltou em %v, quer %v", took, c.ends)
				}
				d.check(t, err, c.starts, c.want)
			})
		})
	}
}

// check confere quando cada tentativa começou, e que o limite dela é o que faltava
// do prazo.
func (d *dropper) check(t *testing.T, err error, starts []time.Duration, want string) {
	t.Helper()
	if want != "" {
		refused(t, err, want)
		if d.writes != nil {
			t.Errorf("mudou %q", d.writes)
		}
	} else if err != nil || d.text(data+"/bin/mise") != exe {
		t.Errorf("não instalou: %v", err)
	}
	if len(d.starts) != len(starts) {
		t.Fatalf("tentativas em %v, quer %v", d.starts, starts)
	}
	for i, at := range starts {
		if d.starts[i] != at || d.limits[i] != fetchLimit-at {
			t.Errorf("tentativa %d em %v com limite %v, quer em %v com %v", i+1, d.starts[i], d.limits[i], at, fetchLimit-at)
		}
	}
}
