package state_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
)

// oddFS faz o Stat de fail devolver o erro dado, e mostra em listed, pela
// pasta de cima, um nome que o Stat não acha: é o link pendente.
type oddFS struct {
	host.FS
	unreadable string // o ReadFile dele falha, depois de ler
	pipe       string // o Stat dele diz que é um FIFO
	fail       map[string]error
	listed     map[string]string // pasta -> nome a mais
}

func (f oddFS) Stat(name string) (fs.FileInfo, error) {
	if err := f.fail[name]; err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	info, err := f.FS.Stat(name)
	if err == nil && name == f.pipe {
		info = pipeInfo{info}
	}
	return info, err
}

func (f oddFS) ReadFile(name string) ([]byte, error) {
	data, err := f.FS.ReadFile(name)
	if name == f.unreadable {
		err = &fs.PathError{Op: "read", Path: name, Err: syscall.EIO}
	}
	return data, err
}

type pipeInfo struct{ fs.FileInfo }

func (pipeInfo) Mode() fs.FileMode { return fs.ModeNamedPipe }

type entryName struct {
	fs.DirEntry
	name string
}

func (e entryName) Name() string { return e.name }

func (f oddFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := f.fail["ls "+name]; err != nil {
		return nil, err
	}
	out, err := f.FS.ReadDir(name)
	if extra, ok := f.listed[name]; ok {
		out = append(out, entryName{name: extra})
	}
	return out, err
}

func (e env) mkdir(t *testing.T, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		must(t, e.disk.MkdirAll(dir, 0o755))
	}
}

// repo é o projeto "app" na pasta dir, do repositório de main.
func repo(dir, main string) state.Project {
	return state.Project{ID: "app", Dir: dir, CommonDir: main + "/.git"}
}

// seed registra os projetos com todas as pastas presentes, como foi um dia, e
// deixa no disco só as de present. As que estão sob /b somem com a de cima.
func (e env) seed(t *testing.T, had []state.Project, present ...string) {
	t.Helper()
	for _, p := range had {
		e.mkdir(t, p.Dir)
	}
	s := e.open(t)
	for _, p := range had {
		must(t, s.AddProject(p))
	}
	must(t, s.Close())
	for _, p := range had {
		if !slices.Contains(present, p.Dir) {
			must(t, e.disk.Remove(p.Dir))
			for at := path.Dir(p.Dir); strings.HasPrefix(at, "/b"); at = path.Dir(at) {
				must(t, e.disk.Remove(at))
			}
		}
	}
	e.mkdir(t, present...)
}

type goneCase struct {
	name    string
	had     []state.Project
	present []string
	git     string // conteúdo do .git de /a/wt; "" não o cria
	odd     oddFS
	add     state.Project
	err     error
	want    []state.Project
}

// loneCases: um registro só do id, e o que o Stat diz da pasta dele.
func loneCases() []goneCase {
	old, moved := repo("/a/old", "/a/old"), repo("/a/new", "/a/new")
	plain := state.Project{ID: "app", Dir: "/a/old"}
	other := state.Project{ID: "x", Dir: "/a/x"}
	denied := map[string]error{"/a/old": fs.ErrPermission}
	return []goneCase{
		{name: "sumiu", had: []state.Project{old, other}, present: []string{"/a/new", "/a/x"}, add: moved,
			want: []state.Project{moved, other}},
		{name: "sumiu_sem_git", had: []state.Project{plain}, present: []string{"/a/new"},
			add: state.Project{ID: "app", Dir: "/a/new"}, want: []state.Project{{ID: "app", Dir: "/a/new"}}},
		{name: "sumiu_a_pasta_de_cima", had: []state.Project{repo("/b/c/app", "/b/c/app")},
			present: []string{"/a/new"}, add: moved, want: []state.Project{moved}},
		{name: "sem_permissao", had: []state.Project{old}, present: []string{"/a/new"},
			odd: oddFS{fail: denied}, add: moved, err: state.ErrProjectID, want: []state.Project{old}},
		{name: "outro_erro", had: []state.Project{old}, present: []string{"/a/new"},
			odd: oddFS{fail: map[string]error{"/a/old": syscall.EIO}}, add: moved,
			err: state.ErrProjectID, want: []state.Project{old}},
		{name: "link_pendente", had: []state.Project{old}, present: []string{"/a/new"},
			odd: oddFS{listed: map[string]string{"/a": "old"}}, add: moved,
			err: state.ErrProjectID, want: []state.Project{old}},
		{name: "link_pendente_acima", had: []state.Project{repo("/b/c/app", "/b/c/app")},
			present: []string{"/a/new"}, odd: oddFS{listed: map[string]string{"/": "b"}}, add: moved,
			err: state.ErrProjectID, want: []state.Project{repo("/b/c/app", "/b/c/app")}},
		{name: "pasta_de_cima_ilegivel", had: []state.Project{old}, present: []string{"/a/new"},
			odd: oddFS{fail: map[string]error{"ls /a": fs.ErrPermission}}, add: moved,
			err: state.ErrProjectID, want: []state.Project{old}},
	}
}

