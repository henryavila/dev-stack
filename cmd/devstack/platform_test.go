package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host/real"
)

const stackTOML = "schema = 1\napt = [\"acl\"]\n[project]\nid = \"fixture-a\"\n[services.redis]\nmin = \"8\"\nmax = \"8\"\n"

const (
	redisAsked = `below="9" min="8" run="started"`
	notThere   = "não existe"
	planned    = "ok plan: "
	aclNew     = "create package/acl: " + notThere
	redisNew   = "create service/redis: pedido: " + redisAsked + "; " + notThere
)

// result é o que um comando mostrou: um "estado id: detalhe" por item.
type result struct {
	code  int
	items []string
}

func (s sandbox) result(t *testing.T, args ...string) result {
	t.Helper()
	code, out, errb := s.run(t, "", append(args, "--json")...)
	if errb != "" {
		t.Errorf("%q: stderr = %q", args, errb)
	}
	r := result{code: code}
	for _, it := range envelope(t, out).Items {
		r.items = append(r.items, strings.TrimSuffix(string(it.State)+" "+it.ID+": "+it.Detail, ": "))
	}
	t.Logf("devstack %s -> código %d\n  %s", strings.Join(args, " "), r.code, strings.Join(r.items, "\n  "))
	return r
}

func (r result) want(t *testing.T, what string, want result) {
	t.Helper()
	if r.code != want.code || !slices.Equal(r.items, want.items) {
		t.Errorf("%s: código %d\n  %s\nquer %d\n  %s", what, r.code, strings.Join(r.items, "\n  "),
			want.code, strings.Join(want.items, "\n  "))
	}
}

type platformCase struct {
	name    string
	files   map[string]string // o host no começo
	check   result
	install result
	changes []string // o que o install mudou, na ordem
	settled bool     // depois dele, o check sai 0 e outro install não muda nada
}

// withRepo soma ao host o repositório com o acl e o redis 8.0.5.
func withRepo(files map[string]string) map[string]string {
	for name, content := range map[string]string{"repo/acl": "2.3.2-2", "repo/redis-server": "5:8.0.5-1ubuntu0.1"} {
		if _, ok := files[name]; !ok {
			files[name] = content
		}
	}
	return files
}

// settledCases são os hosts em que o install chega ao pedido.
func settledCases() []platformCase {
	return []platformCase{
		{
			name: "do zero, com as listas vazias", files: withRepo(map[string]string{}),
			check: result{1, []string{"fail package/acl: " + notThere, "fail service/redis: pedido: " + redisAsked + "; " + notThere}},
			install: result{0, []string{planned + aclNew + "\n" + redisNew,
				"ok package/acl: aplicado: create", "ok service/redis: aplicado: create"}},
			changes: []string{"update", "install acl", "install redis-server", "enable redis-server.service"},
			settled: true,
		},
		{
			name: "já instalado",
			files: withRepo(map[string]string{"pkg/acl": "2.3.2-2", "pkg/redis-server": "5:8.0.5-1ubuntu0.1",
				"up/redis-server.service": ""}),
			check:   result{0, []string{"ok package/acl", "ok service/redis"}},
			install: result{0, []string{planned + "nada a fazer", "ok package/acl", "ok service/redis"}},
			settled: true,
		},
		{
			name:  "parado",
			files: withRepo(map[string]string{"pkg/acl": "2.3.2-2", "pkg/redis-server": "5:8.0.5-1ubuntu0.1"}),
			check: result{1, []string{"ok package/acl", `fail service/redis: pedido: run="started"; no host: nada disso`}},
			install: result{0, []string{planned + `start service/redis: pedido: run="started"; no host: nada disso`,
				"ok package/acl", "ok service/redis: aplicado: start"}},
			changes: []string{"enable redis-server.service"},
			settled: true,
		},
	}
}

