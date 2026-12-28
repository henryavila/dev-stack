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
// que todos leem. Devolve o texto reescrito.
func checkCA(certPEM []byte) (*x509.Certificate, []byte, error) {
	blocks, clean := pemBlocks(certPEM, pemCert)
	if len(blocks) != 1 {
		return nil, nil, errors.New("a CA não é um certificado PEM só")
	}
	cert, err := x509.ParseCertificate(blocks[0].Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("a CA não é um certificado válido: %w", err)
	}
	return cert, clean, nil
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
	ca, _, err := checkCA(certPEM)
	if err := cmp.Or(ctx.Err(), err); err != nil {
		return false, err
	}
	st, err := r.caState(ca)
	return st.ours && st.bundled, err
}

// caState é onde a CA está. As comparações são pelos bytes do certificado, não
// pelo texto.
type caState struct {
	found   bool // há um arquivo no lugar da CA do devstack
	ours    bool // e ele é só esta CA
	bundled bool // está na lista que os programas leem
}

func (r *reader) caState(ca *x509.Certificate) (caState, error) {
	installed, err := r.readMaybe(caFile)
	if err != nil {
		return caState{}, fmt.Errorf("ler a CA instalada: %w", err)
	}
	rest, err := r.readMaybe(caBundle)
	if err != nil {
		return caState{}, fmt.Errorf("ler as CAs do sistema: %w", err)
	}
	blocks, _ := pemBlocks(installed, pemCert)
	st := caState{found: installed != nil, ours: len(blocks) == 1 && bytes.Equal(blocks[0].Bytes, ca.Raw)}
	for block, rest := pem.Decode(rest); block != nil && !st.bundled; block, rest = pem.Decode(rest) {
		st.bundled = bytes.Equal(block.Bytes, ca.Raw)
	}
	return st, nil
}

// TrustCA troca a CA anterior do devstack: o arquivo é um só.
func (p *platform) TrustCA(ctx context.Context, certPEM []byte) error {
	ca, clean, err := checkCA(certPEM)
	if err := cmp.Or(ctx.Err(), err); err != nil {
		return err
	}
	if !ca.BasicConstraintsValid || !ca.IsCA || ca.KeyUsage&x509.KeyUsageCertSign == 0 {
		return errors.New("o certificado não é de uma CA que assina certificados")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	st, err := p.caState(ca)
	if err != nil || (st.ours && st.bundled) {
		return err
	}
	if err := p.writeRoot(ctx, caFile, clean, 0o644); err != nil {
		return err
	}
	if err := p.updateCAs(ctx, ca, true); err != nil {
		return partial("a CA foi gravada em "+caFile+", mas o sistema ainda não confia nela", err)
	}
	return nil
}

// UntrustCA só tira a CA dada. Com outra no lugar, não toca em nada. O arquivo
// que já saiu, com a CA ainda entre as do sistema, é a remoção que parou no
// meio: só falta atualizar.
func (p *platform) UntrustCA(ctx context.Context, certPEM []byte) error {
	ca, _, err := checkCA(certPEM)
	if err := cmp.Or(ctx.Err(), err); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	st, err := p.caState(ca)
	switch {
	case err != nil:
		return err
	case !st.found && st.bundled:
		return p.updateCAs(ctx, ca, false)
	case !st.ours:
		return nil
	}
	if err := p.removeRoot(ctx, "apagar "+caFile, caFile); err != nil {
		return err
	}
	if err := p.updateCAs(ctx, ca, false); err != nil {
		return partial(caFile+" foi apagado, mas o sistema ainda pode confiar na CA", err)
	}
	return nil
}

// updateCAs refaz a lista do sistema e confere o resultado: o
// update-ca-certificates sai 0 também quando pula um arquivo.
func (p *platform) updateCAs(ctx context.Context, ca *x509.Certificate, want bool) error {
	const what = "atualizar as CAs do sistema"
	if _, err := p.run(ctx, what, root(trustLimit, "update-ca-certificates")); err != nil {
		return err
	}
	st, err := p.caState(ca)
	if err != nil {
		return err
	}
	if st.bundled != want {
		return fmt.Errorf("%s: o comando rodou, e a presença da CA em %s é %v", what, caBundle, st.bundled)
	}
	return nil
}
