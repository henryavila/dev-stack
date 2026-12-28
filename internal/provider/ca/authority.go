package ca

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"fmt"
	"math/big"
	"slices"
	"time"
)

const (
	commonName = "devstack local CA"
	zone       = "test" // o único domínio que a CA assina
	years      = 10
	renewDays  = 90
	usage      = x509.KeyUsageCertSign | x509.KeyUsageCRLSign
	slack      = 24 * time.Hour // folga para o relógio de outra máquina, ou de uma que dormiu
)

// pair é a CA. Os campos são nulos quando não se leem.
type pair struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// early é o relógio antes do começo da CA. Não é motivo para trocá-la: quem está
// errado é o relógio.
// escolha do executor: o ADR 0028 não fala do relógio atrasado.
func (p pair) early(now time.Time) error {
	if !p.sound() || !now.Before(p.cert.NotBefore) {
		return nil
	}
	return fmt.Errorf("a CA local só vale a partir de %s, e o relógio do sistema diz %s: acerte o relógio e repita",
		p.cert.NotBefore.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339))
}

// usable diz se a CA serve para mais renewDays dias.
func (p pair) usable(now time.Time) bool {
	return p.sound() && !p.cert.NotAfter.Before(now.AddDate(0, 0, renewDays))
}

// sound diz se os dois são um par e se o certificado é o de uma CA presa a
// .test, que não assina outra. Uma CA mais solta não fica: quem levasse a chave
// dela assinaria qualquer domínio.
func (p pair) sound() bool {
	c := p.cert
	return c != nil && p.key != nil && p.key.PublicKey.Equal(c.PublicKey) &&
		c.CheckSignatureFrom(c) == nil && c.IsCA && c.MaxPathLenZero && c.KeyUsage == usage && limited(c)
}

// limited diz se a restrição de nomes é, byte a byte, a que o devstack escreve:
// só a zona, e nenhum endereço IP.
func limited(c *x509.Certificate) bool {
	want, err := nameLimits()
	return err == nil && slices.ContainsFunc(c.Extensions, func(e pkix.Extension) bool {
		return e.Id.Equal(want.Id) && e.Critical == want.Critical && bytes.Equal(e.Value, want.Value)
	})
}

// generate faz a CA em memória, com a restrição de nomes limits, e a prova antes
// de devolvê-la.
func generate(now time.Time, limits pkix.Extension) (pair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return pair{}, err
	}
	cert, err := sign(&x509.Certificate{
		Subject:   pkix.Name{CommonName: commonName},
		NotBefore: now.Add(-slack), NotAfter: now.AddDate(years, 0, 0),
		IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: usage,
		ExtraExtensions: []pkix.Extension{limits},
	}, nil, key, key)
	if err != nil {
		return pair{}, err
	}
	p := pair{cert, key}
	if err := p.prove(now); err != nil {
		return pair{}, err
	}
	return p, nil
}

// subtree é o GeneralSubtree da RFC 5280, só com o nome.
type subtree struct{ Base asn1.RawValue }

// nameLimits é a restrição de nomes, crítica (RFC 5280, 4.2.1.10): só a zona, e
// nenhum endereço IP. Vai em ASN.1 porque os campos de IP do x509 são do pacote
// net, que o provider não importa (ADR 0023, regra 6).
// escolha do executor: a restrição de DNS do ADR 0028 não alcança um certificado
// de endereço IP; sem a segunda parte, a chave vazada assinaria qualquer um.
func nameLimits() (pkix.Extension, error) {
	const dnsName, ipAddress = 2, 7 // os números do GeneralName
	name := func(tag int, value []byte) subtree {
		return subtree{asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: tag, Bytes: value}}
	}
	// Endereço e máscara zerados são todos os endereços, no IPv4 e no IPv6.
	value, err := asn1.Marshal(struct {
		Permitted []subtree `asn1:"tag:0"`
		Excluded  []subtree `asn1:"tag:1"`
	}{
		[]subtree{name(dnsName, []byte(zone))},
		[]subtree{name(ipAddress, make([]byte, 2*4)), name(ipAddress, make([]byte, 2*16))},
	})
	return pkix.Extension{Id: asn1.ObjectIdentifier{2, 5, 29, 30}, Critical: true, Value: value}, err
}

// sign assina tmpl, para a chave subject; sem parent, é a raiz.
func sign(tmpl, parent *x509.Certificate, subject, by *ecdsa.PrivateKey) (*x509.Certificate, error) {
	serial := make([]byte, 16)
	if _, err := rand.Read(serial); err != nil {
		return nil, err
	}
	serial[0] = serial[0]&0x3f | 0x40 // positivo e sempre do mesmo tamanho
	tmpl.SerialNumber = new(big.Int).SetBytes(serial)
	if parent == nil {
		parent = tmpl
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, subject.Public(), by)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

// prove assina certificados descartáveis: o de .test tem de passar; o de outro
// domínio e o que leva também um endereço IP, não.
func (p pair) prove(now time.Time) error {
	roots := x509.NewCertPool()
	roots.AddCert(p.cert)
	inside := "a." + zone
	for _, c := range []struct {
		name string
		ip   []byte
		want bool
	}{
		{inside, nil, true},
		{"exemplo.com", nil, false},
		{inside, []byte{127, 0, 0, 1}, false},
		{inside, append(make([]byte, 15), 1), false},
	} {
		tmpl := &x509.Certificate{DNSNames: []string{c.name}, NotBefore: now, NotAfter: now.Add(time.Hour)}
		if c.ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, c.ip)
		}
		leaf, err := sign(tmpl, p.cert, p.key, p.key)
		if err != nil {
			return err
		}
		_, err = leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: c.name, CurrentTime: now})
		if accepted := err == nil; accepted != c.want {
			return fmt.Errorf("a CA gerada não serve: %s com o IP %v, aceito é %v", c.name, c.ip, accepted)
		}
	}
	return nil
}
