package vaultdisk

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func disk(t *testing.T, files ...string) *testkit.FS {
	t.Helper()
	f := testkit.NewFS()
	for _, name := range files {
		dir := name[:strings.LastIndex(name, "/")]
		if err := errors.Join(f.MkdirAll(dir, 0o700), f.WriteFile(name, []byte("x"), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestWalk(t *testing.T) {
	f := disk(t, "/p/a/b", "/fora/x")
	f.Symlink("/fora", "/p/link")
	f.Symlink("/fora/x", "/p/a/fim")
	for _, c := range []struct {
		rel    string
		folder bool
		ok     bool
		says   string
	}{
		{"a/b", false, true, ""},
		{"a", true, true, ""},
		{".", true, true, ""},
		{"a/nada", false, false, ""},
		{"link/x", false, false, "é um link"},
		{"a/fim", false, false, "é um link"},
		{"a", false, false, "não é um arquivo comum"},
		{"a/b", true, false, "não é uma pasta"},
	} {
		ok, err := Walk(f, "/p", c.rel, c.folder)
		var why Refusal
		if ok != c.ok || errors.As(err, &why) != (c.says != "") || !strings.Contains(string(why), c.says) {
			t.Errorf("%s: %v, %v", c.rel, ok, err)
		}
	}
}

func TestOutsideProjects(t *testing.T) {
	f := disk(t, "/h/p/.devstack/x")
	if err := OutsideProjects(f, "/h", "p/sub/a.json"); err == nil {
		t.Error("aceitou o destino dentro de um projeto")
	}
	if err := OutsideProjects(f, "/h", "q/a.json"); err != nil {
		t.Error(err)
	}
}

// A pergunta é feita na pasta que existe, e só o 0 é "ignorado".
func TestExposed(t *testing.T) {
	for _, c := range []struct {
		git  bool
		code int
		deny bool
		says string
	}{{true, 0, false, ""}, {true, 1, true, ".gitignore"}, {true, 128, true, "código 128"}, {false, 128, false, "fora do git"}} {
		f := disk(t, "/p/a/b")
		if c.git {
			f = disk(t, "/p/a/b", "/p/.git/x")
		}
		var call host.Call
		run := func(_ context.Context, got host.Call) (host.Result, error) {
			call = got
			return host.Result{Code: c.code}, nil
		}
		why, deny, err := Exposed(t.Context(), f, run, "/p", "a/nova/.env")
		if err != nil || deny != c.deny || (why == "") != (c.says == "") || !strings.Contains(why, c.says) {
			t.Errorf("%+v: %q, %v, %v", c, why, deny, err)
		}
		if call.Dir != "/p/a" || call.Argv[len(call.Argv)-1] != "./nova/.env" {
			t.Errorf("perguntou %+v", call)
		}
	}
}

// Só sai o temporário do devstack, e nada atrás de um link.
func TestSweepEPurge(t *testing.T) {
	f := disk(t, "/p/.devstack-7", "/p/.devstack-meu", "/p/r/d/a", "/fora/x")
	if err := f.WriteFile("/p/.devstack-8", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f.Symlink("/fora", "/p/r/d/link")
	if err := errors.Join(Sweep(f, "/p", "."), Purge(f, "/p/r"), Purge(f, "/p/r")); err != nil {
		t.Fatal(err)
	}
	var names []string
	entries, _ := f.ReadDir("/p")
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if _, err := f.Lstat("/fora/x"); err != nil || !slices.Equal(names, []string{".devstack-8", ".devstack-meu"}) {
		t.Errorf("sobrou %q, %v", names, err)
	}
}
