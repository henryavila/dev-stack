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

func (v *vault) Ready(ctx context.Context, repo string) error {
	_, err := v.git.Clean(ctx, repo)
	return err
}

func (v *vault) Proposals(ctx context.Context, repo string) ([]string, error) {
	clone, err := vaultgit.Cloned(v.fs, v.data, repo)
	if err != nil {
		return nil, err
	}
	return v.git.Proposals(ctx, clone)
}

func (v *vault) Recipients(ctx context.Context, repo string) (out []provider.Recipient, sent bool, err error) {
	clone, err := vaultgit.Cloned(v.fs, v.data, repo)
	if err != nil {
		return nil, false, err
	}
	list, err := v.list(clone)
	if err != nil {
		return nil, false, err
	}
	for _, r := range list {
		out = append(out, provider.Recipient(r))
	}
	blob, err := vaultgit.Unsent(ctx, v.exec.Run, vaultgit.Source{Dir: clone, File: recipientsFile}, recipientsFile)
	return out, blob.ID == "", err
}

// SetRecipients abre e cifra tudo na memória, e só então grava.
func (v *vault) SetRecipients(ctx context.Context, repo string, want []provider.Recipient, identity, pass domain.Secret) ([]provider.Pending, error) {
	clone, err := v.git.Clean(ctx, repo)
	if err != nil {
		return nil, err
	}
	was, err := v.list(clone)
	if err != nil {
		return nil, err
	}
	var to []seal.Recipient
	for _, r := range want {
		to = append(to, seal.Recipient(r))
	}
	if err := v.confirm(ctx, clone, was, to); err != nil {
		return nil, err
	}
	list, err := seal.FormatRecipients(to)
	if err == nil && len(identity.Reveal()) != 0 {
		identity, err = seal.UnlockIdentity(identity.Reveal(), pass)
	}
	if err != nil {
		return nil, err
	}
	files, owed, err := v.reseal(ctx, clone, repo, to, was, identity)
	if err != nil {
		return nil, fmt.Errorf("nada foi gravado: %w", err)
	}
	v.asked = to
	v.wrote, err = v.git.Save(ctx, append(files, vaultgit.Seen(list, clone, path.Join(clone, recipientsFile))))
	return owed, err
}

// reseal cifra para to todos os escopos do clone, e anota as chaves que quem não está em to
// podia ler: os de was e os da lista com que cada arquivo foi gravado, que uma proposta
// antiga traz de volta.
func (v *vault) reseal(ctx context.Context, clone, repo string, to, was []seal.Recipient, identity domain.Secret) (files []vaultgit.Source, owed []provider.Pending, err error) {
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
		left, err := v.left(ctx, clone, scope+".age", to, was)
		if err != nil {
			return nil, nil, err
		}
		for _, name := range left {
			owed = append(owed, due(seal.Owe(&rows, scope, items, name, today))...)
		}
	}
	if len(owed) == 0 {
		return files, nil, nil
	}
	raw, err := seal.FormatRotation(rows)
	return append(files, vaultgit.Seen(raw, clone, path.Join(clone, rotationFile))), owed, err
}

// left são os nomes que podiam ler o arquivo name e não estão em to.
func (v *vault) left(ctx context.Context, clone, name string, to, was []seal.Recipient) (out []string, err error) {
	lists, err := v.git.Written(ctx, clone, name, recipientsFile)
	for _, text := range lists {
		if old, err := seal.ParseRecipients([]byte(text)); err == nil { // a que não se lê não cifrou nada
			was = append(slices.Clone(was), old...)
		}
	}
	for _, r := range was {
		if !slices.Contains(out, r.Name) && !slices.ContainsFunc(to, func(now seal.Recipient) bool { return now.Name == r.Name }) {
			out = append(out, r.Name)
		}
	}
	return out, err
}

func (v *vault) Rotated(ctx context.Context, repo string, ids []string) (marked bool, err error) {
	clone, err := v.git.Clean(ctx, repo)
	if err != nil {
		return false, err
	}
	rows, err := v.rotation(clone)
	if err != nil {
		return false, err
	}
	before := slices.Clone(rows)
	for _, id := range ids {
		if !seal.Rotate(rows, id, v.clock.Now().Format(time.DateOnly)) {
			return false, fmt.Errorf("não há rotação com o id %q, e nenhuma foi marcada: rode devstack vault status para ver os ids", id)
		}
	}
	if slices.Equal(before, rows) {
		return false, nil
	}
	raw, err := seal.FormatRotation(rows)
	if err != nil {
		return false, err
	}
	v.wrote, err = v.git.Save(ctx, []vaultgit.Source{vaultgit.Seen(raw, clone, path.Join(clone, rotationFile))})
	return true, err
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
