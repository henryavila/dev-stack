package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
)

const needIdentity = "rode devstack identity import <arquivo> e repita"

// VaultSave é o pedido do vault capture e do vault edit. Commit e Push respondem
// sim às duas perguntas.
type VaultSave struct {
	Dir          string
	Commit, Push bool
}

// VaultCapture leva ao cofre o que a pessoa mudou nos destinos do projeto.
func VaultCapture(ctx context.Context, d Deps, in VaultSave, emit func(domain.Event)) {
	saveVault(ctx, d, domain.CommandVaultCapture, in, emit)
}

// VaultEdit muda o cofre a partir do que ele tem, sem olhar os destinos.
func VaultEdit(ctx context.Context, d Deps, in VaultSave, emit func(domain.Event)) {
	saveVault(ctx, d, domain.CommandVaultEdit, in, emit)
}

func saveVault(ctx context.Context, d Deps, c domain.Command, in VaultSave, emit func(domain.Event)) {
	ref, ok := vaultOf(d, c, in.Dir, emit)
	if !ok {
		return
	}
	if c == domain.CommandVaultEdit {
		if ref.Dir = ""; !d.Prompt.Interactive() {
			emitItem(emit, domain.Item{ID: string(c), State: domain.ItemAction, Detail: "sem terminal para abrir o editor",
				Hint: "rode num terminal, ou mude o destino e use devstack vault capture --commit --push"})
			return
		}
	}
	// Antes de abrir o editor à toa: sem identidade, ninguém leria de volta.
	if _, err := d.Identity.Show(ctx); err != nil {
		it := vaultFailure(ctx, string(c), err)
		if errors.Is(err, fs.ErrNotExist) {
			it = domain.Item{ID: string(c), State: domain.ItemAction, Detail: "esta máquina não tem a identidade do cofre", Hint: needIdentity}
		}
		emitItem(emit, it)
		return
	}
	emitItem(emit, locked(ctx, d, c, func() domain.Item { return keepDraft(ctx, d, c, in, ref, emit) }))
}

// keepDraft vai do Refresh ao push, com a trava, e devolve o item do comando. O
// rascunho sai em todo caminho; o que não saiu reprova o comando.
func keepDraft(
	ctx context.Context, d Deps, c domain.Command, in VaultSave, ref provider.VaultRef, emit func(domain.Event),
) (it domain.Item) {
	id := string(c)
	if err := d.Vault.Refresh(ctx, ref.Repo); err != nil {
		return vaultFailure(ctx, id, err)
	}
	draft, diff, err := d.Vault.Capture(ctx, ref)
	if err != nil {
		return vaultFailure(ctx, id, err)
	}
	defer func() {
		if err := draft.Discard(); err != nil {
			it.State, it.Detail = domain.ItemFail, strings.TrimPrefix(it.Detail+"; "+err.Error(), "; ")
		}
	}()
	if d.Prompt.Interactive() {
		if diff, err = draft.Edit(ctx); err != nil {
			return vaultFailure(ctx, id, err)
		}
	}
	changes := showDiff(ref, diff, emit)
	if changes == "" {
		if len(diff) != 0 {
			return domain.Item{ID: id, State: domain.ItemWarn, Detail: "nada a gravar no cofre, mas o destino está diferente dele"}
		}
		return domain.Item{ID: id, State: domain.ItemOK, Detail: "o cofre já tem tudo: nada a gravar"}
	}
	// Gravar sem commit deixaria o clone parado para a próxima vez.
	if !in.Commit && !d.Prompt.Interactive() {
		return domain.Item{ID: id, State: domain.ItemAction, Detail: "sem terminal para perguntar, e nada foi gravado no cofre",
			Hint: "use --commit e --push"}
	}
	if err := draft.Seal(ctx); err != nil {
		return vaultFailure(ctx, id, err)
	}
	return publish(ctx, d, id, in, ref, changes)
}

// onlyHere são as duas saídas do que outra pessoa tirou do cofre.
const onlyHere = "para pôr de volta no cofre, rode devstack vault capture num terminal e responda sim; " +
	"para aceitar a retirada, apague-a do destino e, se o item saiu inteiro, tire-o do devstack.toml"

// behind é a saída do destino que ficou para trás.
const behind = "para pôr no destino o que o cofre tem, rode devstack vault apply"

// showDiff emite um item por item do cofre e devolve o que muda nele, que as
// perguntas repetem: com --json, os itens só saem no fim.
func showDiff(ref provider.VaultRef, diff []provider.VaultDiff, emit func(domain.Event)) string {
	var all []string
	for _, r := range ref.Items {
		name := itemName(r)
		mine := diffOf(diff, name)
		if mine == "" {
			continue
		}
		it := domain.Item{ID: ref.Project + "/" + name, State: domain.ItemOK, Detail: mine}
		var hints []string
		changes := false
		for _, v := range diff {
			hint := map[string]string{provider.OnlyHere: onlyHere, provider.Behind: behind}[v.Change]
			switch {
			case v.Item != name:
			case hint == "":
				changes = true
			case !slices.Contains(hints, hint):
				hints = append(hints, hint)
			}
		}
		if len(hints) != 0 {
			it.State, it.Hint = domain.ItemWarn, strings.Join(hints, "; ")
		}
		emitItem(emit, it)
		if changes {
			all = append(all, name+": "+mine)
		}
	}
	return strings.Join(all, "; ")
}

