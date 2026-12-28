//go:build e2e

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// O caminho de uma pessoa nova (A1-M1): o bootstrap.sh instala o binário do PR,
// e daí em diante o devstack é o que o PATH de um shell novo acha.

// bootstrapWait é folgado: ele instala o gh pelo apt.
const bootstrapWait = installWait / 2

func personalBinary() string { return filepath.Join(home(), ".local", "bin", "devstack") }

// caseBootstrap parte do container novo, como o caseSiteLock: a rodada dele tem
// um container só para ela. O Containerfile traz o git e não o gh, então o
// bootstrap passa pelo apt.
func caseBootstrap(t *testing.T, env suiteEnv) {
	t.Helper()
	mustBeNew(t)
	mustBePerson(t)
	if code, out, _ := runCmd(t, "sh", "-c", "command -v gh"); code == 0 {
		t.Fatalf("a máquina nova já tem o gh em %q; o apt do bootstrap não seria provado", out)
	}
	env = bootstrapNew(t, env)
	siteFromZero(t, env)
	mustCheck(t, env)
}

// caseBootstrapSHA roda o bootstrap com o hash de outro arquivo numa pasta
// pessoal vazia, onde nada pode aparecer, e na de verdade, onde nada pode mudar.
func caseBootstrapSHA(t *testing.T, env suiteEnv) {
	t.Helper()
	mustRefuseSHA(t, env, t.TempDir())
	mustRefuseSHA(t, env, home())
}

// mustBePerson confere a partida: usuário comum, com sudo, e nada do devstack.
func mustBePerson(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("o caminho é o de um usuário comum, e este é o root")
	}
	must(t, "sudo", "-n", "true")
	for _, name := range []string{dataDir(), stateDir(), "/etc/devstack"} {
		if _, err := os.Lstat(name); !os.IsNotExist(err) {
			t.Fatalf("a máquina não está sem o devstack: %s, %v", name, err)
		}
	}
}

// bootstrapNew instala pelo bootstrap.sh e devolve o ambiente em que todo comando
// do devstack sai do PATH de um shell novo.
func bootstrapNew(t *testing.T, env suiteEnv) suiteEnv {
	t.Helper()
	bin := personalBinary()
	if strings.Contains(os.Getenv("PATH"), filepath.Dir(bin)) {
		t.Fatalf("o PATH da suíte já tem %s; o do shell novo não provaria nada", filepath.Dir(bin))
	}
	if code, out, _ := inLoginShell(t, "command -v devstack"); code == 0 {
		t.Fatalf("o devstack já existe antes do bootstrap: %s", out)
	}
	code, out, errb := bootstrap(t, env, home(), env.sha256)
	t.Logf("bootstrap: código %d\nstdout:\n%s\nstderr:\n%s", code, out, errb)
	if code != 0 {
		t.Fatalf("bootstrap: código %d, quer 0", code)
	}
	if code, out, errb := inLoginShell(t, "command -v devstack"); code != 0 || out != bin+"\n" {
		t.Fatalf("num shell novo, o devstack é %q (código %d), quer %q; stderr %q", out, code, bin, errb)
	}
	if sum, err := fileSHA256(bin); err != nil || sum != env.sha256 {
		t.Fatalf("o binário instalado tem o SHA-256 %s (%v), quer %s", sum, err, env.sha256)
	}
	if code, out, errb := inLoginShell(t, "command -v git && command -v gh"); code != 0 {
		t.Fatalf("depois do bootstrap falta o git ou o gh: %q, %q", out, errb)
	}
	env.login = true
	return env
}

// bootstrap roda o script pela entrada padrão, como o `curl | bash` do README,
// na pasta pessoal dada.
func bootstrap(t *testing.T, env suiteEnv, home, sum string) (code int, out, errb string) {
	t.Helper()
	argv := append(withoutSuite(), "HOME="+home, "DEVSTACK_BINARY="+env.binary, "DEVSTACK_SHA256="+sum,
		"sh", "-c", `cat "$1" | bash`, "sh", env.bootstrap)
	return runCmdTimeout(t, bootstrapWait, "setsid", append([]string{"-w"}, argv...)...)
}

// mustRefuseSHA confere que a recusa é a do hash, e não outra, e que a pasta dos
// binários fica como estava, também sem temporário.
func mustRefuseSHA(t *testing.T, env suiteEnv, home string) {
	t.Helper()
	before := binaries(t, home)
	wrong := strings.Repeat("0", 64)
	code, out, errb := bootstrap(t, env, home, wrong)
	if code != 1 || !strings.Contains(errb, wrong) || !strings.Contains(errb, env.sha256) {
		t.Errorf("bootstrap com o SHA-256 trocado: código %d, quer 1 com os dois hashes no erro; stdout %q, stderr %q", code, out, errb)
	}
	if after := binaries(t, home); after != before {
		t.Errorf("o bootstrap recusado mudou %s/.local/bin de %q para %q", home, before, after)
	}
}

// binaries é o nome e o hash de cada arquivo do ~/.local/bin; vazio sem a pasta.
func binaries(t *testing.T, home string) string {
	t.Helper()
	dir := filepath.Join(home, ".local", "bin")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return ""
	}
	var all strings.Builder
	for _, name := range entryNames(t, dir) {
		sum, err := fileSHA256(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		all.WriteString(name + " " + sum + "\n")
	}
	return all.String()
}

func mustCheck(t *testing.T, env suiteEnv) {
	t.Helper()
	if r := devstack(t, env, "check", "--project", fixtureDir()); r.code != int(domain.ExitOK) {
		t.Errorf("check com tudo instalado: código %d\n%s", r.code, r.raw)
	}
}

// command é a linha de um comando do devstack: o binário sob teste ou, depois do
// bootstrap, o nome num shell novo.
func (e suiteEnv) command(args ...string) []string {
	if e.login {
		return loginShell(`devstack "$@"`, args...)
	}
	return append([]string{e.binary}, args...)
}

// loginShell roda command num `bash -lic`, o terminal que a pessoa abre. O que o
// perfil escreve vai para o stderr: no WSL, o primeiro shell do dia mostra a
// mensagem do Ubuntu no stdout, que aqui é só do comando.
func loginShell(command string, args ...string) []string {
	argv := append(withoutSuite(), "sh", "-c", `exec bash -lic "$0" devstack "$@" 3>&1 >&2`, "{ "+command+"; } >&3 3>&-")
	return append(argv, args...)
}

// inLoginShell não tem terminal: sem sessão própria, o shell pararia com SIGTTOU
// ao pegar o de quem chamou.
func inLoginShell(t *testing.T, command string) (code int, out, errb string) {
	t.Helper()
	return runCmdTimeout(t, winWait, "setsid", append([]string{"-w"}, loginShell(command)...)...)
}

// withoutSuite é o env que tira do ambiente o que é da suíte e da CI: o terminal
// de uma pessoa não tem nada disso.
func withoutSuite() []string {
	argv := []string{"env"}
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "DEVSTACK_") || name == "GITHUB_ACTIONS" || name == "RUNNER_ENVIRONMENT" {
			argv = append(argv, "-u", name)
		}
	}
	return argv
}
