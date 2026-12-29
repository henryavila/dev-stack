package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const rotationFile = "rotation.toml"

func (v *vault) Recipients(_ context.Context, repo string) (out []provider.Recipient, err error) {
	clone, err := vaultgit.Cloned(v.fs, v.data, repo)
	if err != nil {
		return nil, err
	}
	list, err := v.list(clone)
	for _, r := range list {
		out = append(out, provider.Recipient(r))
	}
	return out, err
}

// SetRecipients abre e cifra tudo na memória, e só então grava.
func (v *vault) SetRecipients(ctx context.Context, repo string, want []provider.Recipient, identity, pass domain.Secret) ([]provider.Pending, error) {
	clone, err := v.git.Clean(ctx, repo)
	if err != nil {
		return nil, err
	}
	left, err := v.recipients(ctx, clone)
	if err != nil {
		return nil, err
	}
	var to []seal.Recipient
	for _, r := range want {
		to = append(to, seal.Recipient(r))
		left = slices.DeleteFunc(left, func(was seal.Recipient) bool { return was.Name == r.Name })
	}
	list, err := seal.FormatRecipients(to)
	if err == nil && len(identity.Reveal()) != 0 {
		identity, err = seal.UnlockIdentity(identity.Reveal(), pass)
	}
	if err != nil {
		return nil, err
	}
	files, owed, err := v.reseal(clone, repo, to, left, identity)
	if err != nil {
		return nil, fmt.Errorf("nada foi gravado: %w", err)
	}
	v.asked = to
	v.wrote, err = v.git.Save(ctx, append(files, vaultgit.Seen(list, clone, path.Join(clone, recipientsFile))))
	return owed, err
}

// reseal cifra para to todos os escopos do clone, e anota as chaves que left podia ler.
func (v *vault) reseal(clone, repo string, to, left []seal.Recipient, identity domain.Secret) (files []vaultgit.Source, owed []provider.Pending, err error) {
	scopes, unread := vaultgit.Scopes(v.fs, clone)
	rows, err := v.rotation(clone)
	today := v.clock.Now().Format(time.DateOnly)
	if err := errors.Join(err, unread); err != nil {
		return nil, nil, err
	}
	for _, scope := range scopes {
		var items []seal.Item
		var sealed []byte
		src, err := vaultgit.Read(v.fs, v.data, repo, scope)
		if err == nil {
			items, err = v.unlock(scope, src, identity)
		}
		if err == nil {
			sealed, err = seal.Encrypt(scope, items, to)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("escopo %q: %w", scope, err)
		}
		files = append(files, vaultgit.Seen(sealed, clone, src.File))
		for _, r := range left {
			owed = append(owed, due(seal.Owe(&rows, scope, items, r.Name, today))...)
		}
	}
	if len(owed) == 0 {
		return files, nil, nil
	}
	raw, err := seal.FormatRotation(rows)
	return append(files, vaultgit.Seen(raw, clone, path.Join(clone, rotationFile))), owed, err
}

func (v *vault) Rotated(ctx context.Context, repo string, ids []string) error {
	clone, err := v.git.Clean(ctx, repo)
	if err != nil {
		return err
	}
	rows, err := v.rotation(clone)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !seal.Rotate(rows, id, v.clock.Now().Format(time.DateOnly)) {
			return fmt.Errorf("não há rotação com o id %q, e nenhuma foi marcada: rode devstack vault status para ver os ids", id)
		}
	}
	raw, err := seal.FormatRotation(rows)
	if err != nil {
		return err
	}
	v.wrote, err = v.git.Save(ctx, []vaultgit.Source{vaultgit.Seen(raw, clone, path.Join(clone, rotationFile))})
	return err
}

// rotation são todas as rotações do clone, também as feitas.
func (v *vault) rotation(clone string) ([]seal.Pending, error) {
	raw, err := vaultgit.File(v.fs, path.Join(clone, rotationFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return seal.ParseRotation(raw)
}

// due são as que faltam fazer.
func due(rows []seal.Pending) (out []provider.Pending) {
	for _, p := range rows {
		if p.Rotated == "" {
			out = append(out, provider.Pending{ID: p.ID, Member: p.Member, Since: p.Since})
		}
	}
	return out
}
