package domain_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestPlatformID(t *testing.T) {
	declared := []domain.PlatformID{domain.PlatformLinux, domain.PlatformWSL, domain.PlatformMacOS}
	want := []domain.PlatformID{"linux", "wsl", "macos"}
	if !slices.Equal(declared, want) {
		t.Errorf("constantes = %q, quer %q", declared, want)
	}
	for _, p := range declared {
		if !p.Valid() {
			t.Errorf("%q é inválido", p)
		}
	}
	checkInvalid(t, domain.PlatformID.Valid, "darwin")
}

func TestErrUnsupportedPlatform(t *testing.T) {
	if err := fmt.Errorf("x: %w", domain.ErrUnsupportedPlatform); !errors.Is(err, domain.ErrUnsupportedPlatform) {
		t.Error("ErrUnsupportedPlatform não é reconhecido no embrulho")
	}
	// O texto é o item que a CLI mostra (ADR 0028).
	if got := domain.ErrUnsupportedPlatform.Error(); got != "plataforma não suportada" {
		t.Errorf("mensagem = %q", got)
	}
}
