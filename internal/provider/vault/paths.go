package vault

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"github.com/henryavila/dev-stack/internal/domain"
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
		err = vaultdisk.OutsideProjects(r.fs, a.base, rel)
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
