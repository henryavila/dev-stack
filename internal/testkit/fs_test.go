package testkit

import (
	"errors"
	"io/fs"
	"syscall"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

func TestFS(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, f *FS)
	}{
		{"grava_le_sobrescreve", fsWriteReadOverwrite},
		{"le_ausente", fsReadAbsent},
		{"stat_ausente", fsStatAbsent},
		{"remove_presente_e_ausente", fsRemove},
		{"escrita_caminho_vazio", fsWriteEmptyPath},
		{"escrita_copia_slice", fsWriteCopiesSlice},
		{"leitura_copia_slice", fsReadCopiesSlice},
		{"snapshot_copia_funda", fsSnapshotDeepCopy},
		{"remove_raiz_e_atual", fsRemoveRoots},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, NewFS())
		})
	}
}

func fsWriteReadOverwrite(t *testing.T, f *FS) {
	t.Helper()
	if err := f.MkdirAll("dir", 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	mustWrite(t, f, "dir/a.txt", "um", 0o640)
	checkContent(t, f, "dir/a.txt", "um")
	mustWrite(t, f, "dir/a.txt", "dois", 0o600)
	checkContent(t, f, "dir/a.txt", "dois")
	st, err := f.Stat("dir/a.txt")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Name() != "a.txt" || st.Size() != 4 || st.Mode() != 0o600 {
		t.Errorf("Stat = nome %q tamanho %d modo %o", st.Name(), st.Size(), st.Mode())
	}
	if st.IsDir() || st.Sys() != nil || !st.ModTime().IsZero() {
		t.Errorf("Stat = IsDir %v Sys %v ModTime %v", st.IsDir(), st.Sys(), st.ModTime())
	}
}

func fsReadAbsent(t *testing.T, f *FS) {
	t.Helper()
	if _, err := f.ReadFile("nao/existe.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("erro = %v, quer fs.ErrNotExist", err)
	}
}

func fsStatAbsent(t *testing.T, f *FS) {
	t.Helper()
	if _, err := f.Stat("nao/existe.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("erro = %v, quer fs.ErrNotExist", err)
	}
}

func fsRemove(t *testing.T, f *FS) {
	t.Helper()
	mustWrite(t, f, "a.txt", "x", 0o644)
	if err := f.Remove("a.txt"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := f.ReadFile("a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("leitura depois de remover: %v", err)
	}
	if err := f.Remove("a.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove ausente: %v, quer fs.ErrNotExist", err)
	}
}

func fsWriteEmptyPath(t *testing.T, f *FS) {
	t.Helper()
	if err := f.WriteFile("", []byte("x"), 0o644); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("erro = %v, quer fs.ErrInvalid", err)
	}
}

