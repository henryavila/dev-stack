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
	return source(sealed, dir), err
}

func source(sealed []byte, dir string) Source {
	sum := sha256.Sum256(sealed)
	return Source{Sealed: sealed, Dir: dir, Sum: hex.EncodeToString(sum[:])}
}

// Upstream é o Read do que o remoto tem, pelo que o clone sabe dele.
func Upstream(ctx context.Context, run runner, data, repo, scope string) (Source, error) {
	dir, err := Dir(path.Clean(data), repo)
	if err != nil {
		return Source{}, err
	}
	out, err := query(ctx, run, dir, "cat-file", "blob", "@{upstream}:"+scope+".age")
	return source([]byte(out), dir), err
}

type runner = func(context.Context, host.Call) (host.Result, error)

// Unsent é o nome, no git, do que o clone tem em name, se o remoto não o tem: há commit
// por enviar, ou mudança fora de um commit. Enviado, é "".
func Unsent(ctx context.Context, run runner, dir, name string) (string, error) {
	out, err := query(ctx, run, dir, "status", "--porcelain=v2", "--branch", "--untracked-files=all", "--", name)
	sent := false
	for line := range strings.Lines(out) {
		if !strings.HasPrefix(line, "# ") { // name mudou
			sent = false
			break
		}
		sent = sent || strings.HasPrefix(line, "# branch.ab +0 ")
	}
	if err != nil || sent {
		return "", err
	}
	blob, err := query(ctx, run, dir, "hash-object", "--", name)
	if err == nil && blob == "" {
		err = fmt.Errorf("git hash-object não respondeu em %q", dir)
	}
	return strings.TrimSpace(blob), err
}

// Arrived diz se o remoto tem, ou já teve, o blob, pelo que o clone sabe dele.
func Arrived(ctx context.Context, run runner, dir, blob string) (bool, error) {
	out, err := query(ctx, run, dir, "log", "-1", "--format=%H", "--find-object="+blob, "--remotes=origin")
	return out != "", err
}

func query(ctx context.Context, run runner, dir string, args ...string) (string, error) {
	res, err := run(ctx, host.Call{Argv: gitArgs(args...), Dir: dir, Env: gitEnv(path.Dir(dir)), Limit: cloneLimit})
	if err == nil && res.Code != 0 {
		err = fmt.Errorf("git %s saiu com código %d em %q", args[0], res.Code, dir)
	}
	return string(res.Stdout), err
}
