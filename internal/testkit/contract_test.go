package testkit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

type recTB struct {
	testing.TB
	msgs []string
}

func (r *recTB) Errorf(format string, args ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}
func (r *recTB) Helper() {}

func (r *recTB) failed(sub string) bool {
	for _, m := range r.msgs {
		if strings.Contains(m, sub) {
			return true
		}
	}
	return false
}

type fake struct {
	removal                  domain.Removal
	obs                      []domain.Observation
	readWrites               bool
	readMkdirs               bool
	removeMkdirs             bool
	createNoop               bool
	removeNoop               bool
	observeFails             bool
	observeWritesAfterCreate bool
	observeTriesWrite        bool
	observeFailAfterRemoval  bool
	alwaysExists             bool
	ro                       host.ReadFS
	rw                       host.Ports
	created                  bool
	removed                  bool
	observeEscaped           bool
	applyCalls               int
}

func (f *fake) cs() Case {
	return Case{
		Describe: func() provider.Descriptor {
			return provider.Descriptor{Kind: domain.KindFile, Removal: f.removal, Observations: f.obs}
		},
		NewObserver: func(ro host.ReadPorts) provider.Observer {
			f.ro = ro.FS
			return f
		},
		NewApplier: func(rw host.Ports) provider.Applier {
			f.rw = rw
			return f
		},
		Sample: FixtureCase().Sample,
	}
}

func (f *fake) Observe(_ context.Context, r domain.Resource) (domain.State, error) {
	if f.observeFails && !f.created {
		return domain.State{}, errors.New("testkit: Observe falhou")
	}
	if f.observeFailAfterRemoval && f.removed {
		return domain.State{}, errors.New("testkit: Observe falhou depois da remoção")
	}
	if f.observeTriesWrite {
		if w, ok := f.ro.(host.FS); ok {
			f.observeEscaped = true
			_ = w.WriteFile("devstack-fixture/escape.txt", []byte("x"), 0o644)
		}
	}
	if f.alwaysExists {
		return domain.State{Exists: true}, nil
	}
	data, err := f.ro.ReadFile(r.Spec["path"])
	if errors.Is(err, fs.ErrNotExist) {
		return domain.State{}, nil
	}
	if err != nil {
		return domain.State{}, err
	}
	if f.observeWritesAfterCreate && f.created {
		if err := putFile(f.rw.FS, "devstack-fixture/extra.txt", []byte("x")); err != nil {
			return domain.State{}, err
		}
	}
	return domain.State{Exists: true, Spec: map[string]string{"path": r.Spec["path"], "content": string(data)}}, nil
}

func (f *fake) Apply(_ context.Context, a domain.Action) error {
	f.applyCalls++
	if err := a.Validate(); err != nil {
		return err
	}
	path := a.Resource.Spec["path"]
	switch a.Effect {
	case domain.EffectRead:
		if f.readMkdirs {
			return f.rw.FS.MkdirAll("devstack-fixture", 0o755)
		}
		if f.readWrites {
			return putFile(f.rw.FS, "devstack-fixture/read.txt", []byte("x"))
		}
		return nil
	case domain.EffectCreate, domain.EffectRewrite:
		if f.createNoop {
			return nil
		}
		f.created = true
		return putFile(f.rw.FS, path, []byte(a.Resource.Spec["content"]))
	case domain.EffectDestructive:
		if f.removeNoop {
			return nil
		}
		f.created = false
		f.removed = true
		if f.removeMkdirs {
			if err := f.rw.FS.MkdirAll("lixo/criado/na/remocao", 0o777); err != nil {
				return err
			}
		}
		return f.rw.FS.Remove(path)
	default:
		return fmt.Errorf("testkit: efeito não suportado: %q", a.Effect)
	}
}

func pendingExceptFile() []domain.ResourceKind {
	return slices.DeleteFunc(domain.ResourceKinds(), func(k domain.ResourceKind) bool {
		return k == domain.KindFile
	})
}

func TestFixturePassa(t *testing.T) {
	rec := &recTB{TB: t}
	useObserverCtor(FixtureCase().NewObserver)
	Contract(rec, []Case{FixtureCase()}, pendingExceptFile())
	if len(rec.msgs) != 0 {
		t.Errorf("falhas = %q, quer vazio", rec.msgs)
	}
}

func useObserverCtor(func(host.ReadPorts) provider.Observer) {}

