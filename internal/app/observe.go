package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/resolve"
)

// observe pergunta ao provider como o recurso está. Depois de uma interrupção
// a resposta não serve para decidir: é erro.
func observe(ctx context.Context, d ReadDeps, r domain.Resource) (domain.State, error) {
	o, ok := d.Observers[r.Kind]
	if !ok {
		return domain.State{}, noProvider(r.Kind)
	}
	got, err := o.Observe(ctx, private(r))
	switch {
	case ctx.Err() != nil && err != nil:
		return domain.State{}, fmt.Errorf("interrompido: %w", err)
	case ctx.Err() != nil:
		return domain.State{}, errors.New("interrompido")
	}
	return got, err
}

// private devolve o recurso com uma cópia do Spec: o que o provider fizer com
// ela não muda o pedido, que serve à comparação.
func private(r domain.Resource) domain.Resource {
	r.Spec = maps.Clone(r.Spec)
	return r
}

func noProvider(k domain.ResourceKind) error {
	return fmt.Errorf("sem provider para %s", k)
}

// difference diz o que se pediu e o que há, só com o que não bate. O que o
// provider viu a mais, como a versão instalada, também entra.
func difference(want domain.Resource, got domain.State) string {
	asked, seen := maps.Clone(want.Spec), maps.Clone(got.Spec)
	if got.Exists {
		for k, v := range want.Spec {
			if have, ok := got.Spec[k]; ok && have == v {
				delete(asked, k)
				delete(seen, k)
			}
		}
	}
	there := "não existe"
	if got.Exists {
		there = "no host: " + specText(seen)
	}
	if len(asked) == 0 {
		return there
	}
	return "pedido: " + specText(asked) + "; " + there
}

// specText escreve os atributos numa linha só: o valor vai entre aspas, com a
// quebra de linha escapada.
func specText(spec map[string]string) string {
	if len(spec) == 0 {
		return "nada disso"
	}
	parts := make([]string, 0, len(spec))
	for _, k := range slices.Sorted(maps.Keys(spec)) {
		parts = append(parts, printable(k)+"="+strconv.Quote(spec[k]))
	}
	return strings.Join(parts, " ")
}

// printable põe entre aspas, no formato do Go, o texto que tem algo a escapar:
// texto de fora não abre uma linha nova.
func printable(s string) string {
	if quoted := strconv.Quote(s); quoted != `"`+s+`"` {
		return quoted
	}
	return s
}

// emitConflicts emite um item fail por conflito, com quem pediu o quê.
func emitConflicts(all []resolve.Conflict, emit func(domain.Event)) {
	for _, c := range all {
		asks := make([]string, 0, len(c.Asks))
		for _, a := range c.Asks {
			asks = append(asks, fmt.Sprintf("%s (%s) pede %q", a.By, a.Key, a.Value))
		}
		emitItem(emit, domain.Item{
			ID: c.Ref.String(), State: domain.ItemFail,
			Detail: "conflito em " + c.Attr + ": " + strings.Join(asks, "; "),
		})
	}
}
