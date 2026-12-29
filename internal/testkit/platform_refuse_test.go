package testkit

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// testCert gera uma CA nova e a chave dela, em PEM.
func testCert(t *testing.T) (cert, key []byte) {
	t.Helper()
	cert, key, err := issue(&x509.Certificate{NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, nil, nil)
	must(t, err)
	return cert, key
}

// issue emite o certificado do modelo, assinado pela CA dada ou, sem ela, por
// ele mesmo.
func issue(tpl *x509.Certificate, caPEM, caKeyPEM []byte) (cert, key []byte, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	tpl.SerialNumber = big.NewInt(1)
	parent, signer := tpl, crypto.PrivateKey(priv)
	if caPEM != nil {
		pair, err := tls.X509KeyPair(caPEM, caKeyPEM)
		if err != nil {
			return nil, nil, err
		}
		parent, signer = pair.Leaf, pair.PrivateKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, parent, &priv.PublicKey, signer)
	if err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), err
}

// op é uma chamada à porta completa.
type op func(context.Context, *Platform) error

// failing tem uma chamada válida de cada método que devolve erro.
func failing(cert []byte) map[string]op {
	return map[string]op{
		"Package":     func(c context.Context, p *Platform) error { _, err := p.Package(c, "acl"); return err },
		"Service":     func(c context.Context, p *Platform) error { _, err := p.Service(c, "redis"); return err },
		"Site":        func(c context.Context, p *Platform) error { _, err := p.Site(c, siteID); return err },
		"CATrusted":   func(c context.Context, p *Platform) error { _, err := p.CATrusted(c, cert); return err },
		"Hosts":       func(c context.Context, p *Platform) error { _, err := p.Hosts(c); return err },
		"CanTraverse": func(c context.Context, p *Platform) error { _, err := p.CanTraverse(c, "/casa"); return err },

		"RefreshPackages": func(c context.Context, p *Platform) error { return p.RefreshPackages(c) },
		"InstallPackage":  func(c context.Context, p *Platform) error { return p.InstallPackage(c, "acl") },
		"InstallService":  func(c context.Context, p *Platform) error { return p.InstallService(c, "redis") },
		"StartService":    func(c context.Context, p *Platform) error { return p.StartService(c, "nginx") },
		"RemoveService":   func(c context.Context, p *Platform) error { return p.RemoveService(c, "nginx") },
		"WriteSite": func(c context.Context, p *Platform) error {
			return p.WriteSite(c, siteID, host.SiteFiles{Conf: []byte("x")})
		},
		"RemoveSite":    func(c context.Context, p *Platform) error { return p.RemoveSite(c, siteID) },
		"TrustCA":       func(c context.Context, p *Platform) error { return p.TrustCA(c, cert) },
		"UntrustCA":     func(c context.Context, p *Platform) error { return p.UntrustCA(c, cert) },
		"EditHosts":     func(c context.Context, p *Platform) error { return p.EditHosts(c, []string{siteID}, nil) },
		"AllowTraverse": func(c context.Context, p *Platform) error { return p.AllowTraverse(c, "/casa") },
	}
}

// TestPlatformFail prova, método a método, que Fail vale uma vez, só no método
// pedido, e que a chamada que falhou não muda nada. A cancelada não gasta o
// Fail nem muda nada.
func TestPlatformFail(t *testing.T) {
	cert, _ := testCert(t)
	all := failing(cert)
	if want := reflect.TypeFor[host.Platform]().NumMethod() - 2; len(all) != want { // menos ID e SitePaths
		t.Fatalf("%d métodos na tabela, quer %d", len(all), want)
	}
	boom := errors.New("quebrou")
	done, cancel := context.WithCancel(context.Background())
	cancel()
	for name, call := range all {
		t.Run(name, func(t *testing.T) {
			ctx, p := context.Background(), platformUp(t)
			p.Fail(name, boom)
			for other, fn := range all {
				if other != name {
					must(t, fn(ctx, platformWith(p)))
				}
			}
			before := p.snapshot()
			if err := call(done, p); !errors.Is(err, context.Canceled) {
				t.Errorf("cancelada = %v", err)
			}
			if err := call(ctx, p); !errors.Is(err, boom) {
				t.Errorf("primeira = %v, quer o erro do Fail", err)
			}
			if !before.equal(p.snapshot()) {
				t.Error("a chamada que falhou mudou o fake")
			}
			must(t, call(ctx, p))
		})
	}
}

