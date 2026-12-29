package real_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// Casos de pasta da tabela de TestFSContrato: o fake e o real recusam com o
// mesmo erro.

func mustMkdirAll(t *testing.T, f host.FS, path string) {
	t.Helper()
	if err := f.MkdirAll(path, 0o700); err != nil {
		t.Fatalf("MkdirAll(%q): %v", path, err)
	}
}

func mustPut(t *testing.T, f host.FS, path, data string) {
	t.Helper()
	if err := f.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
}

func casePastaFunda(t *testing.T, f host.FS, base string) {
	t.Helper()
	deep := filepath.Join(base, "a", "b", "c")
	mustMkdirAll(t, f, deep)
	mustMkdirAll(t, f, deep)
	for _, p := range []string{filepath.Join(base, "a"), deep} {
		st, err := f.Stat(p)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if !st.IsDir() || !st.Mode().IsDir() || st.Mode().Perm() != 0o700 || st.Name() != filepath.Base(p) {
			t.Errorf("Stat(%q) = nome %q modo %v", p, st.Name(), st.Mode())
		}
	}
	mustPut(t, f, filepath.Join(deep, "x"), "x")
}

func caseEscreveSemPasta(t *testing.T, f host.FS, base string) {
	t.Helper()
	sub := filepath.Join(base, "falta")
	err := f.WriteFile(filepath.Join(sub, "a.txt"), []byte("x"), 0o600)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("erro = %v, quer fs.ErrNotExist", err)
	}
	if _, err := f.Stat(sub); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a pasta nasceu: %v", err)
	}
}

func caseLista(t *testing.T, f host.FS, base string) {
	t.Helper()
	dir := filepath.Join(base, "d")
	mustMkdirAll(t, f, filepath.Join(dir, "c", "neto"))
	for _, n := range []string{"e", "b", "a"} {
		mustPut(t, f, filepath.Join(dir, n), "xy")
	}
	entries, err := f.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
		info, err := e.Info()
		if err != nil {
			t.Fatalf("Info: %v", err)
		}
		isDir := e.Name() == "c"
		if e.IsDir() != isDir || e.Type().IsDir() != isDir || info.IsDir() != isDir || (!isDir && info.Size() != 2) {
			t.Errorf("entrada %q: pasta %v tipo %v tamanho %d", e.Name(), e.IsDir(), e.Type(), info.Size())
		}
	}
	if want := []string{"a", "b", "c", "e"}; !slices.Equal(names, want) {
		t.Errorf("nomes = %q, quer %q", names, want)
	}
	mustMkdirAll(t, f, filepath.Join(base, "vazia"))
	if entries, err := f.ReadDir(filepath.Join(base, "vazia")); err != nil || len(entries) != 0 {
		t.Errorf("pasta vazia = %v, %v", entries, err)
	}
	if _, err := f.ReadDir(filepath.Join(base, "falta")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadDir ausente: %v, quer fs.ErrNotExist", err)
	}
}

// wantErrors confere o erro de cada operação recusada.
func wantErrors(t *testing.T, want error, got map[string]error) {
	t.Helper()
	for op, err := range got {
		if !errors.Is(err, want) {
			t.Errorf("%s: erro = %v, quer %v", op, err, want)
		}
	}
}

func casePastaComoArquivo(t *testing.T, f host.FS, base string) {
	t.Helper()
	dir := filepath.Join(base, "d")
	mustMkdirAll(t, f, dir)
	_, readErr := f.ReadFile(dir)
	wantErrors(t, syscall.EISDIR, map[string]error{"ReadFile": readErr})
	wantErrors(t, fs.ErrExist, map[string]error{"WriteFile": f.WriteFile(dir, []byte("x"), 0o600)})
	if st, err := f.Stat(dir); err != nil || !st.IsDir() {
		t.Errorf("a pasta mudou: %v, %v", st, err)
	}
}

func caseArquivoComoPasta(t *testing.T, f host.FS, base string) {
	t.Helper()
	file := filepath.Join(base, "a.txt")
	mustPut(t, f, file, "x")
	under := filepath.Join(file, "x")
	_, readDirErr := f.ReadDir(file)
	_, statErr := f.Stat(under)
	_, slashErr := f.Stat(file + "/")
	_, readErr := f.ReadFile(under)
	wantErrors(t, syscall.ENOTDIR, map[string]error{
		"ReadDir":        readDirErr,
		"Stat":           statErr,
		"Stat com barra": slashErr,
		"ReadFile":       readErr,
		"WriteFile":      f.WriteFile(under, []byte("y"), 0o600),
		"Remove":         f.Remove(under),
		"MkdirAll":       f.MkdirAll(file, 0o700),
		"MkdirAll filho": f.MkdirAll(under, 0o700),
	})
	if got, err := f.ReadFile(file); err != nil || string(got) != "x" {
		t.Errorf("o arquivo mudou: %q, %v", got, err)
	}
}

func caseRemovePasta(t *testing.T, f host.FS, base string) {
	t.Helper()
	dir := filepath.Join(base, "d")
	mustMkdirAll(t, f, dir)
	mustPut(t, f, filepath.Join(dir, "x"), "x")
	wantErrors(t, syscall.ENOTEMPTY, map[string]error{"Remove": f.Remove(dir)})
	if err := f.Remove(filepath.Join(dir, "x")); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if err := f.Remove(dir); err != nil {
		t.Fatalf("Remove pasta vazia: %v", err)
	}
	if _, err := f.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat depois de remover: %v", err)
	}
}

