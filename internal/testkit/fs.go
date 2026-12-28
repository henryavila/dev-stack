// Package testkit guarda os fakes compartilhados e o harness de contrato dos
// providers (ADR 0012; ADR 0023).
package testkit

import (
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// file é um arquivo ou, com dir, uma pasta.
type file struct {
	data []byte
	perm fs.FileMode
	dir  bool
}

// FS é o fake de host.FS, em memória. Só a raiz "/" e a pasta atual "."
// existem no começo. Os erros são os do real; permissão não é conferida.
type FS struct {
	files map[string]file
}

func NewFS() *FS {
	return &FS{files: map[string]file{}}
}

var _ host.FS = (*FS)(nil)

func pathError(op, name string, err error) error {
	return &fs.PathError{Op: op, Path: name, Err: err}
}

// node devolve o que há na chave já resolvida.
func (f *FS) node(key string) (file, bool) {
	if key == "." || key == "/" {
		return file{perm: 0o755, dir: true}, true
	}
	n, ok := f.files[key]
	return n, ok
}

// enter confere que key é uma pasta que existe.
func (f *FS) enter(key string) error {
	n, ok := f.node(key)
	switch {
	case !ok:
		return syscall.ENOENT
	case !n.dir:
		return syscall.ENOTDIR
	default:
		return nil
	}
}

// walk resolve name componente a componente, como o kernel, e devolve a chave,
// que pode não existir. Antes de cada componente, o que veio antes tem de ser
// pasta; missing decide o que fazer quando não existe.
func (f *FS) walk(name string, missing func(key string) error) (string, error) {
	if name == "" {
		return "", syscall.ENOENT
	}
	cur := "."
	if strings.HasPrefix(name, "/") {
		cur = "/"
	}
	for i, part := range strings.Split(name, "/") {
		if i > 0 {
			if _, ok := f.node(cur); !ok {
				if err := missing(cur); err != nil {
					return "", err
				}
			}
			if err := f.enter(cur); err != nil {
				return "", err
			}
		}
		cur = path.Join(cur, part)
	}
	return cur, nil
}

func refuseMissing(string) error { return syscall.ENOENT }

// lookup devolve a chave e o que há nela, que tem de existir.
func (f *FS) lookup(op, name string) (string, file, error) {
	key, err := f.walk(name, refuseMissing)
	if err != nil {
		return "", file{}, pathError(op, name, err)
	}
	n, ok := f.node(key)
	if !ok {
		return "", file{}, pathError(op, name, syscall.ENOENT)
	}
	return key, n, nil
}

func (f *FS) Stat(name string) (fs.FileInfo, error) {
	key, n, err := f.lookup("stat", name)
	if err != nil {
		return nil, err
	}
	return info(key, n), nil
}

func (f *FS) ReadFile(name string) ([]byte, error) {
	_, n, err := f.lookup("open", name)
	if err != nil {
		return nil, err
	}
	if n.dir {
		return nil, pathError("read", name, syscall.EISDIR)
	}
	return slices.Clone(n.data), nil
}

// children devolve as chaves das entradas diretas da pasta.
func (f *FS) children(dir string) []string {
	var out []string
	for key := range f.files {
		if path.Dir(key) == dir {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

func (f *FS) ReadDir(name string) ([]fs.DirEntry, error) {
	key, n, err := f.lookup("open", name)
	if err != nil {
		return nil, err
	}
	if !n.dir {
		return nil, pathError("readdirent", name, syscall.ENOTDIR)
	}
	var out []fs.DirEntry
	for _, child := range f.children(key) {
		out = append(out, fs.FileInfoToDirEntry(info(child, f.files[child])))
	}
	return out, nil
}

// WriteFile exige que a pasta do arquivo exista, como o real.
func (f *FS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if name == "" {
		return pathError("write", name, fs.ErrInvalid)
	}
	key, err := f.walk(name, refuseMissing)
	if err != nil {
		return pathError("write", name, err)
	}
	if n, ok := f.node(key); ok && n.dir {
		return pathError("rename", name, syscall.EEXIST)
	}
	f.files[key] = file{data: slices.Clone(data), perm: perm}
	return nil
}

func (f *FS) Remove(name string) error {
	key, n, err := f.lookup("remove", name)
	if err != nil {
		return err
	}
	if key == "." || key == "/" {
		return pathError("remove", name, syscall.EINVAL)
	}
	if n.dir && len(f.children(key)) > 0 {
		return pathError("remove", name, syscall.ENOTEMPTY)
	}
	delete(f.files, key)
	return nil
}

func (f *FS) MkdirAll(name string, perm fs.FileMode) error {
	create := func(key string) error {
		f.files[key] = file{perm: perm.Perm(), dir: true}
		return nil
	}
	key, err := f.walk(name, create)
	if err != nil {
		return pathError("mkdir", name, err)
	}
	if _, ok := f.node(key); !ok {
		return create(key)
	}
	if err := f.enter(key); err != nil {
		return pathError("mkdir", name, err)
	}
	return nil
}

func (f *FS) ReadOnly() host.ReadFS {
	return readOnly{f: f}
}

type readOnly struct {
	f *FS
}

func (r readOnly) Stat(name string) (fs.FileInfo, error)      { return r.f.Stat(name) }
func (r readOnly) ReadFile(name string) ([]byte, error)       { return r.f.ReadFile(name) }
func (r readOnly) ReadDir(name string) ([]fs.DirEntry, error) { return r.f.ReadDir(name) }

type fileInfo struct {
	name string
	size int64
	mode fs.FileMode
}

func info(key string, n file) fileInfo {
	mode := n.perm
	if n.dir {
		mode |= fs.ModeDir
	}
	return fileInfo{name: path.Base(key), size: int64(len(n.data)), mode: mode}
}

func (i fileInfo) Name() string       { return i.name }
func (i fileInfo) Size() int64        { return i.size }
func (i fileInfo) Mode() fs.FileMode  { return i.mode }
func (i fileInfo) ModTime() time.Time { return time.Time{} }
func (i fileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fileInfo) Sys() any           { return nil }

func (f *FS) snapshot() map[string]file {
	out := make(map[string]file, len(f.files))
	for p, fl := range f.files {
		fl.data = slices.Clone(fl.data)
		out[p] = fl
	}
	return out
}

// filesOnly tira as pastas de um snapshot.
func filesOnly(s map[string]file) map[string]file {
	out := maps.Clone(s)
	maps.DeleteFunc(out, func(_ string, f file) bool { return f.dir })
	return out
}

func equal(a, b map[string]file) bool {
	return maps.EqualFunc(a, b, func(x, y file) bool {
		return x.dir == y.dir && x.perm == y.perm && slices.Equal(x.data, y.data)
	})
}
