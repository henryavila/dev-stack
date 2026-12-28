package app_test

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// faultFS falha a escrita dada: "journal.json#2" é a segunda do journal.
type faultFS struct {
	*testkit.FS
	at    string
	count map[string]int
}

func (f *faultFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	base := path.Base(name)
	f.count[base]++
	if base+"#"+strconv.Itoa(f.count[base]) == f.at {
		return errors.New("disco cheio")
	}
	return f.FS.WriteFile(name, data, perm)
}

// killed roda o install e engole o pânico do gancho, que faz o papel do
// SIGKILL: nada mais do install roda, nem o Close. O kernel solta a trava.
func (w *world) killed(m *machine) {
	w.t.Helper()
	defer func() {
		if recover() == nil {
			w.t.Error("o install não morreu")
		}
		w.lock = testkit.NewLock()
		m.onApply, m.applied = nil, nil
	}()
	w.install(context.Background(), m, w.disk)
}

// Em cada ponto de queda, o que está gravado bate com o que foi feito, e o
// install seguinte converge: o acl, que faltava, fica "criado"; o node, que já
// existia, fica "adotado".
func TestInstallMorreNaAcao(t *testing.T) {
	die := func(id string) func(domain.Ref) {
		return func(r domain.Ref) {
			if r.String() == id {
				panic("morto")
			}
		}
	}
	for _, id := range []string{acl, node} {
		for _, applied := range []bool{false, true} {
			w, m := installed(t)
			m.set(pkg("zip"))
			m.has[refOf(node)] = domain.State{Exists: true}
			if applied {
				m.applied = die(id)
			} else {
				m.onApply = func(_ context.Context, a domain.Action) error {
					die(id)(a.Resource.Ref())
					return nil
				}
			}
			w.killed(m)
			w.origins(id + "=") // sem Done não há origem, só a ação aberta
			if strings.Count(w.journal(), `"stage": "open"`) != 1 {
				t.Errorf("%s: journal = %s, quer uma ação aberta", id, w.journal())
			}
			got := w.install(context.Background(), m, w.disk)
			check(t, got, planned(), ok(acl), ok(zip), ok(node))
			changed(t, got[1+map[string]int{acl: 0, node: 2}[id]], strconv.FormatBool(!applied))
			w.origins(acl+"=created", zip+"=adopted", node+"=adopted")
		}
	}
}

// Uma escrita do estado que falha para o laço sem dizer ok, e o que ficou
// gravado leva o install seguinte ao mesmo fim.
func TestInstallEstadoQueFalha(t *testing.T) {
	const noState = "aplicado, mas o estado não foi gravado: disco cheio"
	cases := []struct {
		name, at string
		want     []wanted
		has      bool   // o acl foi aplicado
		stage    string // a situação do acl no journal
	}{
		{"begin", "journal.json#1", []wanted{unverified(acl, "nada foi aplicado"), skip(zip, acl), skip(node, acl)}, false, ""},
		{"done_origem", "origins.json#1", []wanted{unverified(acl, noState), skip(zip, acl), skip(node, acl)}, true, "open"},
		{"done_journal", "journal.json#2", []wanted{unverified(acl, noState), skip(zip, acl), skip(node, acl)}, true, "open"},
		{"adopt", "origins.json#2", []wanted{ok(acl), unverified(zip, "está como o pedido", "disco cheio"), skip(node, zip)}, true, "done"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m := installed(t)
			m.set(pkg("zip"))
			m.has[refOf(node)] = domain.State{Exists: true}
			got := w.install(context.Background(), m, &faultFS{w.disk, c.at, map[string]int{}})
			check(t, got, append([]wanted{planned()}, c.want...)...)
			if m.has[refOf(acl)].Exists != c.has {
				t.Errorf("acl aplicado = %v, quer %v", !c.has, c.has)
			}
			if j := w.journal(); c.stage == "" && j != "" || !strings.Contains(j, c.stage) {
				t.Errorf("journal = %s, quer %q", j, c.stage)
			}
			check(t, w.install(context.Background(), m, w.disk), planned(), ok(acl), ok(zip), ok(node))
			w.origins(acl+"=created", zip+"=adopted", node+"=adopted")
		})
	}
}

