package linux

import (
	"context"
	"crypto/x509"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

func TestTrustCA(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	p, b := newBox(t)
	checkErr(t, p.TrustCA(ctx, ca))
	if got := b.tree()[caFile]; got != "-rw-r--r-- "+string(ca) || len(b.ran("update-ca-certificates")) != 1 {
		t.Errorf("%s = %q; rodou %q", caFile, got, b.calls)
	}
	b.calls = nil
	checkErr(t, p.TrustCA(ctx, ca))
	if len(b.calls) != 0 {
		t.Errorf("com a CA já confiada, rodou %q", b.calls)
	}
	// Outra pessoa pode ter posto a CA na lista ou só o arquivo na pasta.
	for _, name := range []string{caFile, caBundle} {
		b := func() *box { _, b := newBox(t); return b }()
		withDirs(t, b.disk, "/usr/local/share/ca-certificates")
		checkErr(t, b.disk.WriteFile(name, ca, 0o644))
		if got, err := b.platform().CATrusted(ctx, ca); got || err != nil {
			t.Errorf("só com %s = %v, %v", name, got, err)
		}
	}
}

// TestTrustCAFalha: a falha depois de gravar não é ErrNoRoot, e repetir conclui.
func TestTrustCAFalha(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	for name, fault := range map[string]error{"codigo": nil, "sudo_vence": host.ErrNoRoot} {
		t.Run(name, func(t *testing.T) {
			p, b := newBox(t)
			b.hook = func(n int, _ host.Call) (bool, error) { return b.calls[n] == "update-ca-certificates", nil }
			if fault != nil {
				b.hook = func(n int, _ host.Call) (bool, error) {
					if b.calls[n] == "update-ca-certificates" {
						return true, fault
					}
					return false, nil
				}
			}
			err := p.TrustCA(ctx, ca)
			checkErr(t, err, "ainda não confia")
			if trusted, seen := p.CATrusted(ctx, ca); trusted || seen != nil || errors.Is(err, host.ErrNoRoot) {
				t.Errorf("confia = %v, %v; erro %v", trusted, seen, err)
			}
			b.hook = nil
			checkErr(t, p.TrustCA(ctx, ca))
			if trusted, err := p.CATrusted(ctx, ca); !trusted || err != nil {
				t.Errorf("depois = %v, %v", trusted, err)
			}
		})
	}
}

func TestUntrustCA(t *testing.T) {
	ctx := context.Background()
	ours, _ := testCA(t)
	other, _ := testCA(t)
	cases := []struct {
		name            string
		file, bundle    []byte
		fileEnd, update bool
	}{
		{"nossa", ours, ours, false, true},
		{"de_outro", other, slices.Concat(other, ours), true, false},
		{"nenhuma", nil, other, false, false},
		{"parou_no_meio", nil, slices.Concat(other, ours), false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, b := newBox(t)
			withDirs(t, b.disk, "/usr/local/share/ca-certificates")
			if c.file != nil {
				checkErr(t, b.disk.WriteFile(caFile, c.file, 0o644))
			}
			checkErr(t, b.disk.WriteFile(caBundle, c.bundle, 0o644))
			checkErr(t, p.UntrustCA(ctx, ours))
			if b.has(caFile) != c.fileEnd || (len(b.ran("update-ca-certificates")) == 1) != c.update {
				t.Errorf("rodou %q", b.calls)
			}
			if !c.update && len(b.calls) != 0 {
				t.Errorf("rodou %q, quer nada", b.calls)
			}
			for _, call := range b.ran("rm") {
				if call != "rm -f -- "+caFile {
					t.Errorf("apagou %q", call)
				}
			}
		})
	}
}

