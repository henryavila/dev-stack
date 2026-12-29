package site_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

//go:embed testdata/*.conf
var confs embed.FS

func golden(t *testing.T, name string) []byte {
	t.Helper()
	text, err := confs.ReadFile("testdata/" + name + ".conf")
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// O .conf, o certificado, os nomes e a travessia de cada modo; e o que ficou
// pronto não muda de novo.
func TestSiteModos(t *testing.T) {
	for _, https := range []string{"redirect", "both", "off"} {
		b, want := newBox(t), ask("https", https)
		if st := b.see(want); st.Exists || len(st.Spec) != 0 {
			t.Errorf("%s: antes: %+v", https, st)
		}
		b.ok(b.apply(domain.EffectCreate, want))
		st := b.site()
		if got := golden(t, https); !bytes.Equal(st.Conf, got) {
			t.Errorf("%s:\n%s\nquer\n%s", https, st.Conf, got)
		}
		if https == "off" && len(st.CertPEM) != 0 {
			t.Error("off com certificado")
		}
		if got := b.hosts(); !slices.Equal(got, []string{id, www}) {
			t.Errorf("%s: hosts = %v", https, got)
		}
		for dir, open := range map[string]bool{"/home": false, home: true, path.Dir(root): true, root: true, home + "/.local": false} {
			if b.open(dir) != open {
				t.Errorf("%s: travessia de %s = %v", https, dir, !open)
			}
		}
		if st := b.see(want); !st.Exists || !maps.Equal(st.Spec, want.Spec) {
			t.Errorf("%s: depois: %+v", https, st)
		}
		b.ok(b.apply(domain.EffectRewrite, want))
		if after := b.site(); !bytes.Equal(after.CertPEM, st.CertPEM) || !bytes.Equal(after.Conf, st.Conf) {
			t.Errorf("%s: gravou de novo o site que já estava certo", https)
		}
	}
}

// Os campos do ADR 0028, item 3; e o certificado não serve para mais nada.
func TestSiteCertificado(t *testing.T) {
	b := newBox(t)
	b.ok(b.apply(domain.EffectCreate, ask()))
	cert, parent := b.cert(b.site().CertPEM), b.cert(b.read("ca.crt"))
	key, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() || key.Equal(parent.PublicKey) || cert.SerialNumber.BitLen() < 64 {
		t.Errorf("chave %T, série de %d bits", cert.PublicKey, cert.SerialNumber.BitLen())
	}
	if !slices.Equal(cert.DNSNames, []string{id, www}) || len(cert.IPAddresses)+len(cert.EmailAddresses)+len(cert.URIs) != 0 {
		t.Errorf("nomes: %v %v", cert.DNSNames, cert.IPAddresses)
	}
	if cert.IsCA || !cert.BasicConstraintsValid || cert.KeyUsage != x509.KeyUsageDigitalSignature ||
		!slices.Equal(cert.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}) {
		t.Errorf("uso: CA %v, %v, %v", cert.IsCA, cert.KeyUsage, cert.ExtKeyUsage)
	}
	now := b.clock.Now()
	if !cert.NotAfter.Equal(now.AddDate(0, 0, 397)) || cert.NotBefore.After(now) {
		t.Errorf("validade: %v a %v", cert.NotBefore, cert.NotAfter)
	}
	roots := x509.NewCertPool()
	roots.AddCert(parent)
	for use, want := range map[x509.ExtKeyUsage]bool{x509.ExtKeyUsageServerAuth: true, x509.ExtKeyUsageClientAuth: false} {
		_, err := cert.Verify(x509.VerifyOptions{Roots: roots, DNSName: www, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{use}})
		if (err == nil) != want {
			t.Errorf("uso %v aceito: %v", use, err == nil)
		}
	}
}