// worktreeCases: clone diferente e duas worktrees, com nenhuma, uma ou as duas
// ausentes.
func worktreeCases() []goneCase {
	old, moved := repo("/a/old", "/a/old"), repo("/a/new", "/a/new")
	other := state.Project{ID: "x", Dir: "/a/x"}
	main, wt := repo("/a/main", "/a/main"), repo("/a/wt", "/a/main")
	wt2, clone := repo("/a/wt2", "/a/main"), repo("/a/clone", "/a/clone")
	return []goneCase{
		{name: "clone_diferente", had: []state.Project{old}, present: []string{"/a/old", "/a/new"}, add: moved,
			err: state.ErrProjectID, want: []state.Project{old}},
		{name: "clone_com_uma_worktree_ausente", had: []state.Project{main, wt}, present: []string{"/a/main", "/a/clone"},
			add: clone, err: state.ErrProjectID, want: []state.Project{main, wt}},
		{name: "clone_com_as_duas_ausentes", had: []state.Project{main, wt}, present: []string{"/a/clone"},
			add: clone, want: []state.Project{clone}},
		{name: "mudou_com_as_duas_ausentes", had: []state.Project{main, other, wt}, present: []string{"/a/new", "/a/x"},
			add: moved, want: []state.Project{moved, other}},
		// A que sobrou continua a primeira, a que vale no install.
		{name: "worktree_nova_com_a_primeira_ausente", had: []state.Project{main, wt}, present: []string{"/a/wt", "/a/wt2"},
			add: wt2, want: []state.Project{wt, wt2}},
		{name: "religada_com_o_principal_ausente", had: []state.Project{main, wt}, present: []string{"/a/wt", "/a/new"},
			git: "gitdir: /a/new/.git/worktrees/wt\n", add: moved, want: []state.Project{repo("/a/wt", "/a/new"), moved}},
		{name: "worktree_nova_com_a_segunda_ausente", had: []state.Project{main, wt}, present: []string{"/a/main", "/a/wt2"},
			add: wt2, want: []state.Project{main, wt2}},
		{name: "repetir_nao_tira", had: []state.Project{main, wt}, present: []string{"/a/wt"},
			add: wt, want: []state.Project{main, wt}},
		{name: "id_novo_depois_da_que_saiu",
			had:     []state.Project{old, other, {ID: "y", Dir: "/a/y"}},
			present: []string{"/a/x", "/a/y"}, add: state.Project{ID: "app", Dir: "/a/x"},
			want: []state.Project{{ID: "app", Dir: "/a/x"}, {ID: "y", Dir: "/a/y"}}},
		{name: "id_novo_na_pasta_de_outro", had: []state.Project{other, old}, present: []string{"/a/x"},
			add: state.Project{ID: "app", Dir: "/a/x"}, want: []state.Project{{ID: "app", Dir: "/a/x"}}},
	}
}

// TestAddProjectPastaQueSumiu: o mesmo id noutra pasta só troca o registro do
// que não existe mais. Na dúvida, o registro fica como está e o add é recusado.
func TestAddProjectPastaQueSumiu(t *testing.T) {
	for _, c := range slices.Concat(loneCases(), worktreeCases()) {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.seed(t, c.had, c.present...)
			if c.git != "" {
				must(t, e.disk.WriteFile("/a/wt/.git", []byte(c.git), 0o644))
			}
			c.odd.FS = e.disk
			s, err := e.storeOn(c.odd).Lock(context.Background(), domain.CommandProjectAdd)
			must(t, err)
			before := e.files(t)
			if err := s.AddProject(c.add); !errors.Is(err, c.err) {
				t.Fatalf("AddProject = %v, quero %v", err, c.err)
			}
			if c.err != nil && !maps.Equal(e.files(t), before) {
				t.Errorf("a recusa mudou o estado")
			}
			got, err := e.store().Projects()
			must(t, err)
			if !slices.Equal(got, c.want) {
				t.Errorf("Projects = %v, quero %v", got, c.want)
			}
		})
	}
}

