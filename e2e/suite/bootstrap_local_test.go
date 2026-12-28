//go:build e2e

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// O que o caminho da pessoa nova tem de não depender da máquina: o bootstrap.sh
// de verdade, uma pasta pessoal temporária e um devstack de mentira. Roda também
// fora do e2e, em scripts/e2e-bootstrap_test.sh.

// fakeDevstack responde em JSON com o que recebeu: argumentos, o que vazou da
// suíte e se há terminal. Sai com o código do primeiro argumento "sai-N".
const fakeDevstack = `#!/bin/sh
code=0
case "$1" in sai-*) code=${1#sai-} ;; esac
tty=nao
if (: < /dev/tty) 2> /dev/null; then tty=sim; fi
printf '{"schema":1,"command":"x","exit":%s,"items":[{"id":"visto","detail":"%s","hint":"%s","data":{"tty":"%s"}}]}\n' \
  "$code" "$#:$(printf '<%s>' "$@")" "${DEVSTACK_BINARY-}${DEVSTACK_SHA256-}${DEVSTACK_E2E_ENV-}${GITHUB_ACTIONS-}${RUNNER_ENVIRONMENT-}" "$tty"
echo "erro do devstack" >&2
exit "$code"
`

// newcomer monta a pasta pessoal e um PATH em que git e gh já existem, e em que
// sudo e apt-get são armadilhas: o bootstrap daqui nunca chega à máquina.
func newcomer(t *testing.T) (env suiteEnv, trap string) {
	t.Helper()
	real, err := checkEnv()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	trap = filepath.Join(dir, "armadilha")
	for _, name := range []string{"git", "gh", "sudo", "apt-get"} {
		text := "#!/bin/sh\nexit 0\n"
		if name == "sudo" || name == "apt-get" {
			text = "#!/bin/sh\necho \"$0 $*\" >> '" + trap + "'\nexit 1\n"
		}
		writeText(t, filepath.Join(dir, "fakes", name), text, 0o755)
	}
	me := filepath.Join(dir, "pessoa")
	// O trecho do PATH é o do .profile do Ubuntu; a mensagem, a que o WSL mostra.
	writeText(t, filepath.Join(me, ".profile"), `echo 'Welcome to Ubuntu'
if [ -d "$HOME/.local/bin" ] ; then
    PATH="$HOME/.local/bin:$PATH"
fi
`, 0o644)
	writeText(t, filepath.Join(me, ".bash_logout"), "echo tchau\nfalse\n", 0o644)
	t.Setenv("HOME", me)
	t.Setenv("PATH", filepath.Join(dir, "fakes")+":/usr/bin:/bin")
	env = suiteEnv{binary: filepath.Join(dir, "devstack-do-pr"), bootstrap: real.bootstrap}
	writeText(t, env.binary, fakeDevstack, 0o755)
	if env.sha256, err = fileSHA256(env.binary); err != nil {
		t.Fatal(err)
	}
	return env, trap
}

// TestNewcomer faz o caminho com o devstack de mentira: o que se instala é o
// binário dado, o nome sai do PATH do shell novo, e argumentos, saída e código
// passam inteiros pelo shell.
func TestNewcomer(t *testing.T) {
	env, trap := newcomer(t)
	env = bootstrapNew(t, env)
	if err := os.Remove(env.binary); err != nil { // daqui em diante, só o instalado
		t.Fatal(err)
	}
	for _, code := range []string{"0", "1", "2"} {
		r := devstack(t, env, "sai-"+code, "com espaço", "$HOME;'*", "")
		if want := "5:<sai-" + code + "><com espaço><$HOME;'*><><--json>"; r.item("visto").Detail != want {
			t.Errorf("o devstack recebeu %q, quer %q", r.item("visto").Detail, want)
		}
		if got := r.item("visto"); got.Hint != "" || got.Data["tty"] != "nao" {
			t.Errorf("vazou da suíte %q; terminal: %q, quer nenhum dos dois", got.Hint, got.Data["tty"])
		}
		if string(rune('0'+r.code)) != code || !strings.Contains(r.raw, "erro do devstack") {
			t.Errorf("código %d, quer %s, com o stderr do devstack\n%s", r.code, code, r.raw)
		}
	}
	if _, err := os.Stat(trap); !os.IsNotExist(err) {
		t.Errorf("o bootstrap chamou o sudo ou o apt-get com git e gh instalados: %s", readText(t, trap))
	}
}

// TestNewcomerTerminal é o install do a1_m1: o shell novo dentro do script(1).
// Só onde há as metades, no windows: é o único ambiente que o usa e que o instala.
func TestNewcomerTerminal(t *testing.T) {
	if os.Getenv(halfEnv) == "" {
		return
	}
	env, _ := newcomer(t)
	env = bootstrapNew(t, env)
	r := mustInstallAtTerminal(t, env, "de mentira")
	if got := r.item("visto"); r.code != int(domain.ExitOK) || got.Detail != "2:<install><--json>" || got.Data["tty"] != "sim" {
		t.Errorf("install no terminal: %+v, quer install --json com terminal\n%s", got, r.raw)
	}
	if got := must(t, "sh", "-c", `printf '<%s>' `+quote([]string{"it's", "$HOME a", ""})); got != "<it's><$HOME a><>" {
		t.Errorf("as palavras entre aspas chegaram ao sh como %q", got)
	}
	alone := installAlone(t, env, "de mentira").item("visto")
	if alone.Detail != "2:<install><--json>" || alone.Data["tty"] != "nao" {
		t.Errorf("install sem terminal: %+v", alone)
	}
}

// TestNewcomerSHA prova o caso do SHA trocado sem a máquina: numa pasta vazia
// nada aparece, e o binário já instalado fica.
func TestNewcomerSHA(t *testing.T) {
	env, _ := newcomer(t)
	mustRefuseSHA(t, env, home())
	if got := binaries(t, home()); got != "" {
		t.Errorf("a recusa deixou %q", got)
	}
	bootstrapNew(t, env)
	before := binaries(t, home())
	if before != "devstack "+env.sha256+"\n" {
		t.Fatalf("o bootstrap deixou %q", before)
	}
	mustRefuseSHA(t, env, home())
}

// TestRoundLimits confere a conta dos prazos do container e escreve o de cada
// rodada, em segundos: o scripts/e2e-bootstrap_test.sh compara a soma com o prazo
// do job. O minuto a mais é o dos testes que não são casos.
func TestRoundLimits(t *testing.T) {
	for _, r := range []struct{ environment, part string }{
		{"container", ""}, {"container-dono", roundCases}, {"container-dono", roundBootstrap},
	} {
		spec, _ := specFor(r.environment)
		t.Logf("prazo da rodada %s/%s: %d s", r.environment, r.part, int(spec.limit(r.part).Seconds()))
	}
	sum := time.Minute
	for _, c := range containerDonoCases(roundBootstrap) {
		sum += c.deadline()
	}
	if limit := containerDonoLimit(roundBootstrap); limit < sum {
		t.Errorf("a rodada do bootstrap tem %s, e os casos dela somam %s com a folga", limit, sum)
	}
	if steps := bootstrapWait + installWait; bootstrapSiteWait <= steps {
		t.Errorf("o caso do bootstrap ao cadeado tem %s, e só o bootstrap e o install podem levar %s", bootstrapSiteWait, steps)
	}
	if bootstrapSHAWait <= bootstrapWait {
		t.Errorf("o caso do SHA trocado tem %s, e um bootstrap pode levar %s", bootstrapSHAWait, bootstrapWait)
	}
}
