package linux

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// TestSiteTemporarioDoFS: o FS.WriteFile grava antes num nome sorteado, e uma
// morte ali deixa a chave nele. Toda operação de site o apaga, também a que não
// faz mais nada, e não toca no que não é temporário.
func TestSiteTemporarioDoFS(t *testing.T) {
	ctx, tmp := context.Background(), testData+"/tmp/"
	left := []string{tmp + ".devstack-123", tmp + ".devstack-9", tmp + stageName("/etc/outro")}
	kept := []string{tmp + "mise.tar.gz", tmp + ".pasta/x"}
	for name, c := range map[string]struct {
		do  func(p *platform) error
		err []string
	}{
		"tira_ausente": {func(p *platform) error { return p.RemoveSite(ctx, site) }, nil},
		"grava":        {func(p *platform) error { return p.WriteSite(ctx, site, plainSite("um")) }, nil},
		"reprovado":    {func(p *platform) error { return p.WriteSite(ctx, site, plainSite("ruim")) }, []string{"não mudou"}},
	} {
		t.Run(name, func(t *testing.T) {
			b := startSite(t, nil)
			withDirs(t, b.disk, tmp+".pasta")
			for _, f := range slices.Concat(left, kept) {
				checkErr(t, b.disk.WriteFile(f, []byte("chave"), 0o600))
			}
			checkErr(t, c.do(b.platform()), c.err...)
			for _, f := range left {
				if b.has(f) {
					t.Errorf("sobrou %s", f)
				}
			}
			for _, f := range kept {
				if !b.has(f) {
					t.Errorf("apagou %s", f)
				}
			}
		})
	}
}

// TestSiteSemListar: a pasta que não se consegue listar não é a que está vazia.
func TestSiteSemListar(t *testing.T) {
	b := startSite(t, nil)
	checkErr(t, b.disk.MkdirAll(testData, 0o700))
	checkErr(t, b.disk.WriteFile(testData+"/tmp", nil, 0o600))
	checkErr(t, b.platform().RemoveSite(context.Background(), site), "not a directory")
}

// TestSiteVoltaFalha: quando repor o conjunto anterior falha, nenhuma cópia
// fica, nem a chave, e a marca continua.
func TestSiteVoltaFalha(t *testing.T) {
	old, ctx := tlsSite(t, "velho"), context.Background()
	for _, back := range pathsOf(site).all() {
		b := startSite(t, &old)
		b.hook = func(n int, _ host.Call) (bool, error) {
			return b.calls[n] == "mv -fT -- "+backupName(back)+" "+back, nil
		}
		checkErr(t, b.platform().WriteSite(ctx, site, tlsSite(t, "ruim")), "pela metade")
		checkNoLeft(t, b)
		if why := b.broken(); why != "" || !b.has(pathsOf(site).pending) || len(b.ran("mv")) == 0 {
			t.Errorf("%s: %s; disco %q", back, why, b.tree())
		}
		b.hook = nil
		checkErr(t, b.platform().WriteSite(ctx, site, old))
		checkSite(t, b, old)
	}
}

// TestTipoDoPEM: o tipo do bloco vale inteiro, não pelo fim.
func TestTipoDoPEM(t *testing.T) {
	ctx, good := context.Background(), tlsSite(t, "um")
	ca, _ := testCA(t)
	retype := func(data []byte, from, to string) []byte { return []byte(strings.ReplaceAll(string(data), from, to)) }
	for _, kind := range []string{"TRUSTED CERTIFICATE", "XCERTIFICATE"} {
		p, b := newBox(t)
		bad := good
		bad.CertPEM = retype(good.CertPEM, pemCert, kind)
		checkErr(t, p.WriteSite(ctx, site, bad), "o certificado do site")
		checkErr(t, p.TrustCA(ctx, retype(ca, pemCert, kind)), "não é um certificado PEM só")
		if len(b.calls) != 0 {
			t.Errorf("rodou %q", b.calls)
		}
	}
	for _, kind := range []string{"ENCRYPTED PRIVATE KEY", "XPRIVATE KEY"} {
		p, _ := newBox(t)
		bad := good
		bad.KeyPEM = retype(good.KeyPEM, "PRIVATE KEY", kind)
		checkErr(t, p.WriteSite(ctx, site, bad), "não é uma chave privada só")
	}
	for _, kind := range []string{"EC PRIVATE KEY", "RSA PRIVATE KEY"} {
		p, _ := newBox(t)
		other := good
		other.KeyPEM = retype(good.KeyPEM, "PRIVATE KEY", kind)
		checkErr(t, p.WriteSite(ctx, site, other))
	}
}
