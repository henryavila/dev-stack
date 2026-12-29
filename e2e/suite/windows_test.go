//go:build e2e

package suite

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Os casos deste ambiente mudam o Windows: CA, arquivo hosts, tarefa agendada e
// usuário. Só rodam no runner hospedado do GitHub, que nasce limpo e morre com o
// job (ADR 0025, item 9; ADR 0029).

const (
	halfEnv    = "DEVSTACK_E2E_HALF"
	halfBefore = "antes"
	halfAfter  = "depois"

	// stateFile leva o que a segunda metade precisa da primeira. A /var/tmp fica
	// no disco: passa pelo wsl --shutdown.
	stateFile = "/var/tmp/devstack-e2e-windows.json"
)

// errLocked é a recusa da trava: a suíte sai 2, e nada rodou.
var errLocked = errors.New("os casos que mudam o Windows só rodam no runner hospedado do GitHub")

// windowsLock é a mesma trava do e2e/windows/hosted.sh, para quem chama a suíte
// direto. escolha do executor: as pastas e o marcador entram nela. As variáveis se exportam sem querer; as pastas da máquina do runner e
// o marcador da distro descartável, não.
func windowsLock() error {
	for _, v := range []struct{ name, want string }{{"GITHUB_ACTIONS", "true"}, {"RUNNER_ENVIRONMENT", "github-hosted"}} {
		if os.Getenv(v.name) != v.want {
			return fmt.Errorf("%w: %s não é %s", errLocked, v.name, v.want)
		}
	}
	for _, dir := range []string{"/mnt/c/Users/runneradmin", "/mnt/c/hostedtoolcache/windows"} {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return fmt.Errorf("%w: esta máquina não tem %s", errLocked, dir)
		}
	}
	const marker = "/etc/devstack-e2e"
	text, err := os.ReadFile(marker)
	if err != nil || !regexp.MustCompile(`\Adevstack-e2e-[0-9a-f]{8}\n?\z`).Match(text) {
		return fmt.Errorf("%w: o %s não é o de uma distro descartável", errLocked, marker)
	}
	if half := os.Getenv(halfEnv); half != halfBefore && half != halfAfter {
		return fmt.Errorf("%w: %s tem de ser %s ou %s", errLocked, halfEnv, halfBefore, halfAfter)
	}
	return nil
}

// windowsLimit é menor que o prazo do run.sh para a mesma metade, para a saída
// dizer em que caso parou.
func windowsLimit(half string) time.Duration {
	if half == halfAfter {
		return 6 * time.Minute
	}
	return 22 * time.Minute
}

// windowsCases segue uma ordem: o a1_m1 parte da máquina limpa, e cada um dos
// outros se vira com o que achar (needSite). O a1_m2 deixa um terceiro projeto, e o
// bloco do hosts com o nome dele: por isso vem depois dos que comparam o bloco. O
// desfazer é o último de todos.
func windowsCases(half string) []e2eCase {
	if half == halfAfter {
		return []e2eCase{
			{name: "a2_shutdown", run: caseShutdown, consumers: []string{"app-a-site"}},
			{name: "desfazer", run: caseUndo},
		}
	}
	return []e2eCase{
		{name: "partida", run: caseStart},
		{name: "textos_no_51", run: caseParse},
		{name: "a1_m1", run: caseWindowsSite, consumers: []string{"app-a-site"}},
		{name: "bootstrap_sha_trocado", run: caseBootstrapSHA},
		{name: "sem_terminal", run: caseNoTerminal},
		{name: "sem_interop", run: caseNoInterop},
		{name: "direitos", run: caseRights},
		{name: "tarefa", run: caseTask},
		{name: "pedido_hostil", run: caseHostile},
		{name: "pedido_repetido", run: caseRepeated},
		{name: "hosts_codificacoes", run: caseHostsText},
		{name: "hosts_preso_e_cortado", run: caseHostsHeld},
		{name: "ca_no_windows", run: caseWindowsCA},
		{name: "elevacao", run: caseElevation},
		{name: "script_trocado", run: caseSwapped},
		{name: "usuario_comum_pede", run: caseOtherUser},
		{name: "chamada_morta", run: caseKilledCall},
		{name: "a2_antes", run: caseBeforeShutdown},
		{name: "a1_m2", run: caseVaultSite, consumers: []string{"app-a-cofre"}},
		{name: "defender", run: caseDefender},
	}
}

// saved é o arquivo de estado.
type saved struct {
	Boot     string // o boot_id da distro na primeira metade
	Hosts    string // SHA-256 do arquivo hosts do Windows antes do devstack
	Defender bool   // a proteção em tempo real ficou ligada
	Threats  int    // detecções que já havia
}

func loadState(t *testing.T) saved {
	t.Helper()
	var s saved
	if err := json.Unmarshal([]byte(readText(t, stateFile)), &s); err != nil {
		t.Fatalf("ler o estado da partida: %v", err)
	}
	return s
}

func (s saved) store(t *testing.T) {
	t.Helper()
	text, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	writeText(t, stateFile, string(text), 0o600)
}

func bootID(t *testing.T) string {
	t.Helper()
	return strings.TrimSpace(readText(t, "/proc/sys/kernel/random/boot_id"))
}

// unproved é o que este runner não tem como mostrar. Fica no log do caso, para
// ninguém ler o verde dele como prova disso.
func unproved(t *testing.T, what, why string) {
	t.Helper()
	t.Logf("não verificado: %s; motivo: %s", what, why)
}
