// Package resolve une os pedidos dos projetos num recurso por Ref e aponta
// os conflitos (ADR 0026, item 5). É puro: não importa o plan nem faz IO.
package resolve

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
)

// attrDomain é o Attr do conflito de domínio ou alias entre dois sites.
const attrDomain = "domain"

// Ask é o que uma fonte pediu num atributo em conflito.
type Ask struct{ By, Key, Value string }

// Conflict é um atributo que os pedidos de um recurso não conciliam.
type Conflict struct {
	Ref  domain.Ref
	Attr string // chave de Spec em conflito, ou "domain"
	Asks []Ask
}

// Merge une os pedidos de mesmo Ref. Os recursos saem por tipo e ID, e o
// resultado não depende da ordem da entrada, que não muda.
func Merge(reqs []domain.Requirement) ([]domain.Resource, []Conflict) {
	groups := map[domain.Ref][]domain.Requirement{}
	for _, r := range reqs {
		ref := r.Resource.Ref()
		groups[ref] = append(groups[ref], r)
	}
	conflicts, blocked := sharedNames(reqs)
	var merged []domain.Resource
	for _, ref := range slices.SortedFunc(maps.Keys(groups), compareRefs) {
		res, found := unite(ref, groups[ref])
		conflicts = append(conflicts, found...)
		// escolha do executor: recurso em conflito não sai, para ninguém
		// aplicar metade dele.
		if len(found) == 0 && !slices.Contains(blocked, ref) {
			merged = append(merged, res)
		}
	}
	slices.SortFunc(conflicts, compareConflicts)
	return merged, conflicts
}

// unite junta, chave por chave, os pedidos de um Ref num Spec novo.
func unite(ref domain.Ref, reqs []domain.Requirement) (domain.Resource, []Conflict) {
	asks := map[string][]Ask{}
	for _, r := range reqs {
		for k, v := range r.Resource.Spec {
			if k != domain.SpecMin && k != domain.SpecBelow {
				asks[k] = append(asks[k], Ask{By: r.By, Key: r.Key, Value: v})
			}
		}
	}
	spec := map[string]string{}
	var conflicts []Conflict
	for k, a := range asks {
		if slices.ContainsFunc(a, func(o Ask) bool { return o.Value != a[0].Value }) {
			conflicts = append(conflicts, Conflict{Ref: ref, Attr: k, Asks: sortAsks(a)})
			continue
		}
		spec[k] = a[0].Value
	}
	span, rangeAsks, ok := intersect(reqs)
	if !ok {
		// escolha do executor: faixa vazia é um conflito só, em "min", com a
		// faixa inteira que cada um pediu.
		conflicts = append(conflicts, Conflict{Ref: ref, Attr: domain.SpecMin, Asks: sortAsks(rangeAsks)})
	}
	low, below := span.Bounds()
	if low != "" {
		spec[domain.SpecMin] = low
	}
	if below != "" {
		spec[domain.SpecBelow] = below
	}
	return domain.Resource{Kind: ref.Kind, ID: ref.ID, Spec: spec}, conflicts
}

// intersect cruza as faixas pedidas. Falso, com a faixa zero, quando elas não
// se cruzam ou uma não dá para ler.
func intersect(reqs []domain.Requirement) (domain.Range, []Ask, bool) {
	var all domain.Range
	var asks []Ask
	ok := true
	for _, r := range reqs {
		low, below := r.Resource.Spec[domain.SpecMin], r.Resource.Spec[domain.SpecBelow]
		if low == "" && below == "" {
			continue
		}
		asks = append(asks, Ask{By: r.By, Key: r.Key, Value: rangeText(low, below)})
		// escolha do executor: faixa que não dá para ler vira conflito.
		next, err := domain.NewRange(low, below)
		if err != nil {
			ok = false
		}
		if ok {
			all, ok = all.Intersect(next)
		}
	}
	if !ok {
		return domain.Range{}, asks, false
	}
	return all, asks, true
}

// rangeText escreve a faixa como o Range.String, sem exigir que ela valha.
func rangeText(low, below string) string {
	var out []string
	if low != "" {
		out = append(out, ">="+low)
	}
	if below != "" {
		out = append(out, "<"+below)
	}
	return strings.Join(out, " ")
}

// sharedNames acha os domínios e aliases pedidos por mais de um site: um
// conflito por nome, no primeiro site, e todos os sites que o dividem.
// escolha do executor: o ADR não diz qual dos sites vai no Ref.
func sharedNames(reqs []domain.Requirement) ([]Conflict, []domain.Ref) {
	sites := map[string][]domain.Ref{}
	asks := map[string][]Ask{}
	for _, r := range reqs {
		if r.Resource.Kind != domain.KindSite {
			continue
		}
		spec := r.Resource.Spec
		for _, name := range append(strings.Fields(spec["aliases"]), spec[attrDomain]) {
			if name != "" {
				sites[name] = append(sites[name], r.Resource.Ref())
				asks[name] = append(asks[name], Ask{By: r.By, Key: r.Key, Value: name})
			}
		}
	}
	var conflicts []Conflict
	var blocked []domain.Ref
	for name, refs := range sites {
		slices.SortFunc(refs, compareRefs)
		if refs = slices.Compact(refs); len(refs) < 2 {
			continue
		}
		conflicts = append(conflicts, Conflict{Ref: refs[0], Attr: attrDomain, Asks: sortAsks(asks[name])})
		blocked = append(blocked, refs...)
	}
	return conflicts, blocked
}

// sortAsks ordena por quem, chave e valor, e tira o pedido repetido.
func sortAsks(asks []Ask) []Ask {
	slices.SortFunc(asks, compareAsks)
	return slices.Compact(asks)
}

func compareAsks(a, b Ask) int {
	return cmp.Or(cmp.Compare(a.By, b.By), cmp.Compare(a.Key, b.Key), cmp.Compare(a.Value, b.Value))
}

func compareRefs(a, b domain.Ref) int {
	return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
}

// compareConflicts desempata pelos pedidos: um site pode dividir dois nomes.
func compareConflicts(a, b Conflict) int {
	return cmp.Or(compareRefs(a.Ref, b.Ref), cmp.Compare(a.Attr, b.Attr),
		slices.CompareFunc(a.Asks, b.Asks, compareAsks))
}
