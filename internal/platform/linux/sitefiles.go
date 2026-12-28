package linux

import (
	"bytes"
	"cmp"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"slices"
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

// checkFiles recusa, antes de tocar no disco, o que o nginx reprovaria, e
// devolve o que gravar. Sem certificado e sem chave é o site só na 80. Nenhum
// erro traz pedaço dos arquivos.
func checkFiles(f host.SiteFiles) (host.SiteFiles, error) {
	if len(f.Conf) == 0 {
		return f, errors.New("site sem .conf")
	}
	if err := checkConf(string(f.Conf)); err != nil {
		return f, fmt.Errorf("o .conf do site: %w", err)
	}
	if len(f.CertPEM) == 0 && len(f.KeyPEM) == 0 {
		return f, nil
	}
	// O arquivo do certificado todos leem: nada além dele pode entrar ali.
	certs, certPEM := pemBlocks(f.CertPEM, pemCert)
	if len(certs) == 0 {
		return f, errors.New("o certificado do site não é só certificados em PEM")
	}
	keys, keyPEM := pemBlocks(f.KeyPEM, "PRIVATE KEY", "EC PRIVATE KEY", "RSA PRIVATE KEY")
	if len(keys) != 1 {
		return f, errors.New("a chave do site não é uma chave privada só, em PEM")
	}
	if err := checkPair(certs, keys[0]); err != nil {
		return f, err
	}
	return host.SiteFiles{Conf: f.Conf, CertPEM: certPEM, KeyPEM: keyPEM}, nil
}

// pemBlocks lê data, que tem de ser só blocos desses tipos, separados
// por espaço em branco, e a devolve reescrita a partir do que foi lido. nil é
// qualquer outra coisa: o pem.Decode sozinho pula o texto de fora dos blocos e
// o bloco quebrado, que iriam junto para o disco.
func pemBlocks(data []byte, kinds ...string) (blocks []*pem.Block, clean []byte) {
	const begin = "-----BEGIN "
	for rest := bytes.TrimSpace(data); len(rest) != 0; rest = bytes.TrimSpace(rest) {
		block, after := pem.Decode(rest)
		if block == nil || !slices.Contains(kinds, block.Type) || len(block.Headers) != 0 {
			return nil, nil
		}
		used := rest[:len(rest)-len(after)]
		if !bytes.HasPrefix(used, []byte(begin)) || bytes.Count(used, []byte(begin)) != 1 {
			return nil, nil
		}
		blocks, clean, rest = append(blocks, block), append(clean, pem.EncodeToMemory(block)...), after
	}
	return blocks, clean
}

// checkPair confere que a chave é a do primeiro certificado. O
// tls.X509KeyPair faria isso, mas o crypto/tls é negado aqui (ADR 0023, regra
// 6).
func checkPair(certs []*pem.Block, keyBlock *pem.Block) error {
	var leaf *x509.Certificate
	for _, block := range certs {
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return errors.New("o certificado do site não é válido")
		}
		leaf = cmp.Or(leaf, cert)
	}
	key, ok := parseKey(keyBlock.Bytes)
	if !ok {
		return errors.New("a chave do site não dá para ler")
	}
	public, ok := key.Public().(interface{ Equal(crypto.PublicKey) bool })
	if !ok || !public.Equal(leaf.PublicKey) {
		return errors.New("a chave do site não é a do certificado")
	}
	return nil
}

// parseKey lê a chave nos três formatos que o nginx aceita.
func parseKey(der []byte) (crypto.Signer, bool) {
	if key, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		signer, ok := key.(crypto.Signer)
		return signer, ok
	}
	if key, err := x509.ParseECPrivateKey(der); err == nil {
		return key, true
	}
	key, err := x509.ParsePKCS1PrivateKey(der)
	return key, err == nil
}

// checkConf confere a forma do texto, como o nginx o lê: aspas, chaves e ";"
// fecham, e fora das chaves só há "server". É contra descuido, não contra valor
// hostil: um valor sem escape que feche o server e abra outro passa. Quem
// impede isso é o escape do provider site. O sentido das diretivas é com o
// nginx -t.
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
