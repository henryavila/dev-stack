package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// walk anda de base até rel sem seguir link e diz se ele existe. É erro o link em
// qualquer componente, o que não é pasta no meio nem arquivo comum no fim, e o
// nome que o disco tem em outra caixa.
func walk(fsys host.ReadFS, base, rel string, folder bool) (bool, error) {
	parts, at := strings.Split(rel, "/"), base
	for i, part := range parts {
		dir := at
		at = path.Join(at, part)
		info, err := fsys.Lstat(at)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		isDir := folder || i < len(parts)-1
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			return false, fmt.Errorf("%q é um link, e o cofre não grava através dele", at)
		case isDir && !info.IsDir():
			return false, fmt.Errorf("%q não é uma pasta", at)
		case !isDir && !info.Mode().IsRegular():
			return false, fmt.Errorf("%q não é um arquivo comum", at)
		}
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == part }) {
			return false, fmt.Errorf("%q já existe no disco com outra caixa: use o mesmo nome", at)
		}
	}
	return true, nil
}

// dest é um destino como está no disco. present é o que o item tem ali: num json,
// a key, e não só o arquivo.
type dest struct {
	exists, present bool
	data            domain.Secret
}

func (r reader) read(a ask, rel string) (dest, error) {
	exists, err := walk(r.fs, a.base, rel, false)
	if err == nil && a.home {
		err = r.outsideProjects(a, rel)
	}
	if err != nil || !exists {
		return dest{}, err
	}
	data, err := r.fs.ReadFile(path.Join(a.base, rel))
	if err != nil {
		return dest{}, err
	}
	d := dest{exists: true, present: true, data: domain.NewSecret(data)}
	if a.kind == kindJSON {
		// O documento que não se lê está presente: quem compara diz o erro.
		if marks, err := a.marks(domain.Secret{}, d.data, rel, nil); err == nil {
			d.present = len(marks) != 0
		}
	}
	return d, nil
}

// outsideProjects recusa o ~/ que cai dentro de um projeto do devstack.
// escolha do executor: o pedido não diz a pasta do projeto, e o que se procura é a
// .devstack.
func (r reader) outsideProjects(a ask, rel string) error {
	for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
		mark := path.Join(a.base, dir, ".devstack")
		if _, err := r.fs.Lstat(mark); err == nil {
			return fmt.Errorf("~/%s fica dentro de um projeto do devstack: use o caminho relativo a ele", rel)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// ignored pergunta ao git se ele ignora o destino. Arquivo já rastreado conta como
// não ignorado. Fora do git, inGit é falso.
func (r reader) ignored(ctx context.Context, a ask, rel string) (yes, inGit bool, err error) {
	// Com ./, o git não lê o começo do nome como outra coisa.
	argv := append(append([]string{"git"}, ignoreArgs()...), "./"+rel)
	res, err := r.run(ctx, host.Call{Argv: argv, Dir: a.base, Limit: ignoreLimit})
	if err != nil || res.Code <= 1 {
		return res.Code == 0, true, err
	}
	for dir := a.base; ; dir = path.Dir(dir) {
		if _, err := r.fs.Lstat(path.Join(dir, ".git")); !errors.Is(err, fs.ErrNotExist) {
			return false, true, fmt.Errorf("git check-ignore em %q saiu com código %d", a.base, res.Code)
		}
		if dir == path.Dir(dir) {
			return false, false, nil
		}
	}
}
