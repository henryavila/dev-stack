package tool

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	home    = "/home/pessoa"
	data    = home + "/.local/share/devstack"
	bashrc  = home + "/.bashrc"
	zshrc   = home + "/.zshrc"
	theirs  = "export EDITOR=vi\nalias ll='ls -l'" // sem quebra no fim
	current = "9.9.14"
	exe     = "o binário do mise"
)

var (
	errBoom = errors.New("falha posta pelo teste")
	errDead = errors.New("o processo morreu")
)

// node é o pedido; cada par chave e valor é um atributo.
func node(pairs ...string) domain.Resource {
	spec := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		spec[pairs[i]] = pairs[i+1]
	}
	return domain.Resource{Kind: domain.KindTool, ID: nodeID, Spec: spec}
}

func node22() domain.Resource { return node(domain.SpecMin, "22", domain.SpecBelow, "23") }

// entry é uma entrada do pacote; o tipo zero é arquivo comum.
type entry struct {
	name, body string
	kind       byte
	link       string
}

func pack(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	w := tar.NewWriter(z)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Linkname: e.link, Mode: 0o4777, Size: int64(len(e.body))}
		if e.kind == 0 {
			h.Typeflag = tar.TypeReg
		}
		err := w.WriteHeader(h)
		if _, bad := w.Write([]byte(e.body)); errors.Join(err, bad) != nil {
			t.Fatal(err, bad)
		}
	}
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// box é um host de mentira. Ele faz o papel do mise, do curl e do readlink, e
// é o FS: links são os atalhos, e at é a mudança em que o processo morre.
type box struct {
	host.FS
	t        *testing.T
	pkg      []byte
	rel      release
	have     []string          // node instalados
	next     string            // o que o próximo install põe
	broken   bool              // os node não rodam
	links    map[string]string // atalho e destino
	answer   map[string]host.Result
	fail     string // o comando que não roda
	calls    []host.Call
	writes   []string
	n, at    int
	onlyRead bool
	data     string
	spy      func(what string) // depois de cada leitura
	pipe     string            // o arquivo que é um pipe
	bad      string            // a operação do disco que falha: "ler /a"
}

func newBox(t *testing.T) *box {
	t.Helper()
	b := &box{
		FS: testkit.NewFS(), t: t, next: "22.21.1", links: map[string]string{}, data: data, spy: func(string) {}, answer: map[string]host.Result{},
		pkg: pack(t, entry{name: "mise/", kind: tar.TypeDir}, entry{name: "mise/README.md", body: "leia"}, entry{name: member, body: exe}),
	}
	b.trust()
	b.ok(b.FS.MkdirAll(home, 0o755))
	b.put(bashrc, theirs, 0o640)
	b.writes = nil
	return b
}

// trust fixa a soma do pacote que o curl entrega.
func (b *box) trust() {
	sum := sha256.Sum256(b.pkg)
	b.rel = release{version: current, url: "https://exemplo.test/mise.tar.gz", sum: hex.EncodeToString(sum[:])}
}

func (b *box) ok(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *box) put(name, text string, mode fs.FileMode) {
	b.t.Helper()
	b.ok(b.FS.WriteFile(name, []byte(text), mode))
}

// withMise deixa o host com o mise fixado e os node dados.
func (b *box) withMise(have ...string) *box {
	b.t.Helper()
	b.ok(b.FS.MkdirAll(data+"/bin", 0o755))
	b.put(data+"/bin/mise", exe, 0o755)
	b.have = have
	return b
}

func (b *box) text(name string) string {
	b.t.Helper()
	got, err := b.FS.ReadFile(name)
	b.ok(err)
	return string(got)
}

// files são os arquivos das pastas em que o provider grava, com o modo.
func (b *box) files() []string {
	b.t.Helper()
	var out []string
	for _, dir := range []string{home, data + "/bin", home + "/dot"} {
		entries, err := b.FS.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			b.t.Fatal(err)
		}
		for _, e := range entries {
			if e.Type().IsRegular() {
				name := path.Join(dir, e.Name())
				info, err := b.FS.Stat(name)
				b.ok(err)
				out = append(out, fmt.Sprintf("%s %v %q", name, info.Mode(), b.text(name)))
			}
		}
	}
	return out
}

func (b *box) real(name string) string {
	if to, ok := b.links[name]; ok {
		return to
	}
	return name
}

func (b *box) Stat(name string) (fs.FileInfo, error) {
	if b.bad == "ver "+name {
		return nil, errBoom
	}
	info, err := b.FS.Stat(b.real(name))
	if err == nil && b.pipe == name {
		return pipeInfo{info}, nil
	}
	return info, err
}

type pipeInfo struct{ fs.FileInfo }

