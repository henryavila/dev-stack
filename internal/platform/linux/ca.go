package linux

import (
	"bytes"
	"cmp"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
)

const (
	caFile   = "/usr/local/share/ca-certificates/devstack-local.crt"
	caBundle = "/etc/ssl/certs/ca-certificates.crt"
)

// checkCA exige um certificado só: uma chave no lugar dele iria para uma pasta
// que todos leem.
func checkCA(certPEM []byte) error {
	block, rest := pem.Decode(certPEM)
	if block == nil || block.Type != pemCert || len(bytes.TrimSpace(rest)) != 0 {
		return errors.New("a CA não é um certificado PEM só")
	}
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return fmt.Errorf("a CA não é um certificado válido: %w", err)
	}
	return nil
}

// readMaybe lê o arquivo; o que não existe é nil, sem erro.
func (r *reader) readMaybe(name string) ([]byte, error) {
	data, err := r.files.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func (r *reader) CATrusted(ctx context.Context, certPEM []byte) (bool, error) {
	if err := cmp.Or(ctx.Err(), checkCA(certPEM)); err != nil {
		return false, err
	}
	installed, bundled, err := r.caState(certPEM)
	return bundled && bytes.Equal(installed, certPEM), err
}

// caState devolve a CA instalada pelo devstack, nil sem nenhuma, e se certPEM
// está no arquivo que os programas leem.
func (r *reader) caState(certPEM []byte) (installed []byte, bundled bool, err error) {
	installed, err = r.readMaybe(caFile)
	if err != nil {
		return nil, false, fmt.Errorf("ler a CA instalada: %w", err)
	}
	rest, err := r.readMaybe(caBundle)
	if err != nil {
		return nil, false, fmt.Errorf("ler as CAs do sistema: %w", err)
	}
	want, _ := pem.Decode(certPEM)
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return installed, false, nil
		}
		if bytes.Equal(block.Bytes, want.Bytes) {
			return installed, true, nil
		}
	}
}

// TrustCA troca a CA anterior do devstack: o arquivo é um só.
func (p *platform) TrustCA(ctx context.Context, certPEM []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	trusted, err := p.CATrusted(ctx, certPEM)
	if err != nil || trusted {
		return err
	}
	if err := p.writeRoot(ctx, caFile, certPEM, 0o644); err != nil {
		return err
	}
	if err := p.updateCAs(ctx, certPEM, true); err != nil {
		return partial("a CA foi gravada em "+caFile+", mas o sistema ainda não confia nela", err)
	}
	return nil
}

// UntrustCA só tira a CA dada. Com outra no lugar, não toca em nada. O arquivo
// que já saiu, com a CA ainda entre as do sistema, é a remoção que parou no
// meio: só falta atualizar.
func (p *platform) UntrustCA(ctx context.Context, certPEM []byte) error {
	if err := cmp.Or(ctx.Err(), checkCA(certPEM)); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	installed, bundled, err := p.caState(certPEM)
	switch {
	case err != nil:
		return err
	case installed == nil && bundled:
		return p.updateCAs(ctx, certPEM, false)
	case installed == nil || !bytes.Equal(installed, certPEM):
		return nil
	}
	if err := p.removeRoot(ctx, "apagar "+caFile, caFile); err != nil {
		return err
	}
	if err := p.updateCAs(ctx, certPEM, false); err != nil {
		return partial(caFile+" foi apagado, mas o sistema ainda pode confiar na CA", err)
	}
	return nil
}

// updateCAs refaz a lista do sistema e confere o resultado: o
// update-ca-certificates sai 0 também quando pula um arquivo.
func (p *platform) updateCAs(ctx context.Context, certPEM []byte, want bool) error {
	const what = "atualizar as CAs do sistema"
	if _, err := p.run(ctx, what, root(trustLimit, "update-ca-certificates")); err != nil {
		return err
	}
	_, bundled, err := p.caState(certPEM)
	if err != nil {
		return err
	}
	if bundled != want {
		return fmt.Errorf("%s: o comando rodou, e a presença da CA em %s é %v", what, caBundle, bundled)
	}
	return nil
}