func TestRemocao(t *testing.T) {
	cases := []struct {
		name string
		f    *fake
		want string
	}{
		{"zero", &fake{}, "remoção inválida"},
		{"never", &fake{removal: domain.RemovalNever, removeNoop: true}, ""},
		{"tested_sem_voltar", &fake{removal: domain.RemovalTested, removeNoop: true}, "remoção não voltou o fake"},
		{"destructive_ainda_existe", &fake{removal: domain.RemovalTested, alwaysExists: true}, "ainda diz Exists"},
		{"observe_falha_depois_remocao", &fake{removal: domain.RemovalTested, observeFailAfterRemoval: true}, "Observe depois da remoção falhou"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recTB{TB: t}
			Contract(rec, []Case{c.f.cs()}, pendingExceptFile())
			if c.want == "" {
				if len(rec.msgs) != 0 {
					t.Errorf("falhas = %q, quer vazio", rec.msgs)
				}
				return
			}
			if !rec.failed(c.want) {
				t.Errorf("falhas = %q, sem %q", rec.msgs, c.want)
			}
		})
	}
}

func TestEfeitos(t *testing.T) {
	cases := []struct {
		name string
		f    *fake
		want string
	}{
		{"read_muda", &fake{removal: domain.RemovalTested, readWrites: true}, "ação read mudou o fake"},
		{"create_nao_muda", &fake{removal: domain.RemovalTested, createNoop: true}, "ação create não mudou o fake"},
		{"observe_escreve_depois_do_create", &fake{removal: domain.RemovalTested, observeWritesAfterCreate: true}, "Observe depois do create mudou o fake"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recTB{TB: t}
			Contract(rec, []Case{c.f.cs()}, pendingExceptFile())
			if !rec.failed(c.want) {
				t.Errorf("falhas = %q, sem %q", rec.msgs, c.want)
			}
		})
	}
}

func TestObserveFalhaAntesDoCreate(t *testing.T) {
	f := &fake{removal: domain.RemovalTested, observeFails: true}
	rec := &recTB{TB: t}
	Contract(rec, []Case{f.cs()}, pendingExceptFile())
	if !rec.failed("contrato: file: Observe falhou") {
		t.Errorf("falhas = %q, sem %q", rec.msgs, "contrato: file: Observe falhou")
	}
}

func TestObserveAntesDoCreateMudaFake(t *testing.T) {
	f := NewFS()
	sample := FixtureCase().Sample
	start := f.snapshot()
	ro := host.ReadPorts{FS: f.ReadOnly(), Exec: NewExec(nil).Read(nil)}
	c := Case{
		Describe: FixtureCase().Describe,
		NewObserver: func(host.ReadPorts) provider.Observer {
			return writingObserver{f: f}
		},
		NewApplier: FixtureCase().NewApplier,
		Sample:     sample,
	}
	rec := &recTB{TB: t}
	if checkObserve(rec, c, ro, f, start) {
		t.Error("checkObserve aceitou Observe que mudou o fake")
	}
	if !rec.failed("Observe mudou o fake") {
		t.Errorf("falhas = %q, sem %q", rec.msgs, "Observe mudou o fake")
	}
}

type writingObserver struct{ f *FS }

func (o writingObserver) Observe(_ context.Context, r domain.Resource) (domain.State, error) {
	if err := putFile(o.f, r.Spec["path"], []byte("x")); err != nil {
		return domain.State{}, err
	}
	return domain.State{}, nil
}

func TestObserveNaoEscreve(t *testing.T) {
	f := &fake{removal: domain.RemovalTested, observeTriesWrite: true}
	rec := &recTB{TB: t}
	Contract(rec, []Case{f.cs()}, pendingExceptFile())
	if len(rec.msgs) != 0 {
		t.Errorf("falhas = %q, quer vazio", rec.msgs)
	}
	if f.observeEscaped {
		t.Error("Observe conseguiu converter ReadFS em host.FS")
	}
}

