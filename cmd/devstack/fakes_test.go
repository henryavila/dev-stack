package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/platform/linux"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// Este pacote é o único que enxerga o testkit, o host/real e os adaptadores: as
// tabelas daqui prendem o fake ao real.

// caTexts são textos dados como CA, bons e ruins.
func caTexts(t *testing.T) map[string][]byte {
	t.Helper()
	cert := func(tmpl *x509.Certificate) (certPEM, keyPEM []byte) {
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		tmpl.SerialNumber, tmpl.NotAfter = big.NewInt(1), time.Now().Add(time.Hour)
		der, errCert := x509.CreateCertificate(rand.Reader, tmpl, tmpl, priv.Public(), priv)
		keyDER, errKey := x509.MarshalPKCS8PrivateKey(priv)
		if err := errors.Join(errCert, errKey); err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
			pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	}
	const sign = x509.KeyUsageCertSign
	good, key := cert(&x509.Certificate{IsCA: true, BasicConstraintsValid: true, KeyUsage: sign})
	leaf, _ := cert(&x509.Certificate{BasicConstraintsValid: true, KeyUsage: sign})
	bare, _ := cert(&x509.Certificate{})
	noUse, _ := cert(&x509.Certificate{IsCA: true, BasicConstraintsValid: true})
	crlOnly, _ := cert(&x509.Certificate{IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCRLSign})
	note, broken := []byte("nota\n"), []byte("-----BEGIN PRIVATE KEY-----\n")
	return map[string][]byte{
		"boa": good, "com CRLF": bytes.ReplaceAll(good, []byte("\n"), []byte("\r\n")),
		"com espaço em volta": slices.Concat([]byte("\n \n"), good, []byte("\n\n")),
		"de site":             leaf, "sem restrição": bare, "sem uso": noUse, "só CRL": crlOnly,
		"vazia": nil, "texto": note, "chave": key, "duas": slices.Concat(good, good),
		"com a chave": slices.Concat(good, key), "chave antes": slices.Concat(key, good),
		"texto antes": slices.Concat(note, good), "texto depois": slices.Concat(good, note),
		"bloco quebrado antes": slices.Concat(broken, good), "bloco quebrado depois": slices.Concat(good, broken),
		"com cabeçalho": bytes.Replace(good, []byte("-----\n"), []byte("-----\nNota: x\n\n"), 1),
		"outro rótulo":  bytes.ReplaceAll(good, []byte("CERTIFICATE"), []byte("OUTRO")),
		"lixo":          pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("x")}),
		"cortada":       good[:len(good)/2],
	}
}

// O fake da Platform aceita e recusa como CA o mesmo que o adaptador linux.
func TestFakeDaCAComoOLinux(t *testing.T) {
	ctx := context.Background()
	// O que passa pela conferência chega ao primeiro comando de root.
	accepted := func(err error) bool { return err == nil || errors.Is(err, host.ErrNoRoot) }
	for name, text := range caTexts(t) {
		fake := testkit.NewPlatform(domain.PlatformLinux)
		adapter := linux.New(host.Ports{FS: testkit.NewFS(), Exec: noRoot{}, Data: "/dados"})
		answers := func(p host.Platform) []bool {
			_, see := p.CATrusted(ctx, text)
			return []bool{accepted(see), accepted(p.TrustCA(ctx, text)), accepted(p.UntrustCA(ctx, text))}
		}
		if a, b := answers(fake), answers(adapter); !slices.Equal(a, b) {
			t.Errorf("%s: aceita ver, confiar e tirar: fake %v, linux %v", name, a, b)
		}
	}
}

// noRoot é a máquina em que o sudo pede senha.
type noRoot struct{}

func (noRoot) Run(context.Context, host.Call) (host.Result, error) {
	return host.Result{}, host.ErrNoRoot
}

