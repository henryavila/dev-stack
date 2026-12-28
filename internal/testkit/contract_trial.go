package testkit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// stage é uma chamada ao provider ou ao Case, com os comandos dela.
type stage struct {
	name  string
	steps []Step
	call  func(ctx context.Context, ro host.ReadPorts, rw host.Ports) error
	probe bool // é do provider e se está provando: o erro de cada porta tem de voltar
}

// played é uma fase que passou e os métodos da Platform que ela chamou.
type played struct {
	stage
	calls []string
}

// trial é o provider num host novo, com o que já rodou nele.
type trial struct {
	t     testing.TB
	c     Case
	d     provider.Descriptor
	w     world
	start worldState // depois do Prepare
	past  []played
}

// newTrial monta o host e roda o Prepare.
func newTrial(t testing.TB, c Case, d provider.Descriptor) (*trial, bool) {
	t.Helper()
	tr := &trial{t: t, c: c, d: d}
	w, err := newWorld(c.Sample)
	if err != nil {
		return nil, tr.fail("host do harness: %v", err)
	}
	tr.w, tr.start = w, w.snapshot()
	if c.Prepare != nil {
		ok := tr.play(stage{name: "Prepare", call: func(ctx context.Context, _ host.ReadPorts, rw host.Ports) error {
			return c.Prepare(ctx, rw)
		}})
		if !ok || !tr.keepsOthers("Prepare") {
			return nil, false
		}
		tr.start = w.snapshot()
	}
	return tr, true
}

// fail registra a falha e devolve falso.
func (tr *trial) fail(format string, args ...any) bool {
	tr.t.Helper()
	tr.t.Errorf("contrato: %s: %s", tr.d.Kind, fmt.Sprintf(format, args...))
	return false
}

// play roda a fase e confere o roteiro.
func (tr *trial) play(s stage) bool {
	tr.t.Helper()
	exec := NewExec(s.steps)
	calls, err := tr.w.run(tr.d, s, exec)
	if err != nil {
		return tr.fail("%s falhou: %v", s.name, err)
	}
	if len(exec.stray) > 0 {
		return tr.fail("%s rodou comando fora do roteiro: %s", s.name, exec.stray[0])
	}
	if rest := exec.Rest(); len(rest) > 0 {
		return tr.fail("%s deixou passo no roteiro: %s", s.name, strings.Join(rest[0].Call.Argv, " "))
	}
	tr.past = append(tr.past, played{s, calls})
	return true
}

// run devolve os métodos da Platform que a fase chamou.
func (w world) run(d provider.Descriptor, s stage, exec *Exec) ([]string, error) {
	w.platform.calls = nil
	ro, rw := w.ports(d.Observations, exec)
	err := s.call(context.Background(), ro, rw)
	return w.platform.calls, err
}

// keepsOthers confere que a fase não mexeu nos vizinhos.
func (tr *trial) keepsOthers(name string) bool {
	tr.t.Helper()
	if what := tr.w.others.touched(tr.start, tr.w.snapshot()); what != "" {
		return tr.fail("%s mexeu no que é de outro projeto: %s", name, what)
	}
	return true
}

// observe roda o Observe, que não pode mudar nada, e devolve o que ele viu.
func (tr *trial) observe(name string, steps []Step) (domain.State, bool) {
	tr.t.Helper()
	var st domain.State
	before := tr.w.snapshot()
	ok := tr.play(stage{name: name, steps: steps, probe: true, call: func(ctx context.Context, ro host.ReadPorts, _ host.Ports) error {
		var err error
		st, err = tr.c.NewObserver(ro).Observe(ctx, tr.c.Sample)
		return err
	}})
	if ok && !tr.w.snapshot().equal(before) {
		ok = tr.fail("%s mudou o fake", name)
	}
	return st, ok
}

// apply roda a ação e confere os vizinhos.
func (tr *trial) apply(name string, e domain.Effect, steps []Step, probe bool) bool {
	tr.t.Helper()
	a := domain.Action{Effect: e, Resource: tr.c.Sample}
	return tr.play(stage{name: name, steps: steps, probe: probe, call: func(ctx context.Context, _ host.ReadPorts, rw host.Ports) error {
		return applyValid(ctx, tr.c.NewApplier(rw), a)
	}}) && tr.keepsOthers(name)
}

// applyValid recusa a ação inválida antes do Apply, como o executor.
func applyValid(ctx context.Context, ap provider.Applier, a domain.Action) error {
	if err := a.Validate(); err != nil {
		return fmt.Errorf("ação inválida: %w", err)
	}
	return ap.Apply(ctx, a)
}

