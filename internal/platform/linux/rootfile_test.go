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
	rootDest = "/etc/devstack/sites/a.test.key"
	rootNew  = "/etc/devstack/.novo"
	// o começo do sha256 de rootDest
	rootName   = "root-ec9a4eddf0601033c7fb72aa2b4c6c9b"
	rootStaged = rootNew + "/" + rootName
	rootTmp    = testData + "/tmp/" + rootName
	rootBody   = "chave-sentinela"
	// sha256 de rootBody
	rootSum = "6d26dee4843bbf089a00d9b75c60480a6f08c5a9f03bd64564da97393ff1429a"

	checkCmd   = "stat -c %F:%a:%u -- /etc/devstack " + rootNew
	stageCmd   = "install -m 0640 -o root -g root -- " + rootTmp + " " + rootStaged
	sumCmd     = "sha256sum -- " + rootStaged
	moveCmd    = "mv -fT -- " + rootStaged + " " + rootDest
	unstageCmd = "rm -f -- " + rootStaged
	parentOK   = "directory:755:0\n"
	private    = parentOK + "directory:700:0\n"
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
	blind         string // a pasta que o Stat não consegue ver
}

func (f brokenFS) Stat(name string) (fs.FileInfo, error) {
	if name == f.blind {
		return nil, fs.ErrPermission
	}
	return f.FS.Stat(name)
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
	own := strings.TrimPrefix(private, parentOK)
	for name, c := range map[string]struct{ said, want string }{
		"link":                {parentOK + "symbolic link:777:0\n", rootNew + " tem de ser"},
		"aberta":              {parentOK + "directory:755:0\n", "sudo rm -rf " + rootNew},
		"so_o_grupo_le":       {parentOK + "directory:2740:0\n", rootNew + " tem de ser"},
		"de_outro":            {parentOK + "directory:700:1000\n", rootNew + " tem de ser"},
		"arquivo":             {parentOK + "regular file:700:0\n", rootNew + " tem de ser"},
		"modo_estranho":       {parentOK + "directory:rwx:0\n", rootNew + " tem de ser"},
		"calada":              {"", "stat"},
		"so_a_mae":            {parentOK, "stat"},
		"mae_do_grupo":        {"directory:775:0\n" + own, "sudo chmod go-w /etc/devstack"},
		"mae_de_todos":        {"directory:757:0\n" + own, "/etc/devstack tem de ser"},
		"mae_de_outro":        {"directory:755:1000\n" + own, "sudo chown root:root /etc/devstack"},
		"mae_modo_estranho":   {"directory:rwx:0\n" + own, "/etc/devstack tem de ser"},
		"mae_link":            {"symbolic link:777:0\n" + own, "/etc/devstack tem de ser"},
		"mae_arquivo_fechado": {"regular file:755:0\n" + own, "/etc/devstack tem de ser"},
	} {
		t.Run(name, func(t *testing.T) {
			p, s, files := newTest(t, rooted(checkCmd, 0, c.said))
			withDirs(t, files, rootNew, "/etc/devstack/sites")
			checkErr(t, write(p, context.Background()), rootDest, c.want)
			checkNoTemp(t, files)
			if len(s.calls) != 1 {
				t.Errorf("rodou %+v, quer só o stat", s.calls)
			}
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

// TestWriteRootSetgid: a pasta criada dentro de uma com setgid herda o bit, que
// não abre nada a ninguém.
func TestWriteRootSetgid(t *testing.T) {
	p, _, files := newTest(t, rooted(checkCmd, 0, "directory:2755:0\ndirectory:2700:0\n"), rooted(stageCmd, 0, ""),
		rooted(sumCmd, 0, rootSum), rooted(moveCmd, 0, ""))
	withDirs(t, files, rootNew, "/etc/devstack/sites")
	checkErr(t, write(p, context.Background()))
}

// TestWriteRootSemVer: a pasta que não se consegue ver não é a que falta.
func TestWriteRootSemVer(t *testing.T) {
	for dir, steps := range map[string][]testkit.Step{
		rootNew: nil, "/etc/devstack": nil, "/etc/devstack/sites": {rooted(checkCmd, 0, private)},
	} {
		t.Run(dir, func(t *testing.T) {
			p, s, files := newTest(t, steps...)
			withDirs(t, files, "/etc")
			if dir == "/etc/devstack/sites" {
				withDirs(t, files, rootNew)
			}
			p.fs = brokenFS{FS: files, blind: dir}
			if err := write(p, context.Background()); !errors.Is(err, fs.ErrPermission) {
				t.Errorf("erro = %v, quer fs.ErrPermission", err)
			}
			if len(s.calls) != len(steps) {
				t.Errorf("rodou %+v", s.calls)
			}
			checkNoTemp(t, files)
		})
	}
}

// TestStageName: os destinos que o "_" no lugar da barra confundiria têm nomes
// diferentes, e o tamanho não cresce com o caminho.
func TestStageName(t *testing.T) {
	seen := map[string]string{}
	for _, dest := range []string{rootDest, "/etc/a/b", "/etc/a_b", "/etc_a/b", "/etc/" + strings.Repeat("x", 250)} {
		name := stageName(dest)
		if other, ok := seen[name]; ok || len(name) != len(rootName) || strings.Contains(name, "/") {
			t.Errorf("%q = %q, igual a %q", dest, name, other)
		}
		seen[name] = dest
	}
	if got := stageName(rootDest); got != rootName {
		t.Errorf("= %q, quer %q", got, rootName)
	}
}