// refusedCases são os hosts em que ele para.
func refusedCases() []platformCase {
	return []platformCase{
		{
			name: "instalado fora da faixa",
			files: withRepo(map[string]string{"pkg/acl": "2.3.2-2", "pkg/redis-server": "5:7.0.15-1",
				"up/redis-server.service": ""}),
			check: result{1, []string{"ok package/acl", `fail service/redis: pedido: below="9" min="8"; no host: version="7.0.15"`}},
			install: result{1, []string{planned + `rewrite service/redis: pedido: below="9" min="8"; no host: version="7.0.15"`,
				"ok package/acl", "fail service/redis: rewrite falhou: a versão instalada (7.0.15) está fora da faixa; " +
					"o devstack não migra versão (pedido: service/redis >=8 <9): ajuste a faixa no devstack.toml ou migre à mão"}},
		},
		{
			name: "candidata fora da faixa", files: withRepo(map[string]string{"pkg/acl": "2.3.2-2", "repo/redis-server": "5:7.0.15-1"}),
			check: result{1, []string{"ok package/acl", "fail service/redis: pedido: " + redisAsked + "; " + notThere}},
			install: result{1, []string{planned + redisNew, "ok package/acl",
				"fail service/redis: create falhou: service/redis: a versão que seria instalada é 7.0.15 e o pedido é " +
					">=8 <9; nada foi instalado: ajuste a faixa no devstack.toml"}},
			changes: []string{"update"},
		},
		{
			name: "sem sudo válido", files: withRepo(map[string]string{"no-sudo": ""}),
			check: result{1, []string{"fail package/acl: " + notThere, "fail service/redis: pedido: " + redisAsked + "; " + notThere}},
			install: result{1, []string{planned + aclNew + "\n" + redisNew,
				"action package/acl: create falhou: atualizar as listas do apt: sudo pede senha; " +
					"o comando não rodou: com o sudo instalado, rode sudo -v e repita",
				"skip service/redis: não aplicado: parou em package/acl"}},
		},
	}
}

// check e install com o adaptador linux e as portas reais, sobre programas de
// mentira.
func TestBinarioPlataforma(t *testing.T) {
	for _, c := range append(settledCases(), refusedCases()...) {
		t.Run(c.name, func(t *testing.T) {
			traps := trapParent(t)
			s := newSandbox(t)
			m := s.fakes(t, c.files)
			s.register(t, "p", stackTOML)
			if calls := m.lines(t, "calls"); calls != nil {
				t.Errorf("o project add chamou %q", calls)
			}
			s.result(t, "check", "--project", "p").want(t, "check", c.check)
			m.onlyObserved(t, "check")
			s.result(t, "install").want(t, "install", c.install)
			m.lines(t, "calls")
			if got := m.lines(t, "changes"); !slices.Equal(got, c.changes) {
				t.Errorf("o install mudou %q, quer %q", got, c.changes)
			}
			if c.settled {
				s.result(t, "check", "--project", "p").want(t, "check depois",
					result{0, []string{"ok package/acl", "ok service/redis"}})
				s.result(t, "install").want(t, "install de novo",
					result{0, []string{"ok plan: nada a fazer", "ok package/acl", "ok service/redis"}})
				m.onlyObserved(t, "install de novo")
			}
			untouched(t, traps)
		})
	}
}

// onlyObserved confere que o comando rodou, nunca como root, e não mudou nada.
func (m fakeMachine) onlyObserved(t *testing.T, what string) {
	t.Helper()
	calls := m.lines(t, "calls")
	rooted := func(call string) bool { return strings.HasPrefix(call, "sudo ") }
	if len(calls) == 0 || slices.ContainsFunc(calls, rooted) {
		t.Errorf("%s chamou %q, quer só observações", what, calls)
	}
	if got := m.lines(t, "changes"); got != nil {
		t.Errorf("%s mudou %q", what, got)
	}
}

// O perfil escolhe o que o check pede; sem recurso, nenhum programa roda.
func TestBinarioCheck(t *testing.T) {
	s := newSandbox(t)
	m := s.fakes(t, map[string]string{"pkg/acl": "2.3.2-2"})
	s.project(t, "p", needsTOML)
	s.project(t, "nada", goodTOML)
	for _, c := range []struct {
		args    []string
		code    int
		items   []string
		observe bool
	}{
		{[]string{"--project", "p"}, 0, []string{"ok package/acl"}, true},
		{[]string{"--project", "p", "--profile", "dev"}, 1, []string{"ok package/acl", "fail package/zip: " + notThere}, true},
		{[]string{"--project", "p", "--profile", "outro"}, 1, []string{"fail validate:.devstack/devstack.toml: "}, false},
		{[]string{"--project", "nada"}, 0, []string{"skip check: "}, false},
	} {
		got := s.result(t, append([]string{"check"}, c.args...)...)
		if got.code != c.code || !slices.EqualFunc(got.items, c.items, strings.HasPrefix) {
			t.Errorf("%q: %+v, quer %+v", c.args, got, c)
		}
		if calls := m.lines(t, "calls"); (calls != nil) != c.observe {
			t.Errorf("%q chamou %q", c.args, calls)
		}
	}
	noState(t, s)
}