// A troca é uma escrita só: a queda deixa o registro velho ou o novo, e as
// origens do projeto continuam.
func TestAddProjectTrocaInterrompida(t *testing.T) {
	old, moved := repo("/a/old", "/a/old"), repo("/a/new", "/a/new")
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprint("chegou_ao_disco_", late), func(t *testing.T) {
			e := newEnv()
			e.seed(t, []state.Project{old}, "/a/new")
			s := e.open(t)
			must(t, s.Adopt(file("x")))
			must(t, s.Close())
			disk := &failFS{FS: e.disk, late: late, failAt: 2} // a 1ª é o MkdirAll da raiz
			s, err := e.storeOn(disk).Lock(context.Background(), domain.CommandProjectAdd)
			must(t, err)
			if err := s.AddProject(moved); !errors.Is(err, errDisk) {
				t.Fatalf("AddProject = %v, quero a falha do disco", err)
			}
			must(t, s.Close())
			want := old
			if late {
				want = moved
			}
			got, err := e.store().Projects()
			must(t, err)
			if !slices.Equal(got, []state.Project{want}) {
				t.Errorf("Projects = %v, quero %v", got, want)
			}
			wantOrigin(t, e.store(), "x", domain.OriginAdopted, true)
		})
	}
}

// TestDoneSemRoot: com host.ErrNoRoot nada rodou, e a origem é a de antes do
// Begin, também depois da retomada.
func TestDoneSemRoot(t *testing.T) {
	var none domain.Origin
	noRoot := fmt.Errorf("apt-get: %w", host.ErrNoRoot)
	for _, effect := range []domain.Effect{domain.EffectCreate, domain.EffectStart, domain.EffectRewrite} {
		for _, had := range []domain.Origin{none, domain.OriginAdopted} {
			t.Run(string(effect)+"_"+string(had), func(t *testing.T) {
				e := newEnv()
				s := e.open(t)
				if had != none {
					must(t, s.Adopt(file("x")))
				}
				origins := e.files(t)["origins.json"]
				id, err := s.Begin(act(effect, "x"))
				must(t, err)
				must(t, s.Done(id, noRoot))
				must(t, s.Close())
				must(t, e.open(t).Close())
				wantOrigin(t, e.store(), "x", had, had != none)
				if got := e.files(t)["origins.json"]; got != origins {
					t.Errorf("origins.json = %s, quero %s", got, origins)
				}
				if got := e.journal(t); len(got) != 1 || got[0].Stage != "failed" {
					t.Errorf("journal = %+v, quero uma ação failed", got)
				}
			})
		}
	}
}

// A queda antes de o Done sem root chegar ao disco deixa a ação aberta, e a
// retomada não sabe que o comando não rodou; depois de gravado, sabe.
func TestDoneSemRootInterrompido(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprint("chegou_ao_disco_", late), func(t *testing.T) {
			e := newEnv()
			disk := &failFS{FS: e.disk, late: late, failAt: 3} // MkdirAll, Begin, Done
			s, err := e.storeOn(disk).Lock(context.Background(), domain.CommandInstall)
			must(t, err)
			id, err := s.Begin(act(domain.EffectCreate, "x"))
			must(t, err)
			if err := s.Done(id, host.ErrNoRoot); !errors.Is(err, errDisk) {
				t.Fatalf("Done = %v, quero a falha do disco", err)
			}
			must(t, s.Close())
			must(t, e.open(t).Close())
			want := domain.OriginCreated
			if late {
				want = *new(domain.Origin)
			}
			wantOrigin(t, e.store(), "x", want, !late)
		})
	}
}

// A recusa da pasta não normalizada diz o arquivo, o valor e o que fazer.
func TestPastaNaoNormalizada(t *testing.T) {
	for name, c := range map[string]struct{ row, want string }{
		"dir":        {`"dir":"/a/../b","common_dir":""`, `dir "/a/../b" não está normalizado; troque por "/b"`},
		"common_dir": {`"dir":"/a","common_dir":"/a/.git/"`, `common_dir "/a/.git/" não está normalizado; troque por "/a/.git"`},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			e.put(t, "projects.json", `{"schema":1,"projects":[{"id":"app",`+c.row+`}]}`)
			_, err := e.store().Projects()
			for _, part := range []string{root + "/projects.json", c.want, "ou apague o registro"} {
				if err == nil || !strings.Contains(err.Error(), part) {
					t.Errorf("erro = %v, quero %q", err, part)
				}
			}
		})
	}
}