func caseCaminhoVazio(t *testing.T, f host.FS, _ string) {
	t.Helper()
	_, statErr := f.Stat("")
	_, readErr := f.ReadFile("")
	_, readDirErr := f.ReadDir("")
	wantErrors(t, fs.ErrNotExist, map[string]error{
		"Stat":     statErr,
		"ReadFile": readErr,
		"ReadDir":  readDirErr,
		"Remove":   f.Remove(""),
		"MkdirAll": f.MkdirAll("", 0o700),
	})
}

// casePontos prova que o caminho é resolvido componente a componente, como no
// kernel: "." e "//" não mudam nada, e ".." depois de pasta ausente não a pula.
func casePontos(t *testing.T, f host.FS, base string) {
	t.Helper()
	mustPut(t, f, filepath.Join(base, "a.txt"), "x")
	mustMkdirAll(t, f, filepath.Join(base, "d"))
	dir := filepath.Dir(filepath.Join(base, "a.txt"))
	for _, p := range []string{dir + "/./a.txt", dir + "//a.txt", dir + "/d/../a.txt"} {
		if got, err := f.ReadFile(p); err != nil || string(got) != "x" {
			t.Errorf("ReadFile(%q) = %q, %v", p, got, err)
		}
	}
	_, err := f.ReadFile(dir + "/falta/../a.txt")
	wantErrors(t, fs.ErrNotExist, map[string]error{"ReadFile": err})
}

// caseRemovePontos prova que Remove recusa "." e ".." no fim do caminho. O
// "." sozinho só roda dentro da pasta do teste.
func caseRemovePontos(t *testing.T, f host.FS, base string) {
	t.Helper()
	if base != "" {
		t.Chdir(base)
	}
	mustMkdirAll(t, f, "e")
	wantErrors(t, syscall.EINVAL, map[string]error{
		"Remove .":    f.Remove("."),
		"Remove e/.":  f.Remove("e/."),
		"Remove e/./": f.Remove("e/./"),
	})
	wantErrors(t, syscall.ENOTEMPTY, map[string]error{
		"Remove e/..":    f.Remove("e/.."),
		"Remove ..":      f.Remove(".."),
		"Remove e/../..": f.Remove("e/../.."),
	})
	if st, err := f.Stat("e"); err != nil || !st.IsDir() {
		t.Errorf("a pasta saiu: %v", err)
	}
}

func caseMkdirBarra(t *testing.T, f host.FS, base string) {
	t.Helper()
	file := filepath.Join(base, "a")
	mustPut(t, f, file, "x")
	wantErrors(t, syscall.EEXIST, map[string]error{
		"MkdirAll a/":  f.MkdirAll(file+"/", 0o700),
		"MkdirAll a//": f.MkdirAll(file+"//", 0o700),
	})
	wantErrors(t, syscall.ENOTDIR, map[string]error{"MkdirAll a/./": f.MkdirAll(file+"/./", 0o700)})
	dir := filepath.Join(base, "d") + "/"
	mustMkdirAll(t, f, dir)
	mustMkdirAll(t, f, dir) // sobre a pasta que já existe
}

// caseMkdirBarraDupla: o MkdirAll do real corta no último separador, e o pai
// que sobra com barra no fim, sobre um arquivo, é EEXIST.
func caseMkdirBarraDupla(t *testing.T, f host.FS, base string) {
	t.Helper()
	file := filepath.Join(base, "a")
	mustPut(t, f, file, "x")
	wantErrors(t, syscall.EEXIST, map[string]error{
		"MkdirAll a//x":   f.MkdirAll(file+"//x", 0o700),
		"MkdirAll a//x/y": f.MkdirAll(file+"//x/y", 0o700),
		"MkdirAll a//..":  f.MkdirAll(file+"//..", 0o700),
	})
}

func caseMkdirSticky(t *testing.T, f host.FS, base string) {
	t.Helper()
	dir := filepath.Join(base, "d")
	if err := f.MkdirAll(dir, 0o700|fs.ModeSticky); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if st, err := f.Stat(dir); err != nil || st.Mode() != fs.ModeDir|fs.ModeSticky|0o700 {
		t.Errorf("Stat = %v, %v; quer o sticky", st, err)
	}
}

// caseEscrevePontoPonto só roda dentro da pasta do teste.
func caseEscrevePontoPonto(t *testing.T, f host.FS, base string) {
	t.Helper()
	if base != "" {
		t.Chdir(base)
	}
	mustMkdirAll(t, f, "e")
	mustPut(t, f, "a.txt", "x")
	write := func(path string) error { return f.WriteFile(path, []byte("y"), 0o600) }
	wantErrors(t, syscall.EEXIST, map[string]error{"..": write(".."), "e/../..": write("e/../..")})
	wantErrors(t, syscall.ENOENT, map[string]error{"falta/../b": write("falta/../b")})
	wantErrors(t, syscall.ENOTDIR, map[string]error{"falta/../a.txt/b": write("falta/../a.txt/b")})
}

func caseMkdirPreserva(t *testing.T, f host.FS, base string) {
	t.Helper()
	dir := filepath.Join(base, "d")
	mustMkdirAll(t, f, dir)
	for _, p := range []string{dir, filepath.Join(dir, "sub")} {
		if err := f.MkdirAll(p, 0o750); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
	}
	if st, err := f.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("Stat = %v, %v, quer a permissão 0700 de antes", st, err)
	}
}
