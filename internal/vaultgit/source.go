package vaultgit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

const maxSealed = 8 << 20 // o do seal: nem lê o que ele recusaria

// Source é o <escopo>.age do clone. Com Why, ele não está lá.
type Source struct {
	Sealed []byte
	Dir    string // o clone
	Sum    string // SHA-256
	Why    string
	None   bool // o clone há, e o escopo ainda não
}

// ErrNotFile é o que o repositório traz no lugar de um arquivo: um link, até para
// um que não tem fim, uma pasta ou algo grande demais.
var ErrNotFile = errors.New("não é um arquivo comum de até 8 MiB")

// File lê um arquivo do clone.
func File(fsys host.ReadFS, name string) ([]byte, error) {
	info, err := fsys.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSealed {
		return nil, fmt.Errorf("%q %w", name, ErrNotFile)
	}
	return fsys.ReadFile(name)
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
	sealed, err := File(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return Source{Why: fmt.Sprintf("o cofre não tem o escopo %q", scope), None: true}, nil
	}
	if errors.Is(err, ErrNotFile) {
		return Source{Why: err.Error() + ": conserte-o no repositório do cofre"}, nil
	}
	sum := sha256.Sum256(sealed)
	return Source{Sealed: sealed, Dir: dir, Sum: hex.EncodeToString(sum[:])}, err
}

// Sent diz se o que o clone tem em name veio de um commit que o remoto tem: não há
// commit por enviar, nem mudança fora de um commit.
func Sent(ctx context.Context, run func(context.Context, host.Call) (host.Result, error), dir, name string) (bool, error) {
	args := gitArgs("status", "--porcelain=v2", "--branch", "--untracked-files=all", "--", name)
	res, err := run(ctx, host.Call{Argv: args, Dir: dir, Env: gitEnv(path.Dir(dir)), Limit: cloneLimit})
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("git status saiu com código %d em %q", res.Code, dir)
	}
	sent := false
	for line := range strings.Lines(string(res.Stdout)) {
		if !strings.HasPrefix(line, "# ") {
			return false, err // name mudou
		}
		sent = sent || strings.HasPrefix(line, "# branch.ab +0 ")
	}
	return sent, err
}
