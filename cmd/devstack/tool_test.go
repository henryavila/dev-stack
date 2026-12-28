package main

import (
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
[ "$1" = activate ] || [ "$MISE_NO_CONFIG$MISE_YES" = 11 ] || exit 90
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
activate) echo "ATIVADO='$2 $MISE_SHARED_INSTALL_DIRS'" ;;
*) exit 91 ;;
esac
`

// nodeHost é um sandbox com o projeto do node e o mise falso no lugar do nosso.
func nodeHost(t *testing.T) (s sandbox, mise, rc string) {
	t.Helper()
	s = newSandbox(t)
	s.link(t, "mkdir", "mv", "sleep", "readlink")
	s.env = append(slices.DeleteFunc(s.env, func(v string) bool { return strings.HasPrefix(v, "XDG_DATA_HOME=") }),
		"XDG_DATA_HOME="+filepath.Join(s.home, ".local", "share"))
	s.register(t, "p", nodeTOML)
	data := filepath.Join(s.home, ".local", "share", "devstack")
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

const activated = personRC + `
# devstack:begin mise
if [ -x "$HOME/.local/share/devstack/bin/mise" ] && [ -n "${BASH_VERSION-}${ZSH_VERSION-}" ]; then
  case ":${MISE_SHARED_INSTALL_DIRS-}:" in
    *":$HOME/.local/share/devstack/mise/installs:"*) ;;
    *) export MISE_SHARED_INSTALL_DIRS="${MISE_SHARED_INSTALL_DIRS:+${MISE_SHARED_INSTALL_DIRS}:}$HOME/.local/share/devstack/mise/installs" ;;
  esac
  if [ -n "${BASH_VERSION-}" ]; then eval "$("$HOME/.local/share/devstack/bin/mise" activate bash)"; else eval "$("$HOME/.local/share/devstack/bin/mise" activate zsh)"; fi
fi
# devstack:end mise
`

// O install com o .bashrc sendo um link: grava no destino, com o modo dele, e
// repetir não muda nada.
func TestBinarioNode(t *testing.T) {
	traps := trapParent(t)
	s, _, rc := nodeHost(t)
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
	if err != nil || before.Mode() != 0o640 || read(t, target) != activated {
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
	untouched(t, traps)
}

// blockCase abre o arquivo do shell de um jeito.
type blockCase struct {
	name, script string
	dirs         string // o MISE_SHARED_INSTALL_DIRS que já havia
	mise         string // o mise que está no lugar; o vazio é nenhum
	want         string // as pastas que o mise vê; o vazio é que nada ativa
}

func blockCases(own string) []blockCase {
	const load = `. "$1"`
	return []blockCase{
		{"novo", load, "", miseScript, own},
		{"set -eu", "set -eu; " + load, "", miseScript, own},
		{"com pastas da pessoa", load, "/a b:/c", miseScript, "/a b:/c:" + own},
		{"aberto dentro de outro", load + "; " + load, "/c", miseScript, "/c:" + own},
		{"já com a pasta no meio", load, "/c:" + own + ":/e", miseScript, "/c:" + own + ":/e"},
		{"pasta de nome parecido", load, own + "2", miseScript, own + "2:" + own},
		{"mise que falha, set -eu", "set -eu; " + load, "", "#!/bin/sh\nexit 1\n", ""},
		{"sem o mise, set -eu", "set -eu; " + load, "", "", ""},
	}
}

// O bloco que o install grava, num shell de verdade e com o mise falso: qual
// ativação ele pede, e as pastas que o mise vê. O arquivo é o mesmo nos três.
func TestBlocoNoShell(t *testing.T) {
	s, mise, rc := nodeHost(t)
	if r := s.result(t, "install"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	own := filepath.Join(filepath.Dir(filepath.Dir(mise)), "mise", "installs")
	for _, sh := range []struct{ name, flag, activates string }{
		{"bash", "--norc", "bash"}, {"zsh", "-f", "zsh"}, {"dash", "-e", ""},
	} {
		shell, err := exec.LookPath(sh.name)
		if err != nil && sh.name != "bash" {
			t.Logf("sem o %s nesta máquina", sh.name)
			continue
		}
		for _, c := range blockCases(own) {
			if err := os.Remove(mise); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if c.mise != "" {
				write(t, mise, c.mise, 0o755)
			}
			cmd := exec.Command(shell, sh.flag, "-c", c.script+`; printf '%s|' "${ATIVADO-}"`, sh.name, rc)
			cmd.Env, cmd.Dir = slices.Clone(s.env), s.home
			if c.dirs != "" {
				cmd.Env = append(cmd.Env, "MISE_SHARED_INSTALL_DIRS="+c.dirs)
			}
			want := "|"
			if c.want != "" && sh.activates != "" {
				want = sh.activates + " " + c.want + "|"
			}
			if out, err := cmd.CombinedOutput(); err != nil || string(out) != want {
				t.Errorf("%s, %s: %q %v, quer %q", sh.name, c.name, out, err, want)
			}
		}
	}
}

// Morto com SIGKILL no meio da instalação, o shell fica como estava, e o install
// seguinte chega ao pedido.
func TestBinarioNodeMorto(t *testing.T) {
	s, mise, rc := nodeHost(t)
	root := filepath.Join(filepath.Dir(filepath.Dir(mise)), "mise")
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
	if err != nil || len(left) != 1 || read(t, rc) != activated {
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
	want := filepath.Join(s.bin, "curl") + " -fsSL --retry 2 --proto =https --max-filesize 150000000 " +
		"https://github.com/jdx/mise/releases/download/v2026.12.14/mise-v2026.12.14-linux-x64.tar.gz\n"
	if got := read(t, log); got != want {
		t.Errorf("chamou %q, quer %q", got, want)
	}
	if _, err := os.Stat(mise); !os.IsNotExist(err) || read(t, rc) != personRC {
		t.Errorf("instalou (%v) ou mexeu no .bashrc: %q", err, read(t, rc))
	}
}
