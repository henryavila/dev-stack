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
)

// O clone só serve inteiro: nada por gravar, em arquivo nenhum, nem por enviar.
func TestClean(t *testing.T) {
	const status = "status --porcelain --untracked-files=all"
	for name, c := range map[string]struct {
		more  map[string]host.Result
		says  string
		needs bool
	}{
		"limpo":         {nil, "", false},
		"arquivo solto": {map[string]host.Result{status: says("?? .devstack-1")}, "stash push --include-untracked", true},
		"por enviar":    {map[string]host.Result{"rev-list": says("1")}, "git push", true},
		"sem commit":    {map[string]host.Result{"rev-parse": code(1), status: says("?? recipients.toml")}, "vault capture", true},
		"sem e-mail":    {map[string]host.Result{"config --get user.email": code(1)}, "user.email", true},
		"status falhou": {map[string]host.Result{status: code(128)}, "código 128", false},
	} {
		reply := map[string]host.Result{"config": says("x"), "rev-list": says("0")}
		for k, v := range c.more {
			reply[k] = v
		}
		g, _, dir := newGit(t, true, reply)
		got, err := g.Clean(t.Context(), repo)
		if (err == nil) != (c.says == "") || err == nil && got != dir || err != nil && !strings.Contains(err.Error(), c.says) ||
			errors.Is(err, domain.ErrNeedsUser) != c.needs {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	g, _, _ := newGit(t, true, nil)
	if _, err := g.Clean(t.Context(), "x"); err == nil {
		t.Error("repositório ruim passou")
	}
}

// failing é o disco que recusa gravar o arquivo at.
type failing struct {
	*answers
	at string
}

func (f failing) WriteFile(name string, data []byte, mode fs.FileMode) error {
	if strings.HasSuffix(name, f.at) {
		return errors.New("disco cheio")
	}
	return f.answers.WriteFile(name, data, mode)
}

// O Save dá os nomes para o commit. O sinal só vale antes da primeira gravação, e a falha
// no meio diz como sair dela.
func TestSaveEScopes(t *testing.T) {
	_, a, dir := newGit(t, true, nil)
	files := []Source{Seen([]byte("1"), dir, dir+"/a.age"), Seen([]byte("2"), dir, dir+"/rotation.toml")}
	for at, want := range map[string]string{"nenhum": "", "rotation.toml": "stash push --include-untracked"} {
		f := failing{a, at}
		names, err := New(host.Ports{FS: f, Exec: a, Data: "/data"}).Save(t.Context(), files)
		if want == "" && (err != nil || !slices.Equal(names, []string{"a.age", "rotation.toml"})) || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %q, %v", at, names, err)
		}
	}
	if got, err := Scopes(a, dir); err != nil || !slices.Equal(got, []string{"a"}) {
		t.Errorf("escopos = %q, %v", got, err)
	}
	if _, err := Scopes(a, dir+"/falta"); err == nil {
		t.Error("a pasta que não se lê passou")
	}
	if got, err := Cloned(a, "/data", repo); err != nil || got != dir {
		t.Errorf("clone = %q, %v", got, err)
	}
	if _, err := Cloned(a, "/outra", repo); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("sem clone: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	g, a, dir := newGit(t, true, nil)
	if _, err := g.Save(ctx, files); !errors.Is(err, context.Canceled) {
		t.Errorf("com o sinal: %v", err)
	}
	if _, err := a.Lstat(dir + "/a.age"); err == nil {
		t.Error("gravou depois do sinal")
	}
}

// Os ramos com .age, fora o do clone e o já juntado; o que não se lê entra, também quando o
// merge-base sai 128, e o remoto que não responde é erro.
func TestProposals(t *testing.T) {
	heads := says("1\trefs/heads/main\n2\trefs/heads/x/y\n3\trefs/heads/docs\n4\trefs/heads/novo\n5\trefs/heads/juntado")
	reply := map[string]host.Result{"symbolic-ref": says("main"), "ls-remote": heads, "merge-base": code(1),
		"merge-base --is-ancestor 4": code(128), "merge-base --is-ancestor 5": code(0), "ls-tree": says("a.age\x00notas\x00"),
		"ls-tree -z --name-only 3": says("a.age.md\x00"), "ls-tree -z --name-only 4": code(128)}
	g, _, dir := newGit(t, true, reply)
	if got, err := g.Proposals(t.Context(), dir); err != nil || !slices.Equal(got, []string{"x/y", "novo"}) {
		t.Errorf("%q, %v", got, err)
	}
	reply["ls-remote"] = code(128)
	if _, err := g.Proposals(t.Context(), dir); err == nil {
		t.Error("o remoto que não responde passou")
	}
}

// Só o commit que tem o mesmo blob diz com que lista ele foi gravado.
func TestWritten(t *testing.T) {
	reply := map[string]host.Result{"hash-object": says("b1"), "log": says("c1\nc2"), "rev-parse --verify --quiet c1:": says("b1"),
		"rev-parse --verify --quiet c2:": says("b2"), "cat-file blob c1:": says("lista 1"), "cat-file blob c2:": says("lista 2")}
	g, _, dir := newGit(t, true, reply)
	if got, err := g.Written(t.Context(), dir, "a.age", "lista"); err != nil || !slices.Equal(got, []string{"lista 1"}) {
		t.Errorf("%q, %v", got, err)
	}
	reply["log"] = code(128)
	if _, err := g.Written(t.Context(), dir, "a.age", "lista"); err == nil {
		t.Error("o log que falhou passou")
	}
}
