//go:build e2e

package suite

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
)

// caseRootCancel usa o sudo de verdade, sem o devstack: não muda a máquina.
func caseRootCancel(t *testing.T, _ suiteEnv) {
	t.Helper()
	t.Run("sudo_repassa_o_sinal", checkSudoRelays)
	t.Run("comando_que_acaba", func(t *testing.T) {
		checkCancelledRoot(t, "8.64217", "exec sleep 8.64217")
	})
	// Com root, o Run não manda sinal e espera o comando acabar. Os dois duram mais
	// do que os 5 s entre os sinais da chamada comum: se eles voltassem a sair, o
	// sudo morreria antes do comando. O neto é o papel do dpkg debaixo do apt-get.
	t.Run("filho_que_ignora_o_sigterm", func(t *testing.T) {
		checkCancelledRoot(t, "12.64218", `trap "" TERM; exec sleep 12.64218`)
	})
	t.Run("neto_que_ignora_o_sigterm", func(t *testing.T) {
		checkCancelledRoot(t, "14.64219", `trap "" TERM; sleep 14.64219; exit 0`)
	})
}

// checkSudoRelays confere que o SIGTERM mandado ao sudo, por root, chega ao
// timeout, que encerra o comando, e anota se o processo comum também consegue
// mandá-lo.
func checkSudoRelays(t *testing.T) {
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
	waitSleep(t, marker, true)
	_, version, _ := runCmd(t, "sudo", "--version")
	t.Logf("%s", version)
	for line := range strings.Lines(readText(t, filepath.Join("/proc", strconv.Itoa(cmd.Process.Pid), "status"))) {
		if strings.HasPrefix(line, "Uid:") {
			t.Logf("sudo em execução, uid real, efetivo, salvo e de arquivo: %s", line)
		}
	}
	t.Logf("o usuário comum manda sinal ao sudo: erro = %v", cmd.Process.Signal(syscall.Signal(0)))
	sudo(t, "kill", "-TERM", strconv.Itoa(cmd.Process.Pid))
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Error("o sudo não acabou em 10 s depois do SIGTERM")
	}
	waitSleep(t, marker, false)
}

// checkCancelledRoot cancela uma chamada de root que já roda e confere que,
// quando o Run volta, o comando não está mais vivo: a trava do install seria
// solta com ele ainda mudando o host.
func checkCancelledRoot(t *testing.T, marker, script string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	begin := time.Now()
	go func() {
		for len(sleeping(marker)) == 0 && ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		begin = time.Now()
		cancel()
	}()
	run := real.NewExec([]string{"PATH=" + os.Getenv("PATH")})
	_, err := run.Run(ctx, host.Call{Argv: []string{"sh", "-c", script}, Limit: 30 * time.Second, Root: true})
	left := sleeping(marker)
	t.Logf("o Run voltou %s depois do cancelamento", time.Since(begin).Round(time.Millisecond))
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run cancelado: erro = %v, quer o do cancelamento", err)
	}
	if len(left) != 0 {
		t.Errorf("o Run voltou com o comando de root vivo: %v", left)
		waitSleep(t, marker, false)
	}
}

// sleeping são os sleep com esse argumento. O sudo e o timeout também o têm no
// argv, e antes dele: não contam.
func sleeping(marker string) []string {
	var out []string
	for _, pid := range findPIDs(marker) {
		data, err := os.ReadFile(filepath.Join("/proc", pid, "cmdline"))
		if err == nil && string(data) == "sleep\x00"+marker+"\x00" {
			out = append(out, pid)
		}
	}
	return out
}

// waitSleep espera até 20 s por haver, ou não haver, o sleep.
func waitSleep(t *testing.T, marker string, want bool) {
	t.Helper()
	for range 200 {
		if (len(sleeping(marker)) != 0) == want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("sleep %s: quer vivo=%v, e não ficou assim em 20 s", marker, want)
}
