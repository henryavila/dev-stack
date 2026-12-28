package state_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/state"
)

// TestAddProjectWorktreeReligada: um registro vivo com outra pasta git comum
// só deixa de barrar quando o .git da pasta dele aponta hoje para o
// repositório que se registra, e aí recebe a pasta git nova.
func TestAddProjectWorktreeReligada(t *testing.T) {
	had := repo("/a/wt", "/a/old")
	moved := repo("/a/new", "/a/new")
	linked := []state.Project{repo("/a/wt", "/a/new"), moved}
	const file = "/a/wt/.git"
	cases := []struct {
		name string
		git  string // conteúdo de file; "" não o cria
		odd  oddFS
		add  state.Project
		want []state.Project // nil é a recusa
	}{
		{name: "aponta", git: "gitdir: /a/new/.git/worktrees/wt\n", add: moved, want: linked},
		{name: "relativo", git: "gitdir: ../new/.git/worktrees/wt\n", add: moved, want: linked},
		{name: "sem_quebra_no_fim", git: "gitdir: /a/new/.git/worktrees/wt", add: moved, want: linked},
		{name: "ausente", add: moved},
		{name: "ilegivel", git: "gitdir: /a/new/.git/worktrees/wt\n",
			odd: oddFS{unreadable: file}, add: moved},
		// Ler um FIFO travaria a trava junto.
		{name: "fifo", git: "gitdir: /a/new/.git/worktrees/wt\n", odd: oddFS{pipe: file}, add: moved},
		{name: "outro_repositorio", git: "gitdir: /a/old/.git/worktrees/wt\n", add: moved},
		{name: "vizinho_de_nome", git: "gitdir: /a/new/.git/worktrees2/wt\n", add: moved},
		{name: "fora_de_worktrees", git: "gitdir: /a/new/.git\n", add: moved},
		{name: "sai_com_dois_pontos", git: "gitdir: /a/new/.git/worktrees/../../x\n", add: moved},
		{name: "sem_o_prefixo", git: "/a/new/.git/worktrees/wt\n", add: moved},
		{name: "duas_linhas", git: "gitdir: /a/new/.git/worktrees/wt\nx\n", add: moved},
		{name: "pasta_sem_git", git: "gitdir: worktrees/wt\n", add: state.Project{ID: "app", Dir: "/a/new"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.seed(t, []state.Project{had}, "/a/wt", "/a/new")
			if c.git != "" {
				must(t, e.disk.WriteFile(file, []byte(c.git), 0o644))
			}
			c.odd.FS = e.disk
			s, err := e.storeOn(c.odd).Lock(context.Background(), domain.CommandProjectAdd)
			must(t, err)
			want, wantErr := c.want, error(nil)
			if want == nil {
				want, wantErr = []state.Project{had}, state.ErrProjectID
			}
			if err := s.AddProject(c.add); !errors.Is(err, wantErr) {
				t.Fatalf("AddProject = %v, quero %v", err, wantErr)
			}
			got, err := e.store().Projects()
			must(t, err)
			if !slices.Equal(got, want) {
				t.Errorf("Projects = %v, quero %v", got, want)
			}
		})
	}
}

// Pasta no lugar do arquivo é o repositório principal de um clone, mesmo que
// tenha dentro um nome que pareça o caminho.
func TestAddProjectGitPasta(t *testing.T) {
	had := repo("/a/wt", "/a/old")
	e := newEnv()
	e.seed(t, []state.Project{had}, "/a/wt", "/a/new")
	e.mkdir(t, "/a/wt/.git")
	s := e.open(t)
	if err := s.AddProject(repo("/a/new", "/a/new")); !errors.Is(err, state.ErrProjectID) {
		t.Errorf("AddProject = %v, quero a recusa", err)
	}
}

// Uma recusa não grava a worktree que já teria sido religada.
func TestAddProjectRecusaNaoReliga(t *testing.T) {
	had := []state.Project{repo("/a/wt", "/a/old"), repo("/a/wt2", "/a/old")}
	e := newEnv()
	e.seed(t, had, "/a/wt", "/a/wt2", "/a/new")
	must(t, e.disk.WriteFile("/a/wt/.git", []byte("gitdir: /a/new/.git/worktrees/wt\n"), 0o644))
	s := e.open(t)
	before := e.files(t)["projects.json"]
	if err := s.AddProject(repo("/a/new", "/a/new")); !errors.Is(err, state.ErrProjectID) {
		t.Errorf("AddProject = %v, quero a recusa", err)
	}
	if after := e.files(t)["projects.json"]; after != before {
		t.Errorf("projects.json = %s, quero %s", after, before)
	}
}
