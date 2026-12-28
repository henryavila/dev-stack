package real_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/testkit"
)

type fsCase struct {
	name string
	run  func(t *testing.T, f host.FS, base string)
}

func TestFSContrato(t *testing.T) {
	impls := []struct {
		name string
		new  func(t *testing.T) (host.FS, string)
	}{
		{"fake", func(*testing.T) (host.FS, string) { return testkit.NewFS(), "" }},
		{"real", func(t *testing.T) (host.FS, string) { return real.NewFS(), t.TempDir() }},
	}
	cases := []fsCase{
		{"stat_existe", caseStatExiste},
		{"stat_ausente", caseStatAusente},
		{"le_e_sobrescreve", caseLeESobrescreve},
		{"le_ausente", caseLeAusente},
		{"permissao", casePermissao},
		{"remove", caseRemove},
		{"pasta_funda", casePastaFunda},
		{"escreve_sem_pasta", caseEscreveSemPasta},
		{"lista", caseLista},
		{"pasta_no_lugar_de_arquivo", casePastaComoArquivo},
		{"arquivo_no_lugar_de_pasta", caseArquivoComoPasta},
		{"remove_pasta", caseRemovePasta},
		{"caminho_vazio", caseCaminhoVazio},
		{"ponto_e_ponto_ponto", casePontos},
		{"remove_pontos", caseRemovePontos},
		{"mkdir_barra_no_fim", caseMkdirBarra},
		{"mkdir_preserva_permissao", caseMkdirPreserva},
		{"mkdir_barra_dupla", caseMkdirBarraDupla},
		{"mkdir_sticky", caseMkdirSticky},
		{"escreve_ponto_ponto", caseEscrevePontoPonto},
		{"lstat_sem_link", caseLstatSemLink},
	}
	for _, impl := range impls {
		for _, c := range cases {
			t.Run(impl.name+"/"+c.name, func(t *testing.T) {
				f, base := impl.new(t)
				c.run(t, f, base)
			})
		}
	}
}

func caseStatExiste(t *testing.T, f host.FS, base string) {
	t.Helper()
	p := filepath.Join(base, "a.txt")
	if err := f.WriteFile(p, []byte("abc"), 0o640); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	st, err := f.Stat(p)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Name() != "a.txt" || st.Size() != 3 || st.Mode().Perm() != 0o640 || st.IsDir() {
		t.Errorf("Stat = nome %q tamanho %d modo %o dir %v", st.Name(), st.Size(), st.Mode().Perm(), st.IsDir())
	}
}