// platformWith copia o fake, com as falhas pendentes: cada método é provado
// sobre o mesmo começo.
func platformWith(p *Platform) *Platform {
	out := NewPlatform(p.ID())
	out.state = p.snapshot()
	out.fail = maps.Clone(p.fail)
	return out
}

func TestPlatformFailInvalido(t *testing.T) {
	p := NewPlatform(domain.PlatformLinux)
	for _, name := range []string{"", "Installpackage", "ID", "SitePaths", "Fail"} {
		mustPanic(t, name, func() { p.Fail(name, errors.New("x")) })
	}
	mustPanic(t, "erro nulo", func() { p.Fail("Hosts", nil) })
}

// TestPlatformRecusa prova o que o real recusa. Nada muda numa recusa.
func TestPlatformRecusa(t *testing.T) {
	cert, key := testCert(t)
	otherCert, _ := testCert(t)
	files := func(c, k []byte) host.SiteFiles {
		return host.SiteFiles{Conf: []byte("x"), CertPEM: c, KeyPEM: k}
	}
	refused := map[string]op{
		"mesmo nome nos dois lados": func(c context.Context, p *Platform) error {
			return p.EditHosts(c, []string{"a.test", "b.test"}, []string{"b.test"})
		},
		"site sem conf":          writeSite(siteID, host.SiteFiles{}),
		"certificado sem chave":  writeSite(siteID, files(cert, nil)),
		"chave sem certificado":  writeSite(siteID, files(nil, key)),
		"chave de outro":         writeSite(siteID, files(otherCert, key)),
		"certificado que não é":  writeSite(siteID, files([]byte("x"), key)),
		"start sem instalar":     func(c context.Context, p *Platform) error { return p.StartService(c, "redis") },
		"remoção sem instalar":   func(c context.Context, p *Platform) error { return p.RemoveService(c, "redis") },
		"sem candidata: serviço": noCandidate(func(c context.Context, p *Platform) error { return p.InstallService(c, "redis") }),
		"sem candidata: pacote":  noCandidate(func(c context.Context, p *Platform) error { return p.InstallPackage(c, "redis-server") }),
	}
	for _, name := range []string{"", "-", "a", "nginx-", "-y", "Nginx", "a b", "a*", "acl/x", "acl=1", "acl\n"} {
		refused["pacote "+name] = func(c context.Context, p *Platform) error { return p.InstallPackage(c, name) }
		refused["ver pacote "+name] = func(c context.Context, p *Platform) error { _, err := p.Package(c, name); return err }
	}
	for _, id := range []string{"", "mysql", "redis-server", "nginx.service"} {
		refused["serviço "+id] = func(c context.Context, p *Platform) error { return p.InstallService(c, id) }
		refused["ver serviço "+id] = func(c context.Context, p *Platform) error { _, err := p.Service(c, id); return err }
		refused["subir "+id] = func(c context.Context, p *Platform) error { return p.StartService(c, id) }
		refused["parar "+id] = func(c context.Context, p *Platform) error { return p.RemoveService(c, id) }
	}
	for _, id := range []string{"", "site", "a.com", ".test", "test", "A.test", "../a.test", "a.test/..", "a b.test", "-a.test", "a.test\n", "a.test."} {
		refused["gravar "+id] = writeSite(id, files(nil, nil))
		refused["ver site "+id] = func(c context.Context, p *Platform) error { _, err := p.Site(c, id); return err }
		refused["tirar site "+id] = func(c context.Context, p *Platform) error { return p.RemoveSite(c, id) }
		refused["somar "+id] = func(c context.Context, p *Platform) error { return p.EditHosts(c, []string{"b.test", id}, nil) }
		refused["tirar "+id] = func(c context.Context, p *Platform) error { return p.EditHosts(c, []string{"b.test"}, []string{id}) }
	}
	for _, dir := range []string{"", ".", "casa", "-R"} {
		refused["travessia "+dir] = func(c context.Context, p *Platform) error { return p.AllowTraverse(c, dir) }
		refused["ver travessia "+dir] = func(c context.Context, p *Platform) error { _, err := p.CanTraverse(c, dir); return err }
	}
	allRefused(t, refused, key)
}

