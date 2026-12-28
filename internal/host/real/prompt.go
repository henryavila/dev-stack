package real

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// O terminal do processo, e os bytes de uma resposta, com o Enter.
const ttyPath, maxLine = "/dev/tty", 4096

// prompt usa o modo cru (Ctrl-C é byte, não sinal) e só lê quando há o que ler.
// Sinal que mate o processo na pergunta deixa o terminal sem eco.
type prompt struct{ path string }

// NewPrompt devolve a porta sobre o terminal do processo.
func NewPrompt() host.Prompt { return &prompt{path: ttyPath} }

// openTTY abre o terminal e guarda o estado que set devolve; done o restaura.
func openTTY(path string, set func(int) (*term.State, error)) (f *os.File, done func() error, err error) {
	if f, err = os.OpenFile(path, os.O_RDWR, 0); err == nil {
		var old *term.State
		if old, err = set(int(f.Fd())); err == nil {
			return f, func() error { return errors.Join(term.Restore(int(f.Fd()), old), f.Close()) }, nil
		}
		err = errors.Join(err, f.Close())
	}
	return nil, nil, fmt.Errorf("sem terminal: %w", err)
}

func (p *prompt) Interactive() bool {
	f, err := os.OpenFile(p.path, os.O_RDWR, 0)
	return err == nil && f.Close() == nil
}

func (p *prompt) Secret(ctx context.Context, label string) (domain.Secret, error) {
	buf := make([]byte, maxLine)
	defer clear(buf)
	n, err := p.ask(ctx, label+": ", false, buf)
	if err != nil {
		return domain.Secret{}, err
	}
	return domain.NewSecret(buf[:n]), nil
}

// escolha do executor: o ADR não diz a pontuação nem o que conta como sim.
func (p *prompt) Confirm(ctx context.Context, text string) (bool, error) {
	buf := make([]byte, maxLine)
	n, err := p.ask(ctx, text+" [s/N] ", true, buf)
	a := strings.ToLower(strings.TrimSpace(string(buf[:n])))
	return err == nil && (a == "s" || a == "sim"), err
}

// ask põe em buf a resposta, de n bytes, lendo um a um: o que vem depois fica.
func (p *prompt) ask(ctx context.Context, question string, echo bool, buf []byte) (n int, err error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	f, done, err := openTTY(p.path, term.MakeRaw)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, done()) }()
	// Em modo cru, o "\n" não volta ao começo da linha.
	if _, err := io.WriteString(f, strings.ReplaceAll(question, "\n", "\r\n")); err != nil {
		return 0, fmt.Errorf("escrever no terminal: %w", err)
	}
	defer func() { _, _ = io.WriteString(f, "\r\n") }()
	out := io.Discard
	if echo {
		out = f
	}
	for n < len(buf) {
		if err := waitInput(ctx, int(f.Fd())); err != nil {
			return 0, err
		}
		b := buf[n : n+1]
		if _, err := f.Read(b); err != nil {
			return 0, fmt.Errorf("ler do terminal: %w", err)
		}
		switch b[0] {
		case '\r', '\n':
			return n, nil
		case 0x03, 0x04: // Ctrl-C e Ctrl-D
			return 0, fmt.Errorf("pergunta interrompida: %w", context.Canceled)
		case 0x7f, '\b': // tira o último caractere inteiro
			if _, size := utf8.DecodeLastRune(buf[:n]); size > 0 {
				n -= size
				_, _ = io.WriteString(out, "\b \b")
			}
		default:
			n++
			_, _ = out.Write(b)
		}
	}
	return 0, errors.New("resposta longa demais")
}

// attach liga os três fluxos de cmd ao terminal, sem grupo próprio, para o
// editor o ler; detach desfaz o que um processo encerrado no meio deixou.
func attach(cmd *exec.Cmd, path string) (detach func(), err error) {
	f, done, err := openTTY(path, term.GetState)
	if err != nil {
		return nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = f, f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	return func() { _ = done() }, nil
}
