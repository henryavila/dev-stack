package testkit

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Prompt é o fake de host.Prompt: um roteiro de respostas, em ordem, cada uma
// como a pessoa a digitaria. É seguro para uso concorrente.
type Prompt struct {
	mu      sync.Mutex
	answers []string
	tty     bool
}

var _ host.Prompt = (*Prompt)(nil)

// NewPrompt sem resposta nenhuma é a máquina sem terminal.
// escolha do executor: o ADR não diz como o fake fica sem terminal.
func NewPrompt(answers ...string) *Prompt {
	return &Prompt{answers: slices.Clone(answers), tty: len(answers) > 0}
}

func (p *Prompt) Interactive() bool { return p.tty }

// answer tira do roteiro a resposta da pergunta.
func (p *Prompt) answer(ctx context.Context, question string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !p.tty {
		return "", errors.New("testkit: sem terminal")
	}
	if len(p.answers) == 0 {
		return "", fmt.Errorf("testkit: pergunta fora do roteiro: %q", question)
	}
	a := p.answers[0]
	p.answers = p.answers[1:]
	return a, nil
}

func (p *Prompt) Secret(ctx context.Context, label string) (domain.Secret, error) {
	a, err := p.answer(ctx, label)
	if err != nil {
		return domain.Secret{}, err
	}
	return domain.NewSecret([]byte(a)), nil
}

func (p *Prompt) Confirm(ctx context.Context, text string) (bool, error) {
	a, err := p.answer(ctx, text)
	a = strings.ToLower(strings.TrimSpace(a))
	return err == nil && (a == "s" || a == "sim"), err
}
