package domain

import (
	"errors"
	"fmt"
)

// Resource é um recurso desejado (ADR 0001).
type Resource struct {
	Kind ResourceKind
	ID   string            // único dentro do tipo
	Spec map[string]string // atributos do tipo; nunca segredo
}

// State é o que o Observe viu de um recurso (ADR 0001).
type State struct {
	Exists bool
	Spec   map[string]string // os atributos do Resource, como estão no host
}

// SpecNote é a chave do State.Spec com o texto do provider; com ela, o app
// emite o item como warn em vez de ok (ADR 0031, item 5).
const SpecNote = "note"

// Action é uma ação do plano (ADR 0001; ADR 0003, item 1).
type Action struct {
	Effect   Effect
	Resource Resource
}

var (
	ErrInvalidEffect = errors.New("efeito inválido")
	ErrInvalidKind   = errors.New("tipo de recurso inválido")
)

// Validate recusa Effect inválido, inclusive o zero (D05-38), e Kind
// inválido. O executor e o harness a chamam antes de todo Apply.
func (a Action) Validate() error {
	if !a.Effect.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidEffect, a.Effect)
	}
	if !a.Resource.Kind.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidKind, a.Resource.Kind)
	}
	return nil
}
