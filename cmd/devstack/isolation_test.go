package main

import (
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
		"timeout", "env", "ss", "install", "nginx", "setfacl",
	}
}

// trapParent põe na frente do PATH do teste, que continua sendo o de verdade,
// um falso de cada programa. O falso anota que foi chamado e falha: nem um
// isolamento quebrado chega ao de verdade.
func trapParent(t *testing.T) (touched string) {
	t.Helper()
	dir := t.TempDir()
	touched = filepath.Join(dir, "tocadas")
	script := "#!/bin/sh\necho \"$0 $*\" >> '" + touched + "'\nexit 97\n"
	for _, name := range hostPrograms() {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+os.Getenv("PATH"))
	for _, name := range hostPrograms() {
		if got, err := exec.LookPath(name); err != nil || got != filepath.Join(dir, name) {
			t.Fatalf("o pai não alcança a armadilha de %s: %q %v", name, got, err)
		}
	}
	return touched
}

// O pai tem o PATH da máquina; o devstack que o teste abre, e o que ele abre,
// não acham nenhum programa dela.
func TestBinarioIsoladoDaMaquina(t *testing.T) {
	touched := trapParent(t)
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
	if calls, err := os.ReadFile(touched); !os.IsNotExist(err) {
		t.Errorf("programa da máquina chamado (%v):\n%s", err, calls)
	}
}
