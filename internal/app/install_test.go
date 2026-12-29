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
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/state"
)

const (
	acl, zip, node = "package/acl", "package/zip", "tool/node"
	projectFile    = "project/fixture-a/" + itemFile
)

func refOf(id string) domain.Ref {
	kind, name, _ := strings.Cut(id, "/")
	for _, k := range domain.ResourceKinds() {
		if string(k) == kind {
			return domain.Ref{Kind: k, ID: name}
		}
	}
	return domain.Ref{}
}

// register grava o projeto direto no estado.
func (w world) register(id, at string) {
	w.t.Helper()
	w.registerAt(id, "", at)
}

// registerAt grava uma worktree por pasta, com a pasta git comum dada.
func (w world) registerAt(id, common string, dirs ...string) {
	w.t.Helper()
	session, err := w.store(w.disk).Lock(context.Background(), domain.CommandProjectAdd)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, at := range dirs {
		if err := session.AddProject(state.Project{ID: id, Dir: at, CommonDir: common}); err != nil {
			w.t.Fatal(err)
		}
	}
	if err := session.Close(); err != nil {
		w.t.Fatal(err)
	}
}

// installed é um mundo com a fixture-a registrada, que pede acl, zip e node.
func installed(t *testing.T) (world, *machine) {
	t.Helper()
	w := newWorld(t, map[string]string{mainFile: threeTOML})
	w.register("fixture-a", dir)
	return w, newMachine()
}

func (w world) install(ctx context.Context, m *machine, fsys host.FS) []domain.Item {
	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers()}
	d.Store, d.Observers = w.store(fsys), m.observers()
	return items(func(emit func(domain.Event)) { app.Install(ctx, d, emit) })
}

// origins confere a origem de cada recurso, "id=origem", e que a trava ficou livre.
func (w world) origins(want ...string) {
	w.t.Helper()
	for _, pair := range want {
		id, origin, _ := strings.Cut(pair, "=")
		got, _, err := w.store(w.disk).Origin(refOf(id))
		if err != nil || string(got) != origin {
			w.t.Errorf("origem de %s = %q %v, quer %q", id, got, err, origin)
		}
	}
	lease, err := w.lock.TryAcquire(context.Background(), domain.CommandInstall)
	if err != nil {
		w.t.Fatalf("a trava ficou presa: %v", err)
	}
	if err := lease.Release(); err != nil {
		w.t.Fatal(err)
	}
}

func (w world) journal() string {
	data, err := w.disk.ReadFile(stateRoot + "/journal.json")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.t.Fatal(err)
	}
	return string(data)
}

func ok(id string) wanted            { return wanted{id, domain.ItemOK, nil} }
func planned(lines ...string) wanted { return wanted{"plan", domain.ItemOK, lines} }
func skip(id, stop string) wanted {
	return wanted{id, domain.ItemSkip, []string{"não aplicado: parou em " + stop}}
}
func failed(id string, detail ...string) wanted { return wanted{id, domain.ItemFail, detail} }
func unverified(id string, detail ...string) wanted {
	return wanted{id, domain.ItemUnverified, detail}
}

func changed(t *testing.T, it domain.Item, want string) {
	t.Helper()
	if it.Data["changed"] != want {
		t.Errorf("%s: data = %v, quer changed %q", it.ID, it.Data, want)
	}
}

// O plano sai antes do primeiro Apply, e cada recurso é observado antes e
// depois de aplicar.
func TestInstallAplica(t *testing.T) {
	w, m := installed(t)
	m.set(pkg("zip"))
	old := tool("node")
	old.Spec = map[string]string{"version": "20"}
	m.set(old)
	var got []domain.Item
	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers()}
	d.Observers = m.observers()
	app.Install(context.Background(), d, func(e domain.Event) {
		if e.Item.ID == "plan" {
			sameCalls(t, m.calls, "observe "+acl, "observe "+zip, "observe "+node)
			m.calls = nil
		}
		got = append(got, e.Item)
	})
	check(t, got, planned("create package/acl: não existe\nrewrite tool/node: pedido: "), ok(acl), ok(zip), ok(node))
	want := map[string]string{"create": "1", "start": "0", "rewrite": "1"}
	if !maps.Equal(got[0].Data, want) {
		t.Errorf("contagem = %v, quer %v", got[0].Data, want)
	}
	changed(t, got[1], "true")
	changed(t, got[2], "false")
	changed(t, got[3], "true")
	sameCalls(t, m.calls, "observe "+acl, "create "+acl, "observe "+acl, "observe "+zip,
		"observe "+node, "rewrite "+node, "observe "+node,
		"observe "+acl, "observe "+zip, "observe "+node) // a conferência do fim
	w.origins(acl+"=created", zip+"=adopted", node+"=adopted")

	// Repetido, não há nada a fazer, e a origem não muda.
	m.calls = nil
	again := w.install(context.Background(), m, w.disk)
	check(t, again, planned("nada a fazer"), ok(acl), ok(zip), ok(node))
	for _, it := range again[1:] {
		changed(t, it, "false")
	}
	// O plano e o laço; sem mudança, não há conferência no fim.
	sameCalls(t, m.calls, "observe "+acl, "observe "+zip, "observe "+node, "observe "+acl, "observe "+zip, "observe "+node)
	w.origins(acl+"=created", zip+"=adopted", node+"=adopted")
}

