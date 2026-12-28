package host

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Prompt fala com a pessoa no terminal (ADR 0031, item 8). Sem terminal,
// Interactive é falso, e Secret e Confirm devolvem erro.
type Prompt interface {
	// Secret lê uma linha sem eco.
	Secret(ctx context.Context, label string) (domain.Secret, error)
	// Confirm só é verdadeiro com um sim explícito.
	Confirm(ctx context.Context, text string) (bool, error)
	Interactive() bool
}
