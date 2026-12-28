package main

import (
	"bytes"
	"context"
	"flag"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/state"
)

const (
	goodTOML = "schema = 1\n[project]\nid = \"fixture-a\"\n"
	badTOML  = goodTOML + "nada = 1\n"
)

func TestBinarioValidate(t *testing.T) {
	s := newSandbox(t)
	good := s.project(t, "bom", goodTOML)
	bad := s.project(t, "ruim", badTOML)
	cases := []struct {
		name, cwd string
		args      []string
		code      int
		id        string
		detail    string
	}{
		{"valido", "", []string{"validate", "--project", good}, 0, "validate:.devstack/devstack.toml", ""},
		{"pasta_atual", good, []string{"validate"}, 0, "validate:.devstack/devstack.toml", ""},
		{"relativo", "", []string{"validate", "--project", "bom/"}, 0, "validate:.devstack/devstack.toml", ""},
		{"invalido", "", []string{"validate", "--project=" + bad}, 1, "validate:.devstack/devstack.toml", "linha 4"},
		{"pasta_ausente", "", []string{"validate", "--project", "nada"}, 2, "validate:.devstack/devstack.toml", "nada"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errb := s.run(t, c.cwd, append(c.args, "--json")...)
			env := envelope(t, out)
			if code != c.code || int(env.Exit) != c.code || errb != "" {
				t.Fatalf("código = %d, exit = %d, stderr = %q, quer %d", code, env.Exit, errb, c.code)
			}
			if env.Command != "validate" || len(env.Items) != 1 || env.Items[0].ID != c.id ||
				!strings.Contains(env.Items[0].Detail, c.detail) {
				t.Errorf("envelope = %+v", env)
			}
		})
	}
	noState(t, s)
}

// noState confere que nada criou a pasta do estado nem tocou no HOME.
func noState(t *testing.T, s sandbox) {
	t.Helper()
	if _, err := os.Stat(s.state); !os.IsNotExist(err) {
		t.Errorf("a pasta do estado existe: %v", err)
	}
	if entries, err := os.ReadDir(s.home); err != nil || len(entries) != 0 {
		t.Errorf("HOME = %v, %v; quer vazio", entries, err)
	}
}

func TestBinarioProject(t *testing.T) {
	s := newSandbox(t)
	code, out, _ := s.run(t, "", "project", "list", "--json")
	if env := envelope(t, out); code != 0 || len(env.Items) != 1 || env.Items[0].State != domain.ItemSkip {
		t.Fatalf("list vazio: %d %s", code, out)
	}
	noState(t, s)

	dir := s.project(t, "com espaço", goodTOML)
	link := filepath.Join(s.root, "atalho")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	// A mesma pasta escrita de quatro jeitos é um registro só.
	for _, arg := range []string{dir, dir + "/", "com espaço", link} {
		if code, out, errb := s.run(t, "", "project", "add", arg); code != 0 || errb != "" {
			t.Fatalf("add %q: %d %s %s", arg, code, out, errb)
		}
	}
	if code, out, _ := s.run(t, link, "project", "add", "--json", "."); code != 0 {
		t.Fatalf("add .: %d %s", code, out)
	}
	code, out, _ = s.run(t, "", "project", "list", "--json")
	env := envelope(t, out)
	if code != 0 || env.Command != "project list" || len(env.Items) != 1 {
		t.Fatalf("list: %d %s", code, out)
	}
	if got := env.Items[0].Data; got["dir"] != dir || got["id"] != "fixture-a" || got["common_dir"] != "" {
		t.Errorf("data = %v, quer dir %q fora do git", got, dir)
	}
}