// TestPlatformRecusaCA prova o que nenhuma das três aceita, e o que só o
// TrustCA recusa.
func TestPlatformRecusaCA(t *testing.T) {
	cert, key := testCert(t)
	otherCert, _ := testCert(t)
	refused := map[string]op{}
	for name, ca := range badCAs(cert, key, otherCert) {
		refused["confiar "+name] = func(c context.Context, p *Platform) error { return p.TrustCA(c, ca) }
		refused["desconfiar "+name] = func(c context.Context, p *Platform) error { return p.UntrustCA(c, ca) }
		refused["ver ca "+name] = func(c context.Context, p *Platform) error { _, err := p.CATrusted(c, ca); return err }
	}
	for name, tpl := range notCAs() {
		leaf, _, err := issue(tpl, nil, nil)
		must(t, err)
		refused["confiar "+name] = func(c context.Context, p *Platform) error { return p.TrustCA(c, leaf) }
	}
	allRefused(t, refused, key)
}

func allRefused(t *testing.T, refused map[string]op, key []byte) {
	t.Helper()
	for name, call := range refused {
		t.Run(name, func(t *testing.T) {
			p := platformUp(t)
			before := p.snapshot()
			err := call(context.Background(), p)
			if err == nil {
				t.Error("não recusou")
			} else if strings.Contains(err.Error(), string(key)) {
				t.Error("o erro mostra a chave")
			}
			if !before.equal(p.snapshot()) {
				t.Error("a recusa mudou o fake")
			}
		})
	}
}

// badCAs é o que não é um certificado PEM só.
func badCAs(cert, key, other []byte) map[string][]byte {
	return map[string][]byte{
		"vazia":          nil,
		"texto":          []byte("x"),
		"chave":          key,
		"duas":           slices.Concat(cert, other),
		"rótulo":         bytes.ReplaceAll(cert, []byte("CERTIFICATE"), []byte("OUTRO")),
		"antes":          slices.Concat([]byte("nota\n"), cert),
		"depois":         slices.Concat(cert, []byte("nota\n")),
		"quebrada antes": slices.Concat([]byte("-----BEGIN PRIVATE KEY-----\n"), cert),
		"cabeçalho":      bytes.Replace(cert, []byte("-----\n"), []byte("-----\nNota: x\n\n"), 1),
		"lixo":           pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("x")}),
	}
}

// notCAs são certificados que não são de uma CA que assina.
func notCAs() map[string]*x509.Certificate {
	return map[string]*x509.Certificate{
		"de site":   {BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign},
		"sem uso":   {BasicConstraintsValid: true, IsCA: true},
		"outro uso": {BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCRLSign},
	}
}

func writeSite(id string, f host.SiteFiles) op {
	return func(c context.Context, p *Platform) error { return p.WriteSite(c, id, f) }
}

// noCandidate roda a chamada num host em que o repositório não tem o pacote.
func noCandidate(call op) op {
	return func(c context.Context, p *Platform) error {
		p.candidates["redis"] = ""
		return call(c, p)
	}
}

// TestPlatformSiteSemNginx prova que o site só entra com o nginx de pé: o real
// roda nginx -t e recarrega (ADR 0028, item 2). Remover não depende disso.
func TestPlatformSiteSemNginx(t *testing.T) {
	ctx, p := context.Background(), platformUp(t)
	write := writeSite(siteID, host.SiteFiles{Conf: []byte("x")})
	if write(ctx, NewPlatform(domain.PlatformLinux)) == nil {
		t.Error("gravou sem nginx instalado")
	}
	must(t, write(ctx, p), p.RemoveService(ctx, "nginx"))
	if write(ctx, p) == nil {
		t.Error("gravou com o nginx parado")
	}
	must(t, p.RemoveSite(ctx, siteID))
}