// O que o host perde some do observado, que é o que faz o plano pedir rewrite, e
// o rewrite conserta.
func TestSiteConserta(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		https string
		spoil func(b *box)
		lost  []string          // atributos do pedido que somem; nil é todos
		extra map[string]string // o que aparece no lugar
	}{
		{"conf mudado à mão", "redirect", func(b *box) {
			b.ok(b.p.WriteSite(ctx, id, host.SiteFiles{Conf: append(b.site().Conf, '\n')}))
		}, nil, map[string]string{"conf": "diferente"}},
		{"conf com a escuta antiga, só no 127.0.0.1", "redirect", func(b *box) {
			old := strings.NewReplacer("listen ", "listen 127.0.0.1:", "    allow 127.0.0.1;\n    deny all;\n", "").Replace(string(b.site().Conf))
			b.ok(b.p.WriteSite(ctx, id, host.SiteFiles{Conf: []byte(old)}))
		}, nil, map[string]string{"conf": "diferente"}},
		{"alias a mais", "redirect", func(b *box) { b.ok(b.apply(domain.EffectRewrite, ask("aliases", "www.a.test x.test"))) },
			nil, map[string]string{"conf": "diferente"}},
		{"29 dias", "redirect", func(b *box) { b.clock.Advance((397 - 29) * day) }, []string{"https"}, map[string]string{"cert": "vencendo"}},
		{"certificado com nome a menos", "both", func(b *box) { b.swapCert(ask("https", "both", "aliases", "")) },
			[]string{"https"}, map[string]string{"cert": "vencendo"}},
		{"certificado com nome a mais", "both", func(b *box) { b.swapCert(ask("https", "both", "aliases", "www.a.test x.test")) },
			[]string{"https"}, map[string]string{"cert": "vencendo"}},
		{"outra CA", "redirect", func(b *box) { b.newCA() }, []string{"https"}, map[string]string{"cert": "vencendo"}},
		{"certificado que sobrou", "off", func(b *box) { b.swapCert(ask()) }, []string{"https"}, nil},
		{"sem o domínio no hosts", "off", func(b *box) { b.ok(b.p.EditHosts(ctx, nil, []string{id})) }, []string{"domain"}, nil},
		{"sem o alias no hosts", "off", func(b *box) { b.ok(b.p.EditHosts(ctx, nil, []string{www})) }, []string{"aliases"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, want := newBox(t), ask("https", c.https)
			b.ok(b.apply(domain.EffectCreate, want))
			c.spoil(b)
			spec := maps.Clone(want.Spec)
			maps.DeleteFunc(spec, func(k, _ string) bool { return c.lost == nil || slices.Contains(c.lost, k) })
			maps.Copy(spec, c.extra)
			st := b.see(want)
			if !st.Exists || !maps.Equal(st.Spec, spec) {
				t.Errorf("observado %+v, quer %v", st, spec)
			}
			b.ok(b.apply(domain.EffectRewrite, want))
			if st := b.see(want); !maps.Equal(st.Spec, want.Spec) {
				t.Errorf("não consertou: %+v", st)
			}
			if got := b.site().Conf; !bytes.Equal(got, golden(t, c.https)) {
				t.Errorf("depois do conserto:\n%s", got)
			}
		})
	}
}

// swapCert deixa no lugar o .conf de agora com o certificado do pedido r.
func (b *box) swapCert(r domain.Resource) {
	b.t.Helper()
	other := newBox(b.t)
	other.fs, other.rw.FS = b.fs, b.fs
	m := &mortal{Platform: other.p}
	other.rw.Platform = m
	b.ok(other.apply(domain.EffectCreate, r))
	files := host.SiteFiles{Conf: b.site().Conf, CertPEM: other.site().CertPEM, KeyPEM: m.key}
	b.ok(b.p.WriteSite(context.Background(), id, files))
}

// A 30 dias do fim ainda vale.
func TestSiteTrintaDias(t *testing.T) {
	b := newBox(t)
	b.ok(b.apply(domain.EffectCreate, ask()))
	b.clock.Advance((397 - 30) * day)
	if st := b.see(ask()); !maps.Equal(st.Spec, ask().Spec) {
		t.Errorf("observado: %+v", st)
	}
}

// Sem CA pronta, o erro diz o que rodar, e nada muda no host.
func TestSiteSemCA(t *testing.T) {
	for what, spoil := range map[string]func(b *box){
		"sem ca.crt":  func(b *box) { b.ok(b.fs.Remove(data + "/ca/ca.crt")) },
		"sem ca.key":  func(b *box) { b.ok(b.fs.Remove(data + "/ca/ca.key")) },
		"par trocado": func(b *box) { b.ok(b.fs.WriteFile(data+"/ca/ca.key", newBox(t).read("ca.key"), 0o600)) },
		"ilegível":    func(b *box) { b.ok(b.fs.WriteFile(data+"/ca/ca.crt", b.read("ca.key"), 0o600)) },
		"vencida":     func(b *box) { b.clock.Advance(3700 * day) },
	} {
		b := newBox(t)
		spoil(b)
		if err := b.apply(domain.EffectCreate, ask()); err == nil || !strings.Contains(err.Error(), "devstack install") {
			t.Errorf("%s: %v", what, err)
		}
		if b.site().Exists || len(b.hosts()) != 0 || b.open(home) {
			t.Errorf("%s: a recusa mudou o host", what)
		}
		b.ok(b.apply(domain.EffectCreate, ask("https", "off")))
	}
}