// TestCARecusa: o que não é um certificado só não chega à pasta que todos leem.
func TestCARecusa(t *testing.T) {
	ctx := context.Background()
	ca, key := testCA(t)
	for name, bad := range map[string][]byte{
		"vazia": nil, "texto": []byte("x"), "chave": key, "duas": slices.Concat(ca, ca), "com_a_chave": slices.Concat(ca, key),
		"texto_antes": slices.Concat([]byte("nota\n"), ca), "chave_quebrada_antes": slices.Concat([]byte("-----BEGIN PRIVATE KEY-----\n"), ca),
		"rotulo": []byte(strings.ReplaceAll(string(ca), pemCert, "OUTRO")),
	} {
		p, b := newBox(t)
		_, err := p.CATrusted(ctx, bad)
		for _, err := range []error{err, p.TrustCA(ctx, bad), p.UntrustCA(ctx, bad)} {
			if err == nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Errorf("%s: erro = %v", name, err)
			}
		}
		if len(b.calls) != 0 {
			t.Errorf("%s: rodou %q", name, b.calls)
		}
	}
}

// TestTrustCANaoCA: só entra na lista do sistema quem é CA de verdade; tirar
// não depende disso.
func TestTrustCANaoCA(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		usage x509.KeyUsage
		isCA  bool
	}{"de_site": {x509.KeyUsageCertSign, false}, "sem_uso": {0, true}, "outro_uso": {x509.KeyUsageCRLSign, true}} {
		cert, _ := testCert(t, c.usage, c.isCA)
		p, b := newBox(t)
		checkErr(t, p.TrustCA(ctx, cert), "não é de uma CA")
		if len(b.calls) != 0 {
			t.Errorf("%s: rodou %q", name, b.calls)
		}
		checkErr(t, p.UntrustCA(ctx, cert))
	}
}

// TestCAOutroTexto: o mesmo certificado escrito de outra forma é a mesma CA.
func TestCAOutroTexto(t *testing.T) {
	ctx := context.Background()
	ca, _ := testCA(t)
	other := []byte("\n" + strings.ReplaceAll(string(ca), "\n", "\r\n") + "\n")
	p, b := newBox(t)
	checkErr(t, p.TrustCA(ctx, other))
	if got := b.read(caFile); got != string(ca) {
		t.Errorf("gravou %q", got)
	}
	checkErr(t, b.disk.WriteFile(caFile, other, 0o644))
	b.calls = nil
	if ok, err := p.CATrusted(ctx, ca); !ok || err != nil {
		t.Errorf("CATrusted = %v, %v", ok, err)
	}
	checkErr(t, p.TrustCA(ctx, ca))
	if len(b.calls) != 0 {
		t.Errorf("rodou %q", b.calls)
	}
	checkErr(t, p.UntrustCA(ctx, ca))
	if b.has(caFile) || strings.Contains(b.read(caBundle), "BEGIN") {
		t.Error("a CA continua lá")
	}
}

func TestUntrustCAFalha(t *testing.T) {
	ctx := context.Background()
	ours, _ := testCA(t)
	t.Run("sudo_vence_no_meio", func(t *testing.T) {
		p, b := newBox(t)
		checkErr(t, p.TrustCA(ctx, ours))
		b.calls = nil
		b.hook = func(n int, _ host.Call) (bool, error) {
			if n > 0 {
				return true, host.ErrNoRoot
			}
			return false, nil
		}
		err := p.UntrustCA(ctx, ours)
		checkErr(t, err, "foi apagado", "sudo -v")
		if errors.Is(err, host.ErrNoRoot) {
			t.Error("é ErrNoRoot com o arquivo já apagado")
		}
		b.hook = nil
		checkErr(t, p.UntrustCA(ctx, ours))
		if strings.Contains(b.read(caBundle), string(ours)) {
			t.Error("a CA continua na lista")
		}
	})
	t.Run("continua_por_outro_arquivo", func(t *testing.T) {
		p, b := newBox(t)
		checkErr(t, p.TrustCA(ctx, ours))
		b.after = func(n int) {
			if b.calls[n] == "update-ca-certificates" {
				checkErr(t, b.disk.WriteFile(caBundle, ours, 0o644))
			}
		}
		checkErr(t, p.UntrustCA(ctx, ours), "ainda pode confiar", caBundle)
	})
}
