package ca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"testing"
	"time"
)

// A prova reprova a CA que assina qualquer domínio e a que não assina .test.
func TestProve(t *testing.T) {
	now := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name  string
		zones []string
		good  bool
	}{{"só .test", []string{zone}, true}, {"sem restrição", nil, false}, {"outra zona", []string{"exemplo.org"}, false}} {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := sign(&x509.Certificate{
			NotBefore: now, NotAfter: now.AddDate(1, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: usage,
			PermittedDNSDomainsCritical: true, PermittedDNSDomains: c.zones,
		}, nil, key, key)
		if err != nil {
			t.Fatal(err)
		}
		if err := (pair{cert, key}).prove(now); (err == nil) != c.good {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}
