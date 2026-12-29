package domain_test

import (
	"errors"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestActionValidate(t *testing.T) {
	valid := domain.Resource{Kind: domain.KindFile, ID: "f"}
	cases := []struct {
		name   string
		action domain.Action
		want   error
	}{
		{"ação zero", domain.Action{}, domain.ErrInvalidEffect},
		{"efeito zero com tipo válido", domain.Action{Resource: valid}, domain.ErrInvalidEffect},
		{"efeito desconhecido", domain.Action{Effect: "delete", Resource: valid}, domain.ErrInvalidEffect},
		{"tipo zero", domain.Action{Effect: domain.EffectCreate}, domain.ErrInvalidKind},
		{"tipo desconhecido", domain.Action{
			Effect:   domain.EffectRead,
			Resource: domain.Resource{Kind: "vault", ID: "x"},
		}, domain.ErrInvalidKind},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.action.Validate()
			if !errors.Is(err, c.want) {
				t.Errorf("Validate() = %v, quer %v", err, c.want)
			}
		})
	}
}

func TestActionValidateAceitaValida(t *testing.T) {
	for _, e := range domain.Effects() {
		for _, k := range domain.ResourceKinds() {
			a := domain.Action{Effect: e, Resource: domain.Resource{Kind: k, ID: "x"}}
			if err := a.Validate(); err != nil {
				t.Errorf("Validate(%q, %q) = %v, quer nil", e, k, err)
			}
		}
	}
}

// O SpecNote é a chave que o app lê do observado (ADR 0031, item 5).
func TestSpecNote(t *testing.T) {
	if domain.SpecNote != "note" {
		t.Errorf("SpecNote = %q", domain.SpecNote)
	}
}
