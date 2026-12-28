//go:build unix

package real

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
)

// TestGroupTarget confere a guarda sem mandar sinal: um alvo errado derrubaria
// a sessão de quem roda o teste.
func TestGroupTarget(t *testing.T) {
	for _, pid := range []int{-7, -1, 0, 1} {
		if target, ok := groupTarget(pid); ok || target != 0 {
			t.Errorf("groupTarget(%d) = %d, %v; quer recusa", pid, target, ok)
		}
	}
	if target, ok := groupTarget(4242); !ok || target != -4242 {
		t.Errorf("groupTarget(4242) = %d, %v", target, ok)
	}
}

// sleeper devolve um sleep que a limpeza encerra. O os.Process não manda sinal
// a um processo já recolhido.
func sleeper(t *testing.T, secs string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", secs)
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	return cmd
}

// TestRootSemSinal espia o kill com processos de verdade: na chamada de root
// (hold), nenhum sinal sai, e o run só volta quando o processo acaba ou no teto.
// O kill espiado falha com EPERM: sem root, o run manda os dois sinais e desiste
// do processo que não morreu.
func TestRootSemSinal(t *testing.T) {
	t.Parallel()
	const second = time.Second
	cases := []struct {
		name     string
		secs     string
		limit    time.Duration
		hold     bool
		cancel   bool
		cause    error
		min, max time.Duration
		ended    bool
		sigs     []syscall.Signal
	}{
		{"root_cancelado_espera_o_fim", "1.5", time.Minute, true, true, context.Canceled, 3 * second / 2, 10 * second, true, nil},
		{"root_cancelado_para_no_teto", "300", 3 * second / 2, true, true, context.Canceled, 3 * second / 2, 10 * second, false, nil},
		{"root_no_teto", "300", second / 2, true, false, host.ErrLimit, second / 2, 10 * second, false, nil},
		{"comum_nao_espera_o_limite", "300", time.Minute, false, true, context.Canceled, second / 5, 10 * second, false, []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var sigs []syscall.Signal
			plan := killPlan{
				kill:  func(_ int, sig syscall.Signal) error { sigs = append(sigs, sig); return syscall.EPERM },
				grace: 100 * time.Millisecond, wait: 100 * time.Millisecond,
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if c.cancel {
				cancel()
			}
			cmd, done, begin := sleeper(t, c.secs), make(chan error, 1), time.Now()
			go func() {
				_, err := plan.run(ctx, cmd, c.limit, c.hold)
				done <- err
			}()
			var err error
			select {
			case err = <-done:
			case <-time.After(c.max):
				t.Fatalf("não voltou em %v", c.max)
			}
			if took := time.Since(begin); took < c.min {
				t.Errorf("voltou em %v, antes de %v", took, c.min)
			}
			if !reflect.DeepEqual(sigs, c.sigs) {
				t.Errorf("sinais = %v, quer %v", sigs, c.sigs)
			}
			pid := cmd.Process.Pid
			gone := errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
			alive := err != nil && strings.Contains(err.Error(), fmt.Sprintf("o processo %d não encerrou", pid))
			if !errors.Is(err, c.cause) || gone != c.ended || alive == c.ended {
				t.Errorf("erro = %v, recolhido = %v; quer %v e recolhido = %v", err, gone, c.cause, c.ended)
			}
			// O Ctrl+C do terminal vai ao grupo do devstack, que não é o do processo.
			if group, err := syscall.Getpgid(pid); !c.ended && (err != nil || group != pid) {
				t.Errorf("grupo = %d, %v; quer o do próprio processo, %d", group, err, pid)
			}
		})
	}
}

// TestTetoDoComeco cancela a chamada de root perto do fim do teto: ele conta do
// começo dela, e o cancelamento não lhe dá outro limite inteiro nem prazo a mais.
func TestTetoDoComeco(t *testing.T) {
	t.Parallel()
	const limit, late = 3 * time.Second, 2500 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), late)
	defer cancel()
	begin := time.Now()
	_, err := defaultPlan().run(ctx, sleeper(t, "300"), limit, true)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("erro = %v, quer o do cancelamento", err)
	}
	if took := time.Since(begin); took < limit || took > limit+2*time.Second {
		t.Errorf("voltou em %v, quer %v do começo", took, limit)
	}
}