func caseStatAusente(t *testing.T, f host.FS, base string) {
	t.Helper()
	if _, err := f.Stat(filepath.Join(base, "nao-existe.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("erro = %v, quer fs.ErrNotExist", err)
	}
}

func caseLeESobrescreve(t *testing.T, f host.FS, base string) {
	t.Helper()
	p := filepath.Join(base, "a.txt")
	if err := f.WriteFile(p, []byte("um"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err := f.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "um" {
		t.Errorf("conteúdo = %q, quer %q", got, "um")
	}
	if err := f.WriteFile(p, []byte("dois"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err = f.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "dois" {
		t.Errorf("conteúdo = %q, quer %q", got, "dois")
	}
}

func caseLeAusente(t *testing.T, f host.FS, base string) {
	t.Helper()
	if _, err := f.ReadFile(filepath.Join(base, "nao-existe.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("erro = %v, quer fs.ErrNotExist", err)
	}
}

func casePermissao(t *testing.T, f host.FS, base string) {
	t.Helper()
	p := filepath.Join(base, "a.txt")
	if err := f.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	st, err := f.Stat(p)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("permissão = %o, quer %o", st.Mode().Perm(), 0o600)
	}
	if err := f.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	st, err = f.Stat(p)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Errorf("permissão = %o, quer %o", st.Mode().Perm(), 0o644)
	}
}

func caseRemove(t *testing.T, f host.FS, base string) {
	t.Helper()
	p := filepath.Join(base, "a.txt")
	if err := f.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := f.Remove(p); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := f.Stat(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat depois de remover: %v, quer fs.ErrNotExist", err)
	}
	if err := f.Remove(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Remove ausente: %v, quer fs.ErrNotExist", err)
	}
}

func TestWriteFilePastaSemPermissao(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("pasta sem permissão de escrita não bloqueia root: rode o teste sem privilégio de root")
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "alvo.txt")
	if err := os.WriteFile(dest, []byte("antigo"), 0o640); err != nil {
		t.Fatalf("preparar destino: %v", err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("Chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	err := real.NewFS().WriteFile(dest, []byte("novo"), 0o644)
	if err == nil {
		t.Fatal("WriteFile em pasta sem permissão de escrita não falhou")
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("erro = %v, quer fs.ErrPermission", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "antigo" {
		t.Errorf("destino = %q, quer %q", got, "antigo")
	}
	if names := entryNames(t, dir); !slices.Equal(names, []string{"alvo.txt"}) {
		t.Errorf("pasta = %q, quer só [alvo.txt]", names)
	}
}

func TestWriteFileFalhaRenameLimpaTemporario(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "destino")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dest, "dentro.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("preparar destino: %v", err)
	}
	if err := real.NewFS().WriteFile(dest, []byte("novo"), 0o644); err == nil {
		t.Fatal("WriteFile sobre pasta não falhou")
	}
	if names := entryNames(t, dir); !slices.Equal(names, []string{"destino"}) {
		t.Errorf("pasta = %q, quer só [destino]; sobrou temporário", names)
	}
	if names := entryNames(t, dest); !slices.Equal(names, []string{"dentro.txt"}) {
		t.Errorf("destino = %q, quer [dentro.txt]", names)
	}
}

func TestReadOnlyNaoEFS(t *testing.T) {
	f := real.NewFS()
	ro := f.ReadOnly()
	useReadFS(ro)
	if _, ok := ro.(host.FS); ok {
		t.Error("ReadOnly devolveu um tipo que implementa host.FS")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := f.WriteFile(p, []byte("conteudo"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, err := ro.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "conteudo" {
		t.Errorf("conteúdo = %q, quer %q", got, "conteudo")
	}
	st, err := ro.Stat(p)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Name() != "a.txt" {
		t.Errorf("nome = %q, quer %q", st.Name(), "a.txt")
	}
	if entries, err := ro.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "a.txt" {
		t.Errorf("ReadDir = %v, %v", entries, err)
	}
}

func useReadFS(host.ReadFS) {}

func TestFixtureCaseNoDisco(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	sub := "devstack-fixture"
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	beforeRoot := entryNames(t, dir)
	beforeSub := entryNames(t, sub)

	f := real.NewFS()
	c := testkit.FixtureCase()
	obs := c.NewObserver(host.ReadPorts{FS: f.ReadOnly()})
	ap := c.NewApplier(host.Ports{FS: f})
	ctx := context.Background()

	st, err := obs.Observe(ctx, c.Sample)
	if err != nil {
		t.Fatalf("Observe antes do create: %v", err)
	}
	if st.Exists {
		t.Error("Observe antes do create diz Exists")
	}

	create := domain.Action{Effect: domain.EffectCreate, Resource: c.Sample}
	if err := ap.Apply(ctx, create); err != nil {
		t.Fatalf("Apply create: %v", err)
	}
	st, err = obs.Observe(ctx, c.Sample)
	if err != nil {
		t.Fatalf("Observe depois do create: %v", err)
	}
	if !st.Exists {
		t.Error("Observe depois do create não diz Exists")
	}
	if got := st.Spec["content"]; got != "hello\n" {
		t.Errorf("conteúdo observado = %q, quer %q", got, "hello\n")
	}

	remove := domain.Action{Effect: domain.EffectDestructive, Resource: c.Sample}
	if err := ap.Apply(ctx, remove); err != nil {
		t.Fatalf("Apply destructive: %v", err)
	}
	st, err = obs.Observe(ctx, c.Sample)
	if err != nil {
		t.Fatalf("Observe depois de remover: %v", err)
	}
	if st.Exists {
		t.Error("Observe depois de remover ainda diz Exists")
	}

	if got := entryNames(t, dir); !slices.Equal(got, beforeRoot) {
		t.Errorf("raiz = %q, quer %q", got, beforeRoot)
	}
	if got := entryNames(t, sub); !slices.Equal(got, beforeSub) {
		t.Errorf("pasta = %q, quer %q", got, beforeSub)
	}
}

func entryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%q): %v", dir, err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}
