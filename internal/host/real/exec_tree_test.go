//go:build unix

package real_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
)

// waitUntil repete ok até dar certo ou passar o prazo.
func waitUntil(limit time.Duration, ok func() bool) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return true
		}
	}
	return ok()
}

// tree acompanha os processos que um script abre. O script grava um pid por
// linha em $PIDS; o que o teste não viu morrer, a limpeza encerra.
type tree struct {
	file string
	want int
	dead map[int]bool
}

func newTree(t *testing.T, want int) *tree {
	t.Helper()
	p := &tree{file: filepath.Join(t.TempDir(), "pids"), want: want, dead: map[int]bool{}}
	t.Cleanup(func() {
		for _, pid := range p.pids() {
			if pid > 1 && !p.dead[pid] {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	return p
}

func (p *tree) pids() []int {
	data, _ := os.ReadFile(p.file)
	var pids []int
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if pid, err := strconv.Atoi(strings.TrimSuffix(line, "\n")); err == nil && strings.HasSuffix(line, "\n") {
			pids = append(pids, pid)
		}
	}
	return pids
}

func (p *tree) ready() bool { return len(p.pids()) == p.want }

func (p *tree) checkDead(t *testing.T) {
	t.Helper()
	if !p.ready() {
		t.Fatalf("pids = %v, quer %d: o script não chegou a abrir os processos", p.pids(), p.want)
	}
	for _, pid := range p.pids() {
		p.dead[pid] = waitUntil(3*time.Second, func() bool {
			return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
		})
		if !p.dead[pid] {
			t.Errorf("o processo %d continua vivo", pid)
		}
	}
}

func treeExec(t *testing.T, p *tree) *real.Exec {
	t.Helper()
	return real.NewExec([]string{"PATH=" + toolDir(t, "sh", "sleep"), "PIDS=" + p.file})
}

const (
	child    = `echo $$ >> "$PIDS"; sleep 300 & echo $! >> "$PIDS"; wait`
	stubborn = `echo $$ >> "$PIDS"; (trap "" TERM; exec sleep 300) & echo $! >> "$PIDS"; wait`
)

// TestExecEncerraArvore prova que o limite e o cancelamento encerram o neto,
// também o que ignora o SIGTERM.
func TestExecEncerraArvore(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		script string
		cancel bool
		want   error
	}{
		{"limite", child, false, host.ErrLimit},
		{"limite_neto_ignora_term", stubborn, false, host.ErrLimit},
		{"cancelamento", child, true, context.Canceled},
		{"cancelamento_neto_ignora_term", stubborn, true, context.Canceled},
		{"sai_zero_no_term", `trap "exit 0" TERM; ` + child, false, host.ErrLimit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := newTree(t, 2)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			call := shell(c.script)
			if c.cancel {
				go func() {
					waitUntil(10*time.Second, p.ready)
					cancel()
				}()
			} else {
				call.Limit = 2 * time.Second
			}
			res, err := treeExec(t, p).Run(ctx, call)
			if !errors.Is(err, c.want) || !reflect.DeepEqual(res, host.Result{}) {
				t.Errorf("= %+v, %v; quer %v", res, err, c.want)
			}
			p.checkDead(t)
		})
	}
}

// TestExecTermAntesDoKill prova que a árvore recebe SIGTERM e tem tempo de
// terminar: o neto limpa o que abriu depois de o líder já ter morrido.
func TestExecTermAntesDoKill(t *testing.T) {
	t.Parallel()
	p := newTree(t, 2)
	mark := filepath.Join(t.TempDir(), "limpou")
	script := `echo $$ >> "$PIDS"
(trap 'sleep 1; echo x > "` + mark + `"; exit 0' TERM; while :; do sleep 0.05; done) & echo $! >> "$PIDS"
wait`
	call := shell(script)
	call.Limit = 2 * time.Second
	if _, err := treeExec(t, p).Run(context.Background(), call); !errors.Is(err, host.ErrLimit) {
		t.Errorf("erro = %v, quer ErrLimit", err)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Errorf("o neto não terminou a limpeza: %v", err)
	}
	p.checkDead(t)
}

// TestExecNetoSeguraStdout prova que o Run volta com o resultado do líder, que
// já terminou, e não espera o neto.
func TestExecNetoSeguraStdout(t *testing.T) {
	t.Parallel()
	for _, code := range []int{0, 3} {
		t.Run(strconv.Itoa(code), func(t *testing.T) {
			t.Parallel()
			p := newTree(t, 1)
			begin := time.Now()
			call := shell(`echo a; sleep 300 & echo $! >> "$PIDS"; exit ` + strconv.Itoa(code))
			res, err := treeExec(t, p).Run(context.Background(), call)
			if took := time.Since(begin); took > 12*time.Second {
				t.Errorf("levou %v, quer até 12s", took)
			}
			if err != nil || res.Code != code || string(res.Stdout) != "a\n" {
				t.Errorf("= %+v, %v; quer o código %d e a saída do líder", res, err, code)
			}
		})
	}
}

func TestExecMortePorSinal(t *testing.T) {
	t.Parallel()
	e := real.NewExec([]string{"PATH=" + toolDir(t, "sh")})
	res, err := e.Run(context.Background(), shell("kill -9 $$"))
	if err != nil || res.Code != 137 {
		t.Errorf("= %+v, %v; quer código 137", res, err)
	}
}

// TestExecCorridaFimELimite roda processos que terminam junto com o limite: o
// resultado é um dos dois, inteiro, e nenhuma goroutine sobra.
func TestExecCorridaFimELimite(t *testing.T) {
	e := real.NewExec([]string{"PATH=" + toolDir(t, "sh", "sleep")})
	before := runtime.NumGoroutine()
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Go(func() {
			call := shell("echo a; exec sleep 0.05")
			call.Limit = time.Duration(40+2*i) * time.Millisecond
			res, err := e.Run(context.Background(), call)
			normal := err == nil && res.Code == 0 && string(res.Stdout) == "a\n"
			limit := errors.Is(err, host.ErrLimit) && reflect.DeepEqual(res, host.Result{})
			if !normal && !limit {
				t.Errorf("= %+v, %v; quer o fim normal ou só ErrLimit", res, err)
			}
		})
	}
	wg.Wait()
	if !waitUntil(3*time.Second, func() bool { return runtime.NumGoroutine() <= before }) {
		t.Errorf("sobram %d goroutines, havia %d", runtime.NumGoroutine(), before)
	}
}
