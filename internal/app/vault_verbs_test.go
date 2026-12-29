package app_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// roteiro é o cofre e o rascunho de mentira: fail é o passo que falha, e steps, os
// que rodaram.
type roteiro struct {
	fail  map[string]error
	steps *[]string
	ref   *provider.VaultRef
	diff  []provider.VaultDiff  // nil é o onlyA
	old   bool                  // a lista não foi enviada, e as rotações já estavam feitas
	want  *[]provider.Recipient // a lista que o SetRecipients recebeu
}

func (r roteiro) Recipients(context.Context, string) ([]provider.Recipient, bool, error) {
	return []provider.Recipient{{Name: "ana", Key: "age1ana", Recovery: true}, {Name: "bia", Key: "age1bia"}}, !r.old, r.step("recipients")
}

func (r roteiro) Ready(context.Context, string) error { return r.step("ready") }

func (r roteiro) Proposals(context.Context, string) ([]string, error) {
	return []string{"proposta"}, r.step("proposals")
}

func (r roteiro) SetRecipients(_ context.Context, _ string, want []provider.Recipient, _, _ domain.Secret) ([]provider.Pending, error) {
	*r.want = want
	return []provider.Pending{{ID: "fixture-a/env/A", Member: "bia"}}, r.step("set")
}

func (r roteiro) Rotated(_ context.Context, _ string, ids []string) (bool, error) {
	return !r.old, r.step("rotated " + strings.Join(ids, " "))
}

func onlyA() []provider.VaultDiff {
	return []provider.VaultDiff{{Item: "env", Key: "A", Change: "mudou"}}
}

func (r roteiro) changes() []provider.VaultDiff {
	if r.diff != nil {
		return r.diff
	}
	return onlyA()
}

func (r roteiro) step(name string) error {
	*r.steps = append(*r.steps, name)
	return r.fail[name]
}

func (r roteiro) Refresh(context.Context, string) error { return r.step("refresh") }

func (r roteiro) Capture(_ context.Context, v provider.VaultRef) (provider.Draft, []provider.VaultDiff, error) {
	*r.ref = v
	return r, r.changes(), r.step("capture")
}

func (r roteiro) Apply(context.Context, provider.VaultRef, string, bool) ([]provider.VaultDiff, error) {
	return nil, r.step("apply")
}

func (r roteiro) Status(_ context.Context, v provider.VaultRef) ([]provider.VaultDiff, []provider.Pending, error) {
	return nil, nil, r.step(fmt.Sprintf("status %d", len(v.Items)))
}

func (r roteiro) Publish(_ context.Context, _, message string, push bool) error {
	return r.step(fmt.Sprintf("publish %v %v", message != "", push))
}

func (r roteiro) Edit(context.Context) ([]provider.VaultDiff, error) {
	return r.changes(), r.step("edit")
}
func (r roteiro) Seal(context.Context) error { return r.step("seal") }
func (r roteiro) Discard() error             { return r.step("discard") }

// known é a máquina com identidade, ou com o erro dela.
type known struct {
	provider.Identity
	err error
	key string
}

func (k known) Show(context.Context) (string, error) { return "age1" + k.key, k.err }

func (w world) verbs(p host.Prompt, fail map[string]error) (app.Deps, roteiro) {
	r := roteiro{fail: fail, steps: new([]string), ref: new(provider.VaultRef), want: new([]provider.Recipient)}
	return app.Deps{ReadDeps: w.deps(), Vault: r, Identity: known{}, Prompt: p}, r
}

