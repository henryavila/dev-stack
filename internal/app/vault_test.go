package app_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
)

const (
	vaultURL  = "https://github.com/dono/nome.git"
	vaultID   = "vault/" + vaultURL
	vaultTOML = "schema = 1\n[project]\nid = \"%s\"\n[vault]\nrepo = \"dono/nome\"\n" +
		"[vault.items.env]\nkind = \"env-file\"\npath = \".env\"\n"
	plainTOML = "schema = 1\napt = [\"acl\"]\n[project]\nid = \"fixture-b\"\n"
	envA      = "vault-item/fixture-a/env"
	envC      = "vault-item/fixture-c/env"
)

// cofre anota o Refresh na mesma lista das chamadas do host.
type cofre struct {
	m    *machine
	err  error
	stop context.CancelFunc // o sinal que chega durante o Refresh
}

// Só o Refresh é do install.
func (cofre) Capture(context.Context, provider.VaultRef) (provider.Draft, []provider.VaultDiff, error) {
	panic("fora do install")
}
func (cofre) Apply(context.Context, provider.VaultRef, string, bool) ([]provider.VaultDiff, error) {
	panic("fora do install")
}
func (cofre) Status(context.Context, provider.VaultRef) ([]provider.VaultDiff, []provider.Pending, error) {
	panic("fora do install")
}
func (cofre) Publish(context.Context, string, string, bool) error { panic("fora do install") }
func (cofre) Ready(context.Context, string) error                 { panic("fora do install") }
func (cofre) Proposals(context.Context, string) ([]string, error) { panic("fora do install") }
func (cofre) Recipients(context.Context, string) ([]provider.Recipient, bool, error) {
	panic("fora do install")
}
func (cofre) SetRecipients(context.Context, string, []provider.Recipient, domain.Secret, domain.Secret) ([]provider.Pending, error) {
	panic("fora do install")
}
func (cofre) Rotated(context.Context, string, []string) (bool, error) { panic("fora do install") }

func (c cofre) Refresh(_ context.Context, repo string) error {
	c.m.calls = append(c.m.calls, "refresh "+repo)
	if c.stop != nil {
		c.stop()
	}
	return c.err
}

// vaulted são dois projetos com o mesmo cofre e um sem cofre nenhum.
func vaulted(t *testing.T) (world, *machine) {
	t.Helper()
	w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
	w.register("fixture-a", dir)
	w.put("/p/b", map[string]string{mainFile: plainTOML})
	w.register("fixture-b", "/p/b")
	w.put("/p/c", map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-c")})
	w.register("fixture-c", "/p/c")
	return w, newMachine()
}

func (w world) installVault(m *machine, err error) []domain.Item {
	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers(), Vault: cofre{m: m, err: err}}
	d.Store, d.Observers = w.store(w.disk), m.observers()
	return items(func(emit func(domain.Event)) { app.Install(context.Background(), d, emit) })
}

func exit(got []domain.Item) domain.ExitCode {
	states := make([]domain.ItemState, len(got))
	for i, it := range got {
		states[i] = it.State
	}
	return domain.ExitFor(states)
}

func byID(got []domain.Item, id string) domain.Item {
	i := slices.IndexFunc(got, func(it domain.Item) bool { return it.ID == id })
	if i < 0 {
		return domain.Item{}
	}
	return got[i]
}

// O clone é atualizado uma vez por repositório, antes de qualquer observação. A
// falha com clone avisa, e o install segue; sem clone, nada é aplicado.
func TestInstallRefresh(t *testing.T) {
	var none domain.ItemState // o Refresh que dá certo não emite item
	for name, c := range map[string]struct {
		err   error
		state domain.ItemState
		code  domain.ExitCode
	}{
		"certo":      {nil, none, domain.ExitOK},
		"sem rede":   {errors.New("sem rede em /x"), domain.ItemWarn, domain.ExitOK},
		"divergiu":   {fmt.Errorf("%w: junte os dois em /x", domain.ErrNeedsUser), domain.ItemAction, domain.ExitFail},
		"sem clone":  {fmt.Errorf("clonar o cofre em /x: %w", fs.ErrNotExist), domain.ItemFail, domain.ExitFail},
		"de repente": {context.DeadlineExceeded, domain.ItemWarn, domain.ExitOK},
	} {
		t.Run(name, func(t *testing.T) {
			w, m := vaulted(t)
			got := w.installVault(m, c.err)
			it := byID(got, vaultID)
			if it.State != c.state || (c.err != nil && it.Detail != c.err.Error()) || exit(got) != c.code {
				t.Errorf("item = %+v, código %d\n%+v", it, exit(got), got)
			}
			if (it.State == domain.ItemAction) != strings.Contains(it.Hint, "rode devstack install de novo") {
				t.Errorf("dica = %q", it.Hint)
			}
			if len(m.calls) == 0 || m.calls[0] != "refresh "+vaultURL ||
				slices.Contains(m.calls[1:], "refresh "+vaultURL) {
				t.Errorf("chamadas = %q", m.calls)
			}
			applied := 0
			for _, call := range m.calls {
				if strings.HasPrefix(call, "create ") {
					applied++
				}
			}
			if want := map[bool]int{true: 0, false: 3}[c.state == domain.ItemFail]; applied != want {
				t.Errorf("aplicados = %d, quer %d: %q", applied, want, m.calls)
			}
		})
	}
}

