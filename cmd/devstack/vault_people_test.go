package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// asked anota as perguntas.
type asked struct {
	*testkit.Prompt
	text *[]string
}

func (a asked) Confirm(ctx context.Context, text string) (bool, error) {
	*a.text = append(*a.text, text)
	return a.Prompt.Confirm(ctx, text)
}

// Pessoa nova na lista só recebe o cofre depois do sim, com o nome e a impressão, e
// a resposta vale para as próximas vezes. Chave trocada pergunta de novo.
func TestCapturaPessoaNova(t *testing.T) {
	c := newCaptor(t, "A=1\n")
	clone := c.clone(t)
	age1 := fileText(t, clone+"/fixture-a.age")
	putFile(t, c.dir+"/.env", "A=2\n")
	for name, p := range map[string]*testkit.Prompt{"sem terminal": testkit.NewPrompt(), "não": testkit.NewPrompt("n")} {
		_, err := c.capture(t, c.vault(p), true)
		fails(t, err, "pessoa-0")
		if errors.Is(err, domain.ErrNeedsUser) != (name == "sem terminal") {
			t.Errorf("%s: %v", name, err)
		}
		if fileText(t, clone+"/fixture-a.age") != age1 || c.output(t, clone, "status", "--porcelain") != "" {
			t.Errorf("%s: cifrou", name)
		}
	}
	var text []string
	if _, err := c.capture(t, c.vault(asked{testkit.NewPrompt("s"), &text}), true); err != nil {
		t.Fatal(err)
	}
	print := shortPrint(c.id.Recipient().String())
	if len(text) != 1 || !strings.Contains(text[0], "pessoa-0") || !strings.Contains(text[0], print) || strings.Contains(text[0], "age1") {
		t.Errorf("perguntas = %q, quer a impressão %s", text, print)
	}
	putFile(t, c.dir+"/.env", "A=3\n")
	if _, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil {
		t.Errorf("a pessoa já aceita: %v", err)
	}
	other, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	c.people(t, c.id, other)
	putFile(t, c.dir+"/.env", "A=4\n")
	text = nil
	_, err = c.capture(t, c.vault(asked{testkit.NewPrompt("n"), &text}), true)
	fails(t, err, "pessoa-1")
	if len(text) != 1 || !strings.Contains(text[0], shortPrint(other.Recipient().String())) {
		t.Errorf("perguntas = %q", text)
	}
}

// shortPrint é a impressão que o identity import mostra: SHA-256, 32 letras em grupos.
func shortPrint(key string) string {
	text := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))[:32]
	var groups []string
	for i := 0; i < len(text); i += 4 {
		groups = append(groups, text[i:i+4])
	}
	return strings.Join(groups, "-")
}

// A chave de except é de outro dono: o valor daqui não troca o do cofre, e a que ele
// não tem aparece na diferença antes de entrar.
func TestCapturaExcept(t *testing.T) {
	c := newCaptor(t, "A=1\nHOST=do-cofre\n")
	c.ref.Items[0].Spec["except"] = "HOST PORTA"
	putFile(t, c.dir+"/.env", "A=1\nHOST=daqui\n")
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); err != nil || diff != "" {
		t.Errorf("diferença = %q, %v", diff, err)
	}
	putFile(t, c.dir+"/.env", "A=2\nHOST=daqui\nPORTA=1\n")
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt("s")), true); err != nil || diff != "A: mudou, PORTA: nova" {
		t.Errorf("diferença = %q, %v", diff, err)
	}
	if got := c.published(t); got != "A=2\nHOST=do-cofre\nPORTA=1\n" {
		t.Errorf("cofre = %q", got)
	}
}
