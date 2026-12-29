package app

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Só entra o que não bate, e o texto de fora fica numa linha só.
func TestDifference(t *testing.T) {
	want := map[string]string{"a": "1", "b": "2"}
	cases := []struct {
		name string
		want map[string]string
		got  domain.State
		text string
	}{
		{"ausente", want, domain.State{}, `pedido: a="1" b="2"; não existe`},
		{"ausente_sem_spec", nil, domain.State{}, "não existe"},
		{"uma_chave", want, domain.State{Exists: true, Spec: map[string]string{"a": "1", "b": "3"}},
			`pedido: b="2"; no host: b="3"`},
		{"chave_que_falta", want, domain.State{Exists: true, Spec: map[string]string{"a": "1"}},
			`pedido: b="2"; no host: nada disso`},
		{"quebra_de_linha", map[string]string{"a\nok": "1\nok"}, domain.State{Exists: true, Spec: map[string]string{"c": "\n"}},
			`pedido: "a\nok"="1\nok"; no host: c="\n"`},
	}
	for _, c := range cases {
		if got := difference(domain.Resource{Spec: c.want}, c.got); got != c.text {
			t.Errorf("%s: %q, quer %q", c.name, got, c.text)
		}
	}
}
