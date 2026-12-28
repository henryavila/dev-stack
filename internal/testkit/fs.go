// Package testkit guarda os fakes compartilhados e o harness de contrato dos
// providers (ADR 0012; ADR 0023).
package testkit

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// file é um arquivo, uma pasta (dir) ou um link (link é o alvo).
type file struct {
	data []byte
	perm fs.FileMode
	dir  bool
	link string
}

const maxLinks = 40 // quantos links um caminho atravessa antes de ser um laço

// FS é o fake de host.FS, em memória. Só a raiz "/" e a pasta atual "."
// existem no começo. Os erros são os do real; permissão não é conferida, e a
// umask não é aplicada: o que se pede é o que fica gravado. Os métodos são
// seguros para uso concorrente.
type FS struct {
	mu    sync.Mutex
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
	// ".." acima do começo ("..", "../..") é a pasta de cima, que existe.
	if key == "/" || key == "." || strings.ReplaceAll(key+"/", "../", "") == "" {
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

// follow troca a chave que é link pela do alvo, até não ser. hops conta os
// links do caminho inteiro.
func (f *FS) follow(key string, hops *int) (string, error) {
	n, ok := f.node(key)
	if !ok || n.link == "" {
		return key, nil
	}
	if *hops++; *hops > maxLinks {
		return "", syscall.ELOOP
	}
	target := n.link
	if !path.IsAbs(target) {
		// Sem path.Join: o ".." do alvo vale depois de seguir o que vem antes.
		target = path.Dir(key) + "/" + target
	}
	next, err := f.walkAll(target, hops)
	if err != nil {
		return "", err
	}
	return f.follow(next, hops)
}

// walk resolve name componente a componente, como o kernel, e devolve a chave,
// que pode não existir. Antes de cada componente, o que veio antes tem de ser
// uma pasta que existe; o link do meio é seguido, e o do fim, não.
func (f *FS) walk(name string) (string, error) {
	return f.walkAll(name, new(int))
}

func (f *FS) walkAll(name string, hops *int) (string, error) {
	if name == "" {
		return "", syscall.ENOENT
	}
	cur := "."
	if strings.HasPrefix(name, "/") {
		cur = "/"
	}
	for i, part := range strings.Split(name, "/") {
		if i > 0 {
			var err error
			if cur, err = f.follow(cur, hops); err != nil {
				return "", err
			}
			if err := f.enter(cur); err != nil {
				return "", err
			}
		}
		cur = path.Join(cur, part)
	}
	return cur, nil
}

// lookup devolve a chave e o que há nela, que tem de existir, seguindo o link
// do fim.
func (f *FS) lookup(op, name string) (string, file, error) {
	key, err := f.walk(name)
	if err == nil {
		key, err = f.follow(key, new(int))
	}
	return f.found(op, name, key, err)
}

// entry é o lookup que não segue o link do fim.
func (f *FS) entry(op, name string) (string, file, error) {
	key, err := f.walk(name)
	return f.found(op, name, key, err)
}

func (f *FS) found(op, name, key string, err error) (string, file, error) {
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
	f.mu.Lock()
	defer f.mu.Unlock()
	_, n, err := f.lookup("stat", name)
	if err != nil {
		return nil, err
	}
	// O nome é o do caminho pedido, não o do alvo.
	return info(path.Clean(name), n), nil
}

func (f *FS) Lstat(name string) (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, n, err := f.entry("lstat", name)
	if err != nil {
		return nil, err
	}
	return info(path.Clean(name), n), nil
}

// Symlink é só dos testes: põe em name um link para target. A pasta de name
// tem de existir e name, não; se não, é erro do teste, e ele para.
func (f *FS) Symlink(target, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key, err := f.walk(name)
	if _, taken := f.node(key); err != nil || taken || target == "" {
		panic(fmt.Sprintf("testkit: Symlink(%q, %q): %v", target, name, err))
	}
	f.files[key] = file{perm: fs.ModePerm, link: target}
}

func (f *FS) ReadFile(name string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	f.mu.Lock()
	defer f.mu.Unlock()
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

// WriteFile exige que a pasta do arquivo exista, como o real, que cria o
// temporário em filepath.Dir (o ".." resolvido no texto) antes de o kernel
// resolver o nome inteiro no rename.
func (f *FS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "" {
		return pathError("write", name, fs.ErrInvalid)
	}
	dir, err := f.walk(path.Dir(name))
	if err == nil {
		dir, err = f.follow(dir, new(int))
	}
	if err == nil {
		err = f.enter(dir)
	}
	if err != nil {
		return pathError("open", name, err)
	}
	key, err := f.walk(name)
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
	f.mu.Lock()
	defer f.mu.Unlock()
	// Com barra no fim, o kernel não remove um link, qualquer que seja o alvo.
	if _, last, _ := f.entry("remove", strings.TrimRight(name, "/")); strings.HasSuffix(name, "/") && last.link != "" {
		return pathError("remove", name, syscall.ENOTDIR)
	}
	key, n, err := f.entry("remove", name)
	if err != nil {
		return err
	}
	if err := refusedRemove(name, key); err != nil {
		return pathError("remove", name, err)
	}
	if n.dir && len(f.children(key)) > 0 {
		return pathError("remove", name, syscall.ENOTEMPTY)
	}
	delete(f.files, key)
	return nil
}

// refusedRemove recusa, como o kernel, a raiz e o caminho que termina em "."
// ou "..".
func refusedRemove(name, key string) error {
	trimmed := strings.TrimRight(name, "/")
	switch last := trimmed[strings.LastIndex(trimmed, "/")+1:]; {
	case last == "..":
		return syscall.ENOTEMPTY
	case key == "/":
		return syscall.EBUSY
	case last == ".":
		return syscall.EINVAL
	default:
		return nil
	}
}

func (f *FS) MkdirAll(name string, perm fs.FileMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mkdirAll(name, perm)
}

// mkdirAll segue o os.MkdirAll passo a passo: ele corta o caminho no último
// separador, cria antes o que sobra, e o erro que devolve depende disso.
func (f *FS) mkdirAll(name string, perm fs.FileMode) error {
	if _, n, err := f.lookup("stat", name); err == nil {
		if !n.dir {
			return pathError("mkdir", name, syscall.ENOTDIR)
		}
		return nil
	}
	trimmed := strings.TrimRight(name, "/")
	if parent := trimmed[:max(strings.LastIndex(trimmed, "/"), 0)]; parent != "" {
		if err := f.mkdirAll(parent, perm); err != nil {
			return err
		}
	}
	return f.mkdir(name, perm)
}

// mkdir é a chamada do kernel, que não olha a barra do fim: sobre um arquivo,
// "a/" é EEXIST. A pasta que já existe não é erro para o MkdirAll.
func (f *FS) mkdir(name string, perm fs.FileMode) error {
	trimmed := strings.TrimRight(name, "/")
	key, err := f.walk(trimmed)
	if err != nil {
		return pathError("mkdir", name, err)
	}
	if n, ok := f.node(key); ok && !n.dir {
		return pathError("mkdir", name, syscall.EEXIST)
	} else if !ok {
		f.files[key] = file{perm: perm & (fs.ModePerm | fs.ModeSticky), dir: true}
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
func (r readOnly) Lstat(name string) (fs.FileInfo, error)     { return r.f.Lstat(name) }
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
	if n.link != "" {
		mode |= fs.ModeSymlink
	}
	return fileInfo{name: path.Base(key), size: int64(len(n.data) + len(n.link)), mode: mode}
}

func (i fileInfo) Name() string       { return i.name }
func (i fileInfo) Size() int64        { return i.size }
func (i fileInfo) Mode() fs.FileMode  { return i.mode }
func (i fileInfo) ModTime() time.Time { return time.Time{} }
func (i fileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fileInfo) Sys() any           { return nil }

func (f *FS) snapshot() map[string]file {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]file, len(f.files))
	for p, fl := range f.files {
		fl.data = slices.Clone(fl.data)
		out[p] = fl
	}
	return out
}

// restored diz se end voltou a start. Só se toleram as pastas que o create
// criou (estão em created e não em start) e ficaram como ele as deixou.
// escolha do executor: o ADR 0026 não diz como o harness trata pastas.
func restored(start, created, end map[string]file) bool {
	want := maps.Clone(start)
	for p, n := range created {
		if _, old := start[p]; old || !n.dir {
			continue
		}
		if _, stays := end[p]; stays {
			want[p] = n
		}
	}
	return equal(end, want)
}

func equal(a, b map[string]file) bool {
	return maps.EqualFunc(a, b, func(x, y file) bool {
		return x.dir == y.dir && x.link == y.link && x.perm == y.perm && slices.Equal(x.data, y.data)
	})
}
