// Package real implementa as portas de host sobre o sistema de arquivos e
// processos do host (ADR 0023; D07).
package real

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/henryavila/dev-stack/internal/host"
)

// FS é a implementação real de host.FS, sobre o pacote os.
type FS struct{}

func NewFS() *FS {
	return &FS{}
}

var _ host.FS = (*FS)(nil)

func (f *FS) Stat(path string) (fs.FileInfo, error) {
	return os.Stat(path)
}

func (f *FS) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (f *FS) Lstat(path string) (fs.FileInfo, error) {
	return os.Lstat(path)
}

// ReadDir devolve as entradas ordenadas por nome, como o os.ReadDir.
func (f *FS) ReadDir(path string) ([]fs.DirEntry, error) {
	return os.ReadDir(path)
}

// MkdirAll aplica perm só ao que cria, e a umask do processo tira bits dela.
func (f *FS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (f *FS) Remove(path string) error {
	return os.Remove(path)
}

// WriteFile grava num temporário da mesma pasta, com a permissão pedida,
// sincroniza e renomeia sobre o destino. Numa falha, o destino antigo fica
// como estava e o temporário é removido.
func (f *FS) WriteFile(path string, data []byte, perm fs.FileMode) error {
	if path == "" {
		return &fs.PathError{Op: "write", Path: path, Err: fs.ErrInvalid}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".devstack-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// ReadOnly devolve um tipo que só expõe host.ReadFS, sem os métodos de escrita.
func (f *FS) ReadOnly() host.ReadFS {
	return readOnly{f: f}
}

type readOnly struct {
	f *FS
}

func (r readOnly) Stat(path string) (fs.FileInfo, error) { return r.f.Stat(path) }

func (r readOnly) Lstat(path string) (fs.FileInfo, error) { return r.f.Lstat(path) }

func (r readOnly) ReadFile(path string) ([]byte, error) { return r.f.ReadFile(path) }

func (r readOnly) ReadDir(path string) ([]fs.DirEntry, error) { return r.f.ReadDir(path) }
