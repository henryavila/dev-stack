package vaultgit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/henryavila/dev-stack/internal/host"
)

const maxSealed = 8 << 20 // o do seal: nem lê o que ele recusaria

// Source é o <escopo>.age do clone. Com Why, ele não está lá.
type Source struct {
	Sealed []byte
	Dir    string // o clone
	Sum    string // SHA-256
	Why    string
}

// Read lê o arquivo cifrado do escopo, só pela porta de leitura.
func Read(fsys host.ReadFS, data, repo, scope string) (Source, error) {
	dir, err := Dir(path.Clean(data), repo)
	if err != nil {
		return Source{}, err
	}
	if _, err := fsys.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return Source{Why: "cofre não clonado"}, nil
	}
	name := path.Join(dir, scope+".age")
	info, err := fsys.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return Source{Why: fmt.Sprintf("o cofre não tem o escopo %q", scope)}, nil
	}
	if err != nil {
		return Source{}, err
	}
	// O repositório pode trazer um link, até para um arquivo que não tem fim.
	if !info.Mode().IsRegular() || info.Size() > maxSealed {
		return Source{Why: fmt.Sprintf("%q não é um arquivo comum de até %d bytes: conserte-o no repositório do cofre", name, maxSealed)}, nil
	}
	sealed, err := fsys.ReadFile(name)
	sum := sha256.Sum256(sealed)
	return Source{Sealed: sealed, Dir: dir, Sum: hex.EncodeToString(sum[:])}, err
}
