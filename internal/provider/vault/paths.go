package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
)

// dest é um destino como está no disco. present é o que o item tem ali: num json,
// a key, e não só o arquivo.
type dest struct {
	exists, present bool
	mode            fs.FileMode
	data            domain.Secret
}

// open diz se outros usuários o podem ler e se vale regravá-lo: num disco que não guarda
// permissão, rec tem o modo que ficou.
func (d dest) open(rec vaultdisk.Record) bool { return d.mode&0o077 != 0 && d.mode != rec.Mode }

func (r reader) read(a ask, rel string) (dest, error) {
	exists, err := vaultdisk.Walk(r.fs, a.base, rel, false)
	if err == nil && a.home {
		err = outsideProjects(r.fs, a.base, rel)
	}
	if err != nil || !exists {
		return dest{}, err
	}
	data, err := r.fs.ReadFile(path.Join(a.base, rel))
	if err != nil {
		return dest{}, err
	}
	info, err := r.fs.Lstat(path.Join(a.base, rel))
	if err != nil {
		return dest{}, err
	}
	d := dest{exists: true, present: true, mode: info.Mode().Perm(), data: domain.NewSecret(data)}
	if a.kind == kindJSON {
		// O documento que não se lê está presente: quem compara diz o erro.
		if marks, err := a.marks(domain.Secret{}, d.data, rel, nil); err == nil {
			d.present = len(marks) != 0
		}
	}
	return d, nil
}

// ignored recusa o destino que pode ir para um commit do projeto.
func (r reader) ignored(ctx context.Context, a ask, rel string) error {
	if a.home {
		return nil
	}
	why, deny, err := vaultdisk.Exposed(ctx, r.fs, r.run, a.base, rel)
	if err == nil && deny {
		err = errors.New(why)
	}
	return err
}

// outsideProjects recusa o ~/ que cai dentro de um projeto do devstack.
// escolha do executor: o pedido não diz a pasta do projeto, e o que se procura é a
// .devstack.
func outsideProjects(fsys host.ReadFS, base, rel string) error {
	for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
		mark := path.Join(base, dir, ".devstack")
		if _, err := fsys.Lstat(mark); err == nil {
			return vaultdisk.Refusal(fmt.Sprintf("~/%s fica dentro de um projeto do devstack: use o caminho relativo a ele", rel))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// purge apaga name e o que há dentro, sem seguir link.
func purge(fsys host.FS, name string) error {
	info, err := fsys.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && info.IsDir() {
		var entries []fs.DirEntry
		entries, err = fsys.ReadDir(name)
		for _, e := range entries {
			err = errors.Join(err, purge(fsys, path.Join(name, e.Name())))
		}
	}
	if err != nil {
		return err
	}
	return fsys.Remove(name)
}
