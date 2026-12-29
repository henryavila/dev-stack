//go:build e2e

package suite

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	caRef     = "ca/local"
	scriptDir = "/opt/e2e/scripts" // os .ps1 do produto, copiados pelo prepare.sh
	hostBegin = "# devstack:begin\r\n"
	hostEnd   = "# devstack:end"
)

// installAtTerminal é o devstack install com um terminal, o do script(1): é o que
// ele exige para pedir administrador. A saída vai a arquivo, porque o terminal
// mudaria as quebras de linha.
func installAtTerminal(t *testing.T, env suiteEnv, when string) report {
	t.Helper()
	dir := t.TempDir()
	out, errb := filepath.Join(dir, "out"), filepath.Join(dir, "err")
	begin := time.Now()
	line := quote(env.command("install", "--json")) + " > " + quote([]string{out}) + " 2> " + quote([]string{errb})
	code, talk, _ := runCmdTimeout(t, installWait, "script", "-qec", line, "/dev/null")
	t.Logf("install com terminal (%s): código %d em %s; no terminal: %q", when, code, time.Since(begin).Round(time.Millisecond), talk)
	return readReport(t, "install com terminal", code, readText(t, out), readText(t, errb))
}

// quote escreve as palavras para um sh, cada uma entre aspas simples.
func quote(words []string) string {
	quoted := make([]string, len(words))
	for i, word := range words {
		quoted[i] = "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}

func mustInstallAtTerminal(t *testing.T, env suiteEnv, when string) report {
	t.Helper()
	r := installAtTerminal(t, env, when)
	if r.code != int(domain.ExitOK) {
		t.Fatalf("install com terminal (%s): código %d, quer %d\n%s", when, r.code, domain.ExitOK, r.raw)
	}
	return r
}

// installAlone é o install sem terminal nenhum, como o de uma tarefa agendada: o
// setsid o tira do que a suíte tiver.
func installAlone(t *testing.T, env suiteEnv, when string) report {
	t.Helper()
	begin := time.Now()
	code, out, errb := runCmdTimeout(t, installWait, "setsid", append([]string{"-w"}, env.command("install", "--json")...)...)
	t.Logf("install sem terminal (%s): código %d em %s", when, code, time.Since(begin).Round(time.Millisecond))
	return readReport(t, "install sem terminal", code, out, errb)
}

// needSite deixa a fixture instalada nos dois lados. É por onde começa o caso que
// a espera: o anterior pode ter parado no meio.
func needSite(t *testing.T, env suiteEnv) {
	t.Helper()
	register(t, env)
	if r := devstack(t, env, "check", "--project", fixtureDir()); r.code == int(domain.ExitOK) && windowsNow(t).alive() {
		return
	}
	mustInstallAtTerminal(t, env, "partida do caso")
}

// windowsState é o que o devstack põe no Windows, lido de uma vez.
type windowsState struct {
	SID, Now        string
	Sync, Setup, CA string // os valores de HKLM
	Status          *taskStatus
	Age             float64 // segundos desde o heartbeat; -1 sem status
	Person          []string
	Machine         []string
	HostsSum        string
	Hosts           []byte
	Roots           []string
	Task            string // o State da tarefa; vazio se ela não existe
	Folder          bool
	ReadOnly        bool
}

type taskStatus struct {
	Heartbeat, ID, Error string
	Code                 int
}

func (w windowsState) alive() bool { return w.Status != nil && w.Age < 60 && w.Task == "Running" }

const stateBody = `
$age = -1
$status = Get-Status
if ($null -ne $status) {
    $beat = [DateTime]::ParseExact([string]$status.heartbeat, "yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture, 'AssumeUniversal, AdjustToUniversal')
    $age = ([DateTime]::UtcNow - $beat).TotalSeconds
}
$person = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\devstack')
$machine = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack')
$state = ''
$found = @(Get-ScheduledTask | Where-Object { $_.TaskName -ceq 'devstack-sync' })
if ($found.Length -gt 0) { $state = $found[0].State.ToString() }
$bytes = Read-Hosts
[ordered]@{
    sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    now = [DateTime]::UtcNow.ToString('o')
    sync = Get-Value 'sync'; setup = Get-Value 'setup'; ca = Get-Value 'ca'
    status = $status; age = $age
    person = @(if ($null -ne $person) { $person.GetValueNames() })
    machine = @(if ($null -ne $machine) { $machine.GetValueNames() })
    hostssum = Get-Sum $bytes
    hosts = [Convert]::ToBase64String($bytes)
    roots = @(Get-Roots)
    task = $state
    folder = [IO.Directory]::Exists($folder)
    readonly = ([int][IO.File]::GetAttributes($hosts) -band 1) -ne 0
}
`

func windowsNow(t *testing.T) windowsState {
	t.Helper()
	var w windowsState
	win(t, winWait, "estado do Windows", stateBody, nil, &w)
	t.Logf("o hosts do Windows: %q", w.Hosts)
	return w
}

// mustNotAsk confere que não houve elevação: cada uma grava um setup novo.
func mustNotAsk(t *testing.T, what string, before, after windowsState) {
	t.Helper()
	if before.Setup != after.Setup {
		t.Errorf("%s pediu administrador: o resultado da elevação passou de %q para %q", what, before.Setup, after.Setup)
	}
}

func block(names ...string) string {
	return hostBegin + "127.0.0.1 " + strings.Join(names, "\r\n127.0.0.1 ") + "\r\n" + hostEnd
}

// setHosts grava o arquivo hosts inteiro, como um administrador que o edita.
func setHosts(t *testing.T, text string) {
	t.Helper()
	win(t, winWait, "gravar o hosts", setHostsBody, winData{"hosts": text}, nil)
}

// setHostsBody insiste por 10 s: a tarefa, ou um antivírus, pode estar com ele.
const setHostsBody = `
for ($i = 0; ; $i++) {
    try {
        [IO.File]::SetAttributes($hosts, 'Normal')
        [IO.File]::WriteAllBytes($hosts, [byte[]]$data['hosts'])
        return
    } catch { if ($i -ge 20) { throw }; [Threading.Thread]::Sleep(500) }
}
`

// keepHosts devolve no fim o arquivo de agora, e o pedido dos nomes que ele tem.
func keepHosts(t *testing.T) windowsState {
	t.Helper()
	before := windowsNow(t)
	t.Cleanup(func() {
		if err := tryWin(t, winWait, "limpeza: hosts", setHostsBody, winData{"hosts": string(before.Hosts)}, nil); err != nil {
			t.Error(err)
			return
		}
		if got := ask(t, siteName); got.Status.Code != 0 {
			t.Errorf("limpeza: a tarefa não aplicou o pedido de %s: %+v", siteName, got.Status)
		}
	})
	return before
}

func newRequestID() string {
	id := make([]byte, 8)
	_, _ = rand.Read(id) // não devolve erro desde o Go 1.24
	return "e2e-" + hex.EncodeToString(id)
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func requestText(id string, names ...string) string {
	return "devstack-1 " + id + "\n" + strings.Join(append(slices.Clone(names), ""), "\n")
}

// answer é o que a tarefa fez de um pedido.
type answer struct {
	Status        taskStatus
	Ms            int
	Before, After []byte // o arquivo hosts
	ReadOnly      bool
}

// askBody grava o pedido na conta de quem roda e espera a tarefa. Uma volta que
// já estava no meio pode não o ter visto: por isso a resposta só vale com o id
// dele, ou depois de três heartbeats novos.
const askBody = `
$before = Read-Hosts
$old = Get-Status
$beat = ''
if ($null -ne $old) { $beat = [string]$old.heartbeat }
$key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Software\devstack')
try {
    if ((Get-Data 'kind') -ceq 'text') { $key.SetValue('request', (Get-Data 'request'), 'String') }
    else { $key.SetValue('request', [byte[]]$data['request'], 'Binary') }
} finally { $key.Close() }
$clock = [Diagnostics.Stopwatch]::StartNew()
$beats = 0
$now = $null
while ($clock.ElapsedMilliseconds -lt 45000) {
    [Threading.Thread]::Sleep(250)
    $now = Get-Status
    if ($null -eq $now) { continue }
    if ([string]$now.heartbeat -cne $beat) { $beat = [string]$now.heartbeat; $beats++ }
    if ([string]$now.id -ceq (Get-Data 'id') -and $now.code -ne 2) { break }
    if ($beats -ge 3) { break }
}
if ($null -eq $now) { throw 'a tarefa nao deu sinal' }
[ordered]@{
    status = $now; ms = $clock.ElapsedMilliseconds
    before = [Convert]::ToBase64String($before); after = [Convert]::ToBase64String((Read-Hosts))
    readonly = ([int][IO.File]::GetAttributes($hosts) -band 1) -ne 0
}
`

// ask pede esses nomes, e só eles, com um id novo.
func ask(t *testing.T, names ...string) answer {
	t.Helper()
	id := newRequestID()
	got := askRaw(t, winData{"id": id, "request": requestText(id, names...)})
	if got.Status.ID != id {
		t.Errorf("a tarefa não respondeu ao pedido %s em %d ms: %+v", id, got.Ms, got.Status)
	}
	return got
}

func askRaw(t *testing.T, in winData) answer {
	t.Helper()
	var got answer
	win(t, winWait+30*time.Second, "pedido à tarefa", askBody, in, &got)
	t.Logf("o hosts depois do pedido: %q", got.After)
	return got
}
