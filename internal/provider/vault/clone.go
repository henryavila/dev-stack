package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

type vault struct{ vaultgit.Git }

// NewVault junta as operações do cofre; o editor é o do capture e do edit.
func NewVault(rw host.Ports, _ []string) provider.Vault { return vault{vaultgit.New(rw)} }

func (r reader) source(a ask) (vaultgit.Source, error) {
	return vaultgit.Read(r.fs, r.data, a.repo, a.scope)
}

// open abre o cofre e devolve os arquivos do item, que têm de ser os que o
// devstack.toml declara: o age não diz quem cifrou.
func (r reader) open(a ask, s vaultgit.Source) ([]seal.File, error) {
	if s.Why != "" {
		return nil, errors.New(s.Why)
	}
	id, err := r.fs.ReadFile(path.Join(r.data, "identity.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: falta a identidade do cofre nesta máquina: rode devstack identity import", domain.ErrNeedsUser)
	}
	if err != nil {
		return nil, err
	}
	items, err := seal.Decrypt(s.Sealed, a.scope, domain.NewSecret(id))
	if err != nil {
		return nil, fmt.Errorf("%w; se o arquivo %s.age está estragado, apague a pasta %q e repita: ela é clonada de novo", err, a.scope, s.Dir)
	}
	for _, it := range items {
		if it.ID == a.item {
			return it.Files, a.declared(it)
		}
	}
	return nil, fmt.Errorf("o cofre não tem o item %q no escopo %q", a.item, a.scope)
}

func (a ask) declared(it seal.Item) error {
	if it.Kind != a.kind {
		return fmt.Errorf("o item %q é %s no cofre e %s no devstack.toml", a.item, it.Kind, a.kind)
	}
	if len(it.Files) == 0 {
		return fmt.Errorf("o item %q não tem arquivo nenhum no cofre", a.item)
	}
	seen := map[string]bool{}
	for _, f := range it.Files {
		ok := f.Path == a.path()
		if a.kind == kindGlob {
			folder, name := path.Split(f.Path)
			want, _ := path.Split(a.rel)
			ok = folder == want && a.matches(name)
		}
		if !ok {
			return fmt.Errorf("o item %q traz %q, que não é o %q do devstack.toml", a.item, f.Path, a.path())
		}
		if seen[fold(f.Path)] {
			return fmt.Errorf("o item %q traz %q em duas caixas", a.item, f.Path)
		}
		seen[fold(f.Path)] = true
	}
	return nil
}

// path é o destino como está no devstack.toml.
func (a ask) path() string {
	if a.home {
		return "~/" + a.rel
	}
	return a.rel
}