// Um Apply que falha com o estado também falhando diz as duas coisas.
func TestInstallApplyEDoneFalham(t *testing.T) {
	w, m := installed(t)
	m.onApply = func(context.Context, domain.Action) error { return errors.New("apt quebrou") }
	got := w.install(context.Background(), m, &faultFS{w.disk, "origins.json#1", map[string]int{}})
	check(t, got, planned(), unverified(acl, "apt quebrou", "disco cheio"), skip(zip, acl), skip(node, acl))
	w.origins(acl + "=")
}

// No Finish e no Close tudo já foi aplicado e gravado; o comando só não diz 0.
func TestInstallFimQueFalha(t *testing.T) {
	w, m := installed(t)
	w.install(context.Background(), m, w.disk)
	delete(m.has, refOf(acl))
	// Begin, Done e a poda do Finish.
	got := w.install(context.Background(), m, &faultFS{w.disk, "journal.json#3", map[string]int{}})
	check(t, got, planned("create "+acl), ok(acl), ok(zip), ok(node), unverified("install", "journal", "disco cheio"))
	w.origins(acl+"=created", zip+"=created", node+"=created")
	check(t, w.install(context.Background(), m, w.disk), planned("nada a fazer"), ok(acl), ok(zip), ok(node))
	if w.journal() == "" || strings.Contains(w.journal(), acl) {
		t.Errorf("journal = %s, quer podado", w.journal())
	}

	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers()}
	d.Store = state.New(stateRoot, w.disk, stuckLock{}, testkit.NewClock(time.Unix(1, 0)))
	d.Observers = m.observers()
	got = items(func(emit func(domain.Event)) { app.Install(context.Background(), d, emit) })
	check(t, got, planned(), ok(acl), ok(zip), ok(node), unverified("install", "a trava não foi solta"))
}

// Um install que parou não poda o journal: o Finish não foi chamado.
func TestInstallParadoNaoEncerra(t *testing.T) {
	w, m := installed(t)
	w.install(context.Background(), m, w.disk)
	before := strings.Count(w.journal(), `"stage": "done"`)
	delete(m.has, refOf(acl))
	m.onApply = func(context.Context, domain.Action) error { return errors.New("apt quebrou") }
	w.install(context.Background(), m, w.disk)
	if j := w.journal(); strings.Count(j, `"stage": "done"`) != before || !strings.Contains(j, `"stage": "failed"`) {
		t.Errorf("journal = %s, quer as %d ações de antes e a que falhou", j, before)
	}
}

// Ctrl-C durante o Apply: a trava só sai depois que a ação voltou, e o estado
// diz o que ela fez.
func TestInstallInterrompidoNoApply(t *testing.T) {
	cases := []struct {
		name   string
		result error
		want   wanted
	}{
		{"a_acao_terminou", nil, unverified(acl, "aplicado, mas não conferido: interrompido")},
		{"a_acao_foi_cancelada", context.Canceled, unverified(acl, "create interrompido")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m := installed(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started, release := make(chan struct{}), make(chan struct{})
			m.onApply = func(context.Context, domain.Action) error {
				close(started)
				<-release
				return c.result
			}
			done := make(chan []domain.Item)
			go func() { done <- w.install(ctx, m, w.disk) }()
			<-started
			cancel()
			select {
			case got := <-done:
				t.Fatalf("voltou com a ação rodando: %+v", got)
			case <-time.After(50 * time.Millisecond):
			}
			var busy *host.BusyError
			if _, err := w.lock.TryAcquire(context.Background(), domain.CommandInstall); !errors.As(err, &busy) {
				t.Errorf("a trava saiu com a ação rodando: %v", err)
			}
			close(release)
			check(t, <-done, planned(), c.want, skip(zip, acl), skip(node, acl))
			w.origins(acl+"=created", zip+"=", node+"=")
			m.onApply = nil
			check(t, w.install(context.Background(), m, w.disk), planned(), ok(acl), ok(zip), ok(node))
		})
	}
}
