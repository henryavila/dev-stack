package ca_test

import (
	"bytes"
	"context"
	"crypto/elliptic"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Os campos do ADR 0028, item 3, e os modos dos arquivos.
func TestCACampos(t *testing.T) {
	b := newBox(t)
	b.exists("antes", false)
	b.create()
	b.exists("depois", true)
	cert, key := b.pair()
	if cert.Subject.CommonName != "devstack local CA" || !cert.IsCA || !cert.BasicConstraintsValid ||
		cert.MaxPathLen != 0 || !cert.MaxPathLenZero || cert.KeyUsage != x509.KeyUsageCertSign|x509.KeyUsageCRLSign ||
		!cert.PermittedDNSDomainsCritical || !slices.Equal(cert.PermittedDNSDomains, []string{"test"}) {
		t.Errorf("campos da CA: %+v", cert)
	}
	if key.Curve != elliptic.P256() || !key.PublicKey.Equal(cert.PublicKey) || cert.SerialNumber.BitLen() < 64 {
		t.Errorf("a chave não é a P-256 do certificado, ou a série é curta (%d bits)", cert.SerialNumber.BitLen())
	}
	if !cert.NotAfter.Equal(start().AddDate(10, 0, 0)) || cert.NotBefore.After(start()) {
		t.Errorf("validade: %v a %v", cert.NotBefore, cert.NotAfter)
	}
	for name, want := range map[string]fs.FileMode{dir: 0o700, certFile: 0o644, keyFile: 0o600} {
		if info, err := b.fs.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v, quer %v", name, info.Mode(), err, want)
		}
	}
	if !bytes.Equal(b.read(certFile), certPEM(cert)) || !b.trusts(b.read(certFile)) {
		t.Error("ca.crt não é só o certificado, ou o host não confia nele")
	}
}

// A CA só vale para .test, e não assina outra CA.
func TestCARestrita(t *testing.T) {
	b := newBox(t)
	b.create()
	parent, key := b.pair()
	leaf := func() *x509.Certificate {
		return &x509.Certificate{SerialNumber: big.NewInt(7), NotBefore: start(), NotAfter: start().Add(day), BasicConstraintsValid: true}
	}
	accepts := func(cert *x509.Certificate, name string, middle *x509.CertPool) bool {
		roots := x509.NewCertPool()
		roots.AddCert(parent)
		_, err := cert.Verify(x509.VerifyOptions{Roots: roots, Intermediates: middle, DNSName: name, CurrentTime: start()})
		return err == nil
	}
	for name, want := range map[string]bool{
		"a.test": true, "x.y.test": true, "exemplo.com": false, "atest": false, "a.test.com": false, "192.0.2.1": false, "2001:db8::1": false,
	} {
		tmpl := leaf()
		if ip, err := netip.ParseAddr(name); err == nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip.AsSlice())
		} else {
			tmpl.DNSNames = []string{name}
		}
		cert, _ := issue(t, tmpl, parent, key)
		if got := accepts(cert, name, nil); got != want {
			t.Errorf("%s aceito: %v, quer %v", name, got, want)
		}
	}
	tmpl := leaf()
	tmpl.IsCA, tmpl.KeyUsage = true, x509.KeyUsageCertSign
	tmpl.Subject.CommonName = "outra CA"
	second, secondKey := issue(t, tmpl, parent, key)
	tmpl = leaf()
	tmpl.DNSNames = []string{"a.test"}
	cert, _ := issue(t, tmpl, second, secondKey)
	middle := x509.NewCertPool()
	middle.AddCert(second)
	if accepts(cert, "a.test", middle) {
		t.Error("a CA assinou outra CA")
	}
}

