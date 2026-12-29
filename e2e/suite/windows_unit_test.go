//go:build e2e

package suite

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// unitScripts é a pasta dos scripts do adaptador wsl: a da distro da rodada do
// Windows ou, numa rodada local, a do código. A dos contêineres não a leva, e
// recebe "". Sem ela na do Windows, os casos que chamam o script já caem.
func unitScripts(t *testing.T) string {
	t.Helper()
	source := filepath.Join("..", "..", "internal", "platform", "wsl", "scripts")
	for _, dir := range []string{scriptDir, source} {
		if _, err := os.Stat(dir); err == nil {
			t.Logf("%s com os scripts de %s", t.Name(), dir) // o e2e-bootstrap_test.sh exige
			return dir
		}
	}
	return ""
}

// runShell roda um dos scripts numa pasta temporária, com o systemctl de bin.
func runShell(t *testing.T, bin, stdin string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "/bin/sh", args...)
	cmd.Env = []string{"LC_ALL=C", "PATH=" + bin + ":/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.Stdin = strings.NewReader(stdin)
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), said.String()
}

const (
	unitBlock = "# devstack:begin\n127.0.0.1 a.test\n127.0.0.1 b.test\n# devstack:end\n"
	unitFresh = "# feito pelo WSL\n127.0.0.1\tlocalhost\n"
)

// TestHostsRestore roda o script da devstack-hosts.service duas vezes sobre
// arquivos temporários. Não toca no /etc.
func TestHostsRestore(t *testing.T) {
	dir := unitScripts(t)
	if dir == "" {
		t.Log("esta rodada não leva os scripts: a do Windows roda este teste")
		return
	}
	for _, c := range []struct {
		name, hosts, saved, want string
		code                     int
	}{
		{"sem_bloco", unitFresh, unitBlock, unitFresh + unitBlock, 0},
		{"com_bloco", "a\n" + unitBlock + "z\n", unitBlock, "a\n" + unitBlock + "z\n", 0},
		{"outro_bloco", strings.Replace(unitBlock, "b.test", "c.test", 1), unitBlock, strings.Replace(unitBlock, "b.test", "c.test", 1), 0},
		{"sem_guardado", unitFresh, "", unitFresh, 0},
		{"sem_quebra_no_fim", "127.0.0.1 localhost", unitBlock, "127.0.0.1 localhost\n" + strings.TrimSuffix(unitBlock, "\n"), 0},
		{"vazio", "", unitBlock, unitBlock, 0},
		{"sem_fim", unitFresh + "# devstack:begin\n127.0.0.1 a.test\n", unitBlock, unitFresh + "# devstack:begin\n127.0.0.1 a.test\n", 1},
		{"sem_começo", "127.0.0.1 a.test\n# devstack:end\n", unitBlock, "127.0.0.1 a.test\n# devstack:end\n", 1},
		{"dois_blocos", unitBlock + unitBlock, unitBlock, unitBlock + unitBlock, 1},
		{"guardado_pela_metade", unitFresh, "# devstack:begin\n127.0.0.1 a.test\n", unitFresh, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			work := t.TempDir()
			hosts, saved := filepath.Join(work, "hosts"), filepath.Join(work, "hosts.bloco")
			writeText(t, hosts, c.hosts, 0o644)
			if c.saved != "" {
				writeText(t, saved, c.saved, 0o644)
			}
			for _, turn := range []string{"primeira", "segunda"} {
				code, said := runShell(t, work, "", filepath.Join(dir, "restore.sh"), hosts, saved)
				if got := readText(t, hosts); code != c.code || got != c.want {
					t.Errorf("%s vez: código %d, %q; o arquivo ficou\n%q, quer código %d e\n%q", turn, code, said, got, c.code, c.want)
				}
			}
			if _, err := os.Stat(hosts + ".devstack"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("sobrou a cópia: %v", err)
			}
		})
	}
}

