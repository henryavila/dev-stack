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
	rootStaged = "/etc/devstack/sites/.a.test.key.devstack-new"
	rootTmp    = testData + "/tmp/root_etc_devstack_sites_a.test.key"
	rootBody   = "chave-sentinela"
	// sha256 de rootBody
	rootSum = "6d26dee4843bbf089a00d9b75c60480a6f08c5a9f03bd64564da97393ff1429a"

	stageCmd  = "install -D -m 0600 -o root -g root -- " + rootTmp + " " + rootStaged
	sumCmd    = "sha256sum -- " + rootStaged
	chmodCmd  = "chmod 0640 -- " + rootStaged
	moveCmd   = "mv -fT -- " + rootStaged + " " + rootDest
	unstageOK = "rm -f -- " + rootStaged
)

func write(p *platform, ctx context.Context) error {
	return p.writeRoot(ctx, rootDest, []byte(rootBody), 0o640)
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
	p, s, files := newTest(t, rooted(stageCmd, 0, ""), rooted(sumCmd, 0, rootSum+"  "+rootStaged+"\n"),
		rooted(chmodCmd, 0, ""), rooted(moveCmd, 0, ""))
	checkErr(t, files.MkdirAll(testData+"/tmp", 0o700))
	checkErr(t, files.WriteFile(rootTmp, []byte("sobra de um processo morto"), 0o600))
	s.see = func(c host.Call) {
		if !slices.Contains(c.Argv, "install") {
			return
		}
		data, err := files.ReadFile(rootTmp)
		info, statErr := files.Stat(rootTmp)
		if err != nil || statErr != nil || string(data) != rootBody || info.Mode() != 0o600 {
			t.Errorf("temporário = %q, %v, %v, %v", data, info, err, statErr)
		}
	}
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
	good := []testkit.Step{rooted(stageCmd, 0, ""), rooted(sumCmd, 0, rootSum+"  x\n"), rooted(chmodCmd, 0, ""), rooted(moveCmd, 0, "")}
	unstage := rooted(unstageOK, 0, "")
	upTo := func(n int, last ...testkit.Step) []testkit.Step { return append(slices.Clone(good[:n]), last...) }
	cases := []struct {
		name  string
		steps []testkit.Step
		is    error
		err   []string
	}{
		{"install", upTo(0, rooted(stageCmd, 1, ""), unstage), nil, []string{rootDest, "código 1"}},
		{"sem_sudo", upTo(0, failing(good[0], host.ErrNoRoot, "")), host.ErrNoRoot, []string{"sudo -v"}},
		{"limite", upTo(0, failing(good[0], host.ErrLimit, ""), unstage), host.ErrLimit, []string{rootDest}},
		{"trocado", upTo(1, rooted(sumCmd, 0, strings.Repeat("0", 64)+"  x\n"), unstage), nil, []string{"mudou antes"}},
		{"soma_vazia", upTo(1, rooted(sumCmd, 0, ""), unstage), nil, []string{"mudou antes"}},
		{"soma", upTo(1, rooted(sumCmd, 1, ""), unstage), nil, []string{"código 1"}},
		{"chmod", upTo(2, rooted(chmodCmd, 1, ""), unstage), nil, []string{"código 1"}},
		{"mv", upTo(3, rooted(moveCmd, 1, ""), unstage), nil, []string{"código 1"}},
		{"limpeza", upTo(3, rooted(moveCmd, 1, ""), rooted(unstageOK, 4, "")), nil, []string{"código 1", "apagar " + rootStaged, "código 4"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, s, files := newTest(t, c.steps...)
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
	p, s, files := newTest(t, rooted(stageCmd, 0, ""), rooted(unstageOK, 0, ""))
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
	p, _, files := newTest(t)
	p.fs = brokenFS{FS: files, write: full}
	if err := write(p, context.Background()); !errors.Is(err, full) {
		t.Errorf("erro = %v", err)
	}
	checkNoTemp(t, files)

	p, _, files = newTest(t, failing(rooted(stageCmd, 0, ""), host.ErrNoRoot, ""))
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
