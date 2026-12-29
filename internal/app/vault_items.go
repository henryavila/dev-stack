package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/plan"
	"github.com/henryavila/dev-stack/internal/provider"
)

// VaultApply grava os destinos do cofre de um projeto. O que a pessoa editou fica
// como está, com aviso; com force é trocado, depois de copiado. item é o nome dele,
// com ou sem o projeto na frente; "" são todos.
func VaultApply(ctx context.Context, d Deps, dir, item string, force bool, emit func(domain.Event)) {
	c := domain.CommandVaultApply
	ref, ok := vaultOf(d, c, dir, emit)
	if !ok {
		return
	}
	if item != "" {
		name := strings.TrimPrefix(item, ref.Project+"/")
		ref.Items = slices.DeleteFunc(ref.Items, func(r domain.Resource) bool { return itemName(r) != name })
		if len(ref.Items) == 0 {
			emitItem(emit, domain.Item{ID: string(c), State: domain.ItemFail, Detail: fmt.Sprintf("o projeto não tem o item %q", item),
				Hint: "rode devstack vault list para ver os nomes"})
			return
		}
	}
	session, err := d.Store.Lock(ctx, c)
	if err != nil {
		emitItem(emit, stateFailure(string(c), err))
		return
	}
	if refresh(ctx, d, c, ref.Items, emit) {
		for _, r := range ref.Items {
			emitItem(emit, applyVaultItem(ctx, d, ref, r, force))
		}
	}
	if err := session.Close(); err != nil {
		emitItem(emit, domain.Item{ID: string(c), State: domain.ItemUnverified, Detail: fmt.Sprintf("a trava não foi solta: %v", err)})
	}
}

func applyVaultItem(ctx context.Context, d Deps, ref provider.VaultRef, r domain.Resource, force bool) domain.Item {
	name := itemName(r)
	id := ref.Project + "/" + name
	ref.Items = []domain.Resource{r}
	diff, err := d.Vault.Apply(ctx, ref, name, force)
	edited := diffOf(diff, name)
	switch {
	case err != nil:
		it := vaultFailure(ctx, id, err)
		if it.State == domain.ItemAction {
			it.Hint = needIdentity
		}
		return it
	case edited == "":
		return domain.Item{ID: id, State: domain.ItemOK, Detail: "aplicado"}
	case force:
		return domain.Item{ID: id, State: domain.ItemOK, Detail: "trocado o que estava editado: " + edited,
			Hint: "a cópia do que havia está em vault/backup, na pasta de dados do devstack"}
	}
	return domain.Item{ID: id, State: domain.ItemWarn, Detail: "editado à mão, e não foi trocado: " + edited,
		Hint: "devstack vault capture leva a edição ao cofre; devstack vault apply --force a troca, com cópia"}
}

// VaultStatus diz como cada item do projeto está, e as rotações por fazer do
// repositório. Só lê: vale o clone que há. É também o vault list.
func VaultStatus(ctx context.Context, d Deps, c domain.Command, dir string, emit func(domain.Event)) {
	ref, ok := vaultOf(d, c, dir, emit)
	if !ok {
		return
	}
	for _, r := range ref.Items {
		emitItem(emit, vaultItem(ctx, d, ref, r))
	}
	ref.Items = nil
	_, pending, err := d.Vault.Status(ctx, ref)
	if err != nil {
		emitItem(emit, domain.Item{ID: "rotation", State: domain.ItemUnverified, Detail: err.Error()})
	}
	for _, p := range pending {
		emitItem(emit, domain.Item{ID: "rotation/" + p.ID, State: domain.ItemFail,
			Detail: fmt.Sprintf("rotação pendente: %s podia ler esta chave e saiu do cofre em %s", printable(p.Member), p.Since),
			Hint:   "troque o valor no provedor e guarde o novo com devstack vault edit"})
	}
}

func vaultItem(ctx context.Context, d Deps, ref provider.VaultRef, r domain.Resource) domain.Item {
	it := domain.Item{ID: ref.Project + "/" + itemName(r), State: domain.ItemUnverified}
	ref.Items = []domain.Resource{r}
	diff, _, err := d.Vault.Status(ctx, ref)
	if err != nil {
		if it.Detail = err.Error(); errors.Is(err, domain.ErrNeedsUser) {
			it.State, it.Hint = domain.ItemAction, needIdentity
		}
		return it
	}
	got, err := observe(ctx, d.ReadDeps, r)
	if err != nil {
		it.Detail = err.Error()
		return it
	}
	state := "aplicado"
	if len(diff) != 0 {
		state = "editado"
		it.State, it.Detail = domain.ItemWarn, diffOf(diff, itemName(r))
		it.Hint = "devstack vault capture leva a edição ao cofre; devstack vault apply --force a troca, com cópia"
	} else if _, needed := plan.For(r, got); needed {
		state = "atrasado"
		it.State, it.Detail, it.Hint = domain.ItemWarn, lateWhy(got.Spec), "rode devstack vault apply"
	} else {
		it.State = domain.ItemOK
		it = noted(it, got)
	}
	it.Label, it.Data = it.ID+": "+state, map[string]string{"state": state}
	return it
}

// lateWhy é o motivo do atrasado: o conteúdo, a permissão, que o provider diz na nota,
// ou os dois.
func lateWhy(spec map[string]string) string {
	const content = "o destino não tem o que o cofre tem"
	switch note := spec[domain.SpecNote]; {
	case note == "":
		return content
	case spec["source"] == "aberto":
		return note
	default:
		return content + "; " + note
	}
}
