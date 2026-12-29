package vaultgit

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const repo = "dono/nome"

// answers é um git de mentira: a resposta de cada subcomando, pelo começo dos
// argumentos dele; o que falta sai 0 sem texto.
type answers struct {
	*testkit.FS
	reply map[string]host.Result
	calls []string
	limit bool // toda chamada teve limite, a pasta e o ambiente fechado
}

func (a *answers) Run(_ context.Context, c host.Call) (host.Result, error) {
	line := strings.Join(c.Argv, " ")
	line = strings.TrimPrefix(line, "git -c core.hooksPath=/dev/null -c core.fsmonitor=false ")
	a.calls = append(a.calls, line)
	a.limit = a.limit && c.Limit > 0 && c.Dir != "" && slices.Contains(c.Env, "GIT_TERMINAL_PROMPT=0")
	best, out := -1, host.Result{}
	for start, res := range a.reply {
		if strings.HasPrefix(line, start) && len(start) > best {
			best, out = len(start), res
		}
	}
	return out, nil
}

func newGit(t *testing.T, cloned bool, reply map[string]host.Result) (Git, *answers, string) {
	t.Helper()
	a := &answers{FS: testkit.NewFS(), reply: reply, limit: true}
	dir, err := Dir("/data", repo)
	if err == nil && cloned {
		err = a.MkdirAll(dir+"/.git", 0o700)
	}
	if err != nil {
		t.Fatal(err)
	}
	return New(host.Ports{FS: a, Exec: a, Data: "/data"}), a, dir
}

func says(text string) host.Result { return host.Result{Stdout: []byte(text + "\n")} }
func code(n int) host.Result       { return host.Result{Code: n} }

