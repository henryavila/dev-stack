package config_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// layered é uma base com cada seção do M1; os perfis vêm depois.
const layered = `schema = 1
apt = ["acl", "zip"]
[project]
id = "a"
[runtimes]
node = "20"
[services.redis]
min = "7"
[sites.app]
domain = "a.test"
aliases = ["b.test", "c.test"]
root = "public"
template = "static"
`

// summary escreve cada pedido como "chave tipo/id spec", menos os que todo site
// traz junto.
func summary(t *testing.T, toml, profile string, files map[string][]byte) []string {
	t.Helper()
	p, problems := loadFiles(toml, profile, files)
	if len(problems) != 0 {
		t.Fatalf("Load = problemas %+v, quero nenhum", problems)
	}
	var out []string
	for _, r := range p.Requirements {
		if strings.Contains(r.Key, "sites.") && r.Resource.Kind != domain.KindSite {
			continue
		}
		s := r.Key + " " + r.Resource.Ref().String()
		for _, k := range []string{domain.SpecMin, domain.SpecBelow, "aliases", "root", "https"} {
			if v, ok := r.Resource.Spec[k]; ok {
				s += " " + k + "=" + v
			}
		}
		out = append(out, s)
	}
	return out
}

func TestLoadProfileMerge(t *testing.T) {
	base := []string{
		"apt package/acl", "apt package/zip", "runtimes.node tool/node min=20 below=21",
		"services.redis service/redis min=7",
		"sites.app site/a.test aliases=b.test c.test root=/srv/a/public https=redirect",
	}
	merged := layered + `[profiles.dev]
apt = ["zip", "git"]
[profiles.dev.runtimes]
node = "22"
[profiles.dev.services.redis]
max = "8"
[profiles.dev.sites.app]
aliases = ["c.test", "d.test"]
https = "off"
[profiles.dev.sites.two]
domain = "two.test"
root = "."
template = "static"
`
	cases := []struct {
		name, toml, profile string
		want                []string
	}{
		{"sem perfil nada muda", merged, "", base},
		{"perfil vazio herda tudo", layered + "[profiles.dev]\n", "dev", base},
		{"inherit true escrito", layered + "[profiles.dev]\ninherit = true\n", "dev", base},
		{"herda e funde", merged, "dev", []string{
			"apt package/acl", "profiles.dev.apt package/git", "apt package/zip",
			"profiles.dev.runtimes.node tool/node min=22 below=23",
			"profiles.dev.services.redis service/redis min=7 below=9",
			"profiles.dev.sites.app site/a.test aliases=b.test c.test d.test root=/srv/a/public https=off",
			"profiles.dev.sites.two site/two.test aliases= root=/srv/a https=redirect",
		}},
		{"disable", layered + "[profiles.dev]\ndisable = [\"apt\", \"sites\", \"workers\"]\n", "dev", base[2:4]},
		{"disable do resto", layered + "[profiles.dev]\ndisable = [\"runtimes\", \"services\"]\n", "dev",
			[]string{base[0], base[1], base[4]}},
		{"inherit false", layered + "[profiles.dev]\ninherit = false\napt = [\"git\"]\n", "dev",
			[]string{"profiles.dev.apt package/git"}},
		{"prod sem inherit", layered + "[profiles.prod]\napt = [\"acl\"]\n", "prod",
			[]string{"profiles.prod.apt package/acl"}},
		{"prod com false", layered + "[profiles.prod]\ninherit = false\n", "prod", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := summary(t, c.toml, c.profile, nil); !slices.Equal(got, c.want) {
				t.Fatalf("pedidos:\n%s\nquero:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestLoadProfileSources: as fontes completam a base; com inherit = false ou
// runtimes desligada, o perfil não as lê.
func TestLoadProfileSources(t *testing.T) {
	files := map[string][]byte{".nvmrc": []byte("22"), "package.json": []byte("{")}
	toml := minimal + "[profiles.dev]\n[profiles.off]\ndisable = [\"runtimes\"]\n[profiles.prod]\n"
	for profile, want := range map[string]string{"off": "", "prod": ""} {
		if got := summary(t, toml, profile, files); strings.Join(got, "") != want {
			t.Errorf("%s: pedidos = %q", profile, got)
		}
	}
	p, got := loadFiles(toml, "dev", files)
	if len(got) != 1 || !got[0].Warn || node(p).Key != ".nvmrc" {
		t.Errorf("dev: pedido = %+v, problemas = %+v", node(p), got)
	}
}

// TestLoadProfileProblems: a linha e a chave são de onde está escrito.
func TestLoadProfileProblems(t *testing.T) {
	// layered tem 13 linhas: o perfil começa na 14.
	disable := func(v string) string { return layered + "[profiles.dev]\ndisable = [\n\"sites\",\n" + v + "]\n" }
	cases := []struct {
		name, toml, profile string
		want                []problem
	}{
		{"não existe", layered + "[profiles.dev]\n[profiles.ci]\n", "qa", []problem{{14, "profiles.qa", "existem: ci, dev"}}},
		{"nenhum perfil", layered, "qa", []problem{{0, "profiles.qa", "não há nenhum"}}},
		{"disable que não é seção", disable(`"nada"`), "dev", []problem{{17, "profiles.dev.disable", "não é uma seção"}}},
		{"disable de project", disable(`"project"`), "", []problem{{17, "profiles.dev.disable", "project"}}},
		{"disable do que declara", disable("\"apt\"") + "apt = [\"git\"]\n", "", []problem{{17, "profiles.dev.disable", "também declara"}}},
		{"prod com true", layered + "[profiles.prod]\ninherit = true\n", "", []problem{{15, "profiles.prod.inherit", "prod"}}},
		{"erro na base com perfil", strings.Replace(layered, `min = "7"`, `min = "x"`, 1) + "[profiles.dev]\n", "dev",
			[]problem{{8, "services.redis.min", "não é um número"}}},
		{"erro no perfil", layered + "[profiles.dev]\n[profiles.dev.services.redis]\nmin = \"x\"\n", "dev",
			[]problem{{16, "profiles.dev.services.redis.min", "não é um número"}}},
		{"apt do perfil", layered + "[profiles.dev]\napt = [\"acl\",\n\"-y\"]\n", "dev", []problem{{16, "profiles.dev.apt", "-y"}}},
		{"alias do perfil", layered + "[profiles.dev.sites.app]\naliases = [\"b.test\",\n\"X\"]\n", "dev",
			[]problem{{16, "profiles.dev.sites.app.aliases", `"X"`}}},
		{"repetido na base e no perfil sai uma vez",
			strings.Replace(layered, `"c.test"`, `"X"`, 1) + "[profiles.dev.sites.app]\naliases = [\"X\"]\n", "dev",
			[]problem{{11, "sites.app.aliases", `"X"`}}},
		{"falta na base, e o perfil tem outro site",
			strings.Replace(layered, "root = \"public\"\n", "", 1) + "[profiles.dev.sites.two]\ndomain = \"two.test\"\nroot = \".\"\ntemplate = \"static\"\n",
			"dev", []problem{{9, "sites.app.root", "falta a chave"}}},
		{"site novo incompleto", layered + "[profiles.dev.sites.two]\ndomain = \"two.test\"\nroot = \".\"\n", "dev",
			[]problem{{14, "profiles.dev.sites.two.template", "falta a chave"}}},
		{"sem herdar, falta no perfil", layered + "[profiles.dev]\ninherit = false\n[profiles.dev.services.redis]\nmax = \"8\"\n", "dev",
			[]problem{{16, "profiles.dev.services.redis.min", "falta a chave"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, got := loadFiles(c.toml, c.profile, nil)
			if p.ID != "" || len(got) != len(c.want) {
				t.Fatalf("problemas = %+v, quero %+v", got, c.want)
			}
			for i, w := range c.want {
				g := got[i]
				if g.Line != w.line || g.Key != w.key || !strings.Contains(g.Message, w.text) {
					t.Errorf("problema = %s, quero %+v", fmt.Sprintf("%+v", g), w)
				}
			}
		})
	}
}

// merged é um campo que se funde: a tabela dele, as outras chaves que a base
// precisa, dois valores e o que sai de cada um.
type merged struct {
	table, rest, key, spec string
	a, b, wantA, wantB     string
}

// TestLoadProfileFields: cada campo vale só na base, só no perfil e, nos dois,
// o do perfil.
func TestLoadProfileFields(t *testing.T) {
	const redis, site = "services.redis", "sites.app"
	const repo, item = "repo = 'd/n'\n", "items.i = {kind = 'file', path = 'x'}\n"
	domainRest, rootRest := "domain = 'a.test'\n", "root = 'x'\ntemplate = 'static'\n"
	cases := []merged{
		{"vault", item, "repo", "repo", "'file:///n'", "'file:///m'", "file:///n", "file:///m"},
		{"vault", repo + item, "scope", "scope", "'x'", "'y'", "x", "y"},
		{"vault", repo + "items.i.path = 'x'\n", "items.i.kind", "kind", "'file'", "'env-file'", "file", "env-file"},
		{"vault", repo + "items.i.kind = 'file'\n", "items.i.path", "path", "'x'", "'y'", "x", "y"},
		{"vault", repo + "items.i.kind = 'json'\nitems.i.path = 'x'\n", "items.i.key", "key", "'x'", "'y'", "x", "y"},
		{"runtimes", "", "node", domain.SpecMin, "'20'", "'22'", "20", "22"},
		{redis, "", "min", domain.SpecMin, "'6'", "'7'", "6", "7"},
		{redis, "min = '6'\n", "max", domain.SpecBelow, "'7'", "'8'", "8", "9"},
		{redis, "min = '6'\n", "start", domain.SpecRun, "'boot'", "'demand'", "started", "erro"},
		{site, rootRest, "domain", "domain", "'a.test'", "'b.test'", "a.test", "b.test"},
		{site, domainRest + "template = 'static'\n", "root", "root", "'x'", "'y'", "/srv/a/x", "/srv/a/y"},
		{site, domainRest + "root = 'x'\n", "template", "template", "'static'", "'php'", "static", "erro"},
		{site, domainRest + rootRest, "https", "https", "'off'", "'both'", "off", "both"},
	}
	for _, c := range cases {
		line := func(v string) string {
			if v == "" {
				return ""
			}
			return c.key + " = " + v + "\n"
		}
		for _, side := range []struct{ name, base, over, want string }{
			{"só na base", c.a, "", c.wantA},
			{"só na base, o outro", c.b, "", c.wantB},
			{"só no perfil", "", c.a, c.wantA},
			{"só no perfil, o outro", "", c.b, c.wantB},
			{"nos dois", c.a, c.b, c.wantB},
			{"nos dois, trocados", c.b, c.a, c.wantA},
		} {
			t.Run(c.table+"."+c.key+" "+side.name, func(t *testing.T) {
				toml := minimal + "[" + c.table + "]\n" + c.rest + line(side.base) +
					"[profiles.dev." + c.table + "]\n" + line(side.over)
				p, problems := loadFiles(toml, "dev", nil)
				got := "erro"
				for _, r := range p.Requirements {
					if v, ok := r.Resource.Spec[c.spec]; ok {
						got = v
					}
				}
				if got != side.want {
					t.Errorf("%s = %q, quero %q; problemas = %+v", c.spec, got, side.want, problems)
				}
			})
		}
	}
}

// TestLoadProfileLists: a lista vale só na base, só no perfil e, nos dois, a
// união.
func TestLoadProfileLists(t *testing.T) {
	site := "domain = 'a.test'\nroot = '.'\ntemplate = 'static'\n"
	for _, c := range []struct{ name, base, over, want string }{
		{"só na base", "aliases = ['c.test']\n", "", "c.test"},
		{"só no perfil", "", "aliases = ['d.test']\n", "d.test"},
		{"nos dois", "aliases = ['d.test']\n", "aliases = ['c.test']\n", "c.test d.test"},
	} {
		t.Run(c.name, func(t *testing.T) {
			toml := minimal + "[sites.app]\n" + site + c.base + "[profiles.dev.sites.app]\n" + c.over
			p, problems := loadFiles(toml, "dev", nil)
			if len(problems) != 0 || p.Requirements[3].Resource.Spec["aliases"] != c.want {
				t.Errorf("pedidos = %+v, problemas = %+v; quero %q", p.Requirements, problems, c.want)
			}
		})
	}
}
