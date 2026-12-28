package linux

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	rootDest   = "/etc/devstack/sites/a.test.key"
	rootNew    = "/etc/devstack/.novo"
	rootStaged = rootNew + "/root_etc_devstack_sites_a.test.key"
	rootTmp    = testData + "/tmp/root_etc_devstack_sites_a.test.key"
	rootBody   = "chave-sentinela"
	// sha256 de rootBody
	rootSum = "6d26dee4843bbf089a00d9b75c60480a6f08c5a9f03bd64564da97393ff1429a"

	checkCmd   = "stat -c %F:%a:%u -- " + rootNew
	stageCmd   = "install -m 0640 -o root -g root -- " + rootTmp + " " + rootStaged
	sumCmd     = "sha256sum -- " + rootStaged
	moveCmd    = "mv -fT -- " + rootStaged + " " + rootDest
	unstageCmd = "rm -f -- " + rootStaged
	private    = "directory:700:0\n"
)

func write(p *platform, ctx context.Context) error {
	return p.writeRoot(ctx, rootDest, []byte(rootBody), 0o640)
}

// withDirs põe no fake as pastas do sistema que já existem.
func withDirs(t *testing.T, files *testkit.FS, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		checkErr(t, files.MkdirAll(d, 0o755))
	}
}

func mkdirCmd(mode, dir string) testkit.Step {
	return rooted("install -d -m "+mode+" -o root -g root -- "+dir, 0, "")
}

// checkNoTemp confere que nada sobrou na pasta temporária.
func checkNoTemp(t *testing.T, files *testkit.FS) {
	t.Helper()
	left, err := files.ReadDir(testData + "/tmp")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("sobrou %v", left)
	}
}

func TestWriteRoot(t *testing.T) {
	p, s, files := newTest(t, rooted(checkCmd, 0, private), rooted(stageCmd, 0, ""),
		rooted(sumCmd, 0, rootSum+"  "+rootStaged+"\n"), rooted(moveCmd, 0, ""))
	withDirs(t, files, rootNew, "/etc/devstack/sites")
	s.see = func(c host.Call) {
		if !slices.Contains(c.Argv, "install") {
			return
		}
		data, err := files.ReadFile(rootTmp)
		info, statErr := files.Stat(rootTmp)
		dir, dirErr := files.Stat(testData + "/tmp")
		if err := errors.Join(err, statErr, dirErr); err != nil {
			t.Fatal(err)
		}
		if string(data) != rootBody || info.Mode() != 0o600 || dir.Mode().Perm() != 0o700 {
			t.Errorf("temporário = %q, %v, na pasta %v", data, info.Mode(), dir.Mode())
		}
	}
	checkErr(t, write(p, context.Background()))
	checkNoTemp(t, files)
	// A sobra de um processo morto não atrapalha.
	checkErr(t, files.WriteFile(rootTmp, []byte("sobra"), 0o600))
	p.exec = testkit.NewExec([]testkit.Step{rooted(checkCmd, 0, private), rooted(stageCmd, 0, ""),
		rooted(sumCmd, 0, rootSum), rooted(moveCmd, 0, "")})
	checkErr(t, write(p, context.Background()))
	checkNoTemp(t, files)
	for _, c := range s.calls {
		if strings.Contains(strings.Join(c.Argv, " "), rootBody) || c.Stdin != nil || c.Limit != fileLimit {
			t.Errorf("chamada = %+v", c)
		}
	}
}

// TestWriteRootFalha: em toda falha o temporário some, a cópia de root também,
// e o destino não é tocado (o mv não roda, ou é ele que falha).
func TestWriteRootFalha(t *testing.T) {
	good := []testkit.Step{rooted(checkCmd, 0, private), rooted(stageCmd, 0, ""), rooted(sumCmd, 0, rootSum+"  x\n"), rooted(moveCmd, 0, "")}
	unstage := rooted(unstageCmd, 0, "")
	upTo := func(n int, last ...testkit.Step) []testkit.Step { return append(slices.Clone(good[:n]), last...) }
	cases := []struct {
		name  string
		steps []testkit.Step
		is    error
		err   []string
	}{
		{"install", upTo(1, rooted(stageCmd, 1, ""), unstage), nil, []string{rootDest, "código 1"}},
		{"sem_sudo", upTo(1, failing(good[1], host.ErrNoRoot, "")), host.ErrNoRoot, []string{"sudo -v"}},
		{"limite", upTo(1, failing(good[1], host.ErrLimit, ""), unstage), host.ErrLimit, []string{rootDest}},
		{"trocado", upTo(2, rooted(sumCmd, 0, strings.Repeat("0", 64)+"  x\n"), unstage), nil, []string{"mudou antes"}},
		{"soma_vazia", upTo(2, rooted(sumCmd, 0, ""), unstage), nil, []string{"mudou antes"}},
		{"soma", upTo(2, rooted(sumCmd, 1, ""), unstage), nil, []string{"código 1"}},
		{"mv", upTo(3, rooted(moveCmd, 1, ""), unstage), nil, []string{"código 1"}},
		{"limpeza", upTo(3, rooted(moveCmd, 1, ""), rooted(unstageCmd, 4, "")), nil, []string{"código 1", "apagar " + rootStaged, "código 4"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, s, files := newTest(t, c.steps...)
			withDirs(t, files, rootNew, "/etc/devstack/sites")
			err := write(p, context.Background())
			checkErr(t, err, c.err...)
			if c.is != nil && !errors.Is(err, c.is) {
				t.Errorf("erro = %v, quer que seja %v", err, c.is)
			}
			if strings.Contains(err.Error(), rootBody) {
				t.Errorf("o erro traz o conteúdo: %v", err)
			}
			checkNoTemp(t, files)
			if len(s.calls) != len(c.steps) {
				t.Errorf("rodou %+v, quer só %d comandos", s.calls, len(c.steps))
			}
		})
	}
}