// publish pergunta o commit e o push que a linha de comando não respondeu.
func publish(ctx context.Context, d Deps, id string, in VaultSave, ref provider.VaultRef, changes string) domain.Item {
	commit, err := agreed(ctx, d, in.Commit, "Muda no cofre: "+changes+". Fazer o commit no cofre "+ref.Repo+"?")
	if err != nil {
		return vaultFailure(ctx, id, errors.Join(err, d.Vault.Publish(context.WithoutCancel(ctx), ref.Repo, "", false)))
	}
	message := ""
	if commit {
		message = "cofre: atualiza " + ref.Scope
	}
	it := send(ctx, d, id, in, ref.Repo, message)
	if it.State == domain.ItemOK && ref.Dir == "" {
		it.Hint = "rode devstack vault apply para levar a mudança aos destinos"
	}
	return it
}

// send faz o commit do que foi gravado no clone e pergunta o push. Sem message, o commit
// foi recusado, e o item diz como fazê-lo à mão.
func send(ctx context.Context, d Deps, id string, in VaultSave, repo, message string) domain.Item {
	// O commit vem antes da segunda pergunta: um Ctrl-C nela não o desfaz.
	if err := d.Vault.Publish(ctx, repo, message, false); err != nil {
		return vaultFailure(ctx, id, err)
	}
	push, err := agreed(ctx, d, in.Push, "Enviar o commit ao remoto?")
	if err != nil {
		return vaultFailure(ctx, id, fmt.Errorf("o commit foi feito e não foi enviado: %w", err))
	}
	if !push {
		return domain.Item{ID: id, State: domain.ItemWarn, Detail: "o commit foi feito e não foi enviado: ninguém mais o vê",
			Hint: "rode git push no clone; a próxima devstack vault capture para e diz a pasta dele"}
	}
	if err := d.Vault.Publish(ctx, repo, message, true); err != nil {
		return vaultFailure(ctx, id, err)
	}
	return domain.Item{ID: id, State: domain.ItemOK, Detail: "o cofre foi gravado e enviado"}
}

// agreed é o sim já dado na linha de comando, ou o que a pessoa responde. Sem
// terminal, é não.
func agreed(ctx context.Context, d Deps, yes bool, question string) (bool, error) {
	if yes || !d.Prompt.Interactive() {
		return yes, nil
	}
	return d.Prompt.Confirm(ctx, question)
}

// vaultOf é o cofre do projeto da pasta. Falso: não há, ou o projeto não serve, e
// o item já saiu.
func vaultOf(d Deps, c domain.Command, dir string, emit func(domain.Event)) (provider.VaultRef, bool) {
	p, ok := loadProject(d.ReadDeps, CheckInput{Dir: dir}, emit)
	if !ok {
		return provider.VaultRef{}, false
	}
	ref := provider.VaultRef{Project: p.ID, Dir: dir, Repo: p.Vault.Repo, Scope: p.Vault.Scope}
	for _, r := range p.Requirements {
		if r.Resource.Kind == domain.KindVaultItem {
			ref.Items = append(ref.Items, private(r.Resource))
		}
	}
	if len(ref.Items) == 0 {
		emitItem(emit, domain.Item{ID: string(c), State: domain.ItemSkip, Detail: "o projeto não pede nenhum item do cofre"})
	}
	return ref, len(ref.Items) != 0
}

// itemName é o nome do item no cofre. O ID do json em ~/ não o traz.
func itemName(r domain.Resource) string {
	if name := r.Spec["item"]; name != "" {
		return name
	}
	_, name, _ := strings.Cut(r.ID, "/")
	return name
}

// diffOf é a diferença de um item, só com nome de chave.
func diffOf(diff []provider.VaultDiff, item string) string {
	var out []string
	for _, v := range diff {
		if v.Item == item {
			out = append(out, printable(v.Key)+": "+v.Change)
		}
	}
	return strings.Join(out, ", ")
}

// vaultFailure é o item do verbo que não terminou.
func vaultFailure(ctx context.Context, id string, err error) domain.Item {
	it := domain.Item{ID: id, State: domain.ItemFail, Detail: err.Error()}
	switch {
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		it.State = domain.ItemUnverified
	case errors.Is(err, domain.ErrNeedsUser):
		it.State, it.Hint = domain.ItemAction, "faça o que falta e repita"
	}
	return it
}
