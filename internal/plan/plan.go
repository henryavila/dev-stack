// Package plan compara o desejado com o observado e ordena o que aplicar
// (ADR 0026, item 5). É puro: não faz IO.
package plan

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
)

// kindOrder é a ordem de aplicar os tipos.
func kindOrder() []domain.ResourceKind {
	return []domain.ResourceKind{
		domain.KindPackage, domain.KindCA, domain.KindTool, domain.KindPHP,
		domain.KindService, domain.KindVaultItem, domain.KindFile,
		domain.KindSite, domain.KindWorker, domain.KindStep,
	}
}

// Order devolve uma cópia na ordem de aplicar: por tipo e, dentro dele, por ID.
func Order(want []domain.Resource) []domain.Resource {
	ranks := kindOrder()
	out := slices.Clone(want)
	slices.SortStableFunc(out, func(a, b domain.Resource) int {
		return cmp.Or(
			cmp.Compare(slices.Index(ranks, a.Kind), slices.Index(ranks, b.Kind)),
			cmp.Compare(a.ID, b.ID),
		)
	})
	return out
}

// For devolve a ação que leva o observado ao desejado; falso quando não há
// nada a fazer. Chave que só o observado tem não conta.
func For(want domain.Resource, got domain.State) (domain.Action, bool) {
	effect := domain.EffectCreate
	if got.Exists {
		var differ []string
		for k, v := range want.Spec {
			if seen, ok := got.Spec[k]; !ok || seen != v {
				differ = append(differ, k)
			}
		}
		switch {
		case len(differ) == 0:
			return domain.Action{}, false
		case len(differ) == 1 && differ[0] == domain.SpecRun:
			effect = domain.EffectStart
		default:
			effect = domain.EffectRewrite
		}
	}
	return domain.Action{Effect: effect, Resource: want}, true
}

// Build monta o plano na ordem de Order. Recurso sem estado é erro: não ter
// observado não é "não existe".
func Build(want []domain.Resource, got map[domain.Ref]domain.State) (domain.Plan, error) {
	var actions []domain.Action
	for _, r := range Order(want) {
		state, ok := got[r.Ref()]
		if !ok {
			return domain.Plan{}, fmt.Errorf("plano: sem o estado de %s", r.Ref())
		}
		if a, needed := For(r, state); needed {
			actions = append(actions, a)
		}
	}
	return domain.Plan{Actions: actions}, nil
}