// TestWriteRootCancelado cancela com o install rodando: as duas limpezas
// acontecem mesmo assim.
func TestWriteRootCancelado(t *testing.T) {
	p, s, files := newTest(t, rooted(checkCmd, 0, private), rooted(stageCmd, 0, ""), rooted(unstageCmd, 0, ""))
	withDirs(t, files, rootNew, "/etc/devstack/sites")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.see = func(c host.Call) {
		if slices.Contains(c.Argv, "sha256sum") {
			cancel()
		}
	}
	if err := write(p, ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("erro = %v, quer context.Canceled", err)
	}
	checkNoTemp(t, files)
}

// brokenFS falha ao gravar, depois de deixar um pedaço, ou ao apagar.
type brokenFS struct {
	*testkit.FS
	write, remove error
}

func (f brokenFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return errors.Join(f.FS.WriteFile(name, data[:1], perm), f.write)
}

func (f brokenFS) Remove(name string) error { return errors.Join(f.FS.Remove(name), f.remove) }

func TestWriteRootDisco(t *testing.T) {
	full := errors.New("disco cheio")
	p, _, files := newTest(t, rooted(checkCmd, 0, private))
	withDirs(t, files, rootNew, "/etc/devstack/sites")
	p.fs = brokenFS{FS: files, write: full}
	if err := write(p, context.Background()); !errors.Is(err, full) {
		t.Errorf("erro = %v", err)
	}
	checkNoTemp(t, files)

	p, _, files = newTest(t, rooted(checkCmd, 0, private), failing(rooted(stageCmd, 0, ""), host.ErrNoRoot, ""))
	withDirs(t, files, rootNew, "/etc/devstack/sites")
	p.fs = brokenFS{FS: files, remove: full}
	if err := write(p, context.Background()); !errors.Is(err, full) || !errors.Is(err, host.ErrNoRoot) {
		t.Errorf("erro = %v, quer o do comando e o da limpeza", err)
	}
}

func TestWriteRootRecusa(t *testing.T) {
	p, _, _ := newTest(t)
	for _, dest := range []string{"", "etc/x", "/", "/etc/../x", "/etc/x/", "/etc//x"} {
		checkErr(t, p.writeRoot(context.Background(), dest, nil, 0o644), "destino inválido")
	}
	checkErr(t, p.writeRoot(context.Background(), rootDest, nil, 0o644|fs.ModeSetuid), "modo inválido")
}

// TestWriteRootPastas: só a pasta que falta é criada, um nível por vez e com o
// modo dito; a que existe não é tocada.
func TestWriteRootPastas(t *testing.T) {
	last := []testkit.Step{rooted(checkCmd, 0, private), rooted(stageCmd, 0, ""), rooted(sumCmd, 0, rootSum), rooted(moveCmd, 0, "")}
	parent, private, sites := mkdirCmd("0755", "/etc/devstack"), mkdirCmd("0700", rootNew), mkdirCmd("0755", "/etc/devstack/sites")
	cases := []struct {
		name  string
		dirs  []string
		steps []testkit.Step
	}{
		{"nenhuma", []string{"/etc"}, []testkit.Step{parent, private, last[0], parent, sites, last[1], last[2], last[3]}},
		{"sem_a_de_root", []string{"/etc/devstack/sites"}, append([]testkit.Step{private}, last...)},
		{"sem_a_do_destino", []string{rootNew}, append([]testkit.Step{last[0], sites}, last[1:]...)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, files := newTest(t, c.steps...)
			withDirs(t, files, c.dirs...)
			checkErr(t, write(p, context.Background()))
		})
	}
}

// TestWriteRootPastaErrada: sem uma pasta só de root, a chave não sai da pasta
// da pessoa.
func TestWriteRootPastaErrada(t *testing.T) {
	for name, said := range map[string]string{
		"link": "symbolic link:777:0\n", "aberta": "directory:755:0\n", "de_outro": "directory:700:1000\n",
		"arquivo": "regular file:700:0\n", "calada": "",
	} {
		t.Run(name, func(t *testing.T) {
			p, _, files := newTest(t, rooted(checkCmd, 0, said))
			withDirs(t, files, rootNew, "/etc/devstack/sites")
			checkErr(t, write(p, context.Background()), rootNew, "0700")
			checkNoTemp(t, files)
		})
	}
	t.Run("sem_ver", func(t *testing.T) {
		p, _, files := newTest(t, rooted(checkCmd, 1, ""))
		withDirs(t, files, rootNew, "/etc/devstack/sites")
		checkErr(t, write(p, context.Background()), "código 1")
	})
	t.Run("destino_em_arquivo", func(t *testing.T) {
		p, _, files := newTest(t, rooted(checkCmd, 0, private))
		withDirs(t, files, rootNew)
		checkErr(t, files.WriteFile("/etc/devstack/sites", nil, 0o644))
		checkErr(t, write(p, context.Background()), "/etc/devstack/sites não é uma pasta")
	})
}
