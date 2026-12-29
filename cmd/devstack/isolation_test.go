package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hostPrograms são os programas da máquina que o devstack chama ou poderia
// chamar para mudá-la. Nenhum teste pode alcançar os de verdade.
func hostPrograms() []string {
	return []string{
		"sudo", "apt-get", "apt-cache", "dpkg", "dpkg-query", "systemctl", "update-ca-certificates",
		"timeout", "env", "ss", "install", "nginx", "setfacl", "mise", "curl",
	}
}

// writeTraps põe em dir um falso de cada programa. O falso anota em dir/tocadas
// que foi chamado e falha.
func writeTraps(dir string) error {
	script := "#!/bin/sh\nprintf '%s\\n' \"${0##*/} $*\" >> '" + filepath.Join(dir, trapLog) + "'\nexit 97\n"
	for _, name := range hostPrograms() {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			return err
		}
	}
	return nil
}

const trapLog = "tocadas"

// touchedTraps devolve as chamadas que as armadilhas de dir anotaram.
func touchedTraps(dir string) (string, error) {
	calls, err := os.ReadFile(filepath.Join(dir, trapLog))
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(calls), err
}

// behindTraps é o PATH do processo com dir na frente.
func behindTraps(dir string) string {
	return dir + string(filepath.ListSeparator) + os.Getenv("PATH")
}

// guarded roda a suíte com as armadilhas na frente do PATH do processo: o teste
// que esquece o sandbox não chega aos programas da máquina, e a suíte falha.
func guarded(dir string, suite func() int) int {
	err := errors.Join(os.Mkdir(dir, 0o755), writeTraps(dir), os.Setenv("PATH", behindTraps(dir)))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	code := suite()
	calls, err := touchedTraps(dir)
	if calls == "" && err == nil {
		return code
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	fmt.Fprintf(os.Stderr, "FAIL: um teste sem o sandbox chamou programa da máquina:\n%s", calls)
	return max(code, 1)
}

// trapParent põe armadilhas próprias do teste na frente das da suíte: tocar
// nelas de propósito não a derruba.
func trapParent(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	if err := writeTraps(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", behindTraps(dir))
	reachesTraps(t, dir)
	return dir
}

// reachesTraps confere que o processo do teste acha as armadilhas de dir.
func reachesTraps(t *testing.T, dir string) {
	t.Helper()
	for _, name := range hostPrograms() {
		if got, err := exec.LookPath(name); err != nil || got != filepath.Join(dir, name) {
			t.Errorf("o teste não alcança a armadilha de %s: %q %v", name, got, err)
		}
	}
}

// untouched confere que ninguém chamou as armadilhas de dir.
func untouched(t *testing.T, dir string) {
	t.Helper()
	if calls, err := touchedTraps(dir); calls != "" || err != nil {
		t.Errorf("programa da máquina chamado (%v):\n%s", err, calls)
	}
}

// awayFromHome troca, no processo do teste, o HOME e os XDG_* pelos de dir: o
// teste que esquece o sandbox não lê nem grava nas pastas da pessoa.
func awayFromHome(dir string) error {
	names := []string{"HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME"}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "XDG_") {
			names = append(names, name)
		}
	}
	var errs []error
	for _, name := range names {
		at := filepath.Join(dir, name)
		errs = append(errs, os.MkdirAll(at, 0o700), os.Setenv(name, at))
	}
	return errors.Join(errs...)
}

// Todo teste do pacote roda longe do HOME e dos XDG_* da pessoa.
func TestSuiteLongeDoHome(t *testing.T) {
	seen := map[string]bool{}
	for _, kv := range os.Environ() {
		name, at, _ := strings.Cut(kv, "=")
		if name != "HOME" && !strings.HasPrefix(name, "XDG_") {
			continue
		}
		seen[name] = true
		if rel, err := filepath.Rel(binary(nil).dir, at); err != nil || !filepath.IsLocal(rel) {
			t.Errorf("%s = %q, fora da pasta da suíte (%v)", name, at, err)
		}
	}
	for _, name := range []string{"HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME"} {
		if !seen[name] {
			t.Errorf("%s não está no ambiente da suíte", name)
		}
	}
}

// Todo teste do pacote roda atrás das armadilhas da suíte.
func TestSuiteAtrasDasArmadilhas(t *testing.T) { reachesTraps(t, binary(nil).traps()) }

// A armadilha tocada derruba a suíte, com o nome do programa; sem toque, vale o
// código dela.
func TestSuiteComArmadilhaTocada(t *testing.T) {
	t.Setenv("PATH", os.Getenv("PATH")) // o guarded o troca; volta no fim
	for _, c := range []struct {
		touch       bool
		suite, want int
	}{{false, 0, 0}, {false, 2, 2}, {true, 0, 1}, {true, 2, 2}} {
		dir := filepath.Join(t.TempDir(), "armadilhas")
		got := guarded(dir, func() int {
			if c.touch {
				_ = exec.Command("sudo", "-n", "true").Run()
			}
			return c.suite
		})
		calls, err := touchedTraps(dir)
		if want := map[bool]string{true: "sudo -n true\n"}[c.touch]; got != c.want || err != nil || calls != want {
			t.Errorf("%+v: código %d, chamadas %q, %v", c, got, calls, err)
		}
	}
}

// O pai tem o PATH da máquina; o devstack que o teste abre, e o que ele abre,
// só acham dela o git, que o sandbox liga por nome.
func TestBinarioIsoladoDaMaquina(t *testing.T) {
	traps := trapParent(t)
	s := newSandbox(t)
	s.register(t, "p", needsTOML)
	for _, args := range [][]string{{"check", "--project", "p"}, {"install"}} {
		code, out, _ := s.run(t, "", args...)
		if code != 2 || !strings.Contains(out, `"dpkg-query": executable file not found`) {
			t.Errorf("%q: %d %s, quer 2 por não achar o dpkg-query", args, code, out)
		}
	}
	// O apply roda dentro do devstack e procura cada programa pelo PATH que
	// recebeu; o que achar, chama.
	found := filepath.Join(s.root, "achados")
	dir := s.machine(t, "for p in git "+strings.Join(hostPrograms(), " ")+"; do\n"+
		"  if command -v \"$p\" >> '"+found+"'; then \"$p\" --version; fi\ndone\n: > \"$1\"\n")
	cmd, out, errb := s.helper(dir, "install")
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s%s", err, out, errb)
	}
	got, err := os.ReadFile(found)
	if want := filepath.Join(s.bin, "git") + "\n"; err != nil || string(got) != want {
		t.Errorf("o filho alcança %q (%v), quer só %q", got, err, want)
	}
	untouched(t, traps)
}