// loose é uma CA sem a restrição de nomes, no resto igual.
func loose(t *testing.T) (cert, key []byte) {
	t.Helper()
	parsed, k := issue(t, &x509.Certificate{
		SerialNumber: big.NewInt(9), NotBefore: start(), NotAfter: start().AddDate(10, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}, nil, nil)
	return certPEM(parsed), keyPEM(t, k)
}

// O que não é a CA inteira não existe, e o create conserta. A chave só troca
// quando a que há não serve: trocá-la derruba a confiança de quem já a tem.
func TestCAConserta(t *testing.T) {
	remove := func(name string) func(b box) { return func(b box) { b.ok(b.fs.Remove(name)) } }
	other := newBox(t)
	other.create()
	for _, c := range []struct {
		name  string
		spoil func(b box)
		same  bool // a chave fica
	}{
		{"sem confiança", func(b box) { b.ok(b.p.UntrustCA(context.Background(), b.read(certFile))) }, true},
		{"o host confia em outra", func(b box) { b.ok(b.p.TrustCA(context.Background(), other.read(certFile))) }, true},
		{"chave aberta", func(b box) { b.write(keyFile, b.read(keyFile), 0o644) }, true},
		{"chave no certificado", func(b box) { b.write(certFile, slices.Concat(b.read(certFile), b.read(keyFile)), 0o644) }, true},
		{"sem chave", remove(keyFile), false},
		{"sem certificado", remove(certFile), false},
		{"par trocado", func(b box) { b.write(keyFile, other.read(keyFile), 0o600) }, false},
		{"chave ilegível", func(b box) { b.write(keyFile, []byte("x"), 0o600) }, false},
		{"certificado ilegível", func(b box) { b.write(certFile, []byte("x"), 0o644) }, false},
		{"certificado que não se lê", func(b box) {
			b.write(certFile, []byte("-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"), 0o644)
		}, false},
		{"sem a restrição de nomes", func(b box) {
			cert, key := loose(t)
			b.write(certFile, cert, 0o644)
			b.write(keyFile, key, 0o600)
			b.ok(b.p.TrustCA(context.Background(), cert))
		}, false},
		{"vence em 89 dias", func(b box) { b.clock.Advance(b.untilEnd() - 89*day) }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newBox(t)
			b.create()
			_, before := b.pair()
			c.spoil(b)
			b.exists("estragada", false)
			b.create()
			b.exists("consertada", true)
			cert, after := b.pair()
			if before.Equal(after) != c.same || !after.PublicKey.Equal(cert.PublicKey) {
				t.Errorf("a chave ficou: %v, quer %v", before.Equal(after), c.same)
			}
			info, err := b.fs.Stat(keyFile)
			if err != nil || info.Mode().Perm() != 0o600 || !bytes.Equal(b.read(certFile), certPEM(cert)) {
				t.Errorf("arquivos: %v %v", info, err)
			}
		})
	}
}

// untilEnd é quanto falta para a CA vencer.
func (b box) untilEnd() time.Duration {
	b.t.Helper()
	cert, _ := b.pair()
	return cert.NotAfter.Sub(b.clock.Now())
}

// A CA que está como o pedido não muda, nem a 90 dias do fim.
func TestCAIgual(t *testing.T) {
	b := newBox(t)
	b.create()
	b.clock.Advance(b.untilEnd() - 90*day)
	b.exists("a 90 dias do fim", true)
	cert, key := b.read(certFile), b.read(keyFile)
	b.create()
	if !bytes.Equal(cert, b.read(certFile)) || !bytes.Equal(key, b.read(keyFile)) {
		t.Error("o segundo create trocou a CA")
	}
}

// O processo morre em cada mudança; o create seguinte termina com um par só, e
// a CA velha sai do host.
func TestCAQueda(t *testing.T) {
	for _, c := range []struct {
		name string
		old  bool // há uma CA que vence logo
	}{{"nova", false}, {"troca", true}} {
		for _, late := range []bool{false, true} {
			for at, done := 1, false; !done; at++ {
				if at > 30 {
					t.Fatal("o create não termina")
				}
				b := newBox(t)
				var old []byte
				if c.old {
					b.create()
					b.clock.Advance(b.untilEnd() - day)
					old = b.read(certFile)
				}
				rw, m := b.dying(at, late)
				err := apply(rw, domain.EffectCreate, local())
				if done = m.n < at; done != (err == nil) {
					t.Errorf("%s, morte em %d: %v", c.name, at, err)
				}
				if !done && !late {
					b.exists(fmt.Sprintf("%s, morte em %d", c.name, at), false)
				}
				b.create()
				b.exists(fmt.Sprintf("%s, depois da morte em %d", c.name, at), true)
				cert, key := b.pair()
				entries, err := b.fs.ReadDir(dir)
				if err != nil || len(entries) != 2 || !key.PublicKey.Equal(cert.PublicKey) || old != nil && b.trusts(old) {
					t.Errorf("%s, morte em %d: %v %v, confia na velha: %v", c.name, at, entries, err, old != nil && b.trusts(old))
				}
			}
		}
	}
}