// TestConferenciaPresa prova que o cancelamento durante a conferência do sudo
// chega junto com o pid do processo que não encerrou, também quando a
// conferência já tinha estourado o limite dela. Se ela terminou bem, só o
// cancelamento volta, e o comando não roda.
func TestConferenciaPresa(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sudo"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		stuck error
	}{
		{"cancelada", fmt.Errorf("%w: preso", context.Canceled)},
		{"no_limite", fmt.Errorf("%w: preso", host.ErrLimit)},
		{"terminou", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runs := 0
			e := NewExec([]string{"PATH=" + dir})
			e.run = func(context.Context, *exec.Cmd, time.Duration, bool) (int, error) {
				runs++
				cancel()
				return 0, c.stuck
			}
			call := host.Call{Argv: []string{"prog"}, Limit: time.Second, Root: true}
			_, err := e.Run(ctx, call)
			if !errors.Is(err, context.Canceled) || errors.Is(err, host.ErrNoRoot) || runs != 1 {
				t.Errorf("erro = %v em %d processos, quer context.Canceled em 1", err, runs)
			}
			if c.stuck == nil && err != context.Canceled || c.stuck != nil && !errors.Is(err, c.stuck) {
				t.Errorf("erro = %v, quer também %v", err, c.stuck)
			}
		})
	}
}

// TestPrazosDeProducao fixa os prazos sem esperar por eles: 5 segundos entre os
// sinais (D05-69) e 6 até desistir (ADR 0010).
func TestPrazosDeProducao(t *testing.T) {
	plan := defaultPlan()
	if plan.grace != 5*time.Second || plan.wait != 6*time.Second {
		t.Errorf("grace = %v, wait = %v; quer 5s e 6s", plan.grace, plan.wait)
	}
}

// TestPrazoEntreSinais fixa os 5 segundos do D05-69 entre o SIGTERM e o
// SIGKILL.
func TestPrazoEntreSinais(t *testing.T) {
	t.Parallel()
	var sigs []syscall.Signal
	var at []time.Time
	plan := defaultPlan()
	plan.kill = func(pid int, sig syscall.Signal) error {
		sigs, at = append(sigs, sig), append(at, time.Now())
		return syscall.Kill(pid, sig)
	}
	_, err := plan.run(context.Background(), sleeper(t, "300"), 50*time.Millisecond, false)
	if !errors.Is(err, host.ErrLimit) || !reflect.DeepEqual(sigs, []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}) {
		t.Fatalf("erro = %v, sinais = %v; quer ErrLimit, SIGTERM e SIGKILL", err, sigs)
	}
	if gap := at[1].Sub(at[0]); gap < 5*time.Second || gap > 7*time.Second {
		t.Errorf("%v entre os sinais, quer 5s", gap)
	}
}

// TestLimitesPedidos confere o que o Run pede ao runner, sem rodar nada: a
// conferência do sudo tem teto de 10 segundos, e só a chamada de root espera o
// processo acabar.
func TestLimitesPedidos(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"sudo", "prog"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	type ask struct {
		limit time.Duration
		hold  bool
	}
	cases := []struct {
		name  string
		limit time.Duration
		root  bool
		want  []ask
	}{
		{"root_longa", time.Hour, true, []ask{{10 * time.Second, true}, {time.Hour + 10*time.Second, true}}},
		{"root_curta", 3 * time.Second, true, []ask{{3 * time.Second, true}, {13 * time.Second, true}}},
		{"comum", time.Hour, false, []ask{{time.Hour, false}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []ask
			e := NewExec([]string{"PATH=" + dir})
			e.run = func(_ context.Context, _ *exec.Cmd, limit time.Duration, hold bool) (int, error) {
				got = append(got, ask{limit, hold})
				return 0, nil
			}
			call := host.Call{Argv: []string{"prog"}, Limit: c.limit, Root: c.root}
			if _, err := e.Run(context.Background(), call); err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("pediu %v, %v; quer %v", got, err, c.want)
			}
		})
	}
}