func (pipeInfo) Mode() fs.FileMode { return fs.ModeNamedPipe | 0o644 }
func (b *box) ReadFile(name string) ([]byte, error) {
	defer b.spy("ler " + name)
	if b.pipe == name {
		b.t.Errorf("leu o pipe %s, e não voltaria", name)
	}
	if b.bad == "ler "+name {
		return nil, errBoom
	}
	return b.FS.ReadFile(b.real(name))
}
func (b *box) Remove(name string) error {
	return b.change(name, func() error { return b.FS.Remove(name) })
}
func (b *box) MkdirAll(name string, m fs.FileMode) error {
	return b.change(name, func() error { return b.FS.MkdirAll(name, m) })
}

// change conta uma mudança; a de número at é a da morte.
func (b *box) change(name string, do func() error) error {
	if b.onlyRead {
		b.t.Errorf("o Observe mudou %s", name)
	}
	b.writes = append(b.writes, name)
	if b.bad == "mudar "+name {
		return errBoom
	}
	if b.n++; b.at != 0 && b.n >= b.at {
		return errDead
	}
	return do()
}

// WriteFile morto no meio deixa o temporário do FS real, pela metade.
func (b *box) WriteFile(name string, text []byte, m fs.FileMode) error {
	err := b.change(name, func() error { return b.FS.WriteFile(name, text, m) })
	if errors.Is(err, errDead) && b.n == b.at {
		b.put(path.Dir(name)+"/.devstack-1234", string(text[:len(text)/2]), 0o600)
	}
	return err
}

type linkEntry struct{ fs.DirEntry }

func (linkEntry) Type() fs.FileMode { return fs.ModeSymlink }

func (b *box) ReadDir(name string) ([]fs.DirEntry, error) {
	defer b.spy("listar " + name)
	if b.bad == "listar "+name {
		return nil, errBoom
	}
	out, err := b.FS.ReadDir(name)
	for i, e := range out {
		if _, ok := b.links[path.Join(name, e.Name())]; ok {
			out[i] = linkEntry{e}
		}
	}
	return out, err
}

func (b *box) Observe(ctx context.Context, c host.Call) (host.Result, error) { return b.Run(ctx, c) }

func (b *box) Run(_ context.Context, c host.Call) (host.Result, error) {
	b.calls = append(b.calls, c)
	key := c.Argv[0]
	if key == program {
		key = c.Argv[1]
	}
	if c.Limit <= 0 || c.Root {
		b.t.Errorf("chamada sem limite ou de root: %+v", c)
	}
	if b.fail == key {
		return host.Result{}, errBoom
	}
	if res, ok := b.answer[key]; ok {
		return res, nil
	}
	said := ""
	switch key {
	case "--version":
		said = current + " linux-x64 (2026-12-14)\n"
	case "ls":
		var rows []string
		for _, v := range b.have {
			rows = append(rows, fmt.Sprintf(`{"version":%q,"installed":true,"active":false}`, v))
		}
		said = "[" + strings.Join(rows, ",") + "]"
	case "exec":
		if said = "v" + strings.TrimPrefix(c.Argv[2], "node@") + "\n"; b.broken {
			return host.Result{Code: 127, Stderr: []byte("libatomic.so.1: cannot open")}, nil
		}
	case "install":
		if err := b.change("o node", func() error { b.have = append(b.have, b.next); return nil }); err != nil {
			return host.Result{}, err
		}
	case "curl":
		said = string(b.pkg)
	case "readlink":
		said = b.links[c.Argv[3]] + "\n"
	}
	return host.Result{Stdout: []byte(said)}, nil
}

func (b *box) observe(r domain.Resource) (domain.State, error) {
	b.onlyRead = true
	defer func() { b.onlyRead = false }()
	o := NewObserver(host.ReadPorts{FS: b, Exec: b, Data: b.data, Home: home}).(observer)
	o.rel = b.rel
	return o.Observe(context.Background(), r)
}

func (b *box) apply(r domain.Resource) error {
	a := NewApplier(host.Ports{FS: b, Exec: b, Data: b.data, Home: home}).(applier)
	a.rel = b.rel
	return a.Apply(context.Background(), domain.Action{Effect: domain.EffectCreate, Resource: r})
}

// ran são as linhas de comando desde a última vez.
func (b *box) ran() []string {
	var out []string
	for _, c := range b.calls {
		out = append(out, strings.Join(c.Argv, " "))
	}
	b.calls = nil
	return out
}

func (b *box) wantRan(want ...string) {
	b.t.Helper()
	if got := b.ran(); !slices.Equal(got, want) {
		b.t.Errorf("rodou\n  %s\nquer\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// refused confere que err diz tudo de want.
func refused(t *testing.T, err error, want ...string) {
	t.Helper()
	for _, w := range want {
		if err == nil || !strings.Contains(err.Error(), w) {
			t.Errorf("erro = %v, quer %q", err, w)
		}
	}
}
