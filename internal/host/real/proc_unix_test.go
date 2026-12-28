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

// TestSinalRecusado troca o sinal por um que falha com EPERM, como o de um
// processo comum para um de root. Com hold, o run só volta quando o processo
// acaba ou no teto; sem hold, volta logo depois do SIGKILL.
func TestSinalRecusado(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		secs     string
		limit    time.Duration
		hold     bool
		cancel   bool
		cause    error
		min, max time.Duration
		ended    bool
	}{
		{"root_cancelado_espera_o_fim", "1.5", time.Minute, true, true, context.Canceled, 1500 * time.Millisecond, 10 * time.Second, true},
		{"root_cancelado_para_no_teto", "300", 1500 * time.Millisecond, true, true, context.Canceled, 1500 * time.Millisecond, 10 * time.Second, false},
		{"root_no_limite", "300", 500 * time.Millisecond, true, false, host.ErrLimit, 700 * time.Millisecond, 10 * time.Second, false},
		{"comum_nao_espera_o_limite", "300", time.Minute, false, true, context.Canceled, 200 * time.Millisecond, 10 * time.Second, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			plan := killPlan{
				kill:  func(int, syscall.Signal) error { return syscall.EPERM },
				grace: 100 * time.Millisecond,
				wait:  100 * time.Millisecond,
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
			pid := cmd.Process.Pid
			gone := errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
			alive := err != nil && strings.Contains(err.Error(), fmt.Sprintf("o processo %d não encerrou", pid))
			if !errors.Is(err, c.cause) || gone != c.ended || alive == c.ended {
				t.Errorf("erro = %v, recolhido = %v; quer %v e recolhido = %v", err, gone, c.cause, c.ended)
			}
		})
	}
}

// TestConferenciaPresa prova que o erro da conferência do sudo cancelada chega
// com o pid do processo que não encerrou.
func TestConferenciaPresa(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sudo"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stuck := fmt.Errorf("%w: preso", context.Canceled)
	e := NewExec([]string{"PATH=" + dir})
	e.run = func(context.Context, *exec.Cmd, time.Duration, bool) (int, error) {
		cancel()
		return 0, stuck
	}
	call := host.Call{Argv: []string{"prog"}, Limit: time.Second, Root: true}
	if _, err := e.Run(ctx, call); !errors.Is(err, stuck) || errors.Is(err, host.ErrNoRoot) {
		t.Errorf("erro = %v, quer %v", err, stuck)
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
