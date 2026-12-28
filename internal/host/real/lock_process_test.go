//go:build unix

package real_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host/real"
)

// Com roleEnv no ambiente, o binário de teste vira um processo auxiliar.
const (
	roleEnv = "DEVSTACK_TEST_LOCK_ROLE"
	pathEnv = "DEVSTACK_TEST_LOCK_PATH"

	roleOwner  = "dono"          // toma a trava e a solta no fim do stdin
	roleParent = "dono_com_neto" // toma a trava e abre um roleEcho
	roleEcho   = "eco"           // repete o stdin no stdout

	acquired = "tomada"
)

func TestMain(m *testing.M) {
	if role := os.Getenv(roleEnv); role != "" {
		if err := helper(role, os.Getenv(pathEnv)); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// helper é o corpo do processo auxiliar. Todo papel acaba no fim do stdin: se
// o teste morre, o auxiliar não sobra.
func helper(role, path string) error {
	echo := func() error { _, err := io.Copy(os.Stdout, os.Stdin); return err }
	if role == roleEcho {
		return echo()
	}
	lease, err := real.NewLock(path).TryAcquire(context.Background(), domain.CommandProjectAdd)
	if err != nil {
		return err
	}
	fmt.Println(acquired)
	if role == roleOwner {
		if err := echo(); err != nil {
			return err
		}
		return lease.Release()
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self)
	cmd.Env = []string{roleEnv + "=" + roleEcho}
	cmd.Stdin, cmd.Stdout = os.Stdin, os.Stdout
	err = cmd.Run()
	runtime.KeepAlive(lease)
	return err
}

// lockProc é um processo auxiliar com a trava tomada.
type lockProc struct {
	cmd *exec.Cmd
	in  *os.File
	out *bufio.Reader
}

func startLockProc(t *testing.T, role, path string) *lockProc {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	childIn, in, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, childOut, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := out.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = []string{roleEnv + "=" + role, pathEnv + "=" + path}
	cmd.Stdin, cmd.Stdout = childIn, childOut
	err = cmd.Start()
	_, _ = childIn.Close(), childOut.Close()
	if err != nil {
		t.Fatal(err)
	}
	p := &lockProc{cmd: cmd, in: in, out: bufio.NewReader(out)}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Process.Kill() // depois do Wait, o os.Process não manda sinal
		_ = cmd.Wait()
		// O fim do stdout prova que o neto também acabou.
		if _, err := io.Copy(io.Discard, p.out); err != nil {
			t.Errorf("sobrou processo auxiliar: %v", err)
		}
		_ = out.Close()
	})
	p.expect(t, acquired)
	return p
}

func (p *lockProc) expect(t *testing.T, want string) {
	t.Helper()
	if got, err := p.out.ReadString('\n'); err != nil || got != want+"\n" {
		t.Fatalf("o auxiliar disse %q, %v; quer %q", got, err, want)
	}
}

// ask manda uma linha ao eco e espera a resposta: prova que ele está vivo.
func (p *lockProc) ask(t *testing.T, line string) {
	t.Helper()
	if _, err := fmt.Fprintln(p.in, line); err != nil {
		t.Fatal(err)
	}
	p.expect(t, line)
}

// kill encerra só o auxiliar, com SIGKILL, e o recolhe.
func (p *lockProc) kill(t *testing.T) {
	t.Helper()
	if err := p.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := p.cmd.Wait(); err == nil {
		t.Fatal("o auxiliar saiu sem erro, quer morte por SIGKILL")
	}
}

// TestLockDoisProcessos disputa a trava com outro processo, que a solta por
// Release ou por morte.
func TestLockDoisProcessos(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, role string
		end        func(t *testing.T, p *lockProc)
	}{
		{"release", roleOwner, func(t *testing.T, p *lockProc) {
			_ = p.in.Close()
			if err := p.cmd.Wait(); err != nil {
				t.Fatalf("o auxiliar falhou: %v", err)
			}
		}},
		{"sigkill", roleOwner, func(t *testing.T, p *lockProc) { p.kill(t) }},
		// O neto continua vivo: se herdasse o descritor, seguraria a trava.
		{"sigkill_com_neto_vivo", roleParent, func(t *testing.T, p *lockProc) {
			p.ask(t, "antes")
			p.kill(t)
			p.ask(t, "depois")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "lock")
			p := startLockProc(t, c.role, path)
			l := real.NewLock(path)
			wantBusy(t, l, domain.CommandProjectAdd)
			c.end(t, p)
			lease := mustLock(t, l, domain.CommandInstall)
			wantBusy(t, l, domain.CommandInstall) // e não o nome que o morto deixou
			mustRelease(t, lease)
		})
	}
}