// Um serviço que só está parado é start.
func TestInstallServicoParado(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid + "[services.redis]\nmin = \"7\"\n"})
	w.register("fixture-a", dir)
	m := newMachine()
	m.set(domain.Resource{Kind: domain.KindService, ID: "redis", Spec: map[string]string{domain.SpecMin: "7", domain.SpecRun: "x"}})
	check(t, w.install(context.Background(), m, w.disk),
		planned(`start service/redis: pedido: run="started"; no host: run="x"`), ok("service/redis"))
	w.origins("service/redis=adopted")
}

// O laço para no primeiro problema, e o que sobrou sai skip com o motivo.
func TestInstallParaNoMeio(t *testing.T) {
	applyFails := func(err error) func(*machine) {
		return func(m *machine) {
			m.onApply = func(_ context.Context, a domain.Action) error {
				if a.Resource.ID == "zip" {
					return err
				}
				return nil
			}
		}
	}
	cases := []struct {
		name  string
		setup func(*machine)
		want  wanted
		hint  string
		exit  domain.ExitCode
		// origem do zip: um create que falhou pode ter criado parte; sem root,
		// nada rodou
		origin string
	}{
		{"erro", applyFails(errors.New("apt quebrou")), failed(zip, "create falhou: apt quebrou"), "", domain.ExitFail, "created"},
		{"sem_root", applyFails(fmt.Errorf("apt: %w", host.ErrNoRoot)),
			wanted{zip, domain.ItemAction, []string{"sudo pede senha"}}, "rode sudo -v e repita", domain.ExitFail, ""},
		{"espera_a_pessoa", applyFails(fmt.Errorf("falta o Windows: %w", domain.ErrNeedsUser)),
			wanted{zip, domain.ItemAction, []string{"falta o Windows", "falta uma ação da pessoa"}},
			"faça o que falta e rode devstack install de novo", domain.ExitFail, "created"},
		{"nao_ficou_como_o_pedido", func(m *machine) {
			m.applied = func(r domain.Ref) {
				if r.ID == "zip" {
					delete(m.has, r)
				}
			}
		}, failed(zip, "aplicado, mas o host não ficou como o pedido", "não existe"), "", domain.ExitFail, "created"},
		{"nao_deu_para_conferir", func(m *machine) {
			m.applied = func(domain.Ref) { m.onObserve = failAt(zip, "sumiu") }
		}, unverified(zip, "sumiu"), "", domain.ExitIncomplete, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m := installed(t)
			c.setup(m)
			got := w.install(context.Background(), m, w.disk)
			check(t, got, planned(), ok(acl), c.want, skip(node, zip))
			if got[2].Hint != c.hint || domain.ExitFor(states(got)) != c.exit {
				t.Errorf("dica %q, código %d; quer %q, %d", got[2].Hint, domain.ExitFor(states(got)), c.hint, c.exit)
			}
			w.origins(acl+"=created", zip+"="+c.origin, node+"=")
			if slices.Contains(m.calls, "create "+node) {
				t.Error("aplicou depois do erro")
			}
		})
	}
}

func states(all []domain.Item) []domain.ItemState {
	var out []domain.ItemState
	for _, it := range all {
		out = append(out, it.State)
	}
	return out
}

