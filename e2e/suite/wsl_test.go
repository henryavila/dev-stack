//go:build e2e

package suite

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	polkitAllowedUnit = "devstack-e2e-allowed.service"
	polkitDeniedUnit  = "devstack-e2e-denied.service"
	polkitLimit       = 15 * time.Second
)

func wslCases() []e2eCase {
	cases := containerCases()
	return append(cases,
		e2eCase{name: "exe_bwrap", run: caseExeBwrap},
		e2eCase{name: "polkit_fixture", run: casePolkitFixture},
	)
}

func caseExeBwrap(t *testing.T, _ suiteEnv) {
	t.Helper()
	home := os.Getenv("HOME")
	if home == "" {
		t.Fatal("HOME vazio; a suíte precisa do usuário de teste")
	}
	scratch, bank := bwrapFixture(t, home)
	code, out, errb := runCmd(t, "bwrap", bwrapArgs(scratch, bank, "true")...)
	if code != 0 {
		t.Fatalf("bwrap com a linha do ADR 0003 não rodou true: código %d, stdout %q, stderr %q", code, out, errb)
	}
	const exe = "/mnt/c/Windows/System32/cmd.exe"
	const marker = "devstack-e2e-interop-864213"
	code, out, errb = runCmdTimeout(t, 30*time.Second, exe, "/c", "echo", marker)
	if code != 0 || !strings.Contains(out, marker) {
		t.Fatalf("controle fora do bwrap com %s: código %d, stdout %q, stderr %q", exe, code, out, errb)
	}
	code, out, errb = runCmdTimeout(t, 30*time.Second, "bwrap",
		bwrapArgs(scratch, bank, exe, "/c", "echo", marker)...)
	if strings.Contains(out+errb, marker) {
		t.Fatalf("marca %q apareceu de dentro do bwrap: código %d, stdout %q, stderr %q", marker, code, out, errb)
	}
	if code == 0 {
		t.Fatalf("o .exe rodou de dentro do bwrap: código 0, stdout %q", out)
	}
}

func casePolkitFixture(t *testing.T, _ suiteEnv) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("o caso de polkit precisa rodar como devstack, nunca como root")
	}
	t.Cleanup(func() {
		_ = exec.Command("systemctl", "--no-ask-password", "stop", polkitAllowedUnit).Run()
	})
	startAllowed(t)
	code, out, errb := runCmdTimeout(t, 5*time.Second, "systemctl", "is-active", polkitAllowedUnit)
	if code != 0 || strings.TrimSpace(out) != "active" {
		t.Fatalf("%s depois do start: código %d, estado %q, stderr %q", polkitAllowedUnit, code, strings.TrimSpace(out), errb)
	}
	code, out, errb = runCmdTimeout(t, 5*time.Second, "systemctl", "show", "-p", "LoadState", "--value", polkitDeniedUnit)
	if state := strings.TrimSpace(out); code != 0 || state != "loaded" {
		t.Fatalf("%s antes do start: LoadState código %d, estado %q, stderr %q", polkitDeniedUnit, code, state, errb)
	}
	code, out, errb = runCmdTimeout(t, polkitLimit, "env", "LC_ALL=C",
		"systemctl", "--no-ask-password", "start", polkitDeniedUnit)
	if code == 0 {
		t.Fatalf("%s foi permitida pelo polkit: código 0, stdout %q, stderr %q", polkitDeniedUnit, out, errb)
	}
	if !strings.Contains(errb, "Access denied") && !strings.Contains(errb, "Interactive authentication required") {
		t.Fatalf("%s recusada sem mensagem de autorização: código %d, stdout %q, stderr %q", polkitDeniedUnit, code, out, errb)
	}
	code, out, errb = runCmdTimeout(t, 5*time.Second, "systemctl", "is-active", polkitDeniedUnit)
	if state := strings.TrimSpace(out); state != "inactive" {
		t.Fatalf("%s depois da recusa: código %d, estado %q, stderr %q", polkitDeniedUnit, code, state, errb)
	}
}

func startAllowed(t *testing.T) {
	t.Helper()
	code, out, errb := runCmdTimeout(t, polkitLimit, "systemctl", "--no-ask-password", "start", polkitAllowedUnit)
	if code != 0 {
		t.Fatalf("%s sem sudo: código %d, stdout %q, stderr %q", polkitAllowedUnit, code, out, errb)
	}
}
