package ca

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	pemCert = "CERTIFICATE"
	pemKey  = "PRIVATE KEY"
	// leftover é o começo do nome do temporário do FS real: o processo que
	// morre no WriteFile deixa ali uma cópia da chave.
	leftover = ".devstack-"
	certMode = 0o644 // o certificado é público, e só o dono o muda
)

func folder(data string) string   { return path.Join(data, "ca") }
func certPath(data string) string { return path.Join(folder(data), "ca.crt") }
func keyPath(data string) string  { return path.Join(folder(data), "ca.key") }
func pastPath(data string) string { return path.Join(folder(data), "ca.previous") }

// store é a CA como está no disco.
type store struct {
	pair
	hasCert bool // há um ca.crt, legível ou não
	hasKey  bool // há um ca.key, legível ou não
	tidy    bool // os dois arquivos são os que save gravaria, com os modos dele
	past    *past
}

// load lê o par. Arquivo que falta não é erro, e o que não se lê fica nulo.
func load(fsys host.ReadFS, data string) (store, error) {
	certText, err := readMaybe(fsys, certPath(data))
	if err != nil {
		return store{}, err
	}
	keyText, err := readMaybe(fsys, keyPath(data))
	if err != nil {
		return store{}, err
	}
	pastText, err := readMaybe(fsys, pastPath(data))
	if err != nil {
		return store{}, err
	}
	s := store{hasCert: certText != nil, hasKey: keyText != nil, past: parsePast(pastText)}
	if der := decode(certText, pemCert); der != nil {
		if cert, err := x509.ParseCertificate(der); err == nil {
			s.cert = cert
		}
	}
	// O erro do ParsePKCS8PrivateKey se perde de propósito: é da chave.
	if der := decode(keyText, pemKey); der != nil {
		if key, err := x509.ParsePKCS8PrivateKey(der); err == nil {
			s.key, _ = key.(*ecdsa.PrivateKey)
		}
	}
	if s.cert == nil || s.key == nil {
		return s, nil
	}
	s.tidy, err = s.exact(fsys, data, certText, keyText)
	return s, err
}

// exact diz se os textos e os modos são os que save grava.
func (s store) exact(fsys host.ReadFS, data string, certText, keyText []byte) (bool, error) {
	wantKey, err := s.keyText()
	if err != nil {
		return false, err
	}
	closed, err := private(fsys, folder(data), keyPath(data))
	if err != nil {
		return false, err
	}
	info, err := fsys.Stat(certPath(data))
	if err != nil {
		return false, fmt.Errorf("ler a CA local: %w", err)
	}
	return closed && info.Mode().Perm() == certMode &&
		bytes.Equal(certText, encode(pemCert, s.cert.Raw)) && bytes.Equal(keyText, wantKey), nil
}

// keyText é o ca.key como save o grava.
func (s store) keyText() ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(s.key)
	if err != nil {
		return nil, errors.New("a chave da CA local não vira PKCS #8")
	}
	return encode(pemKey, der), nil
}

func readMaybe(fsys host.ReadFS, name string) ([]byte, error) {
	text, err := fsys.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ler a CA local: %w", err)
	}
	return append([]byte{}, text...), nil // o arquivo vazio não é nil
}

// decode devolve o primeiro bloco, se for do tipo.
func decode(text []byte, kind string) []byte {
	block, _ := pem.Decode(text)
	if block == nil || block.Type != kind {
		return nil
	}
	return block.Bytes
}

func encode(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

// private diz se só o dono alcança cada um.
func private(fsys host.ReadFS, names ...string) (bool, error) {
	for _, name := range names {
		info, err := fsys.Stat(name)
		if err != nil {
			return false, fmt.Errorf("ler a CA local: %w", err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			return false, nil
		}
	}
	return true, nil
}

// save grava a chave antes do certificado: a que parou entre os dois deixa um
// par que não casa, ou uma chave só, e nenhum dos dois é uma CA. As que saem vêm
// antes de tudo: depois da chave nova, só o ca.previous sabe quais são.
func (s store) save(fsys host.FS, data string) error {
	dir := folder(data)
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	closed, err := private(fsys, dir)
	if err != nil {
		return err
	}
	if !closed {
		return fmt.Errorf("a pasta da CA local está aberta a outros usuários: rode chmod 700 %q e repita", dir)
	}
	key, err := s.keyText()
	if err != nil {
		return err
	}
	if s.past != nil {
		if err := fsys.WriteFile(pastPath(data), s.past.text(), certMode); err != nil {
			return err
		}
	}
	if err := fsys.WriteFile(keyPath(data), key, 0o600); err != nil {
		return err
	}
	return fsys.WriteFile(certPath(data), encode(pemCert, s.cert.Raw), certMode)
}

// sweep apaga os temporários de um processo que morreu.
func sweep(fsys host.FS, data string) error {
	entries, err := fsys.ReadDir(folder(data))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), leftover) {
			if err := removeMaybe(fsys, path.Join(folder(data), e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func removeMaybe(fsys host.FS, name string) error {
	if err := fsys.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// erase apaga o que é do devstack; a pasta só sai vazia.
func erase(fsys host.FS, data string) error {
	if err := sweep(fsys, data); err != nil {
		return err
	}
	for _, name := range []string{pastPath(data), keyPath(data), certPath(data)} {
		if err := removeMaybe(fsys, name); err != nil {
			return err
		}
	}
	entries, err := fsys.ReadDir(folder(data))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || len(entries) != 0 {
		return err
	}
	return removeMaybe(fsys, folder(data))
}