func TestBinarioProjectAddRecusado(t *testing.T) {
	s := newSandbox(t)
	bad := s.project(t, "ruim", badTOML)
	if code, out, _ := s.run(t, "", "project", "add", bad); code != 1 || !strings.Contains(out, "linha 4") {
		t.Errorf("add inválido: %d %q", code, out)
	}
	if code, _, _ := s.run(t, "", "project", "add", "nada"); code != 2 {
		t.Errorf("add de pasta ausente: %d, quer 2", code)
	}
	noState(t, s)
}

// Duas worktrees do mesmo repositório dividem o project.id; outra pasta, não.
func TestBinarioWorktree(t *testing.T) {
	s := newSandbox(t)
	repo := s.project(t, "repo", goodTOML)
	s.git(t, repo, "init", "-q")
	s.git(t, repo, "add", "-A")
	s.git(t, repo, "commit", "-qm", "x")
	s.git(t, repo, "worktree", "add", "-q", filepath.Join(s.root, "wt"))
	other := s.project(t, "outro", goodTOML)
	// O GIT_DIR de um hook apontaria o rev-parse para outro repositório.
	s.env = append(s.env, "GIT_DIR=/nada", "GIT_COMMON_DIR=/nada")
	for _, dir := range []string{repo, filepath.Join(s.root, "wt")} {
		code, out, _ := s.run(t, "", "project", "add", "--json", dir)
		env := envelope(t, out)
		if code != 0 || env.Items[0].Data["common_dir"] != filepath.Join(repo, ".git") {
			t.Fatalf("add %s: %d %s", dir, code, out)
		}
	}
	if code, out, _ := s.run(t, "", "project", "add", other); code != 1 || !strings.Contains(out, "já registrado") {
		t.Errorf("add de outra pasta: %d %q", code, out)
	}
}

// Movido o repositório principal, cada registro vivo guarda a pasta git antiga,
// que não existe mais e não barra os outros: registrar de novo, em qualquer
// ordem, conserta, e o estado do meio é lido.
func TestBinarioRepoMovido(t *testing.T) {
	for _, order := range [][]string{
		{"n", "w1", "w2"}, {"n", "w2", "w1"}, {"w1", "n", "w2"},
		{"w1", "w2", "n"}, {"w2", "n", "w1"}, {"w2", "w1", "n"},
	} {
		t.Run(strings.Join(order, "_"), func(t *testing.T) {
			s := newSandbox(t)
			at := func(name string) string { return filepath.Join(s.root, name) }
			main := s.project(t, "m", goodTOML)
			s.git(t, main, "init", "-q")
			s.git(t, main, "add", "-A")
			s.git(t, main, "commit", "-qm", "x")
			s.git(t, main, "worktree", "add", "-q", at("w1"))
			s.git(t, main, "worktree", "add", "-q", at("w2"))
			add := func(name string) {
				t.Helper()
				if code, out, errb := s.run(t, "", "project", "add", at(name)); code != 0 {
					t.Fatalf("add %s: %d %s%s", name, code, out, errb)
				}
			}
			for _, name := range []string{"m", "w1", "w2"} {
				add(name)
			}
			if err := os.Rename(main, at("n")); err != nil {
				t.Fatal(err)
			}
			s.git(t, at("n"), "worktree", "repair")
			var listed string
			for _, name := range order {
				add(name)
				code, out, _ := s.run(t, "", "project", "list", "--json")
				if code != 0 {
					t.Fatalf("list depois de %s: %d %s", name, code, out)
				}
				listed = out
			}
			got := map[string]string{}
			for _, it := range envelope(t, listed).Items {
				got[it.Data["dir"]] = it.Data["common_dir"]
			}
			git := filepath.Join(at("n"), ".git")
			if want := map[string]string{at("n"): git, at("w1"): git, at("w2"): git}; !maps.Equal(got, want) {
				t.Errorf("registro = %v, quero %v", got, want)
			}
		})
	}
}

