// Package testkit guarda os fakes compartilhados e o harness de contrato dos
// providers (ADR 0012; ADR 0023).
package testkit

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

type file struct {
	data []byte
	perm fs.FileMode
}

// FS é o fake de host.FS, em memória.
type FS struct {
	files map[string]file
}

func NewFS() *FS {
	return &FS{files: map[string]file{}}
}

var _ host.FS = (*FS)(nil)

func (f *FS) Stat(path string) (fs.FileInfo, error) {
	fl, ok := f.files[path]
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: path, Err: fs.ErrNotExist}
	}
	name := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		name = path[i+1:]
	}
	return fileInfo{name: name, size: int64(len(fl.data)), perm: fl.perm}, nil
}

func (f *FS) ReadFile(path string) ([]byte, error) {
	fl, ok := f.files[path]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return slices.Clone(fl.data), nil
}

func (f *FS) WriteFile(path string, data []byte, perm fs.FileMode) error {
	if path == "" {
		return &fs.PathError{Op: "write", Path: path, Err: fs.ErrInvalid}
	}
	f.files[path] = file{data: slices.Clone(data), perm: perm}
	return nil
}

func (f *FS) Remove(path string) error {
	if _, ok := f.files[path]; !ok {
		return &fs.PathError{Op: "remove", Path: path, Err: fs.ErrNotExist}
	}
	delete(f.files, path)
	return nil
}

func (f *FS) ReadOnly() host.ReadFS {
	return readOnly{f: f}
}

type readOnly struct {
	f *FS
}

func (r readOnly) Stat(path string) (fs.FileInfo, error) { return r.f.Stat(path) }
func (r readOnly) ReadFile(path string) ([]byte, error)  { return r.f.ReadFile(path) }

type fileInfo struct {
	name string
	size int64
	perm fs.FileMode
}

func (i fileInfo) Name() string       { return i.name }
func (i fileInfo) Size() int64        { return i.size }
func (i fileInfo) Mode() fs.FileMode  { return i.perm }
func (i fileInfo) ModTime() time.Time { return time.Time{} }
func (i fileInfo) IsDir() bool        { return false }
func (i fileInfo) Sys() any           { return nil }

func (f *FS) snapshot() map[string]file {
	out := make(map[string]file, len(f.files))
	for p, fl := range f.files {
		out[p] = file{data: slices.Clone(fl.data), perm: fl.perm}
	}
	return out
}

func equal(a, b map[string]file) bool {
	return maps.EqualFunc(a, b, func(x, y file) bool {
		return x.perm == y.perm && slices.Equal(x.data, y.data)
	})
}
