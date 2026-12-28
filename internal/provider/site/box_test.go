package site_test

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io/fs"
	"path"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider/ca"
	"github.com/henryavila/dev-stack/internal/provider/site"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	home = "/home/pessoa"
	data = home + "/.local/share/devstack"
	root = home + "/meu app/public"
	id   = "a.test"
	www  = "www.a.test"
	day  = 24 * time.Hour
)

// ask é o pedido de exemplo; cada par chave e valor troca um atributo.
func ask(change ...string) domain.Resource {
	spec := map[string]string{"domain": id, "aliases": www, "root": root, "template": "static", "https": "redirect"}
	for i := 0; i < len(change); i += 2 {
		spec[change[i]] = change[i+1]
	}
	return domain.Resource{Kind: domain.KindSite, ID: spec["domain"], Spec: spec}
}

// box é um host de mentira com a CA, o nginx de pé e a raiz do site.
type box struct {
	t     *testing.T
	fs    *testkit.FS
	p     *testkit.Platform
	clock *testkit.Clock
	rw    host.Ports // o que o provider recebe
}

func newBox(t *testing.T) *box {
	t.Helper()
	b := &box{
		t: t, fs: testkit.NewFS(), p: testkit.NewPlatform(domain.PlatformLinux),
		clock: testkit.NewClock(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)),
	}
	b.rw = host.Ports{FS: b.fs, Platform: b.p, Clock: b.clock, Data: data, Home: home}
	b.ok(errors.Join(b.fs.MkdirAll(root, 0o755), b.p.InstallService(context.Background(), "nginx")))
	b.newCA()
	return b
}

func (b *box) ok(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

// newCA troca a CA, pelo provider dela.
func (b *box) newCA() {
	b.t.Helper()
	r := domain.Resource{Kind: domain.KindCA, ID: "local"}
	for _, e := range []domain.Effect{domain.EffectDestructive, domain.EffectCreate} {
		b.ok(ca.NewApplier(host.Ports{FS: b.fs, Platform: b.p, Clock: b.clock, Data: data}).
			Apply(context.Background(), domain.Action{Effect: e, Resource: r}))
	}
}

func (b *box) apply(e domain.Effect, r domain.Resource) error {
	return site.NewApplier(b.rw).Apply(context.Background(), domain.Action{Effect: e, Resource: r})
}

func (b *box) observe(r domain.Resource) (domain.State, error) {
	ro := host.ReadPorts{FS: b.rw.FS, Platform: b.p.ReadOnly(), Clock: b.clock, Data: data, Home: home}
	return site.NewObserver(ro).Observe(context.Background(), r)
}

func (b *box) see(r domain.Resource) domain.State {
	b.t.Helper()
	st, err := b.observe(r)
	b.ok(err)
	return st
}

func (b *box) site() host.SiteState {
	b.t.Helper()
	st, err := b.p.Site(context.Background(), id)
	b.ok(err)
	return st
}

func (b *box) hosts() []string {
	b.t.Helper()
	names, err := b.p.Hosts(context.Background())
	b.ok(err)
	return names
}

func (b *box) open(dir string) bool {
	b.t.Helper()
	yes, err := b.p.CanTraverse(context.Background(), dir)
	b.ok(err)
	return yes
}

func (b *box) read(name string) []byte {
	b.t.Helper()
	text, err := b.fs.ReadFile(path.Join(data, "ca", name))
	b.ok(err)
	return text
}

func (b *box) cert(text []byte) *x509.Certificate {
	b.t.Helper()
	block, _ := pem.Decode(text)
	if block == nil {
		b.t.Fatal("sem certificado")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	b.ok(err)
	return cert
}

// linked é o disco em que uma pasta é um link.
type linked struct {
	host.FS
	name string
}

type linkEntry struct{ fs.DirEntry }

func (linkEntry) Type() fs.FileMode { return fs.ModeSymlink }
func (linkEntry) IsDir() bool       { return false }

func (l linked) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := l.FS.ReadDir(name)
	for i, e := range entries {
		if path.Join(name, e.Name()) == l.name {
			entries[i] = linkEntry{e}
		}
	}
	return entries, err
}

var errDead = errors.New("o processo morreu")

// mortal morre na mudança de número at: antes dela ou, com late, logo depois.
// Guarda a ordem do que foi pedido e a última chave.
type mortal struct {
	host.Platform
	n, at int
	late  bool
	calls []string
	key   []byte
}

func (m *mortal) step(name string, do func() error) error {
	m.n++
	m.calls = append(m.calls, name)
	switch {
	case m.at == 0 || m.n < m.at:
		return do()
	case m.n == m.at && m.late:
		_ = do()
	}
	return errDead
}

func (m *mortal) AllowTraverse(ctx context.Context, dir string) error {
	return m.step("travessia "+dir, func() error { return m.Platform.AllowTraverse(ctx, dir) })
}

func (m *mortal) WriteSite(ctx context.Context, name string, f host.SiteFiles) error {
	m.key = f.KeyPEM
	return m.step("site "+name, func() error { return m.Platform.WriteSite(ctx, name, f) })
}

func (m *mortal) RemoveSite(ctx context.Context, name string) error {
	return m.step("tira "+name, func() error { return m.Platform.RemoveSite(ctx, name) })
}

func (m *mortal) EditHosts(ctx context.Context, add, remove []string) error {
	return m.step("hosts", func() error { return m.Platform.EditHosts(ctx, add, remove) })
}
