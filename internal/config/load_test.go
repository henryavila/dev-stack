package config_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/config"
	"github.com/henryavila/dev-stack/internal/domain"
)

const file = ".devstack/devstack.toml"

// example é o do ADR 0026, item 4, sem mudança.
const example = `schema = 1
apt = ["acl"]

[project]
id = "fixture-a"
devstack = ">=0.1 <1"

[runtimes]
node = "22"

[services.redis]
min = "7"
max = "8"          # aceita todo o 8; vira below = "9"

[sites.app]
domain = "fixture-a.test"
aliases = ["www.fixture-a.test"]
root = "public"
template = "static"
https = "redirect"

[profiles.prod]
inherit = false
apt = ["acl"]
`

// head são as três primeiras linhas de um arquivo válido: o corpo do caso
// começa na linha 4.
const head = "schema = 1\n[project]\nid = \"a\"\n"

func load(text string) (config.Project, []config.Problem) {
	return config.Load(config.Input{
		Dir:   "/srv/a",
		Files: map[string][]byte{file: []byte(text)},
	})
}

func mustLoad(t *testing.T, text string) config.Project {
	t.Helper()
	p, problems := load(text)
	if len(problems) != 0 {
		t.Fatalf("Load = problemas %+v, quero nenhum", problems)
	}
	return p
}

func TestFiles(t *testing.T) {
	if got := config.Files(); !slices.Equal(got, []string{file}) {
		t.Fatalf("Files() = %q", got)
	}
}

func TestLoadExample(t *testing.T) {
	p := mustLoad(t, example)
	if p.ID != "fixture-a" || p.Dir != "/srv/a" || p.Devstack.String() != ">=0.1 <1" {
		t.Fatalf("projeto = %q, %q, %q", p.ID, p.Dir, p.Devstack)
	}
	started := map[string]string{domain.SpecRun: "started"}
	want := []domain.Requirement{
		{Resource: domain.Resource{Kind: domain.KindPackage, ID: "acl"}, Key: "apt"},
		{Resource: domain.Resource{Kind: domain.KindTool, ID: "node", Spec: map[string]string{
			domain.SpecMin: "22", domain.SpecBelow: "23",
		}}, Key: "runtimes.node"},
		{Resource: domain.Resource{Kind: domain.KindService, ID: "redis", Spec: map[string]string{
			domain.SpecMin: "7", domain.SpecBelow: "9", domain.SpecRun: "started",
		}}, Key: "services.redis"},
		{Resource: domain.Resource{Kind: domain.KindService, ID: "nginx", Spec: started}, Key: "sites.app"},
		{Resource: domain.Resource{Kind: domain.KindCA, ID: "local"}, Key: "sites.app"},
		{Resource: domain.Resource{Kind: domain.KindSite, ID: "fixture-a.test", Spec: map[string]string{
			"domain": "fixture-a.test", "aliases": "www.fixture-a.test", "root": "/srv/a/public",
			"template": "static", "https": "redirect",
		}}, Key: "sites.app"},
	}
	if len(p.Requirements) != len(want) {
		t.Fatalf("pedidos = %+v, quero %d", p.Requirements, len(want))
	}
	for i, w := range want {
		w.By = "fixture-a"
		if got := p.Requirements[i]; !reflect.DeepEqual(got, w) {
			t.Errorf("pedido %d = %+v, quero %+v", i, got, w)
		}
	}
}

// TestLoadOrder: seção na ordem do ADR e, dentro dela, por nome, qualquer que
// seja a ordem do arquivo; pacote repetido vira um pedido.
func TestLoadOrder(t *testing.T) {
	site := func(name string) string {
		return "[sites." + name + "]\ndomain = \"" + name + ".test\"\nroot = \".\"\ntemplate = \"static\"\n"
	}
	p := mustLoad(t, "schema = 1\napt = [\"zip\", \"acl\", \"zip\"]\n"+site("b")+site("a")+
		"[services.redis]\nmin = \"7\"\n[project]\nid = \"a\"\n[runtimes]\nnode = \">=22\"\n")
	var got []string
	for _, r := range p.Requirements {
		got = append(got, r.Resource.Ref().String())
	}
	want := []string{
		"package/acl", "package/zip", "tool/node", "service/redis",
		"service/nginx", "ca/local", "site/a.test", "service/nginx", "ca/local", "site/b.test",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("ordem = %q, quero %q", got, want)
	}
}

