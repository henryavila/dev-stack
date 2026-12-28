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

// refusal é uma recusa sobre o destino: no Observe vira nota, porque um erro ali
// pararia o install de todos os projetos; no Apply é erro.
type refusal string

func (r refusal) Error() string { return string(r) }

func refuse(format string, args ...any) error { return refusal(fmt.Sprintf(format, args...)) }

// walk anda de base até rel sem seguir link e diz se ele existe. É erro o link em
// qualquer componente, o que não é pasta no meio nem arquivo comum no fim, e o
// nome que o disco tem em outra caixa.
func walk(fsys host.ReadFS, base, rel string, folder bool) (bool, error) {
	if rel == "." {
		return true, nil // a base é da pessoa, e pode ser link
	}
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
			return false, refuse("%q é um link, e o cofre não grava através dele", at)
		case isDir && !info.IsDir():
			return false, refuse("%q não é uma pasta", at)
		case !isDir && !info.Mode().IsRegular():
			return false, refuse("%q não é um arquivo comum", at)
		}
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == part }) {
			return false, refuse("%q já existe no disco com outra caixa: use o mesmo nome", at)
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
			return refuse("~/%s fica dentro de um projeto do devstack: use o caminho relativo a ele", rel)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// exposed diz por que o destino pode ir para um commit; "" é que o git o ignora.
// Arquivo já rastreado conta como não ignorado. Fora do git, deny é falso. Pergunta
// na pasta mais funda que já existe: ela pode ser outro repositório.
func (r reader) exposed(ctx context.Context, a ask, rel string) (why string, deny bool, err error) {
	var at, name string
	for folder := path.Dir(rel); at == ""; folder = path.Dir(folder) {
		ok, err := walk(r.fs, a.base, folder, true)
		if err != nil {
			return "", false, err
		}
		if ok {
			at, name = path.Join(a.base, folder), strings.TrimPrefix(rel, folder+"/")
		}
	}
	// Com ./, o git não lê o começo do nome como outra coisa. Sem a busca de objeto
	// que falta, ele não roda o comando que o config do projeto dá ao remoto.
	argv := append(append([]string{"git"}, ignoreArgs()...), "./"+name)
	res, err := r.run(ctx, host.Call{Argv: argv, Dir: at, Limit: ignoreLimit, Env: []string{"GIT_NO_LAZY_FETCH=1"}})
	switch {
	case err != nil || res.Code == 0:
		return "", false, err
	case res.Code == 1:
		return fmt.Sprintf("o git não ignora %s, e o segredo iria para um commit: ponha-o no .gitignore", rel), true, nil
	}
	for dir := at; ; dir = path.Dir(dir) {
		if _, err := r.fs.Lstat(path.Join(dir, ".git")); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Sprintf("git check-ignore em %q saiu com código %d", at, res.Code), true, nil
		}
		if dir == path.Dir(dir) {
			return "o projeto está fora do git", false, nil
		}
	}
}

// ignored recusa o destino que pode ir para um commit do projeto.
func (r reader) ignored(ctx context.Context, a ask, rel string) error {
	if a.home {
		return nil
	}
	why, deny, err := r.exposed(ctx, a, rel)
	if err == nil && deny {
		err = errors.New(why)
	}
	return err
}

// leftovers são os temporários que um processo morto deixou em dir: têm segredo, e
// o .gitignore do projeto não os conhece. Só o devstack cria esse nome, com 0600.
func leftovers(fsys host.ReadFS, base, folder string) ([]string, error) {
	if ok, err := walk(fsys, base, folder, true); !ok {
		return nil, err
	}
	dir := path.Join(base, folder)
	entries, err := fsys.ReadDir(dir)
	var out []string
	for _, e := range entries {
		number, ours := strings.CutPrefix(e.Name(), ".devstack-")
		if !ours || number == "" || strings.Trim(number, "0123456789") != "" {
			continue
		}
		name := path.Join(dir, e.Name())
		if info, err := fsys.Lstat(name); err == nil && info.Mode() == 0o600 {
			out = append(out, name)
		}
	}
	return out, err
}
