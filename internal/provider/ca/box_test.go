package ca_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider/ca"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const (
	data     = "/home/pessoa/.local/share/devstack"
	dir      = data + "/ca"
	certFile = dir + "/ca.crt"
	keyFile  = dir + "/ca.key"
	day      = 24 * time.Hour
)

func start() time.Time { return time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC) }

func local() domain.Resource { return domain.Resource{Kind: domain.KindCA, ID: "local"} }

// box é um host de mentira em que o processo pode morrer no meio.
type box struct {
	t     *testing.T
	fs    *testkit.FS
	p     *testkit.Platform
	clock *testkit.Clock
}

func newBox(t *testing.T) box {
	t.Helper()
	return box{t, testkit.NewFS(), testkit.NewPlatform(domain.PlatformLinux), testkit.NewClock(start())}
}

func (b box) ports() host.Ports {
	return host.Ports{FS: b.fs, Platform: b.p, Clock: b.clock, Data: data}
}

func apply(rw host.Ports, e domain.Effect, r domain.Resource) error {
	return ca.NewApplier(rw).Apply(context.Background(), domain.Action{Effect: e, Resource: r})
}

func (b box) create() {
	b.t.Helper()
	b.ok(apply(b.ports(), domain.EffectCreate, local()))
}

func (b box) ok(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b box) observe(r domain.Resource) (domain.State, error) {
	ro := host.ReadPorts{FS: b.fs.ReadOnly(), Platform: b.p.ReadOnly(), Clock: b.clock, Data: data}
	return ca.NewObserver(ro).Observe(context.Background(), r)
}

func (b box) exists(what string, want bool) {
	b.t.Helper()
	if st, err := b.observe(local()); err != nil || st.Exists != want || len(st.Spec) != 0 {
		b.t.Errorf("%s: %+v, %v; quer Exists = %v", what, st, err, want)
	}
}

func (b box) read(name string) []byte {
	b.t.Helper()
	out, err := b.fs.ReadFile(name)
	b.ok(err)
	return out
}

func (b box) write(name string, content []byte, perm fs.FileMode) {
	b.t.Helper()
	b.ok(errors.Join(b.fs.MkdirAll(dir, 0o700), b.fs.WriteFile(name, content, perm)))
}

func (b box) trusts(cert []byte) bool {
	b.t.Helper()
	yes, err := b.p.CATrusted(context.Background(), cert)
	b.ok(err)
	return yes
}

// pair lê o par do disco.
func (b box) pair() (*x509.Certificate, *ecdsa.PrivateKey) {
	b.t.Helper()
	certBlock, _ := pem.Decode(b.read(certFile))
	keyBlock, _ := pem.Decode(b.read(keyFile))
	if certBlock == nil || keyBlock == nil || keyBlock.Type != "PRIVATE KEY" {
		b.t.Fatal("o par não está em PEM")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	b.ok(err)
	key, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	b.ok(err)
	return cert, key.(*ecdsa.PrivateKey)
}

// issue assina tmpl; sem parent, com a própria chave.
func issue(t *testing.T, tmpl, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, key.Public(), parentKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func certPEM(cert *x509.Certificate) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
}

func keyPEM(t *testing.T, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

var errDead = errors.New("o processo morreu")

// mortal conta o que muda o host. Na mudança de número at, o processo morre:
// antes dela ou, com late, logo depois. Morto, nada mais acontece.
type mortal struct {
	host.FS
	host.Platform
	n, at int
	late  bool
}

func (m *mortal) step(do func() error) error {
	m.n++
	switch {
	case m.n < m.at:
		return do()
	case m.n == m.at && m.late:
		_ = do()
	}
	return errDead
}

// WriteFile que morre deixa o temporário do real, com o conteúdo.
func (m *mortal) WriteFile(name string, content []byte, perm fs.FileMode) error {
	if m.n+1 == m.at && !m.late {
		_ = m.FS.WriteFile(dir+"/.devstack-1", content, perm)
	}
	return m.step(func() error { return m.FS.WriteFile(name, content, perm) })
}

func (m *mortal) MkdirAll(name string, perm fs.FileMode) error {
	return m.step(func() error { return m.FS.MkdirAll(name, perm) })
}

func (m *mortal) Remove(name string) error { return m.step(func() error { return m.FS.Remove(name) }) }

func (m *mortal) TrustCA(ctx context.Context, cert []byte) error {
	return m.step(func() error { return m.Platform.TrustCA(ctx, cert) })
}

func (m *mortal) UntrustCA(ctx context.Context, cert []byte) error {
	return m.step(func() error { return m.Platform.UntrustCA(ctx, cert) })
}

// dying são as portas de um processo que morre na mudança at.
func (b box) dying(at int, late bool) (host.Ports, *mortal) {
	m := &mortal{FS: b.fs, Platform: b.p, at: at, late: late}
	rw := b.ports()
	rw.FS, rw.Platform = m, m
	return rw, m
}