// mkdirPaths são todos os caminhos de até quatro partes, com e sem barra no fim.
func mkdirPaths() []string {
	parts := []string{"a", "c", "d", ".", "..", ""}
	paths, last := []string{}, []string{""}
	for range 4 {
		var next []string
		for _, head := range last {
			for _, part := range parts {
				next = append(next, head+part+"/")
			}
		}
		for _, p := range next {
			paths = append(paths, p, strings.TrimSuffix(p, "/"))
		}
		last = next
	}
	// O que começa por barra sairia da pasta do teste, e o que sobe demais também.
	return slices.DeleteFunc(paths, func(p string) bool {
		return strings.HasPrefix(p, "/") || strings.HasPrefix(filepath.Clean(p), "..")
	})
}

// O MkdirAll do fake dá o erro do real e deixa as mesmas pastas, com o arquivo
// "a" e a pasta "d" no começo e o "c" ausente.
func TestFakeDoMkdirAllComoOReal(t *testing.T) {
	t.Chdir(t.TempDir())
	paths := mkdirPaths()
	if !slices.Contains(paths, "c/../a/") {
		t.Fatal("falta c/../a/ na tabela")
	}
	for _, name := range paths {
		fake, disk := testkit.NewFS(), real.NewFS()
		var errs [2]error
		var after [2]string
		for i, fsys := range []host.FS{fake, disk} {
			if err := errors.Join(fsys.WriteFile("a", nil, 0o600), fsys.MkdirAll("d", 0o700)); err != nil {
				t.Fatal(err)
			}
			errs[i] = fsys.MkdirAll(name, 0o700)
			for _, p := range []string{".", "c", "c/a", "c/c", "c/d", "d", "d/a", "d/c", "d/d"} {
				if entries, err := fsys.ReadDir(p); err == nil {
					for _, e := range entries {
						after[i] += p + "/" + e.Name() + " "
					}
				}
			}
		}
		var no [2]syscall.Errno
		for i, err := range errs {
			if err != nil && !errors.As(err, &no[i]) {
				t.Fatalf("%q: %v", name, err)
			}
		}
		if no[0] != no[1] || after[0] != after[1] {
			t.Errorf("MkdirAll(%q): fake %v, real %v\nfake %s\nreal %s", name, errs[0], errs[1], after[0], after[1])
		}
		for _, p := range []string{"a", "c", "d"} {
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// O Exec do fake trata a chamada de root e o nome com "=" como o real, com um
// sudo falso.
func TestFakeDoExecComoOReal(t *testing.T) {
	s := newSandbox(t)
	for _, c := range []struct {
		name string
		argv []string
		env  []string
		root bool
		code int
	}{
		{"root no limite", []string{"prog"}, nil, true, 124},
		{"124 sem root", []string{"prog"}, nil, false, 124},
		{"root não rodou", []string{"prog"}, nil, true, 127},
		{"root com Env", []string{"prog"}, []string{"A=1"}, true, 0},
		{"Env sem root", []string{"prog"}, []string{"A=1"}, false, 0},
		{"nome com = sem root", []string{"a=b"}, nil, false, 0},
		{"nome com = em root", []string{"a=b"}, nil, true, 0},
	} {
		body := fmt.Sprintf("echo saida; exit %d\n", c.code)
		s.program(t, "sudo", "[ \"$2\" = true ] && exit 0\n"+body)
		s.program(t, c.argv[0], body)
		call := host.Call{Argv: c.argv, Env: c.env, Root: c.root, Limit: 20 * time.Second}
		fake := testkit.NewExec([]testkit.Step{{Call: call, Result: host.Result{Code: c.code, Stdout: []byte("saida\n")}}})
		got, errFake := fake.Run(context.Background(), call)
		want, errReal := real.NewExec([]string{"PATH=" + s.bin}).Run(context.Background(), call)
		if (errFake == nil) != (errReal == nil) || errors.Is(errFake, host.ErrLimit) != errors.Is(errReal, host.ErrLimit) ||
			!reflect.DeepEqual(tidy(got), tidy(want)) {
			t.Errorf("%s: fake %+v, %v; real %+v, %v", c.name, got, errFake, want, errReal)
		}
	}
}

// tidy iguala a saída vazia à ausente.
func tidy(r host.Result) host.Result {
	return host.Result{Code: r.Code, Stdout: append([]byte{}, r.Stdout...), Stderr: append([]byte{}, r.Stderr...)}
}
