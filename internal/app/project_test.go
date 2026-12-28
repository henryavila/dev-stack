package app_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	dir       = "/p"
	stateRoot = "/state/devstack"
	mainFile  = ".devstack/devstack.toml"
	itemFile  = "validate:" + mainFile
	valid     = "schema = 1\n[project]\nid = \"fixture-a\"\n"
)

type world struct {
	t    *testing.T
	disk *testkit.FS
	lock *testkit.Lock
}

func newWorld(t *testing.T, files map[string]string) world {
	t.Helper()
	w := world{t: t, disk: testkit.NewFS(), lock: testkit.NewLock()}
	w.put(dir, files)
	return w
}

func (w world) put(at string, files map[string]string) {
	w.t.Helper()
	if err := w.disk.MkdirAll(at+"/.devstack", 0o755); err != nil {
		w.t.Fatal(err)
	}
	for name, data := range files {
		if err := w.disk.WriteFile(at+"/"+name, []byte(data), 0o644); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w world) store(fsys host.FS) *state.Store {
	return state.New(stateRoot, fsys, w.lock, testkit.NewClock(time.Unix(1, 0)))
}

func (w world) deps(steps ...testkit.Step) app.ReadDeps {
	return app.ReadDeps{
		FS:    w.disk.ReadOnly(),
		Git:   testkit.NewExec(steps).Read(app.GitObservations()),
		Store: w.store(w.disk),
	}
}

// git é a resposta do rev-parse na pasta at.
func git(at string, code int, stdout, stderr string) testkit.Step {
	return testkit.Step{
		Call:   host.Call{Argv: []string{"git", "rev-parse", "--path-format=absolute", "--git-common-dir"}, Dir: at},
		Result: host.Result{Code: code, Stdout: []byte(stdout), Stderr: []byte(stderr)},
	}
}

func noGit(at string) testkit.Step {
	return git(at, 128, "", "fatal: not a git repository (or any of the parent directories): .git\n")
}

func items(run func(emit func(domain.Event))) []domain.Item {
	var out []domain.Item
	run(func(e domain.Event) { out = append(out, e.Item) })
	return out
}

func validate(d app.ReadDeps, at string) []domain.Item {
	return items(func(emit func(domain.Event)) { app.Validate(context.Background(), d, at, emit) })
}

func add(d app.ReadDeps, at string) []domain.Item {
	return items(func(emit func(domain.Event)) { app.ProjectAdd(context.Background(), d, at, emit) })
}

func list(d app.ReadDeps) []domain.Item {
	return items(func(emit func(domain.Event)) { app.ProjectList(d, emit) })
}

type wanted struct {
	id     string
	state  domain.ItemState
	detail []string // trechos do detalhe
}

func check(t *testing.T, got []domain.Item, want ...wanted) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("itens = %+v, quer %d", got, len(want))
	}
	for i, w := range want {
		if got[i].ID != w.id || got[i].State != w.state {
			t.Errorf("item %d = %+v, quer %s em %s", i, got[i], w.id, w.state)
		}
		for _, part := range w.detail {
			if !strings.Contains(got[i].Detail, part) {
				t.Errorf("item %d: detalhe %q sem %q", i, got[i].Detail, part)
			}
		}
	}
}