// checkLife segue o recurso do começo à remoção, num host só.
func checkLife(t testing.TB, c Case, d provider.Descriptor) bool {
	t.Helper()
	tr, ok := newTrial(t, c, d)
	if !ok {
		return false
	}
	ro, _ := tr.w.ports(d.Observations, NewExec(nil))
	if !checkPorts(t, ro) {
		return false
	}
	if _, ok := tr.observe("Observe", c.Script.Absent); !ok {
		return false
	}
	if !tr.apply("ação read", domain.EffectRead, nil, false) {
		return false
	}
	if !tr.w.snapshot().equal(tr.start) {
		return tr.fail("ação read mudou o fake")
	}
	if !tr.apply("create", domain.EffectCreate, c.Script.Create, true) {
		return false
	}
	if tr.w.snapshot().equal(tr.start) {
		return tr.fail("ação create não mudou o fake")
	}
	st, ok := tr.observe("Observe depois do create", c.Script.Present)
	if !ok {
		return false
	}
	if !st.Exists {
		return tr.fail("Observe depois do create não diz Exists")
	}
	if d.Removal == domain.RemovalTested && !tr.remove() {
		return false
	}
	return tr.checkErrors()
}

// remove roda a remoção e confere que o host voltou ao começo. O service
// continua existindo: a remoção para e desabilita, sem desinstalar (ADR 0028),
// e quem prova isso é o estado do host.
func (tr *trial) remove() bool {
	tr.t.Helper()
	created := tr.w.snapshot()
	if !tr.apply("remoção", domain.EffectDestructive, tr.c.Script.Remove, true) {
		return false
	}
	if !restoredWorld(tr.start, created, tr.w.snapshot()) {
		return tr.fail("remoção não voltou o fake ao começo")
	}
	st, ok := tr.observe("Observe depois da remoção", tr.c.Script.Absent)
	if ok && st.Exists && tr.d.Kind != domain.KindService {
		return tr.fail("Observe depois da remoção ainda diz Exists")
	}
	return ok
}

// checkRepair estraga e conserta o recurso, num host novo.
func checkRepair(t testing.TB, c Case, d provider.Descriptor, r Repair) bool {
	t.Helper()
	tr, ok := newTrial(t, c, d)
	if !ok || !tr.apply("create", domain.EffectCreate, c.Script.Create, false) {
		return false
	}
	ok = tr.play(stage{name: "Break", call: func(ctx context.Context, _ host.ReadPorts, rw host.Ports) error {
		return r.Break(ctx, rw)
	}})
	if !ok || !tr.keepsOthers("Break") {
		return false
	}
	ro, _ := tr.w.ports(nil, NewExec(nil))
	if r.Check(context.Background(), ro) == nil {
		return tr.fail("reparo %s: o Check passou depois do Break", r.Effect)
	}
	name := "reparo " + string(r.Effect)
	if !tr.apply(name, r.Effect, r.Script, true) {
		return false
	}
	if err := r.Check(context.Background(), ro); err != nil {
		return tr.fail("%s não consertou: %v", name, err)
	}
	return tr.checkErrors()
}

// checkErrors repete cada fase provada, uma vez por chamada que ela fez à
// Platform e por comando do roteiro, com essa chamada falhando: o erro tem de
// voltar.
func (tr *trial) checkErrors() bool {
	tr.t.Helper()
	boom := errors.New("falha posta pelo harness")
	ok := true
	for i, p := range tr.past {
		if !p.probe {
			continue
		}
		uses := map[string]int{}
		for _, method := range p.calls {
			f := failure{err: boom, skip: uses[method]}
			uses[method]++
			err := tr.replay(i, p.steps, func(w world) { w.platform.fail[method] = f })
			if !errors.Is(err, boom) {
				ok = tr.fail("%s engoliu o erro de %s (uso %d): devolveu %v", p.name, method, uses[method], err)
			}
		}
		for j, step := range p.steps {
			steps := slices.Clone(p.steps)
			steps[j] = Step{Call: step.Call, Err: boom}
			if err := tr.replay(i, steps, func(world) {}); !errors.Is(err, boom) {
				ok = tr.fail("%s engoliu o erro do comando %d: %s: devolveu %v",
					p.name, j+1, strings.Join(step.Call.Argv, " "), err)
			}
		}
	}
	return ok
}

// replay refaz num host novo o que veio antes da fase i e roda a fase, com a
// falha armada, devolvendo o erro dela.
func (tr *trial) replay(i int, steps []Step, arm func(w world)) error {
	w, err := newWorld(tr.c.Sample)
	if err != nil {
		return err
	}
	for _, p := range tr.past[:i] {
		if _, err := w.run(tr.d, p.stage, NewExec(p.steps)); err != nil {
			return fmt.Errorf("ao refazer %s: %w", p.name, err)
		}
	}
	arm(w)
	_, err = w.run(tr.d, tr.past[i].stage, NewExec(steps))
	return err
}