func TestDeclaracao(t *testing.T) {
	cases := []struct {
		name string
		obs  domain.Observation
	}{
		{"programa_vazio", domain.Observation{Limit: time.Second}},
		{"programa_com_barra", domain.Observation{Program: "/bin/ls", Limit: time.Second}},
		{"sh", domain.Observation{Program: "sh", Limit: time.Second}},
		{"bash", domain.Observation{Program: "bash", Limit: time.Second}},
		{"env", domain.Observation{Program: "env", Limit: time.Second}},
		{"sudo", domain.Observation{Program: "sudo", Limit: time.Second}},
		{"xargs", domain.Observation{Program: "xargs", Limit: time.Second}},
		{"limite_zero", domain.Observation{Program: "ls"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fake{removal: domain.RemovalTested, obs: []domain.Observation{c.obs}}
			rec := &recTB{TB: t}
			Contract(rec, []Case{f.cs()}, pendingExceptFile())
			if !rec.failed("observação inválida") {
				t.Errorf("falhas = %q, sem observação inválida", rec.msgs)
			}
		})
	}
}

func TestDeclaracaoValida(t *testing.T) {
	f := &fake{removal: domain.RemovalTested, obs: []domain.Observation{{Program: "ls", Prefix: []string{"-1"}, Limit: time.Second}}}
	rec := &recTB{TB: t}
	Contract(rec, []Case{f.cs()}, pendingExceptFile())
	if len(rec.msgs) != 0 {
		t.Errorf("falhas = %q, quer vazio", rec.msgs)
	}
}

func TestEffectZero(t *testing.T) {
	f := &fake{removal: domain.RemovalTested}
	rw := host.Ports{FS: NewFS(), Exec: NewExec(nil)}
	ap := f.cs().NewApplier(rw)
	rec := &recTB{TB: t}
	sample := FixtureCase().Sample
	if applyChecked(rec, ap, domain.Action{Resource: sample}, sample.Kind) {
		t.Error("applyChecked aceitou ação com efeito zero")
	}
	if !rec.failed("ação inválida") {
		t.Errorf("falhas = %q, sem ação inválida", rec.msgs)
	}
	if f.applyCalls != 0 {
		t.Errorf("Apply chamado %d vezes, quer 0", f.applyCalls)
	}
}

func TestTipos(t *testing.T) {
	cases := []struct {
		name string
		make func() ([]Case, []domain.ResourceKind)
		want string
	}{
		{"sem_provider", func() ([]Case, []domain.ResourceKind) { return nil, pendingExceptFile() }, "tipo sem provider"},
		{"pending_com_provider", func() ([]Case, []domain.ResourceKind) {
			return []Case{FixtureCase()}, domain.ResourceKinds()
		}, "tipo em pending tem provider"},
		{"duplicado", func() ([]Case, []domain.ResourceKind) {
			return []Case{FixtureCase(), FixtureCase()}, pendingExceptFile()
		}, "tipo repetido"},
		{"kind_invalido", func() ([]Case, []domain.ResourceKind) {
			return []Case{invalidKindCase()}, domain.ResourceKinds()
		}, "tipo inválido"},
		{"sample_outro_kind", func() ([]Case, []domain.ResourceKind) {
			return []Case{wrongSampleKindCase()}, pendingExceptFile()
		}, "exemplo"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cs, pending := c.make()
			rec := &recTB{TB: t}
			Contract(rec, cs, pending)
			if !rec.failed(c.want) {
				t.Errorf("falhas = %q, sem %q", rec.msgs, c.want)
			}
		})
	}
}

func invalidKindCase() Case {
	c := FixtureCase()
	var zero domain.ResourceKind
	c.Describe = func() provider.Descriptor {
		return provider.Descriptor{Kind: zero, Removal: domain.RemovalTested}
	}
	c.Sample.Kind = zero
	return c
}

func wrongSampleKindCase() Case {
	c := FixtureCase()
	var zero domain.ResourceKind
	c.Sample.Kind = zero
	return c
}

// TestPastasNoContrato prova que o harness acusa a pasta criada por uma ação
// read e a criada pela remoção.
func TestPastasNoContrato(t *testing.T) {
	cases := []struct {
		name string
		f    *fake
		want string
	}{
		{"read_cria_pasta", &fake{removal: domain.RemovalTested, readMkdirs: true}, "ação read mudou o fake"},
		{"remocao_cria_pasta", &fake{removal: domain.RemovalTested, removeMkdirs: true}, "remoção não voltou o fake"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &recTB{TB: t}
			Contract(rec, []Case{c.f.cs()}, pendingExceptFile())
			if !rec.failed(c.want) {
				t.Errorf("falhas = %q, sem %q", rec.msgs, c.want)
			}
		})
	}
}
