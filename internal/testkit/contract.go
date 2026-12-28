package testkit

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// Case é um provider registrado: as três funções do pacote dele e o recurso de
// exemplo que o harness cria e remove.
type Case struct {
	Describe    func() provider.Descriptor
	NewObserver func(ro host.ReadPorts) provider.Observer
	NewApplier  func(rw host.Ports) provider.Applier
	Sample      domain.Resource
}

// Contract roda o harness de contrato (ADRs 0001, 0003, 0010 e 0012; D05-35).
func Contract(t testing.TB, cases []Case, pending []domain.ResourceKind) {
	t.Helper()
	checkKinds(t, cases, pending)
	for _, c := range cases {
		runCase(t, c)
	}
}

func refusedPrograms() []string {
	return []string{"sh", "bash", "dash", "zsh", "fish",
		"env", "sudo", "doas", "su", "xargs", "nohup", "nice", "timeout", "stdbuf", "busybox"}
}

func checkKinds(t testing.TB, cases []Case, pending []domain.ResourceKind) {
	t.Helper()
	for _, p := range pending {
		if !p.Valid() {
			t.Errorf("contrato: pending: tipo inválido: %q", p)
		}
	}
	seen := make(map[domain.ResourceKind]bool, len(cases))
	for _, c := range cases {
		d := c.Describe()
		if !d.Kind.Valid() {
			t.Errorf("contrato: tipo: tipo inválido: %q", d.Kind)
		}
		if seen[d.Kind] {
			t.Errorf("contrato: tipo: tipo repetido: %q", d.Kind)
		}
		seen[d.Kind] = true
		if c.Sample.Kind != d.Kind {
			t.Errorf("contrato: tipo: exemplo com tipo diferente do descritor: %q != %q", c.Sample.Kind, d.Kind)
		}
	}
	for _, k := range domain.ResourceKinds() {
		inPending := slices.Contains(pending, k)
		if !seen[k] && !inPending {
			t.Errorf("contrato: tipo: tipo sem provider: %q", k)
		}
		if seen[k] && inPending {
			t.Errorf("contrato: tipo: tipo em pending tem provider: tire-o da lista: %q", k)
		}
	}
}

func checkDescriptor(t testing.TB, d provider.Descriptor) bool {
	t.Helper()
	if !d.Removal.Valid() {
		t.Errorf("contrato: %s: remoção inválida", d.Kind)
		return false
	}
	for _, o := range d.Observations {
		if reason := observationReason(o); reason != "" {
			t.Errorf("contrato: %s: observação inválida: %s", d.Kind, reason)
			return false
		}
	}
	return true
}

func observationReason(o domain.Observation) string {
	switch {
	case o.Program == "":
		return "programa vazio"
	case strings.Contains(o.Program, "/"):
		return "programa com barra"
	case slices.Contains(refusedPrograms(), o.Program):
		return "programa recusado: " + o.Program
	case o.Limit <= 0:
		return "limite não positivo"
	default:
		return ""
	}
}

func runCase(t testing.TB, c Case) {
	t.Helper()
	d := c.Describe()
	f := NewFS()
	start := f.snapshot()
	// Roteiro vazio: todo comando declarado dá erro, e nenhum roda.
	ro := host.ReadPorts{FS: f.ReadOnly(), Exec: NewExec(nil).Read(d.Observations)}
	rw := host.Ports{FS: f, Exec: NewExec(nil)}
	if !checkDescriptor(t, d) {
		return
	}
	if !checkPorts(t, ro) {
		return
	}
	if !checkObserve(t, c, ro, f, start) {
		return
	}
	if !checkRead(t, c, rw, f, start) {
		return
	}
	if !checkCreate(t, c, ro, rw, f, start) {
		return
	}
	if d.Removal == domain.RemovalTested {
		checkRemoval(t, c, ro, rw, f, start)
	}
}