// Todo passo que falha para o comando, descarta o rascunho que há e solta a trava; o
// código do erro é o que a pessoa pode fazer.
func TestVaultCaptureParaNoErro(t *testing.T) {
	broken, needs := errors.New("quebrou"), fmt.Errorf("falta: %w", domain.ErrNeedsUser)
	for name, c := range map[string]struct {
		answers string
		fail    map[string]error
		steps   string
		want    domain.ItemState
	}{
		"tudo certo":   {"s s", nil, "refresh,capture,edit,seal,publish true false,publish true true,discard", domain.ItemOK},
		"sem rede":     {"s s", map[string]error{"refresh": broken}, "refresh", domain.ItemFail},
		"divergiu":     {"s s", map[string]error{"refresh": needs}, "refresh", domain.ItemAction},
		"destino":      {"s s", map[string]error{"capture": broken}, "refresh,capture", domain.ItemFail},
		"editor":       {"s s", map[string]error{"edit": broken}, "refresh,capture,edit,discard", domain.ItemFail},
		"cancelado":    {"s s", map[string]error{"edit": context.Canceled}, "refresh,capture,edit,discard", domain.ItemUnverified},
		"pessoa nova":  {"s s", map[string]error{"seal": needs}, "refresh,capture,edit,seal,discard", domain.ItemAction},
		"commit":       {"s s", map[string]error{"publish true false": broken}, "refresh,capture,edit,seal,publish true false,discard", domain.ItemFail},
		"sem push":     {"s n", nil, "refresh,capture,edit,seal,publish true false,discard", domain.ItemWarn},
		"push caiu":    {"s s", map[string]error{"publish true true": broken}, "refresh,capture,edit,seal,publish true false,publish true true,discard", domain.ItemFail},
		"não descarta": {"s s", map[string]error{"discard": broken}, "refresh,capture,edit,seal,publish true false,publish true true,discard", domain.ItemFail},
		// Sem resposta para a pergunta, o que foi gravado fica dito.
		"sem resposta": {"s", nil, "refresh,capture,edit,seal,publish true false,discard", domain.ItemFail},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
			d, r := w.verbs(testkit.NewPrompt(strings.Fields(c.answers)...), c.fail)
			for range 2 { // a trava foi solta
				*r.steps = nil
				d.Prompt = testkit.NewPrompt(strings.Fields(c.answers)...)
				got := items(func(emit func(domain.Event)) { app.VaultCapture(t.Context(), d, app.VaultSave{Dir: dir}, emit) })
				if last := got[len(got)-1]; last.State != c.want || last.ID != "vault capture" {
					t.Errorf("item = %+v", last)
				}
				if steps := strings.Join(*r.steps, ","); steps != c.steps {
					t.Errorf("passos = %s\n   quer %s", steps, c.steps)
				}
			}
		})
	}
}

// O edit não olha os destinos; o capture sim. Sem identidade, nem o Refresh roda.
func TestVaultEditParteDoCofre(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
	d, r := w.verbs(testkit.NewPrompt("x"), nil)
	in := app.VaultSave{Dir: dir, Commit: true, Push: true}
	items(func(emit func(domain.Event)) { app.VaultCapture(t.Context(), d, in, emit) })
	if r.ref.Dir != dir || r.ref.Scope != "fixture-a" || len(r.ref.Items) != 1 {
		t.Errorf("capture pediu %+v", *r.ref)
	}
	items(func(emit func(domain.Event)) { app.VaultEdit(t.Context(), d, in, emit) })
	if r.ref.Dir != "" {
		t.Errorf("edit pediu %+v", *r.ref)
	}
	for err, want := range map[error]domain.ItemState{fs.ErrNotExist: domain.ItemAction, errors.New("estragada"): domain.ItemFail} {
		*r.steps, d.Identity = nil, known{err: err}
		got := items(func(emit func(domain.Event)) { app.VaultEdit(t.Context(), d, in, emit) })
		if len(got) != 1 || got[0].State != want || len(*r.steps) != 0 {
			t.Errorf("%v: %+v, %q", err, got, *r.steps)
		}
	}
}

