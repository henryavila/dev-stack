package real_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func caseLstatSemLink(t *testing.T, f host.FS, base string) {
	t.Helper()
	p := filepath.Join(base, "a")
	if err := f.WriteFile(p, []byte("abc"), 0o640); err != nil {
		t.Fatal(err)
	}
	info, err := f.Lstat(p)
	if err != nil || info.Name() != "a" || info.Size() != 3 || info.Mode() != 0o640 {
		t.Errorf("Lstat = %v, %v", info, err)
	}
	if _, err := f.Lstat(filepath.Join(base, "nao-existe")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ausente = %v", err)
	}
}

// diskFS é o FS com a visão de leitura dele.
type diskFS interface {
	host.FS
	ReadOnly() host.ReadFS
}

// linked é uma implementação com o jeito de criar link dela.
type linked struct {
	fs   diskFS
	base string
	link func(target, path string)
}

func (l linked) at(name string) string { return l.base + "/" + name }

// links monta a mesma árvore no falso e no real: dir/arq e, para ele, links
// relativos, absolutos, encadeados, soltos e em laço.
func links(t *testing.T) map[string]linked {
	t.Helper()
	fake := testkit.NewFS()
	impls := map[string]linked{
		"fake": {fs: fake, base: "/casa", link: fake.Symlink},
		"real": {fs: real.NewFS(), base: t.TempDir(), link: func(target, path string) {
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, l := range impls {
		if err := errors.Join(l.fs.MkdirAll(l.at("dir/sub"), 0o755), l.fs.WriteFile(l.at("dir/arq"), []byte("abc"), 0o600)); err != nil {
			t.Fatal(err)
		}
		l.link("dir", l.at("atalho"))
		l.link(l.at("dir/arq"), l.at("absoluto"))
		l.link("atalho/arq", l.at("encadeado"))
		l.link("../arq", l.at("dir/sub/volta"))
		l.link("nada", l.at("solto"))
		l.link("laco", l.at("laco"))
	}
	return impls
}

func TestFSLinkLeitura(t *testing.T) {
	cases := []struct {
		name string
		link bool  // o Lstat vê um link
		stat error // o que o Stat devolve
		dir  bool  // o Stat vê uma pasta
	}{
		{name: "dir/arq"},
		{name: "atalho", link: true, dir: true},
		{name: "atalho/", dir: true},
		{name: "atalho/arq"},
		{name: "atalho/sub/volta", link: true},
		{name: "absoluto", link: true},
		{name: "encadeado", link: true},
		{name: "solto", link: true, stat: fs.ErrNotExist},
		{name: "laco", link: true, stat: syscall.ELOOP},
	}
	for impl, l := range links(t) {
		for _, c := range cases {
			t.Run(impl+"/"+c.name, func(t *testing.T) {
				info, err := l.fs.Lstat(l.at(c.name))
				if err != nil || info.Mode()&fs.ModeSymlink != 0 != c.link {
					t.Errorf("Lstat = %v, %v", info, err)
				}
				info, err = l.fs.ReadOnly().Lstat(l.at(c.name))
				if err != nil || info.Mode()&fs.ModeSymlink != 0 != c.link {
					t.Errorf("Lstat de leitura = %v, %v", info, err)
				}
				info, err = l.fs.Stat(l.at(c.name))
				if !errors.Is(err, c.stat) || err == nil && info.IsDir() != c.dir {
					t.Fatalf("Stat = %v, %v", info, err)
				}
				if err == nil && info.Name() != filepath.Base(c.name) {
					t.Errorf("nome = %q", info.Name())
				}
				if err == nil && !c.dir {
					if data, err := l.fs.ReadFile(l.at(c.name)); err != nil || string(data) != "abc" {
						t.Errorf("ReadFile = %q, %v", data, err)
					}
				}
			})
		}
	}
}

// Com barra no fim, remover um link é erro, e o alvo fica; a pasta vazia sai.
func TestFSLinkRemoveComBarra(t *testing.T) {
	for impl, l := range links(t) {
		t.Run(impl, func(t *testing.T) {
			if err := errors.Join(l.fs.MkdirAll(l.at("vazia"), 0o755), l.fs.MkdirAll(l.at("outra"), 0o755)); err != nil {
				t.Fatal(err)
			}
			l.link("vazia", l.at("para_vazia"))
			for _, name := range []string{"para_vazia/", "atalho/", "absoluto/", "solto/", "laco/", "dir/arq/"} {
				if err := l.fs.Remove(l.at(name)); !errors.Is(err, syscall.ENOTDIR) {
					t.Errorf("Remove(%q) = %v", name, err)
				}
			}
			for _, name := range []string{"vazia", "para_vazia", "solto"} {
				if _, err := l.fs.Lstat(l.at(name)); err != nil {
					t.Errorf("%s sumiu: %v", name, err)
				}
			}
			if err := l.fs.Remove(l.at("outra//")); err != nil {
				t.Errorf("pasta com barra: %v", err)
			}
		})
	}
}

// Ler a pasta segue o link; a entrada dela que é link aparece como link;
// escrever e remover mexem no link, não no alvo.
func TestFSLinkEscrita(t *testing.T) {
	for impl, l := range links(t) {
		t.Run(impl, func(t *testing.T) {
			entries, err := l.fs.ReadDir(l.at("atalho"))
			if err != nil || len(entries) != 2 {
				t.Fatalf("ReadDir = %v, %v", entries, err)
			}
			entries, err = l.fs.ReadDir(l.at("dir/sub"))
			if err != nil || len(entries) != 1 || entries[0].Type() != fs.ModeSymlink {
				t.Errorf("entradas = %v, %v", entries, err)
			}
			if err := l.fs.WriteFile(l.at("atalho/novo"), []byte("n"), 0o600); err != nil {
				t.Errorf("escrever por dentro do link: %v", err)
			}
			if _, err := l.fs.Stat(l.at("dir/novo")); err != nil {
				t.Errorf("o arquivo não foi para o alvo: %v", err)
			}
			if err := l.fs.MkdirAll(l.at("atalho/x/y"), 0o755); err != nil {
				t.Errorf("MkdirAll por dentro do link: %v", err)
			}
			if err := l.fs.MkdirAll(l.at("solto"), 0o755); !errors.Is(err, fs.ErrExist) {
				t.Errorf("MkdirAll sobre link solto = %v", err)
			}
			if err := l.fs.WriteFile(l.at("absoluto"), []byte("troca"), 0o600); err != nil {
				t.Fatal(err)
			}
			info, err := l.fs.Lstat(l.at("absoluto"))
			data, _ := l.fs.ReadFile(l.at("dir/arq"))
			if err != nil || !info.Mode().IsRegular() || string(data) != "abc" {
				t.Errorf("escrever no link = %v, %v, alvo %q", info, err, data)
			}
			if err := l.fs.Remove(l.at("atalho")); err != nil {
				t.Fatal(err)
			}
			if _, err := l.fs.Stat(l.at("dir/arq")); err != nil {
				t.Errorf("remover o link levou o alvo: %v", err)
			}
		})
	}
}