func checkPorts(t testing.TB, ro host.ReadPorts) bool {
	t.Helper()
	ok := true
	if _, isFS := ro.FS.(host.FS); isFS {
		t.Errorf("contrato: harness: ReadOnly implementa host.FS")
		ok = false
	}
	if _, isExec := ro.Exec.(host.Exec); isExec {
		t.Errorf("contrato: harness: ReadExec implementa host.Exec")
		ok = false
	}
	return ok
}

func checkObserve(t testing.TB, c Case, ro host.ReadPorts, f *FS, start map[string]file) bool {
	t.Helper()
	if _, err := c.NewObserver(ro).Observe(context.Background(), c.Sample); err != nil {
		t.Errorf("contrato: %s: Observe falhou: %v", c.Sample.Kind, err)
		return false
	}
	if !equal(f.snapshot(), start) {
		t.Errorf("contrato: %s: Observe mudou o fake", c.Sample.Kind)
		return false
	}
	return true
}

func checkRead(t testing.TB, c Case, rw host.Ports, f *FS, start map[string]file) bool {
	t.Helper()
	a := domain.Action{Effect: domain.EffectRead, Resource: c.Sample}
	if !applyChecked(t, c.NewApplier(rw), a, c.Sample.Kind) {
		return false
	}
	if !equal(f.snapshot(), start) {
		t.Errorf("contrato: %s: ação read mudou o fake", c.Sample.Kind)
		return false
	}
	return true
}

func checkCreate(t testing.TB, c Case, ro host.ReadPorts, rw host.Ports, f *FS, start map[string]file) bool {
	t.Helper()
	a := domain.Action{Effect: domain.EffectCreate, Resource: c.Sample}
	if !applyChecked(t, c.NewApplier(rw), a, c.Sample.Kind) {
		return false
	}
	if equal(f.snapshot(), start) {
		t.Errorf("contrato: %s: ação create não mudou o fake", c.Sample.Kind)
		return false
	}
	after := f.snapshot()
	st, err := c.NewObserver(ro).Observe(context.Background(), c.Sample)
	if err != nil {
		t.Errorf("contrato: %s: Observe depois do create falhou: %v", c.Sample.Kind, err)
		return false
	}
	if !st.Exists {
		t.Errorf("contrato: %s: Observe depois do create não diz Exists", c.Sample.Kind)
		return false
	}
	if !equal(f.snapshot(), after) {
		t.Errorf("contrato: %s: Observe depois do create mudou o fake", c.Sample.Kind)
		return false
	}
	return true
}

func checkRemoval(t testing.TB, c Case, ro host.ReadPorts, rw host.Ports, f *FS, start map[string]file) {
	t.Helper()
	a := domain.Action{Effect: domain.EffectDestructive, Resource: c.Sample}
	if !applyChecked(t, c.NewApplier(rw), a, c.Sample.Kind) {
		return
	}
	// Só os arquivos: a pasta que o create criou pode ficar.
	// escolha do executor: o ADR 0026 não diz como o harness trata pastas.
	if !equal(filesOnly(f.snapshot()), filesOnly(start)) {
		t.Errorf("contrato: %s: remoção não voltou o fake ao começo", c.Sample.Kind)
		return
	}
	st, err := c.NewObserver(ro).Observe(context.Background(), c.Sample)
	if err != nil {
		t.Errorf("contrato: %s: Observe depois da remoção falhou: %v", c.Sample.Kind, err)
		return
	}
	if st.Exists {
		t.Errorf("contrato: %s: Observe depois da remoção ainda diz Exists", c.Sample.Kind)
	}
}

func applyChecked(t testing.TB, ap provider.Applier, a domain.Action, kind domain.ResourceKind) bool {
	t.Helper()
	if err := a.Validate(); err != nil {
		t.Errorf("contrato: %s: ação inválida: %v", kind, err)
		return false
	}
	if err := ap.Apply(context.Background(), a); err != nil {
		t.Errorf("contrato: %s: Apply falhou: %v", kind, err)
		return false
	}
	return true
}