// Sem projeto registrado, o install não chama nada.
func TestBinarioInstallSemProjeto(t *testing.T) {
	s := newSandbox(t)
	m := s.fakes(t, nil)
	s.result(t, "install").want(t, "install", result{0, []string{"skip install: nenhum projeto registrado"}})
	if calls := m.lines(t, "calls"); calls != nil {
		t.Errorf("chamou %q", calls)
	}
}

// A sonda escolhe o linux; outra máquina fica sem adaptador.
func TestPlatformAdapter(t *testing.T) {
	ro := real.NewFS().ReadOnly()
	if ad := platformAdapter(ro, string(domain.PlatformLinux)); ad == nil || len(ad.observations) == 0 ||
		ad.read == nil || ad.write == nil {
		t.Errorf("linux: %+v", ad)
	}
	for _, goos := range []string{"darwin", "plan9", ""} {
		if ad := platformAdapter(ro, goos); ad != nil {
			t.Errorf("%q ganhou um adaptador", goos)
		}
	}
	if platformAdapter(ro, runtime.GOOS) == nil {
		t.Errorf("sem adaptador em %s: os testes de plataforma não valem", runtime.GOOS)
	}
}

// Sem adaptador, check e install param antes de ler, travar ou aplicar, também
// quando nenhum tipo pedido usa a plataforma; os outros comandos seguem.
func TestSemPlataforma(t *testing.T) {
	s := newSandbox(t)
	dir := s.project(t, "p", needsTOML)
	getenv := func(name string) string {
		for _, kv := range s.env {
			if v, ok := strings.CutPrefix(kv, name+"="); ok {
				return v
			}
		}
		return ""
	}
	applied := s.machine(t, `: > "$1"`)
	refused := func(what string) {
		for _, fs := range [][]factory{providers(), scriptedProviders(applied)} {
			for _, args := range [][]string{{"check", "--json", "--project", dir}, {"install", "--json"}} {
				var out, errb bytes.Buffer
				code := runWith(fs, nil, args, getenv, &out, &errb)
				items := envelope(t, out.String()).Items
				if code != domain.ExitIncomplete || errb.Len() != 0 || len(items) != 1 || items[0].ID != args[0] ||
					items[0].State != domain.ItemUnverified || items[0].Detail != "plataforma não suportada" {
					t.Errorf("%s, %q: %d %s %s", what, args, code, &out, &errb)
				}
			}
		}
	}
	refused("sem projeto")
	noState(t, s)
	var out, errb bytes.Buffer
	if code := runWith(providers(), nil, []string{"project", "add", dir}, getenv, &out, &errb); code != domain.ExitOK {
		t.Fatalf("project add: %d %s %s", code, &out, &errb)
	}
	lock := filepath.Join(s.state, "devstack", "lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	refused("com projeto")
	for _, path := range []string{lock, filepath.Join(applied, "acl")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s existe: %v", path, err)
		}
	}
}

// A falta do adaptador é dita antes de olhar o HOME, a pasta dos dados e o
// projeto; o uso errado da linha de comando, antes dela.
func TestSemPlataformaVemAntes(t *testing.T) {
	t.Chdir(t.TempDir())
	empty := func(string) string { return "" }
	for _, name := range []string{"check", "install"} {
		var out, errb bytes.Buffer
		code := runWith(providers(), nil, []string{name, "--json"}, empty, &out, &errb)
		if code != domain.ExitIncomplete || errb.Len() != 0 {
			t.Errorf("%s --json: %d %s %s", name, code, &out, &errb)
		} else if items := envelope(t, out.String()).Items; len(items) != 1 || items[0].ID != name ||
			items[0].State != domain.ItemUnverified || items[0].Detail != "plataforma não suportada" {
			t.Errorf("%s --json: %+v", name, items)
		}
		out.Reset()
		code = runWith(providers(), nil, []string{name}, empty, &out, &errb)
		if want := "unverified " + name + "\n    plataforma não suportada\n"; code != domain.ExitIncomplete ||
			errb.Len() != 0 || out.String() != want {
			t.Errorf("%s: %d %q %s, quer %q", name, code, &out, &errb, want)
		}
		out.Reset()
		code = runWith(providers(), nil, []string{name, "--nada"}, empty, &out, &errb)
		if code != domain.ExitIncomplete || out.Len() != 0 || !strings.Contains(errb.String(), "uso: devstack") {
			t.Errorf("%s --nada: %d %q %q, quer o erro de uso", name, code, &out, &errb)
		}
	}
}