// Sem cofre declarado, nada do cofre roda.
func TestInstallSemCofre(t *testing.T) {
	w, m := installed(t)
	if got := w.installVault(m, errors.New("não era para rodar")); exit(got) != domain.ExitOK {
		t.Errorf("%+v", got)
	}
	if slices.ContainsFunc(m.calls, func(c string) bool { return strings.HasPrefix(c, "refresh") }) {
		t.Errorf("chamadas = %q", m.calls)
	}
}

// noting devolve os atributos do pedido com a nota, como o provider faz com o
// destino editado. Com absent, só depois de o destino ser criado.
type noting struct {
	machineObserver
	notes  map[string]string
	absent map[string]bool
}

func (n noting) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	got, err := n.machineObserver.Observe(ctx, r)
	note := n.notes[r.Ref().String()]
	if note == "" || (n.absent[r.Ref().String()] && !got.Exists) {
		return got, err
	}
	spec := maps.Clone(r.Spec)
	spec[domain.SpecNote] = note
	return domain.State{Exists: true, Spec: spec}, err
}

// A nota vira warn com o texto, o laço não para e o código é 0, no destino que já
// estava certo e no que acabou de ser criado.
func TestInstallNota(t *testing.T) {
	w, m := vaulted(t)
	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers(), Vault: cofre{m: m}}
	d.Store, d.Observers = w.store(w.disk), m.observers()
	d.Observers[domain.KindVaultItem] = noting{
		machineObserver{m}, map[string]string{envA: "editado à mão", envC: "sobrou o temporário"}, map[string]bool{envC: true},
	}
	got := items(func(emit func(domain.Event)) { app.Install(context.Background(), d, emit) })
	for id, want := range map[string]struct{ note, changed string }{
		envA: {"editado à mão", "false"}, envC: {"sobrou o temporário", "true"},
	} {
		if it := byID(got, id); it.State != domain.ItemWarn || it.Detail != want.note || it.Data["changed"] != want.changed {
			t.Errorf("%s = %+v", id, it)
		}
	}
	if byID(got, "package/acl").State != domain.ItemOK || exit(got) != domain.ExitOK {
		t.Errorf("código %d\n%+v", exit(got), got)
	}
	if slices.ContainsFunc(got, func(it domain.Item) bool { return strings.HasPrefix(it.ID, "confere/") }) {
		t.Errorf("a nota reprovou a conferência: %+v", got)
	}
	w.origins(envA+"=adopted", envC+"=created")
}

func TestCheckNota(t *testing.T) {
	w, m := vaulted(t)
	d := w.deps()
	d.Observers = m.observers()
	d.Observers[domain.KindVaultItem] = noting{machineObserver{m}, map[string]string{envA: "editado à mão"}, nil}
	got := runCheck(context.Background(), d, app.CheckInput{Dir: dir})
	if len(got) != 1 || got[0].State != domain.ItemWarn || got[0].Detail != "editado à mão" || exit(got) != domain.ExitOK {
		t.Errorf("%+v", got)
	}
}

// Sem a identidade, o item do cofre é action com a dica de importar, e o laço
// para ali.
func TestInstallSemIdentidade(t *testing.T) {
	w, m := vaulted(t)
	m.onApply = func(_ context.Context, a domain.Action) error {
		if a.Resource.Kind == domain.KindVaultItem {
			return fmt.Errorf("%w: falta a identidade", domain.ErrNeedsUser)
		}
		return nil
	}
	got := w.installVault(m, nil)
	it := byID(got, envA)
	if it.State != domain.ItemAction || !strings.Contains(it.Hint, "devstack identity import") || exit(got) != domain.ExitFail {
		t.Errorf("%+v", got)
	}
	if byID(got, envC).State != domain.ItemSkip {
		t.Errorf("o laço seguiu: %+v", got)
	}
}

// O sinal durante o Refresh: não verificado, e para antes do plano.
func TestInstallRefreshInterrompido(t *testing.T) {
	w, m := vaulted(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers(), Vault: cofre{m: m, err: context.Canceled, stop: cancel}}
	d.Store, d.Observers = w.store(w.disk), m.observers()
	got := items(func(emit func(domain.Event)) { app.Install(ctx, d, emit) })
	if len(got) != 1 || got[0].ID != vaultID || got[0].State != domain.ItemUnverified || len(m.calls) != 1 {
		t.Errorf("%+v; chamadas %q", got, m.calls)
	}
}