// Nem numa morte no meio da troca o host fica com a confiança numa CA que a
// remoção não conhece.
func TestCARemoveDepoisDaQueda(t *testing.T) {
	for _, late := range []bool{false, true} {
		for at := 1; at <= 8; at++ {
			b := newBox(t)
			b.create()
			b.clock.Advance(b.untilEnd() - day)
			old := b.read(certFile)
			rw, _ := b.dying(at, late)
			_ = apply(rw, domain.EffectCreate, local())
			b.ok(apply(b.ports(), domain.EffectDestructive, local()))
			if b.trusts(old) {
				t.Errorf("morte em %d: sobrou a confiança na CA velha", at)
			}
		}
	}
}

func TestCARemocao(t *testing.T) {
	gone := func(b box, what string) {
		if _, err := b.fs.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: sobrou a pasta: %v", what, err)
		}
	}
	for _, late := range []bool{false, true} {
		for at, done := 1, false; !done; at++ {
			b := newBox(t)
			b.create()
			cert := b.read(certFile)
			b.write(dir+"/.devstack-9", b.read(keyFile), 0o600)
			rw, m := b.dying(at, late)
			err := apply(rw, domain.EffectDestructive, local())
			if done = m.n < at; done != (err == nil) {
				t.Errorf("morte em %d: %v", at, err)
			}
			for range 2 {
				b.ok(apply(b.ports(), domain.EffectDestructive, local()))
			}
			if gone(b, fmt.Sprintf("morte em %d", at)); b.trusts(cert) {
				t.Errorf("morte em %d: o host ainda confia", at)
			}
		}
	}
	b := newBox(t)
	b.create()
	b.write(dir+"/nota.txt", []byte("de alguém"), 0o600)
	b.ok(apply(b.ports(), domain.EffectDestructive, local()))
	if entries, err := b.fs.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("a remoção mexeu no que não é dela: %v %v", entries, err)
	}
}

// Sem o certificado legível não se sabe em que CA o host confia: a remoção para
// antes de apagar, e o create destrava.
func TestCARemocaoSemCertificado(t *testing.T) {
	b := newBox(t)
	b.create()
	b.write(certFile, []byte("x"), 0o644)
	err := apply(b.ports(), domain.EffectDestructive, local())
	if err == nil || !strings.Contains(err.Error(), "devstack install") || len(b.read(keyFile)) == 0 {
		t.Errorf("remoção: %v", err)
	}
	b.create()
	b.ok(apply(b.ports(), domain.EffectDestructive, local()))
}

// O relógio atrasado não é motivo para trocar a CA.
func TestCARelogioAtrasado(t *testing.T) {
	b := newBox(t)
	b.create()
	before := b.read(keyFile)
	b.clock.Advance(-48 * time.Hour)
	_, errSee := b.observe(local())
	for what, err := range map[string]error{"Observe": errSee, "create": apply(b.ports(), domain.EffectCreate, local())} {
		if err == nil || !strings.Contains(err.Error(), "relógio") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if !bytes.Equal(before, b.read(keyFile)) {
		t.Error("o create trocou a chave")
	}
}

// A porta não muda o modo de uma pasta que já existe: com ela aberta, nenhuma
// chave é gravada.
func TestCAPastaAberta(t *testing.T) {
	b := newBox(t)
	b.ok(b.fs.MkdirAll(dir, 0o755))
	if err := apply(b.ports(), domain.EffectCreate, local()); err == nil || !strings.Contains(err.Error(), "chmod 700") {
		t.Errorf("create: %v", err)
	}
	if entries, err := b.fs.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("gravou numa pasta aberta: %v %v", entries, err)
	}
}
