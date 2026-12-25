package domain_test

import (
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestObservationAllows(t *testing.T) {
	status := domain.Observation{Program: "svc", Prefix: []string{"status", "-n"}, Limit: time.Second}
	cases := []struct {
		name string
		obs  domain.Observation
		argv []string
		want bool
	}{
		{"programa exato sem prefixo", domain.Observation{Program: "x"}, []string{"x"}, true},
		{"programa exato com prefixo vazio e argumentos", domain.Observation{Program: "x"}, []string{"x", "-v"}, true},
		{"prefixo que casa", status, []string{"svc", "status", "-n"}, true},
		{"argumento a mais depois do prefixo", status, []string{"svc", "status", "-n", "web"}, true},
		{"prefixo incompleto", status, []string{"svc", "status"}, false},
		{"prefixo fora de ordem", status, []string{"svc", "-n", "status"}, false},
		{"outro programa", status, []string{"svx", "status", "-n"}, false},
		{"mesmo programa por caminho", status, []string{"/usr/bin/svc", "status", "-n"}, false},
		{"mesmo programa por caminho relativo", status, []string{"./svc", "status", "-n"}, false},
		{"Program com barra", domain.Observation{Program: "/usr/bin/x"}, []string{"/usr/bin/x"}, false},
		{"Program vazio", domain.Observation{}, []string{""}, false},
		{"Program vazio com argv", domain.Observation{}, []string{"x"}, false},
		{"argv vazio", status, []string{}, false},
		{"argv nulo", domain.Observation{Program: "x"}, nil, false},
		{"-- antes do prefixo", status, []string{"svc", "--", "status", "-n"}, false},
		{"-- como prefixo", domain.Observation{Program: "x", Prefix: []string{"--"}}, []string{"x", "--", "a"}, true},
		{"argumento que imita a opção", status, []string{"svc", "status", "-n=1"}, false},
		{"opção longa que imita o subcomando", status, []string{"svc", "--status", "-n"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.obs.Allows(c.argv); got != c.want {
				t.Errorf("Allows(%q) = %v, quer %v", c.argv, got, c.want)
			}
		})
	}
}

func TestMatch(t *testing.T) {
	decl := []domain.Observation{
		{Program: "svc", Prefix: []string{"status"}, Limit: 2 * time.Second},
		{Program: "svc", Limit: 5 * time.Second},
		{Program: "svc", Prefix: []string{"status", "web"}, Limit: 3 * time.Second},
		{Program: "other", Limit: 9 * time.Second},
	}
	cases := []struct {
		name   string
		decl   []domain.Observation
		argv   []string
		limit  time.Duration
		wantOK bool
	}{
		{"declaração vazia", nil, []string{"svc"}, 0, false},
		{"nenhum item casa", decl, []string{"svd", "status"}, 0, false},
		{"um item casa, limite igual ao declarado", decl[:1], []string{"svc", "status"}, 2 * time.Second, true},
		{"dois casam, vence o maior", decl, []string{"svc", "status"}, 5 * time.Second, true},
		{"maior depois do primeiro", decl[2:3:3], []string{"svc", "status", "web"}, 3 * time.Second, true},
		{"o maior não casa", []domain.Observation{decl[0], decl[3]}, []string{"svc", "status"}, 2 * time.Second, true},
		{"três casam", decl[:3], []string{"svc", "status", "web"}, 5 * time.Second, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			limit, ok := domain.Match(c.decl, c.argv)
			if limit != c.limit || ok != c.wantOK {
				t.Errorf("Match(%q) = (%v, %v), quer (%v, %v)", c.argv, limit, ok, c.limit, c.wantOK)
			}
		})
	}
}

// TestMatchMaiorEmQualquerOrdem confere que o maior limite vence também
// quando ele vem antes de um menor.
func TestMatchMaiorEmQualquerOrdem(t *testing.T) {
	decl := []domain.Observation{
		{Program: "svc", Limit: 7 * time.Second},
		{Program: "svc", Prefix: []string{"a"}, Limit: time.Second},
	}
	limit, ok := domain.Match(decl, []string{"svc", "a"})
	if !ok || limit != 7*time.Second {
		t.Errorf("Match = (%v, %v), quer (7s, true)", limit, ok)
	}
}
