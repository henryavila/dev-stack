package vaultgit

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

const maxSealed = 8 << 20 // o do seal: nem lê o que ele recusaria

// Source é o <escopo>.age do clone. Com Why, ele não está lá.
type Source struct {
	Sealed []byte
	Dir    string // o clone
	File   string // onde está
	Sum    string // SHA-256
	Why    string
	None   bool // o clone há, e o escopo ainda não
}

// ErrNotFile é o que está no lugar de um arquivo: um link, uma pasta ou algo grande demais.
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
	return Seen(sealed, dir, name), err
}

// Seen é o Source de um conteúdo que ainda não está no clone.
func Seen(sealed []byte, dir, file string) Source {
	sum := sha256.Sum256(sealed)
	return Source{Sealed: sealed, Dir: dir, File: file, Sum: hex.EncodeToString(sum[:])}
}

type runner = func(context.Context, host.Call) (host.Result, error)

// asking roda o git em dir até o primeiro erro, que fica em failed; depois dele, nada.
func asking(ctx context.Context, run runner, dir string, failed *error) func(args ...string) string {
	return func(args ...string) string {
		if *failed != nil {
			return ""
		}
		res, err := run(ctx, host.Call{Argv: gitArgs(args...), Dir: dir, Env: gitEnv(path.Dir(dir)), Limit: cloneLimit})
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("git %s saiu com código %d em %q", args[0], res.Code, dir)
		}
		*failed = err
		return string(res.Stdout)
	}
}

// branch é o commit do ramo que o clone acompanha desde que nasceu; vazio, o remoto não tem
// nenhum. O @{upstream} não existe no meio de um rebase, e numa proposta é o dela.
func branch(git func(...string) string) string {
	first, _, _ := strings.Cut(git("config", "--local", "--get-regexp", `^branch\..*\.merge$`), "\n")
	_, name, _ := strings.Cut(first, " refs/heads/")
	return strings.TrimSpace(git("for-each-ref", "--format=%(objectname)", "refs/remotes/origin/"+name))
}

// puts diz se algum commit de revs pôs o blob em name. O -m e o --find-object fariam o git
// seguir também o lado do merge que não valeu. "refs/vazio" é um nome que não existe.
func puts(git func(...string) string, name, id string, revs ...string) bool {
	args := append([]string{"log", "--format=", "--raw", "-c", "--no-abbrev", "--no-renames", "--ignore-missing"}, revs...)
	return slices.ContainsFunc(strings.Split(git(append(args, "--", name)...), "\n"), func(line string) bool {
		change, _, _ := strings.Cut(line, "\t") // …, o blob novo e a letra da mudança
		return strings.HasSuffix(strings.TrimRight(change, "ADMT"), " "+id+" ")
	})
}

// Upstream é o que o clone sabe que o remoto tem do escopo, e o que tinha quando se separaram.
func Upstream(ctx context.Context, run runner, dir, scope string) (out []Source, err error) {
	git := asking(ctx, run, dir, &err)
	tip := cmp.Or(branch(git), "refs/vazio")
	for _, at := range []string{tip, strings.TrimSpace(git("merge-base", "HEAD", tip))} {
		out = append(out, Seen([]byte(git("cat-file", "blob", at+":"+scope+".age")), dir, ""))
	}
	return out, err
}

// Blob é um <escopo>.age: o nome no git, e o commit do ramo do cofre quando ele nasceu, ou "".
type Blob struct{ ID, Base string }

// Unsent é o que o clone tem, ou vai ter, em name, se o remoto não tem o mesmo ali.
func Unsent(ctx context.Context, run runner, src Source, name string) (b Blob, err error) {
	git := asking(ctx, run, src.Dir, &err)
	b.Base, b.ID = branch(git), strings.TrimSpace(git("hash-object", "--path="+name, "--", src.File))
	if b.Base != "" && slices.Contains(strings.Fields(git("ls-tree", b.Base, "--", name)), b.ID) {
		return Blob{}, err
	}
	if err == nil && b.ID == "" {
		err = fmt.Errorf("git hash-object não respondeu em %q", src.Dir)
	}
	return b, err
}

// State é o que o clone sabe de um Blob. Waits é nem um nem outro: ainda pode chegar.
type State int

const Waits, Arrived, Lost State = 0, 1, 2

// Fate diz se o blob de name chegou ao ramo do cofre depois da base, se perdeu ou espera, também
// numa proposta que o remoto tem. Sem a base no ramo, não há como dizer que chegou.
func Fate(ctx context.Context, run runner, fsys host.ReadFS, dir, name string, b Blob) (state State, err error) {
	git := asking(ctx, run, dir, &err)
	tip := branch(git)
	_, gone := fsys.Lstat(path.Join(dir, name))
	switch {
	case tip != "" && strings.Contains(git("rev-list", tip), b.Base) && puts(git, name, b.ID, tip, "--not", cmp.Or(b.Base, "refs/vazio")):
		state = Arrived
	case puts(git, name, b.ID, "--full-history", "HEAD", "--branches", "--remotes=origin", "--not", cmp.Or(tip, "refs/vazio")),
		slices.Contains(strings.Fields(git("ls-files", "--stage", "--", name)), b.ID),
		!errors.Is(gone, fs.ErrNotExist) && strings.TrimSpace(git("hash-object", "--", name)) == b.ID:
	default:
		state = Lost
	}
	return state, err
}