func fsWriteCopiesSlice(t *testing.T, f *FS) {
	t.Helper()
	in := []byte("original")
	if err := f.WriteFile("a.txt", in, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	in[0] = 'X'
	checkContent(t, f, "a.txt", "original")
}

func fsReadCopiesSlice(t *testing.T, f *FS) {
	t.Helper()
	mustWrite(t, f, "a.txt", "original", 0o644)
	got, err := f.ReadFile("a.txt")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	got[0] = 'X'
	checkContent(t, f, "a.txt", "original")
}

func fsSnapshotDeepCopy(t *testing.T, f *FS) {
	t.Helper()
	mustWrite(t, f, "a.txt", "abc", 0o644)
	snap := f.snapshot()
	stored := f.files["a.txt"]
	stored.data[0] = 'X'
	if got := string(snap["a.txt"].data); got != "abc" {
		t.Errorf("snapshot mudou com a cópia guardada: %q, quer %q", got, "abc")
	}
}

// fsRemoveRoots prova que as duas pastas que nascem com o fake não saem,
// mesmo vazias. O "/" não roda contra o real.
func fsRemoveRoots(t *testing.T, f *FS) {
	t.Helper()
	for name, want := range map[string]error{".": syscall.EINVAL, "/": syscall.EBUSY} {
		if err := f.Remove(name); !errors.Is(err, want) {
			t.Errorf("Remove(%q) = %v, quer %v", name, err, want)
		}
		if _, err := f.Stat(name); err != nil {
			t.Errorf("Stat(%q): %v", name, err)
		}
	}
	// ".." que volta à raiz responde pelo "..", e não pela raiz.
	if err := f.MkdirAll("/e", 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := f.Remove("/e/.."); !errors.Is(err, syscall.ENOTEMPTY) {
		t.Errorf("Remove(/e/..) = %v, quer ENOTEMPTY", err)
	}
}

func TestEqual(t *testing.T) {
	a := map[string]file{"a.txt": {data: []byte("x"), perm: 0o644}}
	withB := map[string]file{
		"a.txt": {data: []byte("x"), perm: 0o644},
		"b.txt": {data: []byte("y"), perm: 0o644},
	}
	cases := []struct {
		name string
		a, b map[string]file
		want bool
	}{
		{"iguais", a, map[string]file{"a.txt": {data: []byte("x"), perm: 0o644}}, true},
		{"conteudo_diferente", a, map[string]file{"a.txt": {data: []byte("y"), perm: 0o644}}, false},
		{"permissao_diferente", a, map[string]file{"a.txt": {data: []byte("x"), perm: 0o600}}, false},
		{"arquivo_a_mais", a, withB, false},
		{"pasta_no_lugar_de_arquivo", a, map[string]file{"a.txt": {data: []byte("x"), perm: 0o644, dir: true}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := equal(c.a, c.b); got != c.want {
				t.Errorf("equal = %v, quer %v", got, c.want)
			}
		})
	}
}

func TestRestored(t *testing.T) {
	data := file{data: []byte("x"), perm: 0o644}
	dir, other := file{perm: 0o755, dir: true}, file{perm: 0o700, dir: true}
	start := map[string]file{"d": dir, "d/a": data}
	created := map[string]file{"d": dir, "d/a": data, "n": dir, "n/b": data}
	cases := []struct {
		name string
		end  map[string]file
		want bool
	}{
		{"igual_ao_comeco", start, true},
		{"fica_a_pasta_do_create", map[string]file{"d": dir, "d/a": data, "n": dir}, true},
		{"fica_o_arquivo_do_create", created, false},
		{"pasta_do_create_mudada", map[string]file{"d": dir, "d/a": data, "n": other}, false},
		{"pasta_nova_na_remocao", map[string]file{"d": dir, "d/a": data, "z": dir}, false},
		{"pasta_do_comeco_sumiu", map[string]file{"d/a": data}, false},
		{"pasta_do_comeco_mudada", map[string]file{"d": other, "d/a": data}, false},
		{"arquivo_do_comeco_sumiu", map[string]file{"d": dir}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := restored(start, created, c.end); got != c.want {
				t.Errorf("restored = %v, quer %v", got, c.want)
			}
		})
	}
	// A pasta do começo que o create mudou tem de voltar.
	changed := map[string]file{"d": other, "d/a": data}
	if restored(start, changed, changed) {
		t.Error("restored aceitou a pasta do começo com a permissão do create")
	}
}

func TestReadOnlyNaoEFS(t *testing.T) {
	f := NewFS()
	ro := f.ReadOnly()
	useReadFS(ro)
	if entries, err := ro.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("ReadDir = %v, %v", entries, err)
	}
	if _, ok := ro.(host.FS); ok {
		t.Error("ReadOnly devolveu um tipo que implementa host.FS")
	}
	mustWrite(t, f, "a.txt", "conteudo", 0o644)
	checkContent(t, ro, "a.txt", "conteudo")
}

func useReadFS(host.ReadFS) {}

func mustWrite(t *testing.T, f *FS, path, data string, perm fs.FileMode) {
	t.Helper()
	if err := f.WriteFile(path, []byte(data), perm); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func checkContent(t *testing.T, f interface {
	ReadFile(string) ([]byte, error)
}, path, want string) {
	t.Helper()
	got, err := f.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != want {
		t.Errorf("conteúdo = %q, quer %q", got, want)
	}
}
