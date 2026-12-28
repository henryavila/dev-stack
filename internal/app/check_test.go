package app_test

import (
	"context"
	"io/fs"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const threeTOML = "schema = 1\napt = [\"acl\", \"zip\"]\n[project]\nid = \"fixture-a\"\n[runtimes]\nnode = \"22\"\n"

const twoSites = "[sites.a]\ndomain = \"a.test\"\naliases = [\"x.test\"]\nroot = \"p\"\ntemplate = \"static\"\nhttps = \"off\"\n" +
	"[sites.b]\ndomain = \"b.test\"\naliases = [\"x.test\"]\nroot = \"p\"\ntemplate = \"static\"\nhttps = \"off\"\n"

// O check não tem como aplicar: a assinatura só aceita ReadDeps, e o que ele
// guarda por tipo é um Observer.
var _ func(context.Context, app.ReadDeps, app.CheckInput, func(domain.Event)) = app.Check
var _ map[domain.ResourceKind]provider.Observer = app.ReadDeps{}.Observers

// refusingFS acusa qualquer escrita.
type refusingFS struct {
	*testkit.FS
	t *testing.T
}

func (f refusingFS) refuse(path string) error {
	f.t.Errorf("escreveu em %s", path)
	return fs.ErrPermission
}

func (f refusingFS) WriteFile(path string, _ []byte, _ fs.FileMode) error { return f.refuse(path) }
func (f refusingFS) MkdirAll(path string, _ fs.FileMode) error            { return f.refuse(path) }
func (f refusingFS) Remove(path string) error                             { return f.refuse(path) }

func TestCheck(t *testing.T) {
	old := tool("node")
	old.Spec = map[string]string{"version": "20.1"}
	profiles := threeTOML + "[profiles.dev]\napt = [\"jq\"]\n"
	acl := wanted{"package/acl", domain.ItemOK, nil}
	zip := wanted{"package/zip", domain.ItemOK, nil}
	node := wanted{"tool/node", domain.ItemOK, nil}
	cases := []struct {
		name, toml, profile string
		has                 []domain.Resource
		broken              string
		want                []wanted
	}{
		{"tudo_certo", threeTOML, "", []domain.Resource{pkg("acl"), pkg("zip"), tool("node")}, "", []wanted{acl, zip, node}},
		{"diferencas", threeTOML, "", []domain.Resource{pkg("zip"), old}, "", []wanted{
			{"package/acl", domain.ItemFail, []string{"não existe"}}, zip,
			{"tool/node", domain.ItemFail, []string{`pedido: below="23" min="22"`, `no host: version="20.1"`}},
		}},
		{"erro_nao_esconde_os_outros", threeTOML, "", []domain.Resource{pkg("zip"), tool("node")}, "package/acl", []wanted{
			{"package/acl", domain.ItemUnverified, []string{"quebrou"}}, zip, node,
		}},
		{"perfil", profiles, "dev", []domain.Resource{pkg("acl"), pkg("zip"), tool("node")}, "", []wanted{
			acl, {"package/jq", domain.ItemFail, []string{"não existe"}}, zip, node,
		}},
		{"perfil_que_nao_existe", profiles, "nada", nil, "", []wanted{{itemFile, domain.ItemFail, []string{"nada"}}}},
		{"conflito_no_projeto", threeTOML + twoSites, "", []domain.Resource{pkg("acl"), pkg("zip"), tool("node")}, "", []wanted{
			{"site/a.test", domain.ItemFail, []string{"conflito em domain", `fixture-a (sites.a) pede "x.test"`, "sites.b"}},
			acl, zip, {"ca/local", domain.ItemFail, nil}, node, {"service/nginx", domain.ItemFail, nil},
		}},
		{"nada_pedido", valid, "", nil, "", []wanted{{"check", domain.ItemSkip, []string{"não pede"}}}},
		{"invalido", valid + "nada = 1\n", "", nil, "", []wanted{{itemFile, domain.ItemFail, []string{"linha 4"}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, map[string]string{mainFile: c.toml})
			m := newMachine()
			for _, r := range c.has {
				m.set(r)
			}
			m.onObserve = failAt(c.broken, "quebrou")
			// O Store nulo prova que o check não lê o estado.
			d := app.ReadDeps{FS: refusingFS{w.disk, t}, Observers: m.observers()}
			check(t, runCheck(context.Background(), d, app.CheckInput{Dir: dir, Profile: c.profile}), c.want...)
		})
	}
}

// Sem provider registrado nada foi verificado, e nunca sai ok.
func TestCheckSemProvider(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: threeTOML})
	missing := func(id, kind string) wanted {
		return wanted{id, domain.ItemUnverified, []string{"sem provider para " + kind}}
	}
	check(t, runCheck(context.Background(), app.ReadDeps{FS: w.disk.ReadOnly()}, app.CheckInput{Dir: dir}),
		missing("package/acl", "package"), missing("package/zip", "package"), missing("tool/node", "tool"))
}

// Interrompido, o que o provider respondeu não vira ok.
func TestCheckInterrompido(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: threeTOML})
	m := newMachine()
	for _, r := range []domain.Resource{pkg("acl"), pkg("zip"), tool("node")} {
		m.set(r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.onObserve = func(_ context.Context, r domain.Ref) error {
		if r.ID == "zip" {
			cancel()
		}
		return nil
	}
	d := app.ReadDeps{FS: w.disk.ReadOnly(), Observers: m.observers()}
	stopped := []string{"interrompido"}
	check(t, runCheck(ctx, d, app.CheckInput{Dir: dir}), wanted{"package/acl", domain.ItemOK, nil},
		wanted{"package/zip", domain.ItemUnverified, stopped}, wanted{"tool/node", domain.ItemUnverified, stopped})
}

// O contrato do testkit prova o Observe sem escrita; aqui, o provider de
// arquivo dele observa por portas de um disco que recusa escrever.
func TestCheckComOProviderDoTestkit(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: "schema = 1\napt = [\"acl\"]\n[project]\nid = \"fixture-a\"\n"})
	c := testkit.FixtureCase()
	disk := refusingFS{w.disk, t}
	ports := host.ReadPorts{FS: disk, Exec: testkit.NewExec(nil).Read(c.Describe().Observations)}
	d := app.ReadDeps{FS: disk, Observers: map[domain.ResourceKind]provider.Observer{
		domain.KindPackage: c.NewObserver(ports),
	}}
	check(t, runCheck(context.Background(), d, app.CheckInput{Dir: dir}),
		wanted{"package/acl", domain.ItemFail, []string{"não existe"}})
}
