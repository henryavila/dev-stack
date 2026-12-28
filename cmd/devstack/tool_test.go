package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	nodeTOML  = "schema = 1\n[project]\nid = \"fixture-a\"\n[runtimes]\nnode = \"22\"\n"
	personRC  = "export EDITOR=vi\r\nalias ll='ls -l'" // sem quebra no fim
	nodeAsked = `below="23" min="22"`
)

// miseScript faz o papel do mise: cada pasta de installs/node é uma versão.
const miseScript = `#!/bin/sh
echo "$*" >> "$MISE_DATA_DIR/calls"
[ "$MISE_NO_CONFIG$MISE_YES" = 11 ] || exit 90
case $1 in
--version) echo '2026.12.14 linux-x64 (2026-12-14)' ;;
ls)
	sep=
	printf '['
	for d in "$MISE_DATA_DIR"/installs/node/*/; do
		[ -e "$d" ] || continue
		d=${d%/}
		printf '%s{"version":"%s","installed":true}' "$sep" "${d##*/}"
		sep=,
	done
	echo ']'
	;;
exec) echo "v${2#node@}" ;;
install)
	if [ -e "$MISE_DATA_DIR/hang" ]; then
		echo $$ > "$MISE_DATA_DIR/pid.tmp"
		mv "$MISE_DATA_DIR/pid.tmp" "$MISE_DATA_DIR/pid"
		exec sleep 60
	fi
	mkdir -p "$MISE_DATA_DIR/installs/node/22.21.1"
	;;
activate) echo "ATIVADO=$2" ;;
*) exit 91 ;;
esac
`

// nodeHost é um sandbox com o projeto do node e o mise falso no lugar do nosso.
func nodeHost(t *testing.T) (s sandbox, mise, rc string) {
	t.Helper()
	s = newSandbox(t)
	s.link(t, "mkdir", "mv", "sleep", "readlink")
	s.register(t, "p", nodeTOML)
	data := filepath.Join(s.root, "data", "devstack")
	mise, rc = filepath.Join(data, "bin", "mise"), filepath.Join(s.home, ".bashrc")
	for _, dir := range []string{filepath.Dir(mise), filepath.Join(data, "mise")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, mise, miseScript, 0o755)
	write(t, rc, personRC, 0o640)
	return s, mise, rc
}

func write(t *testing.T, name, text string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func activated(mise string) string {
	return personRC + "\n# devstack:begin mise\nif [ -x '" + mise + "' ]; then eval \"$('" + mise +
		"' activate bash)\"; fi\n# devstack:end mise\n"
}

// O install com o .bashrc sendo um link: grava no destino, com o modo dele, e
// repetir não muda nada. O bash abre com o mise e, sem ele, também.
func TestBinarioNode(t *testing.T) {
	traps := trapParent(t)
	s, mise, rc := nodeHost(t)
	dot := filepath.Join(s.root, "dotfiles")
	if err := os.Mkdir(dot, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dot, "bashrc")
	if err := os.Rename(rc, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../dotfiles/bashrc", rc); err != nil {
		t.Fatal(err)
	}
	fine := result{0, []string{"ok tool/node"}}
	s.result(t, "check", "--project", "p").want(t, "check",
		result{1, []string{"fail tool/node: pedido: " + nodeAsked + "; " + notThere}})
	if got := read(t, target); got != personRC {
		t.Errorf("o check mudou o arquivo: %q", got)
	}
	s.result(t, "install").want(t, "install", result{0, []string{
		planned + "create tool/node: pedido: " + nodeAsked + "; " + notThere, "ok tool/node: aplicado: create"}})
	before, err := os.Stat(target)
	if err != nil || before.Mode() != 0o640 || read(t, target) != activated(mise) {
		t.Errorf("o destino ficou %v %v %q", before, err, read(t, target))
	}
	if to, err := os.Readlink(rc); err != nil || to != "../dotfiles/bashrc" {
		t.Errorf("o link virou %q %v", to, err)
	}
	s.result(t, "check", "--project", "p").want(t, "check depois", fine)
	s.result(t, "install").want(t, "install de novo", result{0, []string{planned + "nada a fazer", "ok tool/node"}})
	if after, err := os.Stat(target); err != nil || !os.SameFile(before, after) {
		t.Errorf("a segunda vez trocou o arquivo: %v", err)
	}
	for _, want := range []string{"ATIVADO=bash|", "ATIVADO=|"} {
		if out := s.shell(t, rc); out != want {
			t.Errorf("o bash abriu com %q, quer %q", out, want)
		}
		_ = os.Remove(mise)
	}
	untouched(t, traps)
}

// shell carrega o arquivo num bash do sandbox, e devolve o que ele disse, nos
// dois canais, e o valor que a ativação põe.
func (s sandbox) shell(t *testing.T, rc string) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	// O \r do arquivo da pessoa é dela: só o bloco é carregado.
	block := filepath.Join(s.root, "bloco")
	_, text, _ := strings.Cut(read(t, rc), "alias ll='ls -l'\n")
	write(t, block, text, 0o600)
	var out bytes.Buffer
	cmd := exec.Command(bash, "--noprofile", "--norc", "-euc", `. "$1"; printf 'ATIVADO=%s|' "${ATIVADO-}"`, "bash", block)
	cmd.Env = append(slices.Clone(s.env), "MISE_DATA_DIR="+filepath.Join(s.root, "data", "devstack", "mise"),
		"MISE_NO_CONFIG=1", "MISE_YES=1")
	cmd.Dir, cmd.Stdout, cmd.Stderr = s.home, &out, &out
	if err := cmd.Run(); err != nil {
		t.Errorf("o bash falhou: %v %s", err, &out)
	}
	return out.String()
}