func TestDir(t *testing.T) {
	same, _ := Dir("/data", "https://github.com/Dono/Nome.git")
	if got, err := Dir("/data", repo); err != nil || got != same || !strings.HasPrefix(got, "/data/vault/") {
		t.Errorf("%q, %v, quer %q", got, err, same)
	}
	upper, _ := Dir("/data", "https://git.example.com/A/b")
	lower, _ := Dir("/data", "https://git.example.com/a/b")
	if upper == lower {
		t.Error("noutro servidor a caixa diferencia")
	}
	for _, bad := range []string{"", "x", "-a/b", "http://a/b", "file://a", "ext::sh"} {
		if _, err := Dir("/data", bad); err == nil || bad != "" && strings.Contains(err.Error(), bad+"\"") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// Sem clone, clona ao lado e só então dá o nome; todo erro ali é "não há clone".
func TestRefreshClona(t *testing.T) {
	g, a, dir := newGit(t, false, nil)
	if err := g.Refresh(t.Context(), repo); err != nil {
		t.Fatal(err)
	}
	want := []string{"rm -rf -- " + dir + ".novo", "clone --quiet -- https://github.com/dono/nome.git " + dir + ".novo", "mv -- " + dir + ".novo " + dir}
	if !slices.Equal(a.calls, want) || !a.limit {
		t.Errorf("chamadas = %q", a.calls)
	}
	g, a, _ = newGit(t, false, map[string]host.Result{"clone": code(128)})
	if err := g.Refresh(t.Context(), repo); !errors.Is(err, fs.ErrNotExist) || len(a.calls) != 2 {
		t.Errorf("%v, %q", err, a.calls)
	}
	if err := g.Refresh(t.Context(), "x"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("repositório ruim: %v", err)
	}
}

// Cada motivo do pull recusado, com a saída dele. Nenhum manda apagar nem juntar.
func TestRefreshRecusado(t *testing.T) {
	const head, remote = "symbolic-ref", "ls-remote --exit-code origin"
	base := map[string]host.Result{"pull": code(1), head: says("main")}
	for name, c := range map[string]struct {
		more  map[string]host.Result
		says  string
		needs bool
	}{
		"divergiu":    {map[string]host.Result{"rev-list": says("1\t2")}, "mova essa pasta", true},
		"só o clone":  {map[string]host.Result{"rev-list": says("1\t0")}, "git pull --ff-only", false},
		"sem o ramo":  {map[string]host.Result{remote: code(2)}, "não existe no remoto", true},
		"vazio":       {map[string]host.Result{remote: code(2), "ls-remote --exit-code --heads": code(2)}, "git push origin HEAD", true},
		"vai nascer":  {map[string]host.Result{remote: code(2), "ls-remote --exit-code --heads": code(2), "rev-parse": code(1)}, "", false},
		"sem remoto":  {map[string]host.Result{remote: code(128), "rev-list": says("0\t0")}, "não foi atualizado", false},
		"atualizado":  {map[string]host.Result{"pull": code(0)}, "", false},
		"solto (sem)": {map[string]host.Result{head: code(1), remote: code(2)}, "não foi atualizado", false},
	} {
		reply := map[string]host.Result{}
		for _, m := range []map[string]host.Result{base, c.more} {
			for k, v := range m {
				reply[k] = v
			}
		}
		g, _, dir := newGit(t, true, reply)
		err := g.Refresh(t.Context(), repo)
		if c.says == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), dir) ||
			errors.Is(err, domain.ErrNeedsUser) != c.needs || strings.Contains(err.Error(), "junte") || strings.Contains(err.Error(), "apague") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReady(t *testing.T) {
	clean := func(more map[string]host.Result) map[string]host.Result {
		reply := map[string]host.Result{"config": says("x"), "rev-list": says("0")}
		for k, v := range more {
			reply[k] = v
		}
		return reply
	}
	for name, c := range map[string]struct {
		more  map[string]host.Result
		first bool
		says  string
	}{
		"limpo":           {nil, false, ""},
		"sem e-mail":      {map[string]host.Result{"config --get user.email": code(1)}, false, "user.email"},
		"mexido":          {map[string]host.Result{"status": says(" M e.age")}, false, "git commit"},
		"por enviar":      {map[string]host.Result{"rev-list": says("1")}, false, "git push"},
		"status falhou":   {map[string]host.Result{"status": code(128)}, false, "código 128"},
		"sem commit":      {map[string]host.Result{"rev-parse": code(1)}, true, ""},
		"primeiro mexido": {map[string]host.Result{"rev-parse": code(1), "status --porcelain --untracked-files=all -- e.age": says("?? e.age")}, false, "e.age"},
	} {
		g, a, dir := newGit(t, true, clean(c.more))
		first, err := g.Ready(t.Context(), dir, "e.age", "lista")
		if first != c.first || (err == nil) != (c.says == "") || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, %v", name, first, err)
		}
		if looked := slices.Contains(a.calls, "status --porcelain --untracked-files=all -- e.age lista"); name == "limpo" && !looked || first && looked {
			t.Errorf("%s: a lista é da pessoa só no primeiro: %q", name, a.calls)
		}
	}
}

func TestCommitEPush(t *testing.T) {
	g, a, dir := newGit(t, true, map[string]host.Result{"symbolic-ref": says("main")})
	if err := errors.Join(g.Commit(t.Context(), dir, "m", []string{"e.age"}), g.Push(t.Context(), dir)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"add -- e.age", "commit --quiet -m m -- e.age", "symbolic-ref --short HEAD", "push --quiet origin HEAD:refs/heads/main"}; !slices.Equal(a.calls, want) {
		t.Errorf("chamadas = %q", a.calls)
	}
	g, _, dir = newGit(t, true, map[string]host.Result{"commit": code(1)})
	if err := g.Commit(t.Context(), dir, "m", []string{"e.age"}); !errors.Is(err, domain.ErrNeedsUser) || !strings.Contains(err.Error(), "git commit") {
		t.Errorf("commit: %v", err)
	}
	for name, c := range map[string]struct {
		remote host.Result
		says   string
	}{
		"andou":    {says("222\trefs/heads/main"), "mova essa pasta"},
		"igual":    {says("111\trefs/heads/main"), "git push"},
		"sem rede": {code(128), "git push"},
	} {
		g, _, dir := newGit(t, true, map[string]host.Result{
			"symbolic-ref": says("main"), "push": code(1), "ls-remote": c.remote, "rev-parse": says("111"),
		})
		err := g.Push(t.Context(), dir)
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), "junt") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Ausente, link e pasta são ditos sem erro; o que se lê vem com o SHA-256.
// Enviado é sem commit por enviar e sem mudança no arquivo; na dúvida, não.
func TestUnsent(t *testing.T) {
	for text, want := range map[string]bool{
		"# branch.oid a\n# branch.upstream origin/main\n# branch.ab +0 -0": true,
		"# branch.ab +0 -3":                  true, // só atrasado
		"# branch.ab +1 -0":                  false,
		"# branch.oid a\n# branch.head main": false, // sem ramo remoto
		"# branch.ab +0 -0\n1 .M N... x.age": false,
		"# branch.ab +0 -0\n? x.age":         false,
		"":                                   false,
	} {
		_, a, dir := newGit(t, true, map[string]host.Result{"status": says(text), "hash-object": says("abc\n")})
		if got, err := Unsent(t.Context(), a.Run, dir, "x.age"); err != nil || got != map[bool]string{false: "abc"}[want] || !a.limit {
			t.Errorf("%q: %v, %v, %v", text, got, err, a.limit)
		}
	}
	for _, bad := range []map[string]host.Result{{"status": code(128)}, {"status": says(""), "hash-object": code(128)}, {"status": says("")}} {
		_, a, dir := newGit(t, true, bad)
		if got, err := Unsent(t.Context(), a.Run, dir, "x.age"); err == nil || got != "" {
			t.Errorf("git que falhou: %q, %v", got, err)
		}
	}
}

// O que o remoto teve e o que ele tem saem do clone, sem rede; git que falha é erro.
func TestArrived(t *testing.T) {
	for want, res := range map[bool]host.Result{true: says("oid"), false: {}} {
		_, a, dir := newGit(t, true, map[string]host.Result{"log": res})
		if got, err := Arrived(t.Context(), a.Run, dir, "abc"); err != nil || got != want || !a.limit {
			t.Errorf("chegou = %v, %v, quer %v", got, err, want)
		}
	}
	_, a, dir := newGit(t, true, map[string]host.Result{"log": code(128), "cat-file": code(128)})
	if _, err := Arrived(t.Context(), a.Run, dir, "abc"); err == nil {
		t.Error("o git log que falhou passou")
	}
	if _, err := Upstream(t.Context(), a.Run, "/data", repo, "e"); err == nil {
		t.Error("o ramo sem remoto passou")
	}
	_, a, dir = newGit(t, true, map[string]host.Result{"cat-file": says("cifrado")})
	if got, err := Upstream(t.Context(), a.Run, "/data", repo, "e"); err != nil || string(got.Sealed) != "cifrado\n" || got.Dir != dir || len(got.Sum) != 64 {
		t.Errorf("remoto = %+v, %v", got, err)
	}
}

func TestRead(t *testing.T) {
	_, a, dir := newGit(t, false, nil)
	read := func() Source {
		got, err := Read(a, "/data", repo, "e")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := read(); got.Why == "" || got.None {
		t.Errorf("sem clone = %+v", got)
	}
	if err := a.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Why == "" || !got.None {
		t.Errorf("sem o escopo = %+v", got)
	}
	a.Symlink("/fora", dir+"/e.age")
	if got := read(); !strings.Contains(got.Why, "não é um arquivo comum") || got.None {
		t.Errorf("link = %+v", got)
	}
	if err := errors.Join(a.Remove(dir+"/e.age"), a.WriteFile(dir+"/e.age", []byte("x"), 0o600)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Why != "" || string(got.Sealed) != "x" || got.Dir != dir || !strings.HasPrefix(got.Sum, "2d711642b726b044") {
		t.Errorf("lido = %+v", got)
	}
}