func TestValidate(t *testing.T) {
	ok := wanted{itemFile, domain.ItemOK, nil}
	ranged := valid + "devstack = \">=1 <2\"\n"
	cases := []struct {
		name    string
		files   map[string]string
		version string
		at      string
		want    []wanted
	}{
		{"valido", map[string]string{mainFile: valid}, "", dir, []wanted{ok}},
		{"sem_toml", nil, "", dir, []wanted{{itemFile, domain.ItemFail, []string{"não existe"}}}},
		{"invalido", map[string]string{mainFile: valid + "nada = 1\n"}, "", dir,
			[]wanted{{itemFile, domain.ItemFail, []string{"linha 4", "chave project.nada"}}}},
		{"dois_problemas", map[string]string{mainFile: valid + "nada = 1\noutra = 2\n"}, "", dir,
			[]wanted{{itemFile, domain.ItemFail, []string{"linha 4"}}, {itemFile, domain.ItemFail, []string{"linha 5"}}}},
		{"aviso_de_fonte", map[string]string{
			mainFile: valid + "[runtimes]\nnode = \"22\"\n", ".nvmrc": "20\n",
		}, "", dir, []wanted{{"validate:.nvmrc", domain.ItemWarn, []string{"20"}}, ok}},
		{"pasta_ausente", nil, "", "/nada", []wanted{{itemFile, domain.ItemUnverified, []string{"/nada"}}}},
		{"pasta_e_arquivo", map[string]string{mainFile: valid}, "", dir + "/" + mainFile,
			[]wanted{{itemFile, domain.ItemUnverified, []string{"não é uma pasta"}}}},
		{"versao_na_faixa", map[string]string{mainFile: ranged}, "v1.4.0", dir, []wanted{ok}},
		{"versao_fora", map[string]string{mainFile: ranged}, "v2.0.0", dir,
			[]wanted{{itemFile, domain.ItemFail, []string{"chave project.devstack", "v2.0.0", ">=1 <2"}}}},
		{"versao_vazia", map[string]string{mainFile: ranged}, "", dir,
			[]wanted{{itemFile, domain.ItemWarn, []string{"project.devstack"}}, ok}},
		{"versao_devel", map[string]string{mainFile: ranged}, "(devel)", dir,
			[]wanted{{itemFile, domain.ItemWarn, []string{"(devel)"}}, ok}},
		{"pseudo_versao", map[string]string{mainFile: ranged}, "v0.0.0-20260101000000-abcdefabcdef+dirty", dir,
			[]wanted{{itemFile, domain.ItemWarn, []string{"release"}}, ok}},
		{"sem_faixa_sem_aviso", map[string]string{mainFile: valid}, "(devel)", dir, []wanted{ok}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, c.files)
			d := w.deps()
			d.Version = c.version
			got := validate(d, c.at)
			check(t, got, c.want...)
			if last := got[len(got)-1]; last.State == domain.ItemOK && last.Data["project"] != "fixture-a" {
				t.Errorf("Data = %v, quer project fixture-a", last.Data)
			}
			if _, err := w.disk.Stat("/state"); err == nil {
				t.Error("validate criou a pasta do estado")
			}
		})
	}
}

// O que não é arquivo comum não é lido: um FIFO travaria a leitura.
func TestValidateNaoLeOQueNaoEArquivo(t *testing.T) {
	w := newWorld(t, nil)
	if err := w.disk.MkdirAll(dir+"/"+mainFile, 0o755); err != nil {
		t.Fatal(err)
	}
	check(t, validate(w.deps(), dir), wanted{itemFile, domain.ItemUnverified, []string{"arquivo comum"}})
}

func TestProjectAdd(t *testing.T) {
	added := wanted{"project/fixture-a", domain.ItemOK, nil}
	cases := []struct {
		name   string
		step   testkit.Step
		common string
		want   wanted
	}{
		{"no_git", git(dir, 0, "/repo com espaço /.git\n", ""), "/repo com espaço /.git", added},
		{"fora_do_git", noGit(dir), "", added},
		{"git_recusa", git(dir, 128, "", "fatal: detected dubious ownership\n"), "",
			wanted{"project/fixture-a", domain.ItemUnverified, []string{"dubious ownership"}}},
		{"git_antigo", git(dir, 0, "--path-format=absolute\n.git\n", ""), "",
			wanted{"project/fixture-a", domain.ItemUnverified, []string{"git"}}},
		{"git_nao_roda", testkit.Step{Call: noGit(dir).Call, Err: errors.New("sem git")}, "",
			wanted{"project/fixture-a", domain.ItemUnverified, []string{"sem git"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, map[string]string{mainFile: valid})
			got := add(w.deps(c.step), dir)
			check(t, got, c.want)
			projects, err := w.store(w.disk).Projects()
			if err != nil {
				t.Fatal(err)
			}
			if c.want.state != domain.ItemOK {
				if len(projects) != 0 {
					t.Errorf("registrou %+v", projects)
				}
				return
			}
			want := state.Project{ID: "fixture-a", Dir: dir, CommonDir: c.common}
			if len(projects) != 1 || projects[0] != want {
				t.Errorf("registro = %+v, quer %+v", projects, want)
			}
			data := map[string]string{"id": "fixture-a", "dir": dir, "common_dir": c.common}
			if !maps.Equal(got[0].Data, data) {
				t.Errorf("Data = %v, quer %v", got[0].Data, data)
			}
		})
	}
}