// Morto com SIGKILL no meio da instalação, o shell fica como estava, e o install
// seguinte chega ao pedido.
func TestBinarioNodeMorto(t *testing.T) {
	s, mise, rc := nodeHost(t)
	root := filepath.Join(s.root, "data", "devstack", "mise")
	hang := filepath.Join(root, "hang")
	write(t, hang, "", 0o600)
	write(t, filepath.Join(filepath.Dir(mise), ".devstack-123"), "meio mise", 0o600)
	cmd := exec.Command(binary(nil).bin, "install")
	cmd.Env, cmd.Dir = s.env, s.root
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	child := readPID(t, filepath.Join(root, "pid"))
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	wait(t, cmd)
	if got := read(t, rc); got != personRC {
		t.Errorf("o .bashrc mudou: %q", got)
	}
	_ = child.Kill()
	if err := os.Remove(hang); err != nil {
		t.Fatal(err)
	}
	if r := s.result(t, "install"); r.code != 0 {
		t.Errorf("a volta: %+v", r)
	}
	left, err := os.ReadDir(filepath.Dir(mise))
	if err != nil || len(left) != 1 || read(t, rc) != activated(mise) {
		t.Errorf("sobrou %v %v; .bashrc = %q", left, err, read(t, rc))
	}
}

// Sem o mise do devstack, o que o PATH da pessoa tem não é chamado; o pacote que
// não confere não é instalado, e o shell fica como estava.
func TestBinarioNodeSemMise(t *testing.T) {
	s, mise, rc := nodeHost(t)
	if err := os.Remove(mise); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(s.root, "chamadas")
	for _, name := range []string{"mise", "curl"} {
		s.program(t, name, "echo \"$0 $*\" >> '"+log+"'\necho falso\n")
	}
	r := s.result(t, "install")
	if r.code != 1 || len(r.items) != 2 || !strings.Contains(r.items[1], "outro SHA-256") {
		t.Errorf("%+v", r)
	}
	want := filepath.Join(s.bin, "curl") + " -fsSL --proto =https --max-filesize 150000000 " +
		"https://github.com/jdx/mise/releases/download/v2026.12.14/mise-v2026.12.14-linux-x64.tar.gz\n"
	if got := read(t, log); got != want {
		t.Errorf("chamou %q, quer %q", got, want)
	}
	if _, err := os.Stat(mise); !os.IsNotExist(err) || read(t, rc) != personRC {
		t.Errorf("instalou (%v) ou mexeu no .bashrc: %q", err, read(t, rc))
	}
}
