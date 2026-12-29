package vault

import (
	"errors"
	"testing"

	"github.com/henryavila/dev-stack/internal/testkit"
)

func TestForaDosProjetos(t *testing.T) {
	f := testkit.NewFS()
	if err := f.MkdirAll("/h/p/.devstack", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := outsideProjects(f, "/h", "p/sub/a.json"); err == nil {
		t.Error("aceitou o destino dentro de um projeto")
	}
	if err := outsideProjects(f, "/h", "q/a.json"); err != nil {
		t.Error(err)
	}
}

// Nada atrás de um link sai com a pasta.
func TestPurge(t *testing.T) {
	f := testkit.NewFS()
	err := errors.Join(f.MkdirAll("/p/r/d", 0o755), f.MkdirAll("/fora", 0o755), f.WriteFile("/p/r/d/a", nil, 0o600), f.WriteFile("/fora/x", nil, 0o600))
	f.Symlink("/fora", "/p/r/d/link")
	if err := errors.Join(err, purge(f, "/p/r"), purge(f, "/p/r")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Lstat("/fora/x"); err != nil {
		t.Error("saiu o que estava atrás do link")
	}
	if _, err := f.Lstat("/p/r"); err == nil {
		t.Error("a pasta ficou")
	}
}