// Sem clone, o apply não grava; com clone velho, avisa e grava. No status, o que não
// se conseguiu comparar não sai 0.
func TestVaultApplyEStatusComErro(t *testing.T) {
	for name, c := range map[string]struct {
		fail   map[string]error
		status bool
		want   domain.ExitCode
		steps  string
	}{
		"sem clone":       {map[string]error{"refresh": fs.ErrNotExist}, false, domain.ExitFail, "refresh"},
		"clone velho":     {map[string]error{"refresh": errors.New("sem rede")}, false, domain.ExitOK, "refresh,apply"},
		"erro no destino": {map[string]error{"apply": errors.New("link")}, false, domain.ExitFail, "refresh,apply"},
		"não comparado":   {map[string]error{"status 1": errors.New("cofre não clonado")}, true, domain.ExitIncomplete, "status 1,status 0"},
		"sem identidade":  {map[string]error{"status 1": domain.ErrNeedsUser}, true, domain.ExitFail, "status 1,status 0"},
		"sem observador":  {nil, true, domain.ExitIncomplete, "status 1,status 0"},
	} {
		w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
		d, r := w.verbs(testkit.NewPrompt(), c.fail)
		got := items(func(emit func(domain.Event)) {
			if c.status {
				app.VaultStatus(t.Context(), d, domain.CommandVaultStatus, dir, emit)
				return
			}
			app.VaultApply(t.Context(), d, dir, "", false, emit)
		})
		if exit(got) != c.want || strings.Join(*r.steps, ",") != c.steps {
			t.Errorf("%s: %+v, %q", name, got, *r.steps)
		}
		if name == "sem clone" && slices.ContainsFunc(got, func(it domain.Item) bool { return strings.Contains(it.Hint, "install") }) {
			t.Errorf("a dica manda ao install: %+v", got)
		}
	}
}

// questions anota as perguntas.
type questions struct {
	*testkit.Prompt
	text *[]string
}

func (q questions) Confirm(ctx context.Context, text string) (bool, error) {
	*q.text = append(*q.text, text)
	return q.Prompt.Confirm(ctx, text)
}

// A pergunta do commit traz a mudança: com --json, os itens só saem no fim. A chave que
// o cofre deixou de ter é aviso, e sozinha não grava nada.
func TestVaultCaptureMostraAntes(t *testing.T) {
	left := provider.VaultDiff{Item: "env", Key: "B", Change: provider.OnlyHere}
	for name, c := range map[string]struct {
		diff  []provider.VaultDiff
		asks  string
		state domain.ItemState
		steps string
	}{
		"mudou":    {onlyA(), "env: A: mudou", domain.ItemOK, "refresh,capture,edit,seal,publish true false,publish true true,discard"},
		"retirada": {[]provider.VaultDiff{left}, "", domain.ItemWarn, "refresh,capture,edit,discard"},
		"atrasada": {[]provider.VaultDiff{{Item: "env", Key: "B", Change: provider.Behind}}, "", domain.ItemWarn, "refresh,capture,edit,discard"},
		"as duas":  {append(onlyA(), left), "env: A: mudou, B: só aqui", domain.ItemWarn, "refresh,capture,edit,seal,publish true false,publish true true,discard"},
	} {
		w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
		var text []string
		d, r := w.verbs(questions{testkit.NewPrompt("s", "s"), &text}, nil)
		r.diff = c.diff
		d.Vault = r
		got := items(func(emit func(domain.Event)) { app.VaultCapture(t.Context(), d, app.VaultSave{Dir: dir}, emit) })
		if strings.Join(*r.steps, ",") != c.steps || byID(got, "fixture-a/env").State != c.state || exit(got) != domain.ExitOK {
			t.Errorf("%s: %+v, %q", name, got, *r.steps)
		}
		hint := byID(got, "fixture-a/env").Hint
		if back := strings.Contains(hint, "devstack vault capture num terminal") && strings.Contains(hint, "apague-a do destino"); back != slices.Contains(c.diff, left) {
			t.Errorf("%s: dica = %q", name, hint)
		}
		if name == "atrasada" && (!strings.Contains(hint, "devstack vault apply") || strings.Contains(fmt.Sprint(got), "já tem tudo")) {
			t.Errorf("%s: %+v", name, got)
		}
		if c.asks == "" && len(text) != 0 || c.asks != "" && !strings.Contains(text[0], c.asks) {
			t.Errorf("%s: perguntas = %q", name, text)
		}
	}
}
