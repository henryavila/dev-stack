package app_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Aplicar um recurso pode desfazer outro que já saiu ok: o fim confere todos.
func TestInstallConfereNoFim(t *testing.T) {
	const again = "estava certo e deixou de estar depois das outras ações"
	cases := []struct {
		name string
		last func(m *machine, cancel func()) // roda depois de aplicar o node
		want []wanted
		exit domain.ExitCode
	}{
		{"desfeito", func(m *machine, _ func()) { delete(m.has, refOf(acl)) },
			[]wanted{failed("confere/"+acl, again, "não existe")}, domain.ExitFail},
		{"dois_desfeitos", func(m *machine, _ func()) { clear(m.has); m.set(tool("node")) },
			[]wanted{failed("confere/"+acl, again), failed("confere/"+zip, again)}, domain.ExitFail},
		{"nao_deu_para_observar", func(m *machine, _ func()) { m.onObserve = failAt(acl, "quebrou") },
			[]wanted{unverified("confere/"+acl, "quebrou")}, domain.ExitIncomplete},
		{"interrompido", func(m *machine, cancel func()) {
			m.onObserve = func(_ context.Context, r domain.Ref) error {
				if r.String() == acl {
					cancel()
				}
				return nil
			}
		}, []wanted{
			unverified("confere/"+acl, "interrompido"), unverified("confere/"+zip, "interrompido"),
			unverified("confere/"+node, "interrompido"),
		}, domain.ExitIncomplete},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, m := installed(t)
			// Uma operação anterior, que só o Finish poda.
			w.install(context.Background(), m, w.disk)
			before := strings.Count(w.journal(), `"stage": "done"`)
			delete(m.has, refOf(node))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			m.applied = func(domain.Ref) { c.last(m, cancel) }
			got := w.install(ctx, m, w.disk)
			check(t, got, append([]wanted{planned(), ok(acl), ok(zip), ok(node)}, c.want...)...)
			if code := domain.ExitFor(states(got)); code != c.exit {
				t.Errorf("código = %d, quer %d", code, c.exit)
			}
			if now := strings.Count(w.journal(), `"stage": "done"`); now != before+1 {
				t.Errorf("journal com %d ações prontas, quer %d: o Finish não pode rodar", now, before+1)
			}
			w.origins(acl+"=created", zip+"=created", node+"=created")
		})
	}
}

// Provider que estraga o pedido que recebe não muda a comparação nem o plano.
func TestProviderNaoMudaOPedido(t *testing.T) {
	spoil := func(spec map[string]string) {
		delete(spec, domain.SpecMin)
		if spec != nil {
			spec[domain.SpecBelow] = "99"
		}
	}
	w, m := installed(t)
	m.set(pkg("acl"))
	m.set(pkg("zip"))
	m.spoil = spoil
	m.inert = true
	const diff = `pedido: below="23" min="22"; não existe`
	d := app.ReadDeps{FS: w.disk.ReadOnly(), Observers: m.observers()}
	check(t, runCheck(context.Background(), d, app.CheckInput{Dir: dir}), ok(acl), ok(zip), failed(node, diff))
	check(t, w.install(context.Background(), m, w.disk), planned("create tool/node: "+diff), ok(acl), ok(zip),
		failed(node, "o host não ficou como o pedido", diff))

	// Aplicado como pedido, o que o Apply fez depois com o mapa não conta.
	m.inert = false
	check(t, w.install(context.Background(), m, w.disk), planned(), ok(acl), ok(zip), ok(node))
	if want := tool("node").Spec; !maps.Equal(m.has[refOf(node)].Spec, want) {
		t.Errorf("aplicado = %v, quer %v", m.has[refOf(node)].Spec, want)
	}
}

// deniedFS não deixa olhar a pasta dada.
type deniedFS struct {
	host.ReadFS
	at string
}

func (f deniedFS) Stat(path string) (fs.FileInfo, error) {
	if path == f.at {
		return nil, fs.ErrPermission
	}
	return f.ReadFS.Stat(path)
}