// O que impede o install antes do primeiro Apply não aplica nada.
func TestInstallNaoAplica(t *testing.T) {
	broken := func(m *machine) { m.onObserve = failAt(zip, "quebrou") }
	other := "schema = 1\n[project]\nid = \"fixture-b\"\n[runtimes]\nnode = \"20\"\n"
	cases := []struct {
		name  string
		setup func(world, *machine)
		want  []wanted
	}{
		{"config_invalida", func(w world, _ *machine) { w.put(dir, map[string]string{mainFile: valid + "nada = 1\n"}) },
			[]wanted{failed(projectFile, "linha 4")}},
		{"id_trocado", func(w world, _ *machine) {
			w.put(dir, map[string]string{mainFile: strings.Replace(threeTOML, "fixture-a", "fixture-z", 1)})
		}, []wanted{failed(projectFile, "fixture-z", "fixture-a")}},
		{"todos_os_projetos_ruins", func(w world, _ *machine) {
			w.put("/q", nil)
			w.register("fixture-b", "/q")
			w.put(dir, map[string]string{mainFile: valid + "nada = 1\n"})
		}, []wanted{failed(projectFile, "linha 4"), failed("project/fixture-b/"+itemFile, "o arquivo não existe")}},
		{"so_o_primeiro_ruim", func(w world, _ *machine) {
			w.put(dir, map[string]string{mainFile: valid + "nada = 1\n"})
			w.put("/q", map[string]string{mainFile: other})
			w.register("fixture-b", "/q")
		}, []wanted{failed(projectFile, "linha 4")}},
		{"conflito", func(w world, _ *machine) {
			w.put("/q", map[string]string{mainFile: other})
			w.register("fixture-b", "/q")
		}, []wanted{failed(node, `fixture-a (runtimes.node) pede ">=22 <23"`, `fixture-b (runtimes.node) pede ">=20 <21"`)}},
		{"observacao_falha", func(_ world, m *machine) { broken(m) },
			[]wanted{skip(acl, zip), unverified(zip, "quebrou"), skip(node, zip)}},
		{"estado_ilegivel", func(w world, _ *machine) {
			if err := w.disk.WriteFile(stateRoot+"/origins.json", []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, []wanted{unverified("install", "origins.json")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m := installed(t)
			c.setup(w, m)
			check(t, w.install(context.Background(), m, w.disk), c.want...)
			for _, call := range m.calls {
				if !strings.HasPrefix(call, "observe ") {
					t.Errorf("aplicou: %q", call)
				}
			}
			if w.journal() != "" {
				t.Errorf("journal = %s", w.journal())
			}
		})
	}
}

// Erro ao observar no meio do laço, depois do plano, também para.
func TestInstallObservacaoFalhaNoLaco(t *testing.T) {
	w, m := installed(t)
	m.applied = func(r domain.Ref) {
		if r.ID == "acl" {
			m.onObserve = failAt(zip, "quebrou")
		}
	}
	check(t, w.install(context.Background(), m, w.disk), planned(), ok(acl), unverified(zip, "quebrou"), skip(node, zip))
	w.origins(acl+"=created", zip+"=", node+"=")
}

func TestInstallSemProjeto(t *testing.T) {
	w := newWorld(t, nil)
	got := w.install(context.Background(), newMachine(), w.disk)
	check(t, got, wanted{"install", domain.ItemSkip, []string{"nenhum projeto"}})
	if code := domain.ExitFor(states(got)); code != domain.ExitOK {
		t.Errorf("código = %d, quer 0", code)
	}
}

// Sem provider, ou só com o Observer, o item é honesto e nada é aplicado.
func TestInstallSemProvider(t *testing.T) {
	w, m := installed(t)
	for name, observers := range map[string]map[domain.ResourceKind]provider.Observer{
		"nenhum": nil, "so_observer": m.observers(),
	} {
		d := app.Deps{ReadDeps: w.deps()}
		d.Observers = observers
		got := items(func(emit func(domain.Event)) { app.Install(context.Background(), d, emit) })
		if len(got) != 3 {
			t.Fatalf("%s: %+v", name, got)
		}
		check(t, got, unverified(acl, "sem provider para package"), unverified(zip, "sem provider para package"),
			unverified(node, "sem provider para tool"))
	}
}

// busyLock está sempre ocupada, com o dono dado.
type busyLock struct{ holder domain.Command }

func (l busyLock) TryAcquire(context.Context, domain.Command) (host.Lease, error) {
	return nil, &host.BusyError{Holder: l.holder}
}

func TestInstallTravaOcupada(t *testing.T) {
	var unknown domain.Command
	for holder, want := range map[domain.Command]string{
		domain.CommandProjectAdd: "outro devstack está rodando: comando project add",
		unknown:                  "outro devstack está rodando",
	} {
		w, m := installed(t)
		d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers()}
		d.Store = state.New(stateRoot, w.disk, busyLock{holder}, nil)
		got := items(func(emit func(domain.Event)) { app.Install(context.Background(), d, emit) })
		check(t, got, failed("install"))
		if got[0].Detail != want {
			t.Errorf("detalhe = %q, quer %q", got[0].Detail, want)
		}
	}
}

// Só o primeiro registro de um ID conta: a segunda worktree não muda nada.
func TestInstallSegundaWorktree(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	w.put("/wt", map[string]string{mainFile: threeTOML})
	w.registerAt("fixture-a", "/p/.git", dir, "/wt")
	check(t, w.install(context.Background(), newMachine(), w.disk), planned("nada a fazer"))

	// A segunda que sumiu não muda nada: não há o que avisar.
	w = newWorld(t, map[string]string{mainFile: valid})
	w.registerAt("fixture-a", "/p/.git", dir, "/sumiu")
	check(t, w.install(context.Background(), newMachine(), w.disk), planned("nada a fazer"))
}
