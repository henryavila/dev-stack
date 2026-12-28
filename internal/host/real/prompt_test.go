//go:build linux

package real

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// pty é um pseudoterminal do teste: master é o lado da pessoa, e slave fica
// aberto para o estado do terminal sobreviver entre as aberturas.
type pty struct {
	master, slave *os.File
	seen          strings.Builder
}

func newPTY(t *testing.T) *pty {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("o ambiente não deixa abrir /dev/ptmx: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	fd := int(master.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatalf("destravar o pseudoterminal: %v", err)
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatalf("número do pseudoterminal: %v", err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatalf("abrir o lado do processo: %v", err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	return &pty{master: master, slave: slave}
}

func (p *pty) state(t *testing.T) term.State {
	t.Helper()
	s, err := term.GetState(int(p.slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	return *s
}

// until lê do master até aparecer text, sem passar de 5 s.
func (p *pty) until(t *testing.T, text string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for !strings.Contains(p.seen.String(), text) {
		if err := waitInput(ctx, int(p.master.Fd())); err != nil {
			t.Fatalf("esperando %q, li %q: %v", text, p.seen.String(), err)
		}
		buf := make([]byte, 256)
		n, err := p.master.Read(buf)
		if err != nil {
			t.Fatalf("ler o master: %v", err)
		}
		p.seen.Write(buf[:n])
	}
}

func (p *pty) typing(t *testing.T, text string) {
	t.Helper()
	if _, err := io.WriteString(p.master, text); err != nil {
		t.Fatal(err)
	}
}

func onPTY(path string) *prompt { return &prompt{path: path, write: io.WriteString} }

// next é o que o próximo leitor do terminal recebe.
func (p *pty) next(t *testing.T) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := waitInput(ctx, int(p.slave.Fd())); err != nil {
		t.Fatalf("a linha sumiu: %v", err)
	}
	buf := make([]byte, 8192)
	n, err := p.slave.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf[:n])
}

// reply é o desfecho de uma pergunta.
type reply struct {
	line string
	yes  bool
	err  error
}

// asking roda a pergunta numa goroutine, que o teste espera terminar.
func asking(t *testing.T, ctx context.Context, question func(context.Context) reply) <-chan reply {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	out, done := make(chan reply, 1), make(chan struct{})
	t.Cleanup(func() { cancel(); <-done })
	go func() {
		defer close(done)
		out <- question(ctx)
	}()
	return out
}

// secret pergunta por Secret. O valor não sai dele aqui: o L-SEC só deixa o
// cofre chamar o Reveal.
func secret(p host.Prompt) func(context.Context) reply {
	return func(ctx context.Context) reply {
		_, err := p.Secret(ctx, "senha")
		return reply{err: err}
	}
}

// line é a pergunta sem eco do Secret, com os bytes antes de virarem segredo.
func line(p *prompt) func(context.Context) reply {
	return func(ctx context.Context) reply {
		buf := make([]byte, maxLine)
		n, err := p.ask(ctx, "senha: ", false, buf)
		return reply{line: string(buf[:n]), err: err}
	}
}

func confirm(p host.Prompt) func(context.Context) reply {
	return func(ctx context.Context) reply {
		yes, err := p.Confirm(ctx, "segue?")
		return reply{yes: yes, err: err}
	}
}

func wait(t *testing.T, c <-chan reply) reply {
	t.Helper()
	select {
	case r := <-c:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("a pergunta não voltou")
		return reply{}
	}
}

// Na confirmação o que se digita aparece, e apagar não come a pergunta.
func TestPromptEcoApaga(t *testing.T) {
	tty := newPTY(t)
	out := asking(t, context.Background(), confirm(onPTY(tty.slave.Name())))
	tty.until(t, "segue? [s/N] ")
	tty.typing(t, "n\x7f\x7fs\r")
	if got := wait(t, out); got != (reply{yes: true}) {
		t.Errorf("= %+v", got)
	}
	tty.until(t, "\r\n")
	if got, want := tty.seen.String(), "segue? [s/N] n\b \bs\r\n"; got != want {
		t.Errorf("tela = %q, quer %q", got, want)
	}
}

// A mesma tabela contra o falso e o real, este num pseudoterminal; o terminal
// volta ao estado de antes, e o segredo não é ecoado.
func TestPromptContrato(t *testing.T) {
	cases := []struct {
		name    string
		confirm bool
		typed   string // o que a pessoa digita, com o Enter
		answer  string // a resposta do roteiro
		want    reply
	}{
		{"segredo", false, "girafa azul\r", "girafa azul", reply{line: "girafa azul"}},
		{"ctrl_u", false, "errado\x15certo\r", "certo", reply{line: "certo"}},
		{"segredo_vazio", false, "\r", "", reply{}},
		{"segredo_com_nova_linha", false, "abc\n", "abc", reply{line: "abc"}},
		{"apaga", false, "abç\x7fd\be\r", "abe", reply{line: "abe"}},
		{"apaga_o_vazio", false, "\x7fa\r", "a", reply{line: "a"}},
		{"sim", true, "s\r", "s", reply{yes: true}},
		{"sim_por_extenso", true, " SIM \r", " SIM ", reply{yes: true}},
		{"nao", true, "n\r", "n", reply{}},
		{"so_enter_e_nao", true, "\r", "", reply{}},
		{"outra_coisa_e_nao", true, "sima\r", "sima", reply{}},
	}
	for _, c := range cases {
		// Do segredo, o falso só mostra que a resposta foi consumida sem erro.
		t.Run("fake/"+c.name, func(t *testing.T) {
			p, want := testkit.NewPrompt(c.answer), c.want
			question := confirm(p)
			if !c.confirm {
				question, want.line = secret(p), ""
			}
			if got := wait(t, asking(t, context.Background(), question)); got != want {
				t.Errorf("= %+v, quer %+v", got, want)
			}
		})
		t.Run("real/"+c.name, func(t *testing.T) {
			tty := newPTY(t)
			before := tty.state(t)
			p := onPTY(tty.slave.Name())
			label, question := "senha: ", line(p)
			if c.confirm {
				label, question = "segue? [s/N] ", confirm(p)
			}
			out := asking(t, context.Background(), question)
			tty.until(t, label)
			tty.typing(t, c.typed)
			if got := wait(t, out); got != c.want {
				t.Errorf("= %+v, quer %+v", got, c.want)
			}
			tty.until(t, "\r\n")
			if after := tty.state(t); !reflect.DeepEqual(after, before) {
				t.Errorf("estado depois = %+v, antes %+v", after, before)
			}
			echoed := strings.TrimSuffix(strings.TrimPrefix(tty.seen.String(), label), "\r\n")
			if c.confirm && echoed != strings.TrimRight(c.typed, "\r") {
				t.Errorf("a confirmação ecoou %q", echoed)
			}
			if !c.confirm && echoed != "" {
				t.Errorf("o segredo ecoou %q", echoed)
			}
		})
	}
}

// Todo fim sem resposta devolve erro, sem o que foi digitado, e o terminal
// volta ao estado de antes.
func TestPromptSemResposta(t *testing.T) {
	cases := []struct {
		name  string
		typed string
		want  string // o que o erro diz
	}{
		{"ctrl_c", "girafa\x03", "pergunta interrompida: context canceled"},
		{"ctrl_d", "\x04", "pergunta interrompida: context canceled"},
		{"linha_longa", "girafa" + strings.Repeat("z", maxLine) + "\r", "longa demais"},
		{"longa_e_ctrl_c", strings.Repeat("z", maxLine+1) + "\x03", "context canceled"},
		{"cancelado", "girafa", "context canceled"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tty := newPTY(t)
			before := tty.state(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out := asking(t, ctx, secret(onPTY(tty.slave.Name())))
			tty.until(t, "senha: ")
			if reflect.DeepEqual(tty.state(t), before) {
				t.Error("o terminal continua com eco durante a leitura")
			}
			tty.typing(t, c.typed)
			if c.name == "cancelado" {
				time.Sleep(150 * time.Millisecond) // o que foi digitado é consumido antes
				cancel()
			}
			got := wait(t, out)
			if got.err == nil || !strings.Contains(got.err.Error(), c.want) || strings.Contains(got.err.Error(), "girafa") {
				t.Errorf("erro = %v, quer %q", got.err, c.want)
			}
			if after := tty.state(t); !reflect.DeepEqual(after, before) {
				t.Errorf("estado depois = %+v, antes %+v", after, before)
			}
		})
	}
}

// Cancelada a pergunta, o que a pessoa digita depois é de quem ler em seguida.
func TestPromptCanceladoNaoComeOSeguinte(t *testing.T) {
	tty := newPTY(t)
	ctx, cancel := context.WithCancel(context.Background())
	out := asking(t, ctx, secret(onPTY(tty.slave.Name())))
	tty.until(t, "senha: ")
	cancel()
	if got := wait(t, out); !errors.Is(got.err, context.Canceled) {
		t.Fatalf("erro = %v", got.err)
	}
	tty.typing(t, "depois\r")
	if got := tty.next(t); got != "depois\n" {
		t.Errorf("li %q", got)
	}
}

// Falha de leitura: o outro lado fecha no meio da pergunta.
func TestPromptErroDeLeitura(t *testing.T) {
	tty := newPTY(t)
	out := asking(t, context.Background(), secret(onPTY(tty.slave.Name())))
	tty.until(t, "senha: ")
	_ = tty.master.Close()
	// O restaurar também falha num terminal fechado: o erro tem de ser o da leitura.
	if got := wait(t, out); got.err == nil || !strings.Contains(got.err.Error(), "ler do terminal") {
		t.Errorf("erro = %v", got.err)
	}
}

// Contexto já cancelado não toca no terminal nem escreve nele.
func TestPromptJaCancelado(t *testing.T) {
	tty := newPTY(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := onPTY(tty.slave.Name())
	if _, err := p.Secret(ctx, "senha"); !errors.Is(err, context.Canceled) {
		t.Errorf("Secret = %v", err)
	}
	if ok, err := testkit.NewPrompt("s").Confirm(ctx, "segue?"); ok || !errors.Is(err, context.Canceled) {
		t.Errorf("Confirm falso = %v, %v", ok, err)
	}
	tty.typing(t, "x\r")
	tty.until(t, "x")
	if strings.Contains(tty.seen.String(), "senha") {
		t.Errorf("escreveu %q", tty.seen.String())
	}
}

// Sem terminal, Interactive é falso e os outros dois devolvem erro.
func TestPromptSemTerminal(t *testing.T) {
	if got := NewPrompt().(*prompt).path; got != "/dev/tty" {
		t.Errorf("caminho = %q", got)
	}
	ctx := context.Background()
	impls := map[string]host.Prompt{
		"fake": testkit.NewPrompt(),
		"real": onPTY(filepath.Join(t.TempDir(), "nao-existe")),
	}
	for name, p := range impls {
		t.Run(name, func(t *testing.T) {
			if p.Interactive() {
				t.Error("Interactive = true")
			}
			if _, err := p.Secret(ctx, "senha"); err == nil {
				t.Error("Secret sem erro")
			}
			if ok, err := p.Confirm(ctx, "segue?"); err == nil || ok {
				t.Errorf("Confirm = %v, %v", ok, err)
			}
		})
	}
	if !onPTY(newPTY(t).slave.Name()).Interactive() {
		t.Error("com terminal, Interactive = false")
	}
}
