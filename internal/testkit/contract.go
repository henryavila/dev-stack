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

// Case é um provider registrado: as três funções do pacote dele, o recurso de
// exemplo que o harness cria e remove e, se o provider precisar, o resto.
type Case struct {
	Describe    func() provider.Descriptor
	NewObserver func(ro host.ReadPorts) provider.Observer
	NewApplier  func(rw host.Ports) provider.Applier
	Sample      domain.Resource

	// Prepare põe no host o que o provider espera achar pronto, como a CA que o
	// site lê em Data/ca; nunca o próprio recurso. Faz parte do começo: não conta
	// como mudança do create, e nada do que o provider faz pode mexer nele. Roda
	// uma vez por host novo.
	Prepare func(ctx context.Context, rw host.Ports) error
	// Script são os comandos do provider. Sem ele, todo comando é erro.
	Script Script
	// Repairs são os consertos que o provider sabe fazer. O tipo service tem de
	// trazer um start, e o site, um rewrite.
	Repairs []Repair
}

// Script é o roteiro de cada chamada ao provider, em ordem. Passo que sobra
// reprova, como o comando fora do roteiro. No Apply, cada comando é repetido
// com código de saída 1, e o provider tem de devolver erro; o passo que já tem
// outro código é resposta esperada e não é repetido assim.
type Script struct {
	Absent  []Step // Observe antes do create e depois da remoção
	Create  []Step // Apply de create
	Present []Step // Observe depois do create
	Remove  []Step // Apply de destructive
}

// Repair é um conserto: num host novo, o harness aplica o create e confere que
// Check passa, chama Break, confere que Check falha, aplica Effect e confere que
// Check passa de novo.
type Repair struct {
	Effect domain.Effect // start ou rewrite
	// Break estraga o host, sem mexer no que é de outro projeto; o que ele muda
	// no que o Prepare pôs deixa de ser conferido. Para envelhecer um certificado:
	// rw.Clock.(*Clock).Advance.
	Break func(ctx context.Context, rw host.Ports) error
	// Check devolve erro se o recurso não está como o pedido. Não tem comandos:
	// olha o FS e a Platform.
	Check  func(ctx context.Context, ro host.ReadPorts) error
	Script []Step // Apply de Effect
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
	if want, ok := rules()[d.Kind]; ok && d.Removal != want.removal {
		t.Errorf("contrato: %s: a remoção declarada tem de ser %s", d.Kind, want.removal)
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
	if !checkDescriptor(t, d) || !checkRepairs(t, c, d) || !checkLife(t, c, d) {
		return
	}
	for _, r := range c.Repairs {
		if !checkRepair(t, c, d, r) {
			return
		}
	}
}

// rule é o que o ADR 0028, item 3, fixa para um tipo.
type rule struct {
	removal domain.Removal
	repair  domain.Effect // reparo que o Case tem de trazer; zero é nenhum
}

// rules é a tabela dos tipos do M1; tipo fora dela não tem regra.
func rules() map[domain.ResourceKind]rule {
	return map[domain.ResourceKind]rule{
		domain.KindPackage: {removal: domain.RemovalNever},
		domain.KindTool:    {removal: domain.RemovalNever},
		domain.KindCA:      {removal: domain.RemovalTested},
		domain.KindService: {removal: domain.RemovalTested, repair: domain.EffectStart},
		domain.KindSite:    {removal: domain.RemovalTested, repair: domain.EffectRewrite},
	}
}

// checkRepairs confere a lista de reparos, sem rodar nenhum.
func checkRepairs(t testing.TB, c Case, d provider.Descriptor) bool {
	t.Helper()
	var none domain.Effect
	want := rules()[d.Kind].repair
	missing := want != none
	for _, r := range c.Repairs {
		if r.Effect != domain.EffectStart && r.Effect != domain.EffectRewrite {
			t.Errorf("contrato: %s: reparo com efeito que não é start nem rewrite: %q", d.Kind, r.Effect)
			return false
		}
		if r.Break == nil || r.Check == nil {
			t.Errorf("contrato: %s: reparo sem Break ou sem Check", d.Kind)
			return false
		}
		missing = missing && r.Effect != want
	}
	if missing {
		t.Errorf("contrato: %s: falta o reparo %s", d.Kind, want)
	}
	return !missing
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
	if _, isPlatform := ro.Platform.(host.Platform); isPlatform {
		t.Errorf("contrato: harness: ReadPlatform implementa host.Platform")
		ok = false
	}
	return ok
}
