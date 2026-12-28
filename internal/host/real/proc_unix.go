//go:build unix

package real

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"github.com/henryavila/dev-stack/internal/host"
)

const (
	termGrace = 5 * time.Second // entre o SIGTERM e o SIGKILL (D05-69)
	waitDelay = 6 * time.Second // espera pelo neto que segura o stdout
)

// runProc roda cmd em grupo próprio e devolve o código de saída. Só esta
// goroutine manda sinal e recolhe o processo, nesta ordem: até o cmd.Wait, o
// líder, mesmo morto, segura o pid, e o sinal não alcança um grupo alheio.
func runProc(ctx context.Context, cmd *exec.Cmd, limit time.Duration) (int, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = waitDelay
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	exited := make(chan struct{})
	go func() {
		awaitExit(pid)
		close(exited)
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-exited:
		return reap(cmd)
	case <-ctx.Done():
	case <-timer.C:
	}
	select {
	case <-exited: // terminou junto com o limite: vale o fim normal
		return reap(cmd)
	default:
	}
	cause := ctx.Err()
	if cause == nil {
		cause = host.ErrLimit
	}
	return 0, stop(cmd, exited, cause)
}

// stop encerra o grupo de cmd e devolve cause. Espera os 5 segundos inteiros
// também quando o líder já morreu: um neto pode estar terminando, e o líder
// ainda não recolhido não deixa ver se o grupo esvaziou.
func stop(cmd *exec.Cmd, exited <-chan struct{}, cause error) error {
	pid := cmd.Process.Pid
	signalGroup(pid, syscall.SIGTERM)
	time.Sleep(termGrace)
	signalGroup(pid, syscall.SIGKILL)
	select {
	case <-exited:
		_, _ = reap(cmd)
		return cause
	case <-time.After(waitDelay):
		// O kernel recusou o sinal (processo de root) ou o processo está preso
		// nele. Quem chamou não fica preso junto; o processo é recolhido depois.
		go func() {
			<-exited
			_, _ = reap(cmd)
		}()
		return fmt.Errorf("%w: o processo %d não encerrou", cause, pid)
	}
}

// signalGroup manda sig ao grupo que pid lidera. O erro não muda o que fazer:
// quem confere o fim é o stop.
func signalGroup(pid int, sig syscall.Signal) {
	if target, ok := groupTarget(pid); ok {
		_ = syscall.Kill(target, sig)
	}
}

// groupTarget devolve o alvo do kill para o grupo de pid. Recusa pid menor que
// 2: 0 é o grupo do próprio devstack, e -1, todos os processos do usuário.
func groupTarget(pid int) (int, bool) {
	if pid < 2 {
		return 0, false
	}
	return -pid, true
}

// awaitExit volta quando pid termina, sem recolher o processo (WNOWAIT).
func awaitExit(pid int) {
	const pPID = 1         // P_PID do waitid, igual no Linux e no macOS
	var siginfo [16]uint64 // siginfo_t tem no máximo 128 bytes
	info := unsafe.Pointer(&siginfo)
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, pPID, uintptr(pid),
			uintptr(info), syscall.WEXITED|syscall.WNOWAIT, 0, 0)
		if errno != syscall.EINTR {
			return
		}
	}
}

// reap recolhe o processo e devolve o código de saída; morte por sinal é
// 128+sinal, como no shell (escolha do executor). O neto que segura o stdout
// não é erro: o processo terminou, e a saída dele já foi lida.
func reap(cmd *exec.Cmd) (int, error) {
	err := cmd.Wait()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) && !errors.Is(err, exec.ErrWaitDelay) {
		return 0, err
	}
	if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), nil
	}
	return cmd.ProcessState.ExitCode(), nil
}
