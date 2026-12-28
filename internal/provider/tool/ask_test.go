package tool

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// O que chega ao mise depois de "node@"; o resto é recusa sem comando nem gravação.
func TestPedido(t *testing.T) {
	const lo, hi, exact = domain.SpecMin, domain.SpecBelow, attrVersion
	for _, c := range []struct {
		name string
		r    domain.Resource
		want string // depois de "node@"
		err  string
	}{
		{"faixa", node(lo, "22", hi, "23"), "22", ""},
		{"só piso", node(lo, "22"), "22", ""},
		{"zero à esquerda", node(lo, "022"), "22", ""},
		{"piso de dois números", node(lo, "22.4", hi, "23"), "22.4", ""},
		{"piso exato", node(lo, "22.4.1", hi, "22.5"), "22.4.1", ""},
		{"exata", node(exact, "22.4.1"), "22.4.1", ""},
		{"exata na faixa", node(exact, "22.4.1", lo, "22", hi, "23"), "22.4.1", ""},
		{"exata fora da faixa", node(exact, "24.0.0", hi, "23"), "", "caber na faixa"},
		{"exata curta", node(exact, "22.4"), "", "três números"},
		{"só teto", node(hi, "23"), "", "não tem piso"},
		{"teto dentro do piso", node(lo, "22", hi, "22.5"), "", "três números"},
		{"faixa vazia", node(lo, "23", hi, "22"), "", "faixa vazia"},
		{"nada", node(), "", "não diz a versão"},
		{"atributo", node(lo, "22", "canal", "lts"), "", `"canal"`},
		{"outro runtime", domain.Resource{Kind: domain.KindTool, ID: "--help", Spec: map[string]string{lo: "1"}}, "", "só conhece o node"},
	} {
		b := newBox(t).withMise()
		err := b.apply(c.r)
		_, seen := b.observe(c.r)
		if c.err != "" {
			refused(t, err, c.err)
			refused(t, seen, c.err)
			if len(b.writes) != 0 || b.have != nil {
				t.Errorf("%s: gravou %q e instalou %q", c.name, b.writes, b.have)
			}
			continue
		}
		if err != nil || seen != nil {
			t.Errorf("%s: %v; %v", c.name, err, seen)
		}
		if got := b.ran()[2]; got != "mise install node@"+c.want {
			t.Errorf("%s: rodou %q", c.name, got)
		}
	}
}

// Nada que o mise leia como outra coisa passa por versão.
func TestVersaoHostil(t *testing.T) {
	for _, bad := range []string{
		"-1", "--help", " 22", "22 ", "22 --force", "path:/tmp/x", "ref:main", "prefix:22", "sub-1:22", "latest", "lts",
		"https://exemplo.test/x", "plugin@1", "22;id", "$(id)", "22\n", "../22", "22.x", "v22", "22-rc1", "٢٢",
	} {
		for _, key := range []string{domain.SpecMin, domain.SpecBelow, attrVersion} {
			b := newBox(t).withMise("22.1.0")
			_, seen := b.observe(node(key, bad))
			if err := b.apply(node(key, bad)); err == nil || seen == nil || b.calls != nil || b.writes != nil {
				t.Errorf("%s=%q: %v, %v, rodou %q", key, bad, err, seen, b.ran())
			}
		}
	}
}
