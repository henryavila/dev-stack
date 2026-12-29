package domain

import (
	"errors"
	"slices"
)

// PlatformID é a plataforma do host (ADR 0009; ADR 0028, item 1).
type PlatformID string

const (
	PlatformLinux PlatformID = "linux"
	PlatformWSL   PlatformID = "wsl"
	PlatformMacOS PlatformID = "macos"
)

// ErrUnsupportedPlatform é o que toda operação de uma plataforma sem suporte
// devolve; a CLI sai 2, antes de qualquer efeito (D05-87).
var ErrUnsupportedPlatform = errors.New("plataforma não suportada")

// ErrNeedsUser é a mudança que só anda com a pessoa; o item sai action. Parte
// dela pode já ter sido feita, e por isso não é o ErrNoRoot do host, que para o
// estado é "nada rodou".
var ErrNeedsUser = errors.New("falta uma ação da pessoa")

// Valid é verdadeiro só para as três plataformas declaradas.
func (p PlatformID) Valid() bool {
	return slices.Contains([]PlatformID{PlatformLinux, PlatformWSL, PlatformMacOS}, p)
}