func TestLoadRanges(t *testing.T) {
	cases := []struct{ name, body, min, below string }{
		{"max 8", "[services.redis]\nmin = \"7\"\nmax = \"8\"", "7", "9"},
		{"max 8.0", "[services.redis]\nmin = \"7\"\nmax = \"8.0\"", "7", "8.1"},
		{"max 8.1", "[services.redis]\nmin = \"7\"\nmax = \"8.1\"", "7", "8.2"},
		{"max igual ao min", "[services.redis]\nmin = \"8.0\"\nmax = \"8.0\"", "8.0", "8.1"},
		{"sem max", "[services.redis]\nmin = \"7\"", "7", ""},
		{"start boot", "[services.redis]\nmin = \"7\"\nstart = \"boot\"", "7", ""},
		{"node aberto em cima", "[runtimes]\nnode = \">=22\"", "22", ""},
		{"node aberto embaixo", "[runtimes]\nnode = \"<23\"", "", "23"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec := mustLoad(t, head+c.body).Requirements[0].Resource.Spec
			if spec[domain.SpecMin] != c.min || spec[domain.SpecBelow] != c.below {
				t.Fatalf("spec = %v, quero [%q, %q)", spec, c.min, c.below)
			}
			for _, k := range []string{domain.SpecMin, domain.SpecBelow} {
				if v, ok := spec[k]; ok && v == "" {
					t.Errorf("spec = %v: lado aberto não entra", spec)
				}
			}
		})
	}
}

func TestLoadSite(t *testing.T) {
	base := "[sites.app]\ndomain = \"a.test\"\ntemplate = \"static\"\n"
	cases := []struct{ name, body, key, want string }{
		{"root ponto", "root = \".\"", "root", "/srv/a"},
		{"root que volta para dentro", "root = \"x/../public/\"", "root", "/srv/a/public"},
		{"root com nome que começa por pontos", "root = \"..x\"", "root", "/srv/a/..x"},
		{"https padrão", "root = \".\"", "https", "redirect"},
		{"https both", "root = \".\"\nhttps = \"both\"", "https", "both"},
		{"https off", "root = \".\"\nhttps = \"off\"", "https", "off"},
		{"aliases ordenados, sem repetir", "root = \".\"\naliases = [\"c.test\", \"b.test\", \"c.test\"]", "aliases", "b.test c.test"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec := mustLoad(t, head+base+c.body).Requirements[2].Resource.Spec
			if spec[c.key] != c.want {
				t.Fatalf("%s = %q, quero %q", c.key, spec[c.key], c.want)
			}
		})
	}
	spec := mustLoad(t, head+base+"root = \".\"").Requirements[2].Resource.Spec
	if v, ok := spec["aliases"]; !ok || v != "" {
		t.Errorf("sem aliases, spec = %v; quero a chave presente e vazia, para o plano ver alias velho", spec)
	}
}

func TestLoadFileMissing(t *testing.T) {
	p, problems := config.Load(config.Input{Dir: "/srv/a"})
	if len(problems) != 1 || problems[0].File != file || problems[0].Warn ||
		!strings.Contains(problems[0].Message, "não existe") {
		t.Fatalf("problemas = %+v", problems)
	}
	if !reflect.DeepEqual(p, config.Project{}) {
		t.Errorf("projeto = %+v, quero o zero", p)
	}
}

// TestLoadProfiles: o perfil é lido e conferido na forma, mas ainda não se
// aplica; pedir um não devolve a base calado.
func TestLoadProfiles(t *testing.T) {
	text := head + "[profiles.dev]\ninherit = true\ndisable = [\"sites\"]\napt = [\"zip\"]\n" +
		"[profiles.dev.services.redis]\nmax = \"8\"\n"
	if p := mustLoad(t, text); len(p.Requirements) != 0 {
		t.Fatalf("pedidos = %+v, quero nenhum", p.Requirements)
	}
	_, problems := config.Load(config.Input{
		Dir: "/srv/a", Profile: "dev", Files: map[string][]byte{file: []byte(text)},
	})
	if len(problems) != 1 || problems[0].Key != "profiles.dev" || problems[0].Line != 4 {
		t.Fatalf("problemas = %+v", problems)
	}
}
