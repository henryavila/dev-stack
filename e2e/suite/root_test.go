//go:build e2e

package suite

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
)

// caseRootCancel usa o sudo de verdade, sem o devstack: não muda a máquina.
func caseRootCancel(t *testing.T, _ suiteEnv) {
	t.Helper()
	checkSudoRelays(t)
	checkCancelledRoot(t)
}

// checkSudoRelays confere que o SIGTERM mandado ao sudo, por root, chega ao
// timeout, que encerra o comando. O processo comum não pode mandá-lo.
func checkSudoRelays(t *testing.T) {
	t.Helper()
	const marker = "864219"
	cmd := exec.Command("sudo", "-n", "--", "timeout", "--signal=TERM", "--kill-after=5s", "300s", "sleep", marker)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait() // só o fim interessa: o código é o do sinal
		close(ended)
	}()
	waitPIDs(t, marker, true)
	if err := cmd.Process.Signal(os.Interrupt); !errors.Is(err, os.ErrPermission) {
		t.Errorf("o usuário comum mandou sinal ao sudo: erro = %v, quer sem permissão", err)
	}
	sudo(t, "kill", "-TERM", strconv.Itoa(cmd.Process.Pid))
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		sudo(t, "kill", "-KILL", strconv.Itoa(cmd.Process.Pid))
		t.Error("o sudo não acabou em 10 s depois do SIGTERM")
	}
	waitPIDs(t, marker, false)
}

// checkCancelledRoot confere que, quando o Run de uma chamada cancelada volta, o
// comando de root não está mais vivo.
func checkCancelledRoot(t *testing.T) {
	t.Helper()
	const seconds = "7.864217"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for len(findPIDs(seconds)) == 0 && ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	run := real.NewExec([]string{"PATH=" + os.Getenv("PATH")})
	begin := time.Now()
	_, err := run.Run(ctx, host.Call{Argv: []string{"sleep", seconds}, Limit: 30 * time.Second, Root: true})
	if left := findPIDs(seconds); len(left) != 0 {
		t.Errorf("o Run voltou com o comando de root vivo: %v", left)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run cancelado: erro = %v, quer o do cancelamento", err)
	}
	t.Logf("o Run cancelado voltou em %s", time.Since(begin).Round(time.Millisecond))
}

// waitPIDs espera até 10 s por haver, ou não haver, processo com o marcador.
func waitPIDs(t *testing.T, marker string, want bool) {
	t.Helper()
	for range 100 {
		if (len(findPIDs(marker)) != 0) == want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("processo com %s: quer vivo=%v, e não ficou assim em 10 s", marker, want)
}
