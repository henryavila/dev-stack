package tool

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	nodeID      = "node"    // o único runtime que o provider conhece
	attrVersion = "version" // no pedido, a versão exata; no observado, a real, fora da faixa
)

// ask é o pedido lido. Só o texto de uma domain.Version chega à linha de comando
// do mise: dígitos e pontos. "-x", "path:", "ref:", URL e nome de plugin não passam.
type ask struct {
	ref   domain.Ref
	span  domain.Range
	exact *domain.Version // nil é só a faixa
}

// parseAsk recusa o pedido que o provider não sabe conferir.
func parseAsk(r domain.Resource) (ask, error) {
	out := ask{ref: r.Ref()}
	if r.ID != nodeID {
		return ask{}, fmt.Errorf("o provider tool só conhece o %s, e não %q", nodeID, r.ID)
	}
	for _, k := range slices.Sorted(maps.Keys(r.Spec)) {
		if k != domain.SpecMin && k != domain.SpecBelow && k != attrVersion {
			return ask{}, fmt.Errorf("%s: o provider tool não conhece o atributo %q", out.ref, k)
		}
	}
	low, below, exact := r.Spec[domain.SpecMin], r.Spec[domain.SpecBelow], r.Spec[attrVersion]
	if low+below+exact == "" {
		return ask{}, fmt.Errorf("%s: o pedido não diz a versão: fixe runtimes.node no devstack.toml", out.ref)
	}
	var err error
	if out.span, err = domain.NewRange(low, below); err != nil {
		return ask{}, fmt.Errorf("%s: %w", out.ref, err)
	}
	if exact == "" {
		return out, nil
	}
	v, err := domain.ParseVersion(exact)
	if err != nil || !full(v) || !out.span.Contains(v) {
		return ask{}, fmt.Errorf("%s: a versão exata %q tem de ter três números e caber na faixa", out.ref, exact)
	}
	out.exact = &v
	return out, nil
}

// full diz se v é a versão de um node, e não o começo de uma.
func full(v domain.Version) bool { return strings.Count(v.String(), ".") == 2 }

func (a ask) fits(v domain.Version) bool {
	return a.span.Contains(v) && (a.exact == nil || v.Compare(*a.exact) == 0)
}

// toInstall é o que o mise recebe depois de "node@". Ele instala a versão mais
// nova que começa pelo piso; se ela pode passar do teto, é recusa.
func (a ask) toInstall() (string, error) {
	if a.exact != nil {
		return a.exact.String(), nil
	}
	low, _ := a.span.Bounds()
	if low == "" {
		return "", fmt.Errorf("%s: a faixa %s não tem piso, e o mise precisa de um: fixe runtimes.node no devstack.toml",
			a.ref, a.span)
	}
	family, err := domain.ParseRange(low)
	if both, _ := a.span.Intersect(family); err != nil || both != family {
		return "", fmt.Errorf("%s: o mise instalaria a versão mais nova que começa por %s, que pode sair da faixa %s: "+
			"escreva o piso com três números no devstack.toml", a.ref, low, a.span)
	}
	return low, nil
}
