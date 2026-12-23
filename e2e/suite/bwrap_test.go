//go:build e2e

package suite

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func caseBwrap(t *testing.T, _ suiteEnv) {
	t.Helper()
	home := os.Getenv("HOME")
	if home == "" {
		t.Fatal("HOME vazio; a suíte precisa do usuário de teste")
	}
	scratch, bank := bwrapFixture(t, home)
	checkBwrapTrue(t, scratch, bank)
	checkBwrapHomeReadOnly(t, home, scratch, bank)
	checkBwrapHidesRun(t, scratch, bank)
	checkBwrapNoSurvivor(t, scratch, bank)
}

func bwrapFixture(t *testing.T, home string) (string, string) {
	t.Helper()
	work, err := os.MkdirTemp(home, ".devstack-e2e-bwrap-")
	if err != nil {
		t.Fatalf("criar pasta de trabalho do bwrap em $HOME: %v", err)
	}
	scratch := filepath.Join(work, "scratch")
	if err := os.Mkdir(scratch, 0o700); err != nil {
		_ = os.RemoveAll(work)
		t.Fatalf("criar scratch do bwrap: %v", err)
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		runtimeDir = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}
	bank := filepath.Join(runtimeDir, "devstack-e2e-banco")
	if err := os.Mkdir(bank, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		_ = os.RemoveAll(work)
		t.Fatalf("criar banco de fixture do bwrap: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(work)
		_ = os.RemoveAll(bank)
	})
	return scratch, bank
}

func bwrapArgs(scratch, bank string, command ...string) []string {
	args := []string{
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--tmpfs", "/run",
		"--ro-bind", bank, bank,
		"--tmpfs", "/tmp",
		"--tmpfs", scratch,
		"--die-with-parent",
		"--unshare-pid",
	}
	return append(args, command...)
}

func checkBwrapTrue(t *testing.T, scratch, bank string) {
	t.Helper()
	code, out, errb := runCmd(t, "bwrap", bwrapArgs(scratch, bank, "true")...)
	if code != 0 {
		t.Fatalf("bwrap com a linha do ADR 0003 rodou true: código %d, stdout %q, stderr %q", code, out, errb)
	}
}

func checkBwrapHomeReadOnly(t *testing.T, home, scratch, bank string) {
	t.Helper()
	target := filepath.Join(home, "devstack-e2e-bwrap-home")
	if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("limpar alvo em $HOME: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Remove(target)
	})
	script := `printf x > "$HOME/devstack-e2e-bwrap-home"`
	code, out, errb := runCmd(t, "bwrap", bwrapArgs(scratch, bank, "sh", "-c", script)...)
	if code == 0 {
		t.Fatalf("bwrap deixou escrever em $HOME: stdout %q", out)
	}
	if !strings.Contains(errb, "Read-only file system") {
		t.Fatalf("bwrap negou $HOME sem EROFS: código %d, stderr %q", code, errb)
	}
	if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("escrita em $HOME deixou arquivo: %v", err)
	}
}

func checkBwrapHidesRun(t *testing.T, scratch, bank string) {
	t.Helper()
	script := `test ! -e /run/dbus && test ! -e /run/systemd`
	code, out, errb := runCmd(t, "bwrap", bwrapArgs(scratch, bank, "sh", "-c", script)...)
	if code != 0 {
		t.Fatalf("bwrap não esconde /run/dbus e /run/systemd: código %d, stdout %q, stderr %q", code, out, errb)
	}
}

func checkBwrapNoSurvivor(t *testing.T, scratch, bank string) {
	t.Helper()
	const marker = "864213"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bwrap", bwrapArgs(scratch, bank, "sh", "-c", "sleep "+marker+" &")...)
	if err := cmd.Run(); err != nil {
		t.Fatalf("bwrap com processo em segundo plano: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if pids := findPIDs(marker); len(pids) > 0 {
		t.Fatalf("processo %s vivo depois do bwrap sair: %v", marker, pids)
	}
}

func findPIDs(marker string) []string {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var pids []string
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err != nil {
			continue
		}
		for _, arg := range strings.Split(string(data), "\x00") {
			if arg == marker {
				pids = append(pids, entry.Name())
				break
			}
		}
	}
	return pids
}

func caseSudoDenied(t *testing.T, _ suiteEnv) {
	t.Helper()
	if _, err := exec.LookPath("sudo"); err != nil {
		t.Fatalf("sudo ausente no container: %v", err)
	}
	code, out, errb := runCmd(t, "sudo", "-n", "true")
	if code == 0 {
		t.Fatalf("sudo -n true passou para o usuário de teste: stdout %q", out)
	}
	if errb == "" {
		t.Fatalf("sudo -n true negou sem mensagem (código %d)", code)
	}
}
