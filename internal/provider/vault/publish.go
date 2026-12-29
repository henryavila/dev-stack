package vault

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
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
	asked  []seal.Recipient  // a lista que a pessoa pediu, aceita com o commit dela
	sealed vaultgit.Source   // o último cofre que ele gravou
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

// settled resolve as pendências do repositório: a que chegou ao remoto passa a valer, a que
// se perdeu sai, e a que ainda pode chegar fica, se nenhuma mais nova do destino chegou.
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
	for id := range b.Targets {
		for _, p := range b.Targets[id].Pending { // na ordem em que nasceram
			scope, ours := strings.CutPrefix(p.From, path.Base(clone)+"#")
			if !ours {
				continue
			}
			fate, err := vaultgit.Fate(ctx, v.run, v.fs, clone, scope+".age", vaultgit.Blob{ID: p.Blob, Base: p.Base})
			if err == nil && fate != vaultgit.Waits {
				rec := b.Targets[id]
				if fate == vaultgit.Arrived {
					rec = since(rec, p.Sealed)
				}
				valid := map[vaultgit.State]string{vaultgit.Arrived: p.Sealed}[fate]
				b.Targets[id] = rec.Put(vaultdisk.Pending{Sealed: p.Sealed, Record: rec.At(valid)})
				err = b.Save(v.rw)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// recipients é a lista do cofre. Quem pode gravar no repositório pode pôr nela uma
// chave própria, ou tirar a de recuperação: o que mudou desde a lista aceita nesta
// máquina só passa com um sim da pessoa.
func (v *vault) recipients(ctx context.Context, clone string) ([]seal.Recipient, error) {
	list, err := v.list(clone)
	if err == nil {
		err = v.confirm(ctx, clone, list, list)
	}
	if err == nil {
		err = v.accept(clone, list)
	}
	return list, err
}

// accept guarda a lista aceita.
func (v *vault) accept(clone string, list []seal.Recipient) error {
	b, err := v.readBook()
	if err != nil {
		return err
	}
	b.Accept(path.Base(clone), people(list))
	return b.Save(v.rw)
}

func people(list []seal.Recipient) []vaultdisk.Person {
	out := make([]vaultdisk.Person, len(list))
	for i, r := range list {
		out[i] = vaultdisk.Person{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(r.Key))), Name: r.Name, Recovery: r.Recovery}
	}
	return out
}

// confirm pergunta pelo que mudou em list desde a aceita. A chave que a pessoa está pondo, ou
// tirando, para chegar a want ela já confirmou.
func (v *vault) confirm(ctx context.Context, clone string, list, want []seal.Recipient) error {
	b, err := v.readBook()
	if err != nil {
		return err
	}
	in := func(l []seal.Recipient, id string) bool {
		return slices.ContainsFunc(people(l), func(p vaultdisk.Person) bool { return p.ID == id })
	}
	for _, n := range b.News(path.Base(clone), people(list)) {
		if in(list, n.ID) != in(want, n.ID) {
			continue
		}
		short := n.ID[:4]
		for i := 4; i < 32; i += 4 { // como o identity import a mostra
			short += "-" + n.ID[i:i+4]
		}
		who := fmt.Sprintf("%s, chave de impressão %s, %s", n.Name, short, n.Text)
		if err := v.agree(ctx, who+". Aceitar a lista assim?",
			fmt.Errorf("%w: %s: rode num terminal, para confirmar", domain.ErrNeedsUser, who),
			fmt.Errorf("%s: não foi aceito, e nada foi cifrado: confira o %s", who, recipientsFile)); err != nil {
			return err
		}
	}
	return nil
}

func (v *vault) list(clone string) ([]seal.Recipient, error) {
	raw, err := vaultgit.File(v.fs, path.Join(clone, recipientsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: o cofre não diz para quem cifrar: crie %q com schema = 1 e uma tabela [[recipient]] por pessoa, "+
			"com name, key (devstack identity show) e, em exatamente uma, recovery = true", domain.ErrNeedsUser, path.Join(clone, recipientsFile))
	}
	if err != nil {
		return nil, err
	}
	return seal.ParseRecipients(raw)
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
		err := v.git.Commit(ctx, clone, message, v.wrote)
		if err == nil && v.asked != nil {
			err = v.accept(clone, v.asked)
		}
		if err != nil {
			return err
		}
		v.wrote, v.asked = nil, nil
	}
	if !push {
		return nil
	}
	if err := v.git.Push(ctx, clone); err != nil {
		return err
	}
	if err := v.adopt(ctx, v.sealed); err != nil {
		return fmt.Errorf("o cofre foi enviado, mas o registro desta máquina não foi gravado: %w", err)
	}
	return nil
}
