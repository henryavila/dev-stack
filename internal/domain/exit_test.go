package domain_test

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// TestExitFor é a tabela da regra do código de saída (ADR 0006, item 12;
// D05-50 e D05-105).
func TestExitFor(t *testing.T) {
	cases := []struct {
		name   string
		states []domain.ItemState
		want   domain.ExitCode
	}{
		{"lista nula", nil, domain.ExitIncomplete},
		{"lista vazia", []domain.ItemState{}, domain.ExitIncomplete},
		{"só ok", []domain.ItemState{domain.ItemOK, domain.ItemOK}, domain.ExitOK},
		{"warn e skip", []domain.ItemState{domain.ItemWarn, domain.ItemSkip}, domain.ExitOK},
		{"action", []domain.ItemState{domain.ItemOK, domain.ItemAction}, domain.ExitFail},
		{"fail", []domain.ItemState{domain.ItemOK, domain.ItemFail, domain.ItemWarn}, domain.ExitFail},
		{"action com fail", []domain.ItemState{domain.ItemAction, domain.ItemFail}, domain.ExitFail},
		{"unverified", []domain.ItemState{domain.ItemUnverified}, domain.ExitIncomplete},
		{"unverified depois de fail", []domain.ItemState{domain.ItemFail, domain.ItemUnverified}, domain.ExitIncomplete},
		{"unverified antes de fail", []domain.ItemState{domain.ItemUnverified, domain.ItemFail}, domain.ExitIncomplete},
		{"unverified depois de action", []domain.ItemState{domain.ItemAction, domain.ItemUnverified}, domain.ExitIncomplete},
		{"unverified antes de action", []domain.ItemState{domain.ItemUnverified, domain.ItemAction}, domain.ExitIncomplete},
		{"estado zero", []domain.ItemState{domain.ItemOK, ""}, domain.ExitIncomplete},
		{"estado zero com fail", []domain.ItemState{domain.ItemFail, ""}, domain.ExitIncomplete},
		{"estado desconhecido", []domain.ItemState{"passed"}, domain.ExitIncomplete},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := domain.ExitFor(c.states); got != c.want {
				t.Errorf("ExitFor(%q) = %d, quer %d", c.states, got, c.want)
			}
		})
	}
}