// TestPlatformCopias prova que quem entrega ou recebe bytes e listas não
// alcança o estado do fake.
func TestPlatformCopias(t *testing.T) {
	ctx, p := context.Background(), platformUp(t)
	cert, key := testCert(t)
	ca := slices.Clone(cert)
	in := host.SiteFiles{Conf: []byte("conf"), CertPEM: slices.Clone(cert), KeyPEM: slices.Clone(key)}
	names := []string{"a.test", "b.test"}
	must(t, p.WriteSite(ctx, siteID, in), p.TrustCA(ctx, ca), p.EditHosts(ctx, names, nil))
	before := p.snapshot()
	in.Conf[0], in.CertPEM[0], in.KeyPEM[0], ca[0], names[0] = 'X', 'X', 'X', 'X', "x.test"
	for range 2 {
		st, err := p.Site(ctx, siteID)
		must(t, err)
		if string(st.Conf) != "conf" || !bytes.Equal(st.CertPEM, cert) {
			t.Fatalf("Site = %+v", st)
		}
		hosts, err := p.Hosts(ctx)
		must(t, err)
		if !slices.Equal(hosts, []string{"a.test", "b.test"}) {
			t.Fatalf("Hosts = %q", hosts)
		}
		st.Conf[0], st.CertPEM[0], hosts[0] = 'Y', 'Y', "y.test"
	}
	if ok, err := p.CATrusted(ctx, cert); err != nil || !ok {
		t.Errorf("CATrusted = %v, %v", ok, err)
	}
	if !before.equal(p.snapshot()) {
		t.Error("o estado mudou por fora")
	}
}

// TestPlatformReadOnly prova que a porta de leitura vê o mesmo estado e o mesmo
// Fail, e não tem método além dos da interface.
func TestPlatformReadOnly(t *testing.T) {
	ctx, p := context.Background(), platformUp(t)
	ro := p.ReadOnly()
	if _, ok := ro.(host.Platform); ok {
		t.Error("ReadOnly vira host.Platform")
	}
	if got, want := reflect.TypeOf(ro).NumMethod(), reflect.TypeFor[host.ReadPlatform]().NumMethod(); got != want {
		t.Errorf("a porta de leitura tem %d métodos, quer %d", got, want)
	}
	cert, _ := testCert(t)
	must(t, p.InstallPackage(ctx, "acl"), p.EditHosts(ctx, []string{"a.test"}, nil), p.TrustCA(ctx, cert),
		p.WriteSite(ctx, siteID, host.SiteFiles{Conf: []byte("x")}), p.AllowTraverse(ctx, "/casa"))
	pkg, errPkg := ro.Package(ctx, "acl")
	site, errSite := ro.Site(ctx, siteID)
	ca, errCA := ro.CATrusted(ctx, cert)
	hosts, errHosts := ro.Hosts(ctx)
	dir, errDir := ro.CanTraverse(ctx, "/casa")
	must(t, errPkg, errSite, errCA, errHosts, errDir)
	if !pkg.Installed || !service(t, ro, "nginx").Active || !site.Exists || !ca || len(hosts) != 1 || !dir {
		t.Errorf("leitura = %+v %+v %v %q %v", pkg, site, ca, hosts, dir)
	}
	cert1, key1 := p.SitePaths(siteID)
	if cert2, key2 := ro.SitePaths(siteID); cert1 != cert2 || key1 != key2 {
		t.Errorf("SitePaths = %q %q", cert2, key2)
	}
	boom := errors.New("quebrou")
	p.Fail("Hosts", boom)
	if _, err := ro.Hosts(ctx); !errors.Is(err, boom) {
		t.Errorf("Fail na leitura = %v", err)
	}
	if _, err := p.Hosts(ctx); err != nil {
		t.Errorf("Fail valeu duas vezes: %v", err)
	}
}
