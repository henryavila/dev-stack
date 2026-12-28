package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repos é o repositório m com as worktrees w1 e w2, os três registrados.
type repos struct{ s sandbox }

func newRepos(t *testing.T, relative bool) repos {
	t.Helper()
	r := repos{newSandbox(t)}
	main := r.s.project(t, "m", goodTOML)
	r.s.git(t, main, "init", "-q")
	r.s.git(t, main, "add", "-A")
	r.s.git(t, main, "commit", "-qm", "x")
	if relative {
		r.s.git(t, main, "config", "worktree.useRelativePaths", "true")
	}
	r.s.git(t, main, "worktree", "add", "-q", r.at("w1"))
	r.s.git(t, main, "worktree", "add", "-q", r.at("w2"))
	for _, name := range []string{"m", "w1", "w2"} {
		r.add(t, name)
	}
	return r
}

func (r repos) at(name string) string { return filepath.Join(r.s.root, name) }

func (r repos) move(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(r.at(from), r.at(to)); err != nil {
		t.Fatal(err)
	}
}

func (r repos) add(t *testing.T, name string) {
	t.Helper()
	if code, out, errb := r.s.run(t, "", "project", "add", r.at(name)); code != 0 {
		t.Fatalf("add %s: %d %s%s", name, code, out, errb)
	}
}

// refused confere a recusa com a dica e que o registro ficou como estava.
func (r repos) refused(t *testing.T, name, hint string) {
	t.Helper()
	before := r.rows(t)
	code, out, _ := r.s.run(t, "", "project", "add", r.at(name))
	if code != 1 || !strings.Contains(out, "já registrado") || !strings.Contains(out, hint) {
		t.Errorf("add %s: %d %q, quer a recusa com %q", name, code, out, hint)
	}
	if after := r.rows(t); !maps.Equal(after, before) {
		t.Errorf("a recusa de %s mudou o registro: %v, era %v", name, after, before)
	}
}

// rows é o registro: pasta -> pasta git comum, as duas relativas ao sandbox.
func (r repos) rows(t *testing.T) map[string]string {
	t.Helper()
	code, out, _ := r.s.run(t, "", "project", "list", "--json")
	if code != 0 {
		t.Fatalf("list: %d %s", code, out)
	}
	got := map[string]string{}
	for _, it := range envelope(t, out).Items {
		dir, _ := filepath.Rel(r.s.root, it.Data["dir"])
		common, _ := filepath.Rel(r.s.root, it.Data["common_dir"])
		got[dir] = common
	}
	return got
}

func (r repos) want(t *testing.T, want map[string]string) {
	t.Helper()
	if got := r.rows(t); !maps.Equal(got, want) {
		t.Errorf("registro = %v, quero %v", got, want)
	}
}

// Movido o principal e feito o repair, registrar de novo, em qualquer ordem,
// conserta: cada worktree viva já aponta para a pasta git nova.
func TestBinarioRepoMovido(t *testing.T) {
	moved := map[string]string{"n": "n/.git", "w1": "n/.git", "w2": "n/.git"}
	for _, relative := range []bool{false, true} {
		for _, order := range []string{"n w1 w2", "n w2 w1", "w1 n w2", "w1 w2 n", "w2 n w1", "w2 w1 n"} {
			t.Run(map[bool]string{true: "relativo "}[relative]+order, func(t *testing.T) {
				r := newRepos(t, relative)
				r.move(t, "m", "n")
				r.s.git(t, r.at("n"), "worktree", "repair")
				for _, name := range strings.Fields(order) {
					r.add(t, name)
					r.rows(t) // o estado do meio é lido
				}
				r.want(t, moved)
			})
		}
	}
}

// Sem o repair, as worktrees ainda apontam para o lugar antigo.
func TestBinarioRepoMovidoSemRepair(t *testing.T) {
	r := newRepos(t, false)
	r.move(t, "m", "n")
	r.refused(t, "n", "git worktree repair")
}

// Um clone alheio do mesmo id não entra enquanto o principal está fora, e os
// do repositório voltam a entrar.
func TestBinarioCloneAlheio(t *testing.T) {
	for _, relative := range []bool{false, true} {
		t.Run(map[bool]string{false: "movido", true: "movido relativo"}[relative], func(t *testing.T) {
			r := newRepos(t, relative)
			r.s.git(t, r.s.root, "clone", "-q", r.at("m"), r.at("c"))
			r.move(t, "m", "n")
			r.refused(t, "c", "git worktree repair")
			r.s.git(t, r.at("n"), "worktree", "repair")
			r.add(t, "w1")
			r.add(t, "n")
			r.refused(t, "c", "dica:")
			r.want(t, map[string]string{"n": "n/.git", "w1": "n/.git", "w2": "n/.git"})
		})
	}
	t.Run("disco desmontado", func(t *testing.T) {
		r := newRepos(t, false)
		r.s.git(t, r.s.root, "clone", "-q", r.at("m"), r.at("c"))
		r.move(t, "m", "fora")
		r.refused(t, "c", "git worktree repair")
		r.move(t, "fora", "m")
		r.add(t, "w1")
		r.add(t, "m")
		r.refused(t, "c", "dica:")
		r.want(t, map[string]string{"m": "m/.git", "w1": "m/.git", "w2": "m/.git"})
	})
}
