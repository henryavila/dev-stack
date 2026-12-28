package site

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"path"
	"slices"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	pemCert   = "CERTIFICATE"
	pemKey    = "PRIVATE KEY"
	validDays = 397
	renewDays = 30
	slack     = time.Hour // folga para o relógio que anda um pouco para trás
)

// authority é a CA local, que o provider ca grava em Data/ca.
type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func errNoCA() error {
	return errors.New("a CA local não está pronta para assinar o certificado do site: rode devstack install")
}

// readDER lê o primeiro bloco do arquivo, se for do tipo; nil é não haver.
func readDER(fsys host.ReadFS, name, kind string) ([]byte, error) {
	text, err := fsys.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("ler a CA local: %w", err)
	}
	block, _ := pem.Decode(text)
	if block == nil || block.Type != kind {
		return nil, nil
	}
	return block.Bytes, nil
}

// readCA lê só o certificado; nil é a CA que falta ou não se lê.
func readCA(fsys host.ReadFS, data string) (*x509.Certificate, error) {
	der, err := readDER(fsys, path.Join(data, "ca", "ca.crt"), pemCert)
	if err != nil || der == nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil // o provider ca a refaz
	}
	return cert, nil
}

// readAuthority lê o par. O erro da leitura da chave não sai daqui.
func readAuthority(fsys host.ReadFS, data string) (authority, error) {
	cert, err := readCA(fsys, data)
	if err != nil {
		return authority{}, err
	}
	der, err := readDER(fsys, path.Join(data, "ca", "ca.key"), pemKey)
	if err != nil {
		return authority{}, err
	}
	parsed, _ := x509.ParsePKCS8PrivateKey(der)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if cert == nil || !ok || !key.PublicKey.Equal(cert.PublicKey) {
		return authority{}, errNoCA()
	}
	return authority{cert, key}, nil
}

// issue faz a chave e o certificado do site, em memória, e confere que ele
// serve. A chave só sai daqui para o WriteSite.
func (a authority) issue(names []string, now time.Time) (host.SiteFiles, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return host.SiteFiles{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return host.SiteFiles{}, err
	}
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: serial.SetBit(serial, 126, 1), // positivo e sempre do mesmo tamanho
		Subject:      pkix.Name{Organization: []string{"devstack"}},
		NotBefore:    now.Add(-slack), NotAfter: now.AddDate(0, 0, validDays),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, DNSNames: names,
	}, a.cert, key.Public(), a.key)
	if err != nil {
		return host.SiteFiles{}, fmt.Errorf("assinar o certificado do site: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return host.SiteFiles{}, errors.New("a chave do site não vira PKCS #8")
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: pemCert, Bytes: der})
	if !serves(certPEM, a.cert, names, now) {
		return host.SiteFiles{}, errNoCA() // vencida, por exemplo
	}
	return host.SiteFiles{CertPEM: certPEM, KeyPEM: pem.EncodeToMemory(&pem.Block{Type: pemKey, Bytes: keyDER})}, nil
}

// serves diz se o certificado é da CA, tem exatamente os nomes, só serve para
// servidor e vale mais renewDays dias.
func serves(certPEM []byte, ca *x509.Certificate, names []string, now time.Time) bool {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != pemCert || ca == nil {
		return false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || cert.IsCA || !slices.Equal(slices.Sorted(slices.Values(cert.DNSNames)), slices.Sorted(slices.Values(names))) ||
		!slices.Equal(cert.ExtKeyUsage, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}) ||
		cert.NotAfter.Before(now.AddDate(0, 0, renewDays)) {
		return false
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: now}) // o padrão já é serverAuth
	return err == nil
}
