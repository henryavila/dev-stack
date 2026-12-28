package linux

import (
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

const pemCert = "CERTIFICATE"

// checkDomain é a regra de domínio do ADR 0026, item 4. O nome que passa por
// ela não tem barra nem "..": pode virar caminho.
func checkDomain(name string) error {
	if !regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test$`).MatchString(name) {
		return fmt.Errorf("não é um domínio .test: %q", name)
	}
	return nil
}

// checkFiles recusa, antes de tocar no disco, o que o nginx reprovaria. Sem
// certificado e sem chave é o site só na 80.
func checkFiles(f host.SiteFiles) error {
	if len(f.Conf) == 0 {
		return errors.New("site sem .conf")
	}
	if err := checkConf(string(f.Conf)); err != nil {
		return fmt.Errorf("o .conf do site: %w", err)
	}
	if len(f.CertPEM) == 0 && len(f.KeyPEM) == 0 {
		return nil
	}
	return checkPair(f.CertPEM, f.KeyPEM)
}

// checkPair confere que a chave é a do certificado. O tls.X509KeyPair faria
// isso, mas o crypto/tls é negado aqui (ADR 0023, regra 6). Nenhum erro traz
// pedaço dos arquivos.
func checkPair(certPEM, keyPEM []byte) error {
	var leaf *x509.Certificate
	for rest := certPEM; ; {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		// O arquivo do certificado todos leem: nada além dele entra ali.
		if block.Type != pemCert {
			return errors.New("o certificado do site traz outra coisa além de certificados")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return errors.New("o certificado do site não é válido")
		}
		if leaf == nil {
			leaf = cert
		}
	}
	if leaf == nil {
		return errors.New("o certificado do site não é um PEM")
	}
	key, ok := parseKey(keyPEM)
	if !ok {
		return errors.New("a chave do site não é um PEM de chave privada")
	}
	public, ok := key.Public().(interface{ Equal(crypto.PublicKey) bool })
	if !ok || !public.Equal(leaf.PublicKey) {
		return errors.New("a chave do site não é a do certificado")
	}
	return nil
}

// parseKey lê a primeira chave do PEM, nos três formatos que o nginx aceita.
func parseKey(keyPEM []byte) (crypto.Signer, bool) {
	for {
		var block *pem.Block
		if block, keyPEM = pem.Decode(keyPEM); block == nil {
			return nil, false
		}
		if !strings.HasSuffix(block.Type, "PRIVATE KEY") {
			continue
		}
		if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
			signer, ok := key.(crypto.Signer)
			return signer, ok
		}
		if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
			return key, true
		}
		key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		return key, err == nil
	}
}

// checkConf confere a forma do texto, como o nginx o lê: aspas, chaves e ";"
// fecham, e fora das chaves só há "server". Um valor sem escape que feche o
// bloco e abra outro para aqui. O sentido das diretivas é com o nginx -t.
func checkConf(conf string) error {
	depth, args, first := 0, 0, ""
	for conf != "" {
		switch c := conf[0]; c {
		case ' ', '\t', '\r', '\n':
			conf = conf[1:]
		case '#':
			_, conf, _ = strings.Cut(conf, "\n")
		case ';', '{':
			if args == 0 || (depth == 0 && (c == ';' || args != 1 || first != "server")) {
				return fmt.Errorf("%q fora de lugar; fora das chaves só cabe um bloco server", c)
			}
			if c == '{' {
				depth++
			}
			conf, args = conf[1:], 0
		case '}':
			if args != 0 || depth == 0 {
				return errors.New(`"}" fora de lugar`)
			}
			conf, depth = conf[1:], depth-1
		default:
			n := wordLen(conf)
			if n == 0 {
				return errors.New("há aspas que não fecham, ou com texto colado")
			}
			if args == 0 {
				first = conf[:n]
			}
			conf, args = conf[n:], args+1
		}
	}
	if depth != 0 || args != 0 {
		return errors.New("o texto acaba no meio de um bloco ou de uma diretiva")
	}
	return nil
}

// wordLen mede a palavra do começo de s, que não é vazia; 0 é aspas abertas ou
// com texto colado depois. As aspas só valem no começo da palavra, e a "{" de
// uma variável "${x}" é parte dela.
func wordLen(s string) int {
	quote := s[0]
	quoted := quote == '"' || quote == '\''
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case quoted && i > 0 && c == quote:
			if i+1 < len(s) && strings.IndexByte(" \t\r\n;{)", s[i+1]) < 0 {
				return 0
			}
			return i + 1
		case quoted:
		case c == '$' && strings.HasPrefix(s[i+1:], "{"):
			i++
		case strings.IndexByte(" \t\r\n;{", c) >= 0:
			return i
		}
	}
	if quoted {
		return 0
	}
	return len(s)
}