// unitRoot é uma raiz de sistema temporária e a pasta de um systemctl de mentira,
// que só anota o que lhe pedem.
func unitRoot(t *testing.T) (root, bin string) {
	t.Helper()
	root, bin = t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc", "systemd", "system"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeText(t, filepath.Join(bin, "systemctl"), "#!/bin/sh\necho \"$*\" >> \"${0%/*}/pedidos\"\n", 0o755)
	return root, bin
}

// TestHostsKeep roda o script que o EditHosts leva ao root, numa raiz temporária:
// guarda, guarda de novo, troca o bloco, repõe com o que guardou e tira tudo.
func TestHostsKeep(t *testing.T) {
	dir := unitScripts(t)
	if dir == "" {
		t.Log("esta rodada não leva os scripts: a do Windows roda este teste")
		return
	}
	unit, restore := readText(t, filepath.Join(dir, "devstack-hosts.service")), readText(t, filepath.Join(dir, "restore.sh"))
	root, bin := unitRoot(t)
	keep := func(root, block string) (int, string) {
		return runShell(t, bin, block, "-c", readText(t, filepath.Join(dir, "keep.sh")), "sh", root, unit, restore)
	}
	files := map[string]string{"etc/devstack/hosts.sh": restore, "etc/systemd/system/devstack-hosts.service": unit}
	for _, block := range []string{unitBlock, unitBlock, strings.Replace(unitBlock, "b.test", "c.test", 1)} {
		if code, said := keep(root, block); code != 0 {
			t.Fatalf("guardar: código %d, %s", code, said)
		}
		files["etc/devstack/hosts.bloco"] = block
		for name, want := range files {
			info, err := os.Stat(filepath.Join(root, name))
			if err != nil || info.Mode().Perm() != 0o644 {
				t.Fatalf("%s: %v %v, quer 0644", name, info, err)
			}
			if got := readText(t, filepath.Join(root, name)); got != want {
				t.Errorf("%s ficou %q, quer %q", name, got, want)
			}
		}
		hosts := filepath.Join(root, "hosts")
		writeText(t, hosts, unitFresh, 0o644)
		code, said := runShell(t, bin, "", filepath.Join(root, "etc/devstack/hosts.sh"), hosts, filepath.Join(root, "etc/devstack/hosts.bloco"))
		if got := readText(t, hosts); code != 0 || got != unitFresh+block {
			t.Errorf("repor o guardado: código %d, %s, %q", code, said, got)
		}
	}
	for range 2 {
		if code, said := keep(root, ""); code != 0 {
			t.Fatalf("tirar: código %d, %s", code, said)
		}
		for name := range files {
			if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("sobrou %s: %v", name, err)
			}
		}
	}
	const on, off, reload = "enable devstack-hosts.service\n", "disable devstack-hosts.service\n", "daemon-reload\n"
	if got := readText(t, filepath.Join(bin, "pedidos")); got != on+on+on+off+reload+reload {
		t.Errorf("pedidos ao systemctl: %q", got)
	}
	refuseFolders(t, keep)
}

// refuseFolders: quem escreve na pasta escolheria o que roda como root.
func refuseFolders(t *testing.T, keep func(root, block string) (int, string)) {
	t.Helper()
	open, _ := unitRoot(t)
	folder := filepath.Join(open, "etc", "devstack")
	if err := errors.Join(os.Mkdir(folder, 0o755), os.Chmod(folder, 0o775)); err != nil {
		t.Fatal(err)
	}
	linked, _ := unitRoot(t)
	if err := os.Symlink(folder, filepath.Join(linked, "etc", "devstack")); err != nil {
		t.Fatal(err)
	}
	for what, root := range map[string]string{"pasta aberta ao grupo": open, "pasta que é um link": linked} {
		if code, said := keep(root, unitBlock); code == 0 {
			t.Errorf("%s: aceitou, %s", what, said)
		}
	}
	if left, err := os.ReadDir(folder); err != nil || len(left) != 0 {
		t.Errorf("escreveu na pasta recusada: %v %v", left, err)
	}
}
