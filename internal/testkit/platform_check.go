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

// checkCA exige um certificado só: uma chave no lugar dele iria para uma pasta
// que todos leem.
func checkCA(certPEM []byte) error {
	block, rest := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("testkit: a CA não é um certificado PEM só")
	}
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return fmt.Errorf("testkit: CA: %w", err)
	}
	return nil
}

func checkDir(dir string) error {
	if !path.IsAbs(dir) {
		return fmt.Errorf("testkit: a pasta não é um caminho absoluto: %q", dir)
	}
	return nil
}
