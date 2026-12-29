package real

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// O terminal do processo, e os bytes de uma resposta.
const ttyPath, maxLine = "/dev/tty", 4096

// Depois do Enter de um segredo, o silêncio que se espera e o máximo da espera.
const settleQuiet, settleMax = 50 * time.Millisecond, time.Second

// prompt usa o modo cru (Ctrl-C é byte, não sinal) e só lê quando há o que ler.
// Sinal que mate o processo na pergunta deixa o terminal sem eco.
type prompt struct {
	path  string
	write func(io.Writer, string) (int, error) // io.WriteString, que o teste troca
}

// NewPrompt devolve a porta sobre o terminal do processo.
func NewPrompt() host.Prompt { return &prompt{path: ttyPath, write: io.WriteString} }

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
	return p.secret(ctx, label, make([]byte, maxLine))
}

// secret lê a resposta em buf, que volta zerado.
func (p *prompt) secret(ctx context.Context, label string, buf []byte) (domain.Secret, error) {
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

// ask põe em buf a resposta, de n bytes. Sem eco, o que sobrou na fila de
// entrada é jogado fora em todo fim, para um texto colado não chegar ao shell.
func (p *prompt) ask(ctx context.Context, question string, echo bool, buf []byte) (n int, err error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	f, done, err := openTTY(p.path, term.MakeRaw)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, done()) }()
	fd := int(f.Fd())
	out := io.Writer(f)
	if !echo {
		out = io.Discard
		defer func() { err = errors.Join(err, flushInput(fd)) }()
	}
	// Em modo cru, o "\n" não volta ao começo da linha.
	if _, err := p.write(f, strings.ReplaceAll(question, "\n", "\r\n")); err != nil {
		return 0, fmt.Errorf("escrever no terminal: %w", err)
	}
	defer func() { _, _ = io.WriteString(f, "\r\n") }()
	// O descritor foi aberto aqui: o modo não passa ao terminal dos outros.
	if err := nonblock(fd); err != nil {
		return 0, fmt.Errorf("preparar o terminal: %w", err)
	}
	n, err = readLine(ctx, fd, out, buf)
	// Só a pergunta interrompida não espera o resto de um texto colado.
	if !echo && !errors.Is(err, context.Canceled) {
		err = errors.Join(err, discard(ctx, fd))
	}
	return n, err
}

// discard joga fora o que ainda chega, até o terminal ficar settleQuiet sem nada
// novo, ou até settleMax. O erro é só o do cancelamento: a falha de leitura só
// encerra a espera, e a fila ainda é descartada.
func discard(ctx context.Context, fd int) error {
	limit, cancel := context.WithTimeout(ctx, settleMax)
	defer cancel()
	var b [1]byte
	defer clear(b[:])
	for {
		quiet, stop := context.WithTimeout(limit, settleQuiet)
		err := waitInput(quiet, fd)
		stop()
		if err == nil {
			_, err = readByte(fd, b[:])
		}
		if err != nil {
			return ctx.Err()
		}
	}
}

// readLine lê um byte de cada vez até o Enter, para o que vem depois ficar. A
// resposta que não cabe é lida até o fim antes do erro.
func readLine(ctx context.Context, fd int, echo io.Writer, buf []byte) (n int, err error) {
	var spare [1]byte
	defer clear(spare[:])
	for long := false; ; {
		if err := waitInput(ctx, fd); err != nil {
			return 0, err
		}
		b := spare[:]
		if n < len(buf) {
			b = buf[n : n+1]
		}
		// Falso sem erro: outro leitor do terminal levou o byte.
		ok, err := readByte(fd, b)
		if err != nil {
			return 0, fmt.Errorf("ler do terminal: %w", err)
		}
		if !ok {
			continue
		}
		switch b[0] {
		case '\r', '\n':
			return answered(buf[:n], long)
		case 0x03, 0x04: // Ctrl-C e Ctrl-D
			return 0, fmt.Errorf("pergunta interrompida: %w", context.Canceled)
		case 0x7f, '\b':
			n = erase(buf[:n], echo)
		case 0x15: // Ctrl-U
			for n > 0 {
				n = erase(buf[:n], echo)
			}
		default:
			if n == len(buf) {
				long = true
				continue
			}
			n++
			if b[0] >= ' ' {
				_, _ = echo.Write(b)
			}
		}
	}
}

// answered é o desfecho da linha que terminou no Enter. O erro não diz o que
// se digitou.
func answered(line []byte, long bool) (int, error) {
	switch {
	case long:
		return 0, errors.New("resposta longa demais")
	case bytes.ContainsFunc(line, unicode.IsControl):
		return 0, errors.New("a resposta tem tecla que não é texto")
	}
	return len(line), nil
}

// erase tira o último caractere, inteiro, e devolve o novo tamanho. O de
// controle não apareceu na tela.
func erase(line []byte, echo io.Writer) int {
	r, size := utf8.DecodeLastRune(line)
	if size > 0 && !unicode.IsControl(r) {
		_, _ = io.WriteString(echo, "\b \b")
	}
	return len(line) - size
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