func TestBinarioUso(t *testing.T) {
	s := newSandbox(t)
	for _, args := range [][]string{
		{"project"}, {"project", "remove"}, {"project add"}, {"project", "add"}, {"project", "add", "a", "b"},
		{"project", "add", ""}, {"project", "list", "x"}, {"project", "list", "--project", "x"},
		{"validate", "--nada"}, {"validate", "x"}, {"validate", "--project"}, {"validate", "--project="},
		{"check", "--profile"}, {"check", "--profile="}, {"check", "--profile", "--project", "x"}, {"check", "x"},
		{"install", "x"}, {"install", "--project", "x"},
		{"validate", "--profile", "dev"}, {"validate", "-h"}, {"project", "add", "x", "--nada"},
	} {
		for _, extra := range [][]string{nil, {"--json"}} {
			all := append(append([]string{}, args...), extra...)
			code, out, errb := s.run(t, "", all...)
			if code != 2 || out != "" || strings.Count(errb, "uso: devstack") != 1 ||
				strings.Count(errb, "not defined") > 1 {
				t.Errorf("%q: código %d, stdout %q, stderr %q; quer 2 e um erro só no stderr", all, code, out, errb)
			}
		}
	}
	noState(t, s)
}

// "--" encerra as flags: a pasta pode começar por "-".
func TestBinarioDoisTracos(t *testing.T) {
	s := newSandbox(t)
	s.project(t, "-x", goodTOML)
	if code, out, errb := s.run(t, "", "project", "add", "--json", "--", "-x"); code != 0 {
		t.Errorf("add -- -x: %d %s %s", code, out, errb)
	}
	// Depois dele, --json é argumento, e sobra um.
	if code, out, _ := s.run(t, "", "project", "add", "--", "-x", "--json"); code != 2 || out != "" {
		t.Errorf("add -- -x --json: %d %q, quer 2", code, out)
	}
}

// Sem HOME absoluto o estado iria para a pasta atual.
func TestBinarioSemHOME(t *testing.T) {
	for _, home := range []string{"HOME=", "HOME=relativo"} {
		s := newSandbox(t)
		s.env = append(s.env, home)
		for _, args := range [][]string{{"validate"}, {"project", "list"}, {"project", "add", "."}} {
			if code, out, errb := s.run(t, "", args...); code != 2 || out != "" || !strings.Contains(errb, "HOME") {
				t.Errorf("%s %q: %d %q %q", home, args, code, out, errb)
			}
		}
		noState(t, s)
		if code, _, _ := s.run(t, "", "version"); code != 0 {
			t.Errorf("%s version: %d, quer 0", home, code)
		}
	}
}

// Sem XDG_STATE_HOME absoluto, o estado fica em $HOME/.local/state/devstack.
func TestBinarioPastaDoEstado(t *testing.T) {
	cases := []struct{ name, set, want string }{
		{"xdg", "", "state/devstack"},
		{"vazio", "XDG_STATE_HOME=", "home/.local/state/devstack"},
		{"relativo", "XDG_STATE_HOME=rel", "home/.local/state/devstack"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newSandbox(t)
			if c.set != "" {
				s.env = append(s.env, c.set)
			}
			dir := s.project(t, "p", goodTOML)
			if code, out, errb := s.run(t, "", "project", "add", dir); code != 0 {
				t.Fatalf("add: %d %s %s", code, out, errb)
			}
			if _, err := os.Stat(filepath.Join(s.root, c.want, "projects.json")); err != nil {
				t.Errorf("estado fora de %s: %v", c.want, err)
			}
		})
	}
}