// A raiz que não serve é erro claro, antes de mudar o host; num site que já
// existe, o root some do observado.
func TestSiteRaiz(t *testing.T) {
	for _, c := range []struct {
		name, root, why string
		spoil           func(b *box)
	}{
		{"ausente", root, "não existe", func(b *box) { b.ok(b.fs.Remove(root)) }},
		{"arquivo", root, "não é uma pasta", func(b *box) {
			b.ok(errors.Join(b.fs.Remove(root), b.fs.WriteFile(root, nil, 0o644)))
		}},
		{"link", root, "é um link", func(b *box) { b.rw.FS = linked{b.fs, root} }},
		{"link no meio", root, "é um link", func(b *box) { b.rw.FS = linked{b.fs, path.Dir(root)} }},
		{"pasta pessoal", home, "pasta pessoal inteira", nil},
		{"acima da pessoal", "/home", "acima dela", nil},
		{"disco inteiro", "/", "acima dela", nil},
		{"fora e fechada", "/srv/p", "só muda permissão dentro da pasta pessoal", func(b *box) { b.ok(b.fs.MkdirAll("/srv/p", 0o755)) }},
		{"vizinha de nome parecido", home + "2", "só muda permissão", func(b *box) { b.ok(b.fs.MkdirAll(home+"2", 0o755)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, want := newBox(t), ask("root", c.root)
			if c.spoil != nil {
				c.spoil(b)
			}
			if err := b.apply(domain.EffectCreate, want); err == nil || !strings.Contains(err.Error(), c.why) {
				t.Errorf("create: %v", err)
			}
			if b.site().Exists || len(b.hosts()) != 0 || b.open(home) || b.open("/srv") {
				t.Error("a recusa mudou o host")
			}
			conf := bytes.ReplaceAll(golden(t, "off"), []byte(root), []byte(c.root))
			b.ok(b.p.WriteSite(context.Background(), id, host.SiteFiles{Conf: conf}))
			want.Spec["https"] = "off"
			if _, ok := b.see(want).Spec["root"]; ok || b.see(want).Spec["https"] != "off" {
				t.Errorf("observado: %+v", b.see(want))
			}
			b.ok(b.apply(domain.EffectDestructive, want))
		})
	}
}

// Fora da pasta pessoal, a pasta que já deixa passar serve.
func TestSiteRaizDeFora(t *testing.T) {
	b, want := newBox(t), ask("root", "/srv/p")
	b.ok(errors.Join(b.fs.MkdirAll("/srv/p", 0o755), b.p.AllowTraverse(context.Background(), "/srv"),
		b.p.AllowTraverse(context.Background(), "/srv/p")))
	b.ok(b.apply(domain.EffectCreate, want))
	if st := b.see(want); !maps.Equal(st.Spec, want.Spec) || b.open(home) {
		t.Errorf("observado: %+v; abriu a pasta pessoal: %v", st, b.open(home))
	}
}

// O hosts é o fim, só com os nomes deste site; a morte em qualquer passo deixa
// o que a execução seguinte termina.
func TestSiteQueda(t *testing.T) {
	want := ask()
	for _, late := range []bool{false, true} {
		for at := 1; at <= 5; at++ {
			b := newBox(t)
			b.ok(b.p.EditHosts(context.Background(), []string{"vizinho.test"}, nil))
			m := &mortal{Platform: b.p, at: at, late: late}
			b.rw.Platform = m
			if err := b.apply(domain.EffectCreate, want); !errors.Is(err, errDead) {
				t.Fatalf("morte em %d: %v", at, err)
			}
			if st := b.see(want); !maps.Equal(st.Spec, want.Spec) {
				m.at, m.calls = 0, nil
				b.ok(b.apply(map[bool]domain.Effect{false: domain.EffectCreate, true: domain.EffectRewrite}[st.Exists], want))
				if m.calls[len(m.calls)-1] != "hosts" {
					t.Errorf("morte em %d: %v não termina no hosts", at, m.calls)
				}
			}
			if st := b.see(want); !maps.Equal(st.Spec, want.Spec) || !slices.Equal(b.hosts(), []string{id, "vizinho.test", www}) {
				t.Errorf("morte em %d: %+v, hosts %v", at, st, b.hosts())
			}
		}
	}
}

func TestSiteRemocao(t *testing.T) {
	for at := 1; at <= 2; at++ {
		b := newBox(t)
		b.ok(b.p.EditHosts(context.Background(), []string{"vizinho.test"}, nil))
		b.ok(b.apply(domain.EffectCreate, ask()))
		m := &mortal{Platform: b.p, at: at, late: true}
		b.rw.Platform = m
		if err := b.apply(domain.EffectDestructive, ask()); !errors.Is(err, errDead) {
			t.Errorf("morte em %d: %v", at, err)
		}
		m.at = 0
		b.ok(b.apply(domain.EffectDestructive, ask()))
		if b.site().Exists || !slices.Equal(b.hosts(), []string{"vizinho.test"}) {
			t.Errorf("morte em %d: site %v, hosts %v", at, b.site().Exists, b.hosts())
		}
	}
}

// unreadable é o disco em que ler um caminho dá erro.
type unreadable struct {
	host.FS
	name string
}

func (u unreadable) ReadFile(name string) ([]byte, error) {
	if name == u.name {
		return nil, errDead
	}
	return u.FS.ReadFile(name)
}

func (u unreadable) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == u.name {
		return nil, errDead
	}
	return u.FS.ReadDir(name)
}

