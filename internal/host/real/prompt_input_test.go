//go:build linux

package real

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Do que se cola num segredo nada sobra para quem lê depois, que seria o shell;
// na confirmação a fila fica.
func TestPromptNadaSobra(t *testing.T) {
	long := "girafa" + strings.Repeat("z", 3*maxLine)
	cases := []struct {
		name    string
		confirm bool
		pasted  string
		next    string
	}{
		{"tres_linhas", false, "um\rdois\rtres\r", "depois\n"},
		{"longa_de_tres_linhas", false, long + "\rdois\rtres\r", "depois\n"},
		{"ctrl_c_com_resto", false, "um\x03dois\rtres\r", "depois\n"},
		{"confirmacao", true, "s\rresto\n", "resto\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tty := newPTY(t)
			p := onPTY(tty.slave.Name())
			label, question := "senha: ", secret(p)
			if c.confirm {
				label, question = "[s/N] ", confirm(p)
			}
			out := asking(t, context.Background(), question)
			tty.until(t, label)
			tty.typing(t, c.pasted)
			wait(t, out)
			if !c.confirm {
				tty.typing(t, "depois\r")
			}
			if got := tty.next(t); got != c.next {
				t.Errorf("o seguinte leu %q, quer %q", got, c.next)
			}
		})
	}
}

// drip escreve linhas como um colar que chega aos poucos, uma a cada 10 ms; com
// lines negativo, não para. finish espera o fim, ou o manda parar se não houver.
func drip(t *testing.T, tty *pty, lines int) (finish func()) {
	t.Helper()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i != lines; i++ {
			_, _ = io.WriteString(tty.master, "resto\r")
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	finish = sync.OnceFunc(func() {
		if lines < 0 {
			close(stop)
		}
		<-done
	})
	t.Cleanup(finish)
	return finish
}

// O colar que ainda está chegando depois do Enter também não sobra.
func TestPromptColaAosPoucos(t *testing.T) {
	tty := newPTY(t)
	out := asking(t, context.Background(), secret(onPTY(tty.slave.Name())))
	tty.until(t, "senha: ")
	tty.typing(t, "um\r")
	finish := drip(t, tty, 30)
	if got := wait(t, out); got.err != nil {
		t.Fatal(got.err)
	}
	finish()
	tty.typing(t, "depois\r")
	if got := tty.next(t); got != "depois\n" {
		t.Errorf("o seguinte leu %q", got)
	}
}

// A espera pelo silêncio tem limite e respeita o cancelamento; a pergunta
// cancelada não espera.
func TestPromptColaSemFim(t *testing.T) {
	cases := []struct {
		name   string
		typed  string
		cancel bool
		want   error
		within time.Duration
	}{
		{"limite", "um\r", false, nil, 3 * time.Second},
		{"cancelado_na_espera", "um\r", true, context.Canceled, 700 * time.Millisecond},
		{"ctrl_c_nao_espera", "um\x03", false, context.Canceled, 700 * time.Millisecond},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tty := newPTY(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out := asking(t, ctx, secret(onPTY(tty.slave.Name())))
			tty.until(t, "senha: ")
			begin := time.Now()
			tty.typing(t, c.typed)
			drip(t, tty, -1)
			if c.cancel {
				time.Sleep(200 * time.Millisecond)
				cancel()
			}
			got := wait(t, out)
			if took := time.Since(begin); !errors.Is(got.err, c.want) || took > c.within {
				t.Errorf("= %v em %v; quer %v em até %v", got.err, took, c.want, c.within)
			}
		})
	}
}

// Outro processo lendo o mesmo terminal não deixa a pergunta presa numa
// leitura: o cancelamento continua valendo. A janela entre a espera e a leitura
// é estreita, e por isso são várias rodadas.
func TestPromptDoisLeitores(t *testing.T) {
	for range 25 {
		againstOtherReaders(t)
	}
}