func TestProjectAddInvalidoNaoRegistra(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid + "nada = 1\n"})
	check(t, add(w.deps(), dir), wanted{itemFile, domain.ItemFail, []string{"linha 4"}})
	if _, err := w.disk.Stat(stateRoot); err == nil {
		t.Error("projeto inválido criou o estado")
	}
}

func TestProjectAddRecusas(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	check(t, add(w.deps(noGit(dir)), dir), wanted{"project/fixture-a", domain.ItemOK, nil})
	check(t, add(w.deps(noGit(dir)), dir), wanted{"project/fixture-a", domain.ItemOK, nil})

	w.put("/outra", map[string]string{mainFile: valid})
	check(t, add(w.deps(noGit("/outra")), "/outra"),
		wanted{"project/fixture-a", domain.ItemFail, []string{"já registrado", dir}})

	lease, err := w.lock.TryAcquire(context.Background(), domain.CommandInstall)
	if err != nil {
		t.Fatal(err)
	}
	check(t, add(w.deps(noGit(dir)), dir), wanted{"project/fixture-a", domain.ItemFail, []string{"install"}})
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	if got := list(w.deps()); len(got) != 1 {
		t.Errorf("list = %+v, quer um projeto", got)
	}
}

// failFS falha a escrita no estado.
type failFS struct{ *testkit.FS }

func (failFS) WriteFile(string, []byte, fs.FileMode) error { return errors.New("disco cheio") }

func TestProjectAddEstadoQueFalha(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	d := w.deps(noGit(dir))
	d.Store = w.store(failFS{w.disk})
	check(t, add(d, dir), wanted{"project/fixture-a", domain.ItemUnverified, []string{"disco cheio"}})
}

