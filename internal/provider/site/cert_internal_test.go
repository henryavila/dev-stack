package site

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func testCA(t *testing.T, now time.Time) authority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := signed(t, &x509.Certificate{IsCA: true, KeyUsage: x509.KeyUsageCertSign}, authority{key: key}, now)
	return authority{cert, key}
}

// signed assina tmpl, com a própria chave da CA, por um ano.
func signed(t *testing.T, tmpl *x509.Certificate, by authority, now time.Time) *x509.Certificate {
	t.Helper()
	tmpl.SerialNumber, tmpl.NotBefore, tmpl.NotAfter, tmpl.BasicConstraintsValid = big.NewInt(1), now, now.AddDate(1, 0, 0), true
	parent := by.cert
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, by.key.Public(), by.key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

// O certificado de CA e o de outro uso não servem ao site, mesmo com os nomes e
// a CA certos.
func TestServes(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	ca := testCA(t, now)
	server, client := x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth
	for _, c := range []struct {
		name string
		isCA bool
		uses []x509.ExtKeyUsage
		want bool
	}{
		{"servidor", false, []x509.ExtKeyUsage{server}, true},
		{"CA", true, []x509.ExtKeyUsage{server}, false},
		{"cliente", false, []x509.ExtKeyUsage{client}, false},
		{"servidor e cliente", false, []x509.ExtKeyUsage{server, client}, false},
		{"qualquer uso", false, []x509.ExtKeyUsage{x509.ExtKeyUsageAny}, false},
		{"sem uso", false, nil, false},
	} {
		cert := signed(t, &x509.Certificate{DNSNames: []string{"a.test"}, IsCA: c.isCA, ExtKeyUsage: c.uses}, ca, now)
		text := pem.EncodeToMemory(&pem.Block{Type: pemCert, Bytes: cert.Raw})
		if got := serves(text, ca.cert, []string{"a.test"}, now); got != c.want {
			t.Errorf("%s: %v, quer %v", c.name, got, c.want)
		}
	}
}

// Cada byte da série muda entre 40 certificados. Um byte aleatório que não
// mudasse por acaso teria chance menor que 2^-200.
func TestSerieDoSite(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	ca, varies := testCA(t, now), [16]bool{}
	var first []byte
	for range 40 {
		files, err := ca.issue([]string{"a.test"}, now)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := pem.Decode(files.CertPEM)
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		serial := cert.SerialNumber.FillBytes(make([]byte, 16))
		if first == nil {
			first = serial
		}
		for i := range serial {
			varies[i] = varies[i] || serial[i] != first[i]
		}
	}
	for i, v := range varies {
		if !v {
			t.Errorf("o byte %d da série não muda", i)
		}
	}
}