// Não conseguir ler o disco é erro, nunca "não existe" nem motivo para refazer.
func TestSiteErroDeLeitura(t *testing.T) {
	for name, seen := range map[string]bool{data + "/ca/ca.crt": true, data + "/ca/ca.key": false, path.Dir(root): true, home: true} {
		b := newBox(t)
		b.rw.FS = unreadable{b.fs, name}
		if err := b.apply(domain.EffectCreate, ask()); !errors.Is(err, errDead) || b.site().Exists || b.open(home) {
			t.Errorf("%s: create: %v", name, err)
		}
		b.rw.FS = b.fs
		b.ok(b.apply(domain.EffectCreate, ask()))
		b.rw.FS = unreadable{b.fs, name}
		if _, err := b.observe(ask()); errors.Is(err, errDead) != seen {
			t.Errorf("%s: Observe: %v", name, err)
		}
	}
}

// forgetful é a plataforma em que uma gravação do hosts parou no meio: a leitura
// vem vazia, sem erro, com os nomes ainda lá.
type forgetful struct{ host.Platform }

func (forgetful) Hosts(context.Context) ([]string, error) { return nil, nil }

// A remoção pede a saída dos nomes sem olhar o que a leitura diz.
func TestSiteRemocaoHostsVazio(t *testing.T) {
	b := newBox(t)
	b.ok(b.apply(domain.EffectCreate, ask()))
	b.rw.Platform = forgetful{b.p}
	b.ok(b.apply(domain.EffectDestructive, ask()))
	if got := b.hosts(); len(got) != 0 {
		t.Errorf("sobraram nomes no hosts: %v", got)
	}
}

// Nem o erro nem o observado trazem uma chave.
func TestSiteSemVazar(t *testing.T) {
	for at := 1; at <= 5; at++ {
		b := newBox(t)
		m := &mortal{Platform: b.p, at: at}
		b.rw.Platform = m
		err := b.apply(domain.EffectCreate, ask())
		text := fmt.Sprintf("%v %+v %#v %+v", err, err, err, b.see(ask()))
		for _, key := range [][]byte{b.read("ca.key"), m.key} {
			for line := range strings.Lines(string(key)) {
				if strings.Contains(text, strings.TrimSpace(line)) {
					t.Errorf("falha em %d: o texto traz a chave", at)
				}
			}
		}
		if at == 4 && !bytes.Contains(m.key, []byte("PRIVATE KEY")) {
			t.Error("o caso não chegou a ter a chave do site")
		}
	}
}