func TestProjectList(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	check(t, list(w.deps()), wanted{"project list", domain.ItemSkip, []string{"nenhum projeto"}})
	if _, err := w.disk.Stat("/state"); err == nil {
		t.Error("list criou a pasta do estado")
	}
	add(w.deps(noGit(dir)), dir)
	got := list(w.deps())
	check(t, got, wanted{"project/fixture-a", domain.ItemOK, nil})
	data := map[string]string{"id": "fixture-a", "dir": dir, "common_dir": ""}
	if !maps.Equal(got[0].Data, data) || got[0].Label != "fixture-a em /p" {
		t.Errorf("item = %+v", got[0])
	}
	if err := w.disk.WriteFile(stateRoot+"/projects.json", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(t, list(w.deps()), wanted{"project list", domain.ItemUnverified, []string{"projects.json"}})
}

// O item diz o que ficou no registro: repetir a pasta não troca o CommonDir.
func TestProjectAddRespondeComORegistro(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	add(w.deps(noGit(dir)), dir)
	got := add(w.deps(git(dir, 0, "/p/.git\n", "")), dir)
	check(t, got, wanted{"project/fixture-a", domain.ItemOK, nil})
	projects, err := w.store(w.disk).Projects()
	if err != nil || len(projects) != 1 {
		t.Fatal(projects, err)
	}
	if got[0].Data["common_dir"] != projects[0].CommonDir {
		t.Errorf("common_dir do item = %q, o registro tem %q", got[0].Data["common_dir"], projects[0].CommonDir)
	}
}

// gitDirFS falha ao olhar qualquer .git.
type gitDirFS struct{ host.ReadFS }

func (f gitDirFS) Stat(path string) (fs.FileInfo, error) {
	if strings.HasSuffix(path, "/.git") {
		return nil, fs.ErrPermission
	}
	return f.ReadFS.Stat(path)
}

// Com um .git à vista, "não é repositório" é repositório ilegível ou quebrado.
func TestProjectAddGitQuebradoNaoRegistra(t *testing.T) {
	const at = "/repo/p"
	cases := []struct {
		name, gitDir string
		wrap         func(host.ReadFS) host.ReadFS
		detail       string
	}{
		{"na_pasta", at + "/.git", nil, "not a git repository"},
		{"acima", "/repo/.git", nil, "not a git repository"},
		{"na_raiz", "/.git", nil, "not a git repository"},
		{"ilegivel", "", func(f host.ReadFS) host.ReadFS { return gitDirFS{f} }, "permission denied"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, nil)
			w.put(at, map[string]string{mainFile: valid})
			if c.gitDir != "" {
				if err := w.disk.MkdirAll(c.gitDir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			d := w.deps(noGit(at))
			if c.wrap != nil {
				d.FS = c.wrap(d.FS)
			}
			check(t, add(d, at), wanted{"project/fixture-a", domain.ItemUnverified, []string{c.detail}})
			if _, err := w.disk.Stat(stateRoot); err == nil {
				t.Error("registrou")
			}
		})
	}
}

// O git para na fronteira do disco: o .git do outro lado não é deste projeto.
func TestProjectAddPontoDeMontagem(t *testing.T) {
	const at = "/repo/disco/p"
	refused := wanted{"project/fixture-a", domain.ItemUnverified, []string{"há um .git em"}}
	cases := []struct {
		name, gitDir, mount string
		want                wanted
	}{
		{"alem_da_fronteira", "/repo/.git", "/repo", wanted{"project/fixture-a", domain.ItemOK, nil}},
		{"na_raiz_do_disco", "/repo/disco/.git", "/repo", refused},
		{"fronteira_que_nao_esta_acima", "/repo/.git", "/outra", refused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, nil)
			w.put(at, map[string]string{mainFile: valid})
			if err := w.disk.MkdirAll(c.gitDir, 0o755); err != nil {
				t.Fatal(err)
			}
			step := git(at, 128, "", "fatal: not a git repository (or any parent up to mount point "+c.mount+")\n"+
				"Stopping at filesystem boundary (GIT_DISCOVERY_ACROSS_FILESYSTEM not set).\n")
			check(t, add(w.deps(step), at), c.want)
		})
	}
}

// stuckLock toma a trava e falha ao soltar.
type stuckLock struct{}

func (stuckLock) TryAcquire(context.Context, domain.Command) (host.Lease, error) {
	return stuckLock{}, nil
}

func (stuckLock) Release() error { return errors.New("a trava não soltou") }

func TestProjectAddErroAoSoltarATrava(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	d := w.deps(noGit(dir))
	d.Store = state.New(stateRoot, w.disk, stuckLock{}, testkit.NewClock(time.Unix(1, 0)))
	check(t, add(d, dir), wanted{"project/fixture-a", domain.ItemUnverified, []string{"não soltou"}})
}

// Um caminho que não foi resolvido pelo cmd não serve: o Join o mudaria pelo texto.
func TestValidateCaminhoNaoResolvido(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: valid})
	for _, at := range []string{dir + "/.devstack/..", "."} {
		check(t, validate(w.deps(), at), wanted{itemFile, domain.ItemUnverified, []string{at}})
	}
}
