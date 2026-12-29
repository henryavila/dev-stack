package testkit

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"path"
	"regexp"

	"github.com/henryavila/dev-stack/internal/host"
)

// checkPackage usa a regra de nome do Debian e recusa o "-" no fim: para o apt,
// "nginx-" é remover o nginx.
func checkPackage(name string) error {
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*[a-z0-9+]$`).MatchString(name) {
		return fmt.Errorf("testkit: nome de pacote inválido: %q", name)
	}
	return nil
}

// checkDomain é a regra de domínio do ADR 0026, item 4.
func checkDomain(name string) error {
	if !regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test$`).MatchString(name) {
		return fmt.Errorf("testkit: não é um domínio .test: %q", name)
	}
	return nil
}

// checkFiles recusa o que o nginx -t reprovaria. Sem certificado e sem chave é
// o site só na 80.
func checkFiles(f host.SiteFiles) error {
	if len(f.Conf) == 0 {
		return errors.New("testkit: site sem .conf")
	}
	if len(f.CertPEM) == 0 && len(f.KeyPEM) == 0 {
		return nil
	}
	if _, err := tls.X509KeyPair(f.CertPEM, f.KeyPEM); err != nil {
		return fmt.Errorf("testkit: certificado e chave do site: %w", err)
	}
	return nil
}

// checkCA exige um certificado só, sem texto nem cabeçalho em volta, como o
// adaptador linux: uma chave ali iria para uma pasta que todos leem.
func checkCA(certPEM []byte) (*x509.Certificate, error) {
	const begin = "-----BEGIN "
	text := bytes.TrimSpace(certPEM)
	block, rest := pem.Decode(text)
	// O pem.Decode pula o texto antes do bloco, e o bloco quebrado também.
	if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 || len(bytes.TrimSpace(rest)) != 0 ||
		!bytes.HasPrefix(text, []byte(begin)) || bytes.Count(text, []byte(begin)) != 1 {
		return nil, errors.New("testkit: a CA não é um certificado PEM só")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("testkit: CA: %w", err)
	}
	return cert, nil
}

// checkSigner é o que só o TrustCA exige: tirar não depende disso.
func checkSigner(c *x509.Certificate) error {
	if c != nil && (!c.BasicConstraintsValid || !c.IsCA || c.KeyUsage&x509.KeyUsageCertSign == 0) {
		return errors.New("testkit: o certificado não é de uma CA que assina certificados")
	}
	return nil
}

func checkDir(dir string) error {
	if !path.IsAbs(dir) {
		return fmt.Errorf("testkit: a pasta não é um caminho absoluto: %q", dir)
	}
	return nil
}
