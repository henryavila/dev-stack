package testkit

import (
	"context"
	"strings"
	"testing"
)

// A pergunta além do roteiro é erro, e sem roteiro não há terminal.
func TestPromptRoteiro(t *testing.T) {
	ctx := context.Background()
	p := NewPrompt("um", "s")
	if first, err := NewPrompt("um", "dois").answer(ctx, "a"); err != nil || first != "um" {
		t.Fatalf("primeira resposta = %q, %v", first, err)
	}
	if _, err := p.Secret(ctx, "a"); err != nil {
		t.Fatalf("primeira pergunta: %v", err)
	}
	if ok, err := p.Confirm(ctx, "b"); err != nil || !ok {
		t.Fatalf("segunda resposta = %v, %v", ok, err)
	}
	if _, err := p.Secret(ctx, "terceira"); err == nil || !strings.Contains(err.Error(), "terceira") {
		t.Errorf("Secret fora do roteiro = %v", err)
	}
	if ok, err := p.Confirm(ctx, "quarta"); err == nil || ok {
		t.Errorf("Confirm fora do roteiro = %v, %v", ok, err)
	}
	if !p.Interactive() {
		t.Error("o roteiro esgotado não tira o terminal")
	}
	none := NewPrompt()
	if none.Interactive() {
		t.Error("sem roteiro, Interactive = true")
	}
	if _, err := none.Secret(ctx, "a"); err == nil {
		t.Error("sem roteiro, Secret não deu erro")
	}
	if _, err := none.Confirm(ctx, "a"); err == nil {
		t.Error("sem roteiro, Confirm não deu erro")
	}
}
