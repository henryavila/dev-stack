package ca

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"slices"
)

// past é o ca.previous: as CAs em que o host ainda pode confiar enquanto uma
// troca não termina. São mais de uma quando outra troca começa antes disso: no
// WSL, o Linux e o Windows podem estar cada um com a sua.
type past struct {
	certs []*x509.Certificate
	// unknown é a troca que achou sinal de uma CA e não o certificado dela: só o
	// TrustCA, que troca o que houver, tira a que estava lá.
	unknown bool
}

// outgoing são as que podem ficar para trás se a CA do disco for trocada. Sem
// arquivo nenhum, a criação é a primeira, e não há troca (ADR 0028).
func (s store) outgoing() *past {
	if s.past == nil && !s.hasCert && !s.hasKey {
		return nil
	}
	p := &past{}
	if s.past != nil {
		p.certs, p.unknown = slices.Clone(s.past.certs), s.past.unknown
	}
	switch {
	case s.cert == nil:
		p.unknown = true
	case !slices.ContainsFunc(p.certs, s.cert.Equal):
		p.certs = append(p.certs, s.cert)
	}
	return p
}

func (p past) text() []byte {
	var out []byte
	if p.unknown {
		out = []byte("desconhecida\n")
	}
	for _, c := range p.certs {
		out = append(out, encode(pemCert, c.Raw)...)
	}
	return out
}

// parsePast lê o texto; nil é nenhuma troca aberta. O que o text não escreveria
// só com certificados é unknown: na dúvida, a remoção espera pelo create.
func parsePast(text []byte) *past {
	if text == nil {
		return nil
	}
	p := &past{}
	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
			p.certs = append(p.certs, cert)
		}
	}
	p.unknown = len(p.certs) == 0 || !bytes.Equal(text, p.text())
	return p
}
