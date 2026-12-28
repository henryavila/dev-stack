package ca

import (
	"crypto/x509/pkix"
	"encoding/asn1"
	"testing"
	"time"
)

func now() time.Time { return time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC) }

// limits é a restrição de nomes com a zona e, se pedido, sem endereço IP.
func limits(t *testing.T, zone string, ips bool) pkix.Extension {
	t.Helper()
	name := func(tag int, value []byte) subtree {
		return subtree{asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: tag, Bytes: value}}
	}
	var none []subtree
	if ips {
		none = []subtree{name(7, make([]byte, 8)), name(7, make([]byte, 32))}
	}
	value, err := asn1.Marshal(struct {
		Permitted []subtree `asn1:"tag:0"`
		Excluded  []subtree `asn1:"tag:1,omitempty"`
	}{[]subtree{name(2, []byte(zone))}, none})
	if err != nil {
		t.Fatal(err)
	}
	return pkix.Extension{Id: asn1.ObjectIdentifier{2, 5, 29, 30}, Critical: true, Value: value}
}

// O generate prova a CA antes de devolvê-la: a que assina outro domínio, um
// endereço IP ou não assina .test não sai dele, e nada é gravado.
func TestGenerateProva(t *testing.T) {
	for _, c := range []struct {
		name string
		ext  pkix.Extension
		good bool
	}{
		{"a do devstack", limits(t, "test", true), true},
		{"outra zona", limits(t, "exemplo.org", true), false},
		{"qualquer domínio", limits(t, "", true), false},
		{"endereço IP", limits(t, "test", false), false},
	} {
		if _, err := generate(now(), c.ext); (err == nil) != c.good {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// Cada byte da série muda entre 40 CAs. Um byte aleatório que não mudasse por
// acaso teria chance menor que 2^-200.
func TestSerieDaCA(t *testing.T) {
	var first []byte
	varies := [16]bool{}
	for range 40 {
		p, err := generate(now(), limits(t, "test", true))
		if err != nil {
			t.Fatal(err)
		}
		serial := p.cert.SerialNumber.FillBytes(make([]byte, 16))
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