// Quando a primeira worktree sumiu, o aviso diz qual pasta passou a valer: a
// primeira das seguintes que existe.
func TestInstallWorktreeQueSumiu(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: threeTOML})
	for _, at := range []string{"/sumiu", "/tambem"} {
		if err := w.disk.MkdirAll(at, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.registerAt("fixture-a", "/repo/.git", "/sumiu", "/tambem", dir)
	for _, at := range []string{"/sumiu", "/tambem"} {
		if err := w.disk.Remove(at); err != nil {
			t.Fatal(err)
		}
	}
	got := w.install(context.Background(), newMachine(), w.disk)
	stands := func(at string) wanted {
		return wanted{"project/fixture-a", domain.ItemWarn, []string{at + " não existe mais; vale a pasta " + dir}}
	}
	check(t, got, stands("/sumiu"), stands("/tambem"), planned(), ok(acl), ok(zip), ok(node))
	if strings.Contains(got[0].Detail, "pulado") || got[0].Hint == "" {
		t.Errorf("item = %+v", got[0])
	}

	// A pasta de outro id, mais adiante, não substitui a que sumiu.
	w = newWorld(t, map[string]string{mainFile: threeTOML})
	w.register("fixture-b", "/sumiu")
	w.register("fixture-a", dir)
	got = w.install(context.Background(), newMachine(), w.disk)
	if got[0].ID != "project/fixture-b" || !strings.Contains(got[0].Detail, "o projeto foi pulado") {
		t.Errorf("item = %+v, quer o projeto pulado", got[0])
	}
}

// A segunda worktree que sumiu não muda nada com a primeira presente: não há
// aviso.
func TestInstallSegundaWorktreeQueSumiu(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: threeTOML})
	if err := w.disk.MkdirAll("/sumiu", 0o755); err != nil {
		t.Fatal(err)
	}
	w.registerAt("fixture-a", "/repo/.git", dir, "/sumiu")
	if err := w.disk.Remove("/sumiu"); err != nil {
		t.Fatal(err)
	}
	check(t, w.install(context.Background(), newMachine(), w.disk), planned(), ok(acl), ok(zip), ok(node))
}

// A pasta que não existe mais é pulada com aviso; a que existe e não dá para
// usar continua bloqueando.
func TestInstallPastaQueSumiu(t *testing.T) {
	gone := func(id, at string) wanted {
		return wanted{"project/" + id, domain.ItemWarn, []string{at, "não existe"}}
	}
	w, m := installed(t)
	w.register("fixture-b", "/sumiu")
	got := w.install(context.Background(), m, w.disk)
	check(t, got, gone("fixture-b", "/sumiu"), planned(), ok(acl), ok(zip), ok(node))
	if !strings.Contains(got[0].Hint, "devstack project add na pasta nova") || domain.ExitFor(states(got)) != domain.ExitOK {
		t.Errorf("item = %+v, quer a dica de registrar a pasta nova e código 0", got[0])
	}

	d := app.Deps{ReadDeps: w.deps(), Appliers: m.appliers()}
	d.Observers, d.FS = m.observers(), deniedFS{w.disk.ReadOnly(), "/sumiu"}
	got = items(func(emit func(domain.Event)) { app.Install(context.Background(), d, emit) })
	check(t, got, unverified("project/fixture-b/"+itemFile, "permission denied"))

	w = newWorld(t, nil)
	w.register("fixture-a", "/x")
	w.register("fixture-b", "/y")
	got = w.install(context.Background(), m, w.disk)
	check(t, got, gone("fixture-a", "/x"), gone("fixture-b", "/y"),
		wanted{"install", domain.ItemSkip, []string{"nenhum projeto registrado"}})
	if code := domain.ExitFor(states(got)); code != domain.ExitOK {
		t.Errorf("código = %d, quer 0", code)
	}
}

// O item de um problema diz de qual projeto e de qual arquivo ele é.
func TestInstallRotuloDoProblema(t *testing.T) {
	w, m := installed(t)
	w.put(dir, map[string]string{mainFile: valid + "[runtimes]\nnode = \"22\"\n", ".nvmrc": "20\n"})
	got := w.install(context.Background(), m, w.disk)
	if want := "fixture-a em /p: validate:.nvmrc"; got[0].State != domain.ItemWarn || got[0].Label != want {
		t.Errorf("item = %+v, quer o rótulo %q", got[0], want)
	}
}

// Com duas falhas na observação do plano, "parou em" cita a primeira.
func TestInstallDuasFalhasNoPlano(t *testing.T) {
	w, m := installed(t)
	m.onObserve = func(_ context.Context, r domain.Ref) error {
		if r.String() == acl {
			return nil
		}
		return errors.New("quebrou em " + r.String())
	}
	check(t, w.install(context.Background(), m, w.disk),
		skip(acl, zip), unverified(zip, "quebrou em "+zip), unverified(node, "quebrou em "+node))
}

// O erro do provider na interrupção pode dizer que um processo ficou vivo.
func TestObservacaoInterrompidaGuardaOErro(t *testing.T) {
	w, m := installed(t)
	ctx, cancel := context.WithCancel(context.Background())
	m.onObserve = func(context.Context, domain.Ref) error {
		cancel()
		return errors.New("o processo 42 não encerrou")
	}
	d := app.ReadDeps{FS: w.disk.ReadOnly(), Observers: m.observers()}
	got := runCheck(ctx, d, app.CheckInput{Dir: dir})
	check(t, got[:1], unverified(acl, "interrompido", "o processo 42 não encerrou"))
}
