package vault

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const recipientsFile = "recipients.toml"

type vault struct {
	applier
	git    vaultgit.Git
	exec   host.Exec
	prompt host.Prompt
	editor []string
	items  []domain.Resource // os do último Capture
	wrote  []string          // o que o Seal gravou no clone, ainda sem commit
}

// NewVault junta as operações do cofre; o editor é o do capture e do edit.
func NewVault(rw host.Ports, editor []string) provider.Vault {
	return &vault{applier: newApplier(rw), git: vaultgit.New(rw), exec: rw.Exec, prompt: rw.Prompt, editor: editor}
}

// Refresh roda com a trava, no começo de todo comando que grava: o rascunho que
// há ali é de um processo morto.
func (v *vault) Refresh(ctx context.Context, repo string) error {
	swept := v.sweepDrafts()
	return errors.Join(v.git.Refresh(ctx, repo), swept, v.settled(ctx, repo))
}

// settled resolve as pendências do repositório. O cofre que o remoto tem, ou já teve,
// passa a valer no registro; o que ainda espera no clone fica; o resto nunca chegou.
func (v *vault) settled(ctx context.Context, repo string) error {
	clone, err := vaultgit.Dir(v.data, repo)
	if err == nil {
		_, err = v.fs.Lstat(clone)
	}
	if err != nil {
		return nil // sem clone não há como saber, e o Refresh do git já o disse
	}
	b, err := v.readBook()
	if err != nil {
		return err
	}
	for id, rec := range b.Targets {
		if rec.Pending == nil {
			continue
		}
		scope, ours := strings.CutPrefix(rec.Pending.From, path.Base(clone)+"#")
		if !ours {
			continue
		}
		there, err := vaultgit.Arrived(ctx, v.run, clone, rec.Pending.Blob)
		src, unread := vaultgit.Read(v.fs, v.data, repo, scope)
		switch {
		case err != nil || unread != nil:
			return errors.Join(err, unread)
		case there:
			b.Targets[id] = rec.Pending.Record
		case src.Sum != rec.Pending.Sealed:
			b.Targets[id] = rec.At("")
		}
		if err := b.Save(v.rw); err != nil {
			return err
		}
	}
	return nil
}

// recipients é a lista do cofre. Quem pode gravar no repositório pode pôr nela uma
// chave própria, ou tirar a de recuperação: o que mudou desde a lista aceita nesta
// máquina só passa com um sim da pessoa.
func (v *vault) recipients(ctx context.Context, clone string) ([]seal.Recipient, error) {
	raw, err := vaultgit.File(v.fs, path.Join(clone, recipientsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: o cofre não diz para quem cifrar: crie %q com schema = 1 e uma tabela [[recipient]] por pessoa, "+
			"com name, key (devstack identity show) e, em exatamente uma, recovery = true", domain.ErrNeedsUser, path.Join(clone, recipientsFile))
	}
	if err != nil {
		return nil, err
	}
	list, err := seal.ParseRecipients(raw)
	if err != nil {
		return nil, err
	}
	b, err := v.readBook()
	if err != nil {
		return nil, err
	}
	people := make([]vaultdisk.Person, len(list))
	for i, r := range list {
		people[i] = vaultdisk.Person{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(r.Key))), Name: r.Name, Recovery: r.Recovery}
	}
	for _, n := range b.News(path.Base(clone), people) {
		short := n.ID[:4]
		for i := 4; i < 32; i += 4 { // como o identity import a mostra
			short += "-" + n.ID[i:i+4]
		}
		who := fmt.Sprintf("%s, chave de impressão %s, %s", n.Name, short, n.Text)
		if err := v.agree(ctx, who+". Aceitar a lista assim?",
			fmt.Errorf("%w: %s: rode num terminal, para confirmar", domain.ErrNeedsUser, who),
			fmt.Errorf("%s: não foi aceito, e nada foi cifrado: confira o %s", who, recipientsFile)); err != nil {
			return nil, err
		}
	}
	b.Accept(path.Base(clone), people)
	return list, b.Save(v.rw)
}

// agree devolve nil só com o sim da pessoa; alone é o erro sem terminal, e no, o do não.
func (v *vault) agree(ctx context.Context, question string, alone, no error) error {
	if !v.prompt.Interactive() {
		return alone
	}
	yes, err := v.prompt.Confirm(ctx, question)
	if err == nil && !yes {
		return no
	}
	return err
}

func (v *vault) Publish(ctx context.Context, repo, message string, push bool) error {
	clone, err := vaultgit.Dir(v.data, repo)
	if err != nil {
		return err
	}
	if message == "" {
		return vaultgit.Uncommitted(clone, v.wrote)
	}
	if len(v.wrote) != 0 {
		// A pendência vem antes do commit: quem morre depois dele, e envia à mão, não perde
		// o que o cofre teve. Sem a identidade não há como comparar; o envio não depende disso.
		if err := v.adopt(ctx); err != nil && !errors.Is(err, domain.ErrNeedsUser) {
			return errors.Join(fmt.Errorf("o registro desta máquina não foi gravado: %w", err), vaultgit.Uncommitted(clone, v.wrote))
		}
		if err := v.git.Commit(ctx, clone, message, v.wrote); err != nil {
			return err
		}
		v.wrote = nil
	}
	if !push {
		return nil
	}
	if err := v.git.Push(ctx, clone); err != nil {
		return err
	}
	if err := v.adopt(ctx); err != nil {
		return fmt.Errorf("o cofre foi enviado, mas o registro desta máquina não foi gravado: %w", err)
	}
	return nil
}