// againstOtherReaders cancela uma pergunta enquanto outros leem sem parar.
func againstOtherReaders(t *testing.T) {
	t.Helper()
	tty := newPTY(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := asking(t, ctx, secret(onPTY(tty.slave.Name())))
	tty.until(t, "senha: ")
	var stop atomic.Bool
	var others sync.WaitGroup
	defer func() {
		stop.Store(true)
		others.Wait()
		// Se a pergunta ficou presa, o Enter a solta para o teste terminar.
		_, _ = io.WriteString(tty.master, "\r")
	}()
	for range 4 {
		fd, err := unix.Open(tty.slave.Name(), unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
		if err != nil {
			t.Fatal(err)
		}
		others.Add(1)
		go func() {
			defer others.Done()
			defer func() { _ = unix.Close(fd) }()
			var b [1]byte
			for !stop.Load() {
				_, _ = unix.Read(fd, b[:])
			}
		}()
	}
	for range 200 {
		tty.typing(t, "a")
		time.Sleep(50 * time.Microsecond)
	}
	// Os concorrentes continuam: nada mais chega para soltar uma leitura presa.
	cancel()
	if got := wait(t, out); !errors.Is(got.err, context.Canceled) {
		t.Errorf("erro = %v", got.err)
	}
}

// Tecla de controle não entra calada na resposta, e o erro não diz qual.
func TestPromptTeclas(t *testing.T) {
	for name, typed := range map[string]string{
		"tab": "girafa\t\r", "seta": "girafa\x1b[A\r", "nulo": "gira\x00fa\r", "c1": "girafa\u0085\r",
	} {
		t.Run(name, func(t *testing.T) {
			tty := newPTY(t)
			out := asking(t, context.Background(), line(onPTY(tty.slave.Name())))
			tty.until(t, "senha: ")
			tty.typing(t, typed)
			got := wait(t, out)
			const want = "a resposta tem tecla que não é texto"
			if got.err == nil || got.err.Error() != want || got.line != "" {
				t.Errorf("= %q, %v", got.line, got.err)
			}
		})
	}
}

// Na tela, o Ctrl-U apaga a linha inteira, e a tecla que não apareceu não apaga
// nada ao ser desfeita.
func TestPromptEcoDeControle(t *testing.T) {
	for name, c := range map[string]struct{ typed, screen string }{
		"ctrl_u":      {"abç\x15s\r", "abç\b \b\b \b\b \bs"},
		"tab_apagado": {"s\t\x7f\r", "s"},
		"tab_e_linha": {"a\t\x15s\r", "a\b \bs"},
	} {
		t.Run(name, func(t *testing.T) {
			tty := newPTY(t)
			out := asking(t, context.Background(), confirm(onPTY(tty.slave.Name())))
			tty.until(t, "segue? [s/N] ")
			tty.typing(t, c.typed)
			if got := wait(t, out); got != (reply{yes: true}) {
				t.Errorf("= %+v", got)
			}
			tty.until(t, "\r\n")
			if got, want := tty.seen.String(), "segue? [s/N] "+c.screen+"\r\n"; got != want {
				t.Errorf("tela = %q, quer %q", got, want)
			}
		})
	}
}

// O buffer do segredo volta zerado, com resposta ou sem ela.
func TestPromptApagaOBuffer(t *testing.T) {
	for name, typed := range map[string]string{"resposta": "girafa\r", "ctrl_c": "girafa\x03"} {
		t.Run(name, func(t *testing.T) {
			tty := newPTY(t)
			p, buf := onPTY(tty.slave.Name()), make([]byte, maxLine)
			out := asking(t, context.Background(), func(ctx context.Context) reply {
				_, err := p.secret(ctx, "senha", buf)
				return reply{err: err}
			})
			tty.until(t, "senha: ")
			tty.typing(t, typed)
			wait(t, out)
			if !reflect.DeepEqual(buf, make([]byte, maxLine)) {
				t.Errorf("sobrou %q", strings.TrimRight(string(buf), "\x00"))
			}
		})
	}
}

// Sem conseguir mostrar a pergunta, não se lê a resposta.
func TestPromptFalhaAoEscrever(t *testing.T) {
	tty := newPTY(t)
	before := tty.state(t)
	p := onPTY(tty.slave.Name())
	p.write = func(io.Writer, string) (int, error) { return 0, errors.New("disco cheio") }
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := p.Secret(ctx, "senha")
	if err == nil || !strings.Contains(err.Error(), "escrever no terminal: disco cheio") {
		t.Errorf("erro = %v", err)
	}
	if after := tty.state(t); !reflect.DeepEqual(after, before) {
		t.Errorf("estado depois = %+v, antes %+v", after, before)
	}
}

func openFDs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// Todo descritor aberto se fecha, no caminho que dá certo e no que falha.
func TestPromptFechaDescritores(t *testing.T) {
	// Sem o coletor, nenhum finalizador fecha o que o código esqueceu.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	tty := newPTY(t)
	file := filepath.Join(t.TempDir(), "nao-e-terminal")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := tools(t)
	run := func(path string) {
		p := onPTY(path)
		p.Interactive()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()
		_, _ = p.Secret(ctx, "senha")
		e.tty = path
		_, _ = e.Run(ctx, onTTY("exit 0"))
	}
	for _, path := range []string{tty.slave.Name(), file} {
		run(path) // o runtime abre o que é dele na primeira vez
		before := openFDs(t)
		run(path)
		if after := openFDs(t); after != before {
			t.Errorf("%s: %d descritores, antes %d", path, after, before)
		}
	}
}

// Descritor que não cabe no select é erro, não pânico.
func TestPromptDescritorGrande(t *testing.T) {
	err := waitInput(context.Background(), unix.FD_SETSIZE)
	if err == nil || !strings.Contains(err.Error(), "select") {
		t.Errorf("erro = %v", err)
	}
}