// Nome de pasta e texto do TOML são de outra pessoa: o terminal não os executa.
func TestBinarioControle(t *testing.T) {
	s := newSandbox(t)
	name := "a\x1b[2J\nok falso\u009b\u202e"
	dir := s.project(t, name, goodTOML)
	if code, out, errb := s.run(t, "", "project", "add", dir); code != 0 {
		t.Fatalf("add: %d %s %s", code, out, errb)
	}
	_, text, _ := s.run(t, "", "project", "list")
	want := "ok fixture-a em " + s.root + `/a\x1b[2J\nok falso\u009b\u202e` + "\n"
	if text != want {
		t.Errorf("texto = %q, quer %q", text, want)
	}
	_, out, _ := s.run(t, "", "project", "list", "--json")
	if strings.ContainsAny(out, "\x1b\u009b") || strings.Count(out, "\n") != 1 {
		t.Errorf("JSON com controle cru: %q", out)
	}
	if got := envelope(t, out).Items[0].Data["dir"]; got != dir {
		t.Errorf("dir = %q, quer %q", got, dir)
	}
}

// Com o leitor do pipe fechado, o comando sai 2 em vez de morrer por SIGPIPE.
func TestBinarioPipeFechado(t *testing.T) {
	s := newSandbox(t)
	for _, args := range [][]string{{"version", "--json"}, {"project", "list"}, {"project", "list", "--json"}} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		var errb bytes.Buffer
		cmd := exec.Command(binary(nil).bin, args...)
		cmd.Env, cmd.Stdout, cmd.Stderr = s.env, w, &errb
		_ = cmd.Run()
		_ = w.Close()
		if code := cmd.ProcessState.ExitCode(); code != 2 || errb.Len() == 0 {
			t.Errorf("%q: %v, stderr %q; quer 2", args, cmd.ProcessState, errb.String())
		}
	}
}

// Ida e volta do state com o disco e a trava de verdade (nota do M1-09).
func TestEstadoReal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state", "devstack")
	store := func() *state.Store {
		return state.New(root, real.NewFS(), real.NewLock(filepath.Join(root, "lock")), real.NewClock())
	}
	ctx := context.Background()
	res := domain.Resource{Kind: domain.KindPackage, ID: "acl"}
	first, err := store().Lock(ctx, domain.CommandInstall)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store().Lock(ctx, domain.CommandProjectAdd); err == nil ||
		!strings.Contains(err.Error(), "install") {
		t.Errorf("segunda trava = %v, quer ocupada por install", err)
	}
	project := state.Project{ID: "fixture-a", Dir: "/p"}
	if err := first.AddProject(project); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Begin(domain.Action{Effect: domain.EffectCreate, Resource: res}); err != nil {
		t.Fatal(err)
	}
	// Sem Done: a operação foi interrompida.
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := store().Lock(ctx, domain.CommandProjectAdd)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
	if origin, ok, err := store().Origin(res.Ref()); err != nil || !ok || origin != domain.OriginCreated {
		t.Errorf("origem = %q %v %v, quer created", origin, ok, err)
	}
	if got, err := store().Projects(); err != nil || len(got) != 1 || got[0] != project {
		t.Errorf("projetos = %+v %v", got, err)
	}
	modes(t, root, "journal.json", "lock", "origins.json", "projects.json")
}

// modes confere a raiz 0700 e os arquivos 0600.
func modes(t *testing.T, root string, files ...string) {
	t.Helper()
	want := map[string]fs.FileMode{root: 0o700}
	for _, name := range files {
		want[filepath.Join(root, name)] = 0o600
	}
	for path, mode := range want {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v, quer %o", path, info, err, mode)
		}
	}
}

// update regenera o doc versionado em vez de comparar (só no teste).
var update = flag.Bool("update", false, "regenera docs/cli.md")

func TestDocCLI(t *testing.T) {
	const path = "../../docs/cli.md"
	got := docMarkdown()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != got {
		t.Errorf("docs/cli.md difere da tabela (%v); rode go test ./cmd/devstack -run TestDocCLI -update", err)
	}
	// Todo comando da tabela está no usage.
	var usageText bytes.Buffer
	usage(&usageText)
	for _, c := range commands() {
		if !strings.Contains(usageText.String(), c.synopsis()) || !c.name.Valid() {
			t.Errorf("usage sem %q", c.synopsis())
		}
	}
}
