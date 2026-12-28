package tool

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

const (
	member   = "mise/bin/mise" // o único arquivo que sai do pacote
	maxPlain = 300_000_000     // teto do pacote aberto, que hoje tem 218 MB
)

// unpack devolve o conteúdo do member, sem gravar nada. O teto vale para o que
// sai do gzip, o pacote inteiro, e não só para o que o cabeçalho diz.
func unpack(pkg string, limit int64) ([]byte, error) {
	zipped, err := gzip.NewReader(strings.NewReader(pkg))
	if err != nil {
		return nil, fmt.Errorf("abrir o pacote do mise: %w", err)
	}
	plain := &io.LimitedReader{R: zipped, N: limit + 1}
	data, err := pick(tar.NewReader(plain), limit)
	if err == nil {
		_, err = io.Copy(io.Discard, plain) // o fim traz a soma do gzip
	}
	if plain.N == 0 {
		err = fmt.Errorf("passa de %d bytes aberto", limit)
	}
	if err != nil {
		return nil, fmt.Errorf("abrir o pacote do mise: %w", err)
	}
	return data, nil
}

func pick(t *tar.Reader, limit int64) (data []byte, err error) {
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) && data != nil {
			return data, nil
		}
		if err != nil {
			return nil, fmt.Errorf("procurar %s: %w", member, err)
		}
		if err := checkEntry(h, limit); err != nil {
			return nil, err
		}
		if h.Name != member {
			continue
		}
		if data != nil {
			return nil, fmt.Errorf("tem %s duas vezes", member)
		}
		data = make([]byte, h.Size)
		if _, err := io.ReadFull(t, data); err != nil {
			return nil, err
		}
	}
}

// checkEntry recusa link, nome que sai da pasta e outro jeito de escrever o member.
func checkEntry(h *tar.Header, limit int64) error {
	switch {
	case path.IsAbs(h.Name) || slices.Contains(strings.Split(h.Name, "/"), ".."):
		return fmt.Errorf("a entrada %q sai da pasta", h.Name)
	case h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir:
		return fmt.Errorf("a entrada %q não é arquivo comum nem pasta", h.Name)
	case path.Clean(h.Name) != member:
		return nil
	case h.Name != member || h.Typeflag != tar.TypeReg || h.Size == 0 || h.Size > limit:
		return fmt.Errorf("a entrada %q, de %d bytes, não é o arquivo %s", h.Name, h.Size, member)
	}
	return nil
}
