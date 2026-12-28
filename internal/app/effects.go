package app

import (
	"fmt"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
)

// effectsOf devolve os efeitos que o comando pode aplicar (ADR 0003, D05-44).
// Comando fora da lista não aplica nada.
func effectsOf(c domain.Command) []domain.Effect {
	switch c {
	case domain.CommandCheck:
		return []domain.Effect{domain.EffectRead}
	case domain.CommandInstall:
		return []domain.Effect{domain.EffectRead, domain.EffectCreate, domain.EffectStart, domain.EffectRewrite}
	}
	return nil
}

// allow recusa a ação inválida e a de efeito fora do conjunto do comando.
func allow(c domain.Command, a domain.Action) error {
	if err := a.Validate(); err != nil {
		return err
	}
	if !slices.Contains(effectsOf(c), a.Effect) {
		return fmt.Errorf("o %s não aplica o efeito %s", c, a.Effect)
	}
	return nil
}
