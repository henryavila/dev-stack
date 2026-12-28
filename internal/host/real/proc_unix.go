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

// killPlan diz como encerrar um grupo. Os testes trocam o sinal e os prazos.
type killPlan struct {
	kill  func(pid int, sig syscall.Signal) error
	grace time.Duration // entre o SIGTERM e o SIGKILL
	wait  time.Duration // depois do SIGKILL, até desistir
	alone bool          // o processo não lidera grupo: o sinal vai só a ele
}

func defaultPlan() killPlan {
	return killPlan{kill: syscall.Kill, grace: termGrace, wait: waitDelay}
}

func runProc(ctx context.Context, cmd *exec.Cmd, limit time.Duration, hold bool) (int, error) {
	return defaultPlan().run(ctx, cmd, limit, hold)
}

// run roda cmd em grupo próprio, que o Ctrl+C do terminal não alcança, e devolve o
// código de saída. Com SysProcAttr já posto (TTY), não cria grupo: o limite encerra
// só o processo, e um neto pode sobreviver. Com hold, a chamada de root, nenhum
// sinal sai. Só esta goroutine manda sinal e recolhe o processo, nesta ordem: até o
// cmd.Wait, o líder, mesmo morto, segura o pid, e o sinal não alcança um grupo alheio.
func (k killPlan) run(ctx context.Context, cmd *exec.Cmd, limit time.Duration, hold bool) (int, error) {
	if k.alone = cmd.SysProcAttr != nil; !k.alone {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	cmd.WaitDelay = waitDelay
	ceiling := time.Now().Add(limit)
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
	if hold {
		// O sudo aceita o sinal da pessoa, e o SIGKILL o mata com o comando de root
		// ainda vivo: o run voltaria, e a trava seria solta com ele mudando o host.
		// O comando acaba sozinho, ou pelo timeout, que roda como root.
		return 0, settle(cmd, exited, time.Until(ceiling), cause)
	}
	// O grace corre inteiro também quando o líder já morreu: um neto pode estar
	// terminando, e o líder ainda não recolhido não deixa ver se o grupo esvaziou.
	k.signalGroup(pid, syscall.SIGTERM)
	time.Sleep(k.grace)
	k.signalGroup(pid, syscall.SIGKILL)
	return 0, settle(cmd, exited, k.wait, cause)
}

// settle espera cmd acabar, até wait, e devolve cause; com o pid, se ele não
// acabou.
func settle(cmd *exec.Cmd, exited <-chan struct{}, wait time.Duration, cause error) error {
	select {
	case <-exited:
		_, _ = reap(cmd)
		return cause
	case <-time.After(wait):
		// O comando de root passou do teto, ou o processo está preso no kernel.
		// Quem chamou não fica preso junto; o processo é recolhido depois.
		go func() {
			<-exited
			_, _ = reap(cmd)
		}()
		return fmt.Errorf("%w: o processo %d não encerrou", cause, cmd.Process.Pid)
	}
}

// signalGroup manda sig ao grupo que pid lidera ou, com alone, só a ele. O
// erro não muda o que fazer: quem confere o fim é o settle.
func (k killPlan) signalGroup(pid int, sig syscall.Signal) {
	if target, ok := groupTarget(pid); ok {
		if k.alone {
			target = pid
		}
		_ = k.kill(target, sig)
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
