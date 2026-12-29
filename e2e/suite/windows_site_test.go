//go:build e2e

package suite

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// caseStart grava no log a máquina em que o resto roda. escolha do executor: ele
// liga o antivírus, que a imagem do runner traz desligado. Perguntas: Defender ligado, Restricted, e o
// que o runner tem no lugar do UAC.
func caseStart(t *testing.T, _ suiteEnv) {
	t.Helper()
	var got struct {
		Policy, UAC     string
		Defender, Admin bool
		Threats         int
	}
	win(t, 3*time.Minute, "máquina", startBody, nil, &got)
	if got.Policy != "Restricted" {
		t.Errorf("a política de execução do PowerShell 5.1 é %q, quer Restricted, a do Windows de uso pessoal", got.Policy)
	}
	mode := strings.TrimSpace(must(t, "wslinfo", "--networking-mode"))
	t.Logf("modo de rede do WSL: %s", mode)
	if !got.Defender {
		unproved(t, "os scripts com o Microsoft Defender ligado", "este runner não deixou ligar a proteção em tempo real")
	}
	unproved(t, "a janela do UAC", "a conta do runner já é administradora e o UAC não pergunta: EnableLUA="+got.UAC)
	unproved(t, "o Windows em português", "a imagem do runner só tem inglês; os casos conferem tipos e números, não textos")
	now := windowsNow(t)
	saved{Boot: bootID(t), Hosts: now.HostsSum, Defender: got.Defender, Threats: got.Threats}.store(t)
}

const startBody = `
$net = @(Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.LocalPort -in 80, 443 } | ForEach-Object {
    '{0}:{1} {2}' -f $_.LocalAddress, $_.LocalPort, (Get-Process -Id $_.OwningProcess).ProcessName })
$note = ''
$real = $false
$threats = 0
try {
    Set-MpPreference -DisableRealtimeMonitoring $false -DisableScriptScanning $false -DisableBehaviorMonitoring $false -DisableIOAVProtection $false -ErrorAction Stop
    $skip = @((Get-MpPreference).ExclusionPath | Where-Object { $_ })
    if ($skip.Length -gt 0) { Remove-MpPreference -ExclusionPath $skip -ErrorAction Stop }
    for ($i = 0; $i -lt 30 -and -not $real; $i++) {
        [Threading.Thread]::Sleep(1000)
        $real = [bool](Get-MpComputerStatus).RealTimeProtectionEnabled
    }
    $threats = @(Get-MpThreatDetection).Length
} catch { $note = $_.FullyQualifiedErrorId }
$uac = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System'
$me = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
[ordered]@{
    windows = [Environment]::OSVersion.Version.ToString(); powershell = $PSVersionTable.PSVersion.ToString()
    culture = [Globalization.CultureInfo]::InstalledUICulture.Name
    policy = (Get-ExecutionPolicy -Scope LocalMachine).ToString()
    policies = @(Get-ExecutionPolicy -List | ForEach-Object { '{0}={1}' -f $_.Scope, $_.ExecutionPolicy })
    uac = [string]$uac.EnableLUA; prompt = [string]$uac.ConsentPromptBehaviorAdmin
    admin = $me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
    session = [Diagnostics.Process]::GetCurrentProcess().SessionId
    seclogon = (Get-Service seclogon).StartType.ToString()
    listen = $net; defender = $real; defendernote = $note; threats = $threats
}
`

// caseParse responde: o PowerShell 5.1 lê os scripts do produto sem erro? O
// ParseFile só olha: não roda nada.
func caseParse(t *testing.T, _ suiteEnv) {
	t.Helper()
	for _, name := range []string{"elevate.ps1", "setup.ps1", "sync.ps1", "read.ps1", "write.ps1"} {
		var got struct {
			Errors []string
			Tokens int
		}
		win(t, winWait, "ParseFile de "+name, `
$path = [IO.Path]::GetTempPath() + 'e2e-' + [Guid]::NewGuid().ToString('N') + '.ps1'
try {
    [IO.File]::WriteAllBytes($path, [byte[]]$data['text'])
    $tokens = $null
    $bad = $null
    [void][Management.Automation.Language.Parser]::ParseFile($path, [ref]$tokens, [ref]$bad)
} finally { [IO.File]::Delete($path) }
[ordered]@{ errors = @($bad | ForEach-Object { '{0}: {1}' -f $_.Extent.StartLineNumber, $_.ErrorId }); tokens = $tokens.Length }
`, winData{"text": script(t, name)}, &got)
		if len(got.Errors) != 0 || got.Tokens < 10 {
			t.Errorf("%s no PowerShell 5.1: %d tokens, erros %q", name, got.Tokens, got.Errors)
		}
	}
}

func script(t *testing.T, name string) string {
	t.Helper()
	return readText(t, filepath.Join(scriptDir, name))
}

// caseWindowsSite é o A1-M1: da distro sem nada do devstack ao cadeado visto do
// Windows, com o bootstrap.sh, o devstack do PATH de um shell novo e um install só. Responde também: o nginx da distro é alcançável pelo encaminhamento
// do WSL e com que endereço o pedido chega; o runas e o WaitForExit alcançam o
// processo elevado; setup, sync e ca somem do registro da pessoa no fim; o
// segundo install não pede nada.
func caseWindowsSite(t *testing.T, env suiteEnv) {
	t.Helper()
	before := windowsNow(t)
	if before.Setup != "" || before.Task != "" || before.Folder {
		t.Fatalf("o Windows não está limpo: %+v", before)
	}
	mustBePerson(t)
	env = bootstrapNew(t, env)
	register(t, env)
	mustInstallAtTerminal(t, env, "máquina nova")
	after := windowsNow(t)
	if !strings.Contains(after.Setup, "\nEXIT=0 ") {
		t.Errorf("o resultado da elevação é %q, quer EXIT=0", after.Setup)
	}
	if !slices.Equal(after.Person, []string{"request"}) {
		t.Errorf("no registro da pessoa ficou %q, quer só o request", after.Person)
	}
	if !after.alive() {
		t.Errorf("depois do install, a tarefa está %q com o heartbeat de %.0f s", after.Task, after.Age)
	}
	if !strings.Contains(string(after.Hosts), block(siteName)) {
		t.Errorf("o hosts do Windows ficou sem o bloco: %q", after.Hosts)
	}
	mustOwnRoot(t, before, after)
	mustSeeLock(t, siteName, siteText)
	checkSiteUp(t)
	checkRedirect(t)
	mustSettled(t, env)
	mustNotAsk(t, "o segundo install", after, windowsNow(t))
	mustCheck(t, env)
	unproved(t, "o terminal do Windows Terminal", "aqui o terminal é o do script(1); com e sem ele é o que os casos provam")
}

// mustOwnRoot confere que entrou no Windows uma CA só, a deste host.
func mustOwnRoot(t *testing.T, before, after windowsState) {
	t.Helper()
	added := missingFrom(after.Roots, before.Roots)
	want := caPrint(t)
	if !slices.Equal(added, []string{want}) || after.CA != want {
		t.Errorf("entraram as raízes %q e o valor ca é %q; quer só %s", added, after.CA, want)
	}
	if gone := missingFrom(before.Roots, after.Roots); len(gone) != 0 {
		t.Errorf("saíram raízes que não são do devstack: %q", gone)
	}
}

// caPrint é o SHA-1 da CA local, como o Windows o escreve.
func caPrint(t *testing.T) string {
	t.Helper()
	out := must(t, "openssl", "x509", "-in", filepath.Join(dataDir(), "ca", "ca.crt"), "-noout", "-fingerprint", "-sha1")
	_, sum, _ := strings.Cut(strings.TrimSpace(out), "=")
	return strings.ReplaceAll(sum, ":", "")
}

// windowsCurl pede uma página com o curl.exe do Windows, que usa o repositório de
// raízes dele: sem -k e sem --cacert. A CA local não publica lista de revogação,
// e o Schannel, ao contrário dos navegadores, recusaria por isso: daí o
// best-effort, que não afrouxa a confiança (escolha do executor:).
func windowsCurl(t *testing.T, url string) (code int, out, errb string) {
	t.Helper()
	return winProgram(t, "curl.exe", "-sS", "--noproxy", "*", "--max-time", "20", "--ssl-revoke-best-effort",
		"-w", `\n%{http_code} %{ssl_verify_result} %{http_version} %{remote_ip}`, url)
}

// mustSeeLock confere o cadeado do lado do Windows e grava no log com que
// endereço o pedido chegou ao nginx. O 403 é a regra de acesso do site.
func mustSeeLock(t *testing.T, name, text string) {
	t.Helper()
	mark := newRequestID()
	code, out, errb := windowsCurl(t, "https://"+name+"/?"+mark)
	_, seen, _ := runCmd(t, "sudo", "-n", "grep", "-h", mark, "/var/log/nginx/access.log")
	_, mode, _ := runCmd(t, "wslinfo", "--networking-mode")
	t.Logf("curl.exe https://%s: código %d, stderr %q; saída:\n%s\nmodo de rede: %s\nno nginx: %s",
		name, code, errb, out, strings.TrimSpace(mode), seen)
	if code == 0 && strings.Contains(out, text) && strings.Contains(out, "\n200 0 ") {
		return
	}
	if strings.Contains(out, "\n403 ") {
		t.Errorf("o nginx recusou o pedido do Windows: o site só aceita o 127.0.0.1, e neste modo de rede (%s) ele chega com o endereço do log: %s",
			strings.TrimSpace(mode), seen)
		return
	}
	t.Errorf("https://%s visto do Windows: código %d, quer 200 com o certificado aceito; stderr %q", name, code, errb)
}

// caseNoTerminal tira a CA do Windows e roda o install como uma tarefa agendada
// rodaria. Pergunta: sem terminal, ele nunca eleva? O item sai action, e o
// Windows fica como estava; com terminal, o seguinte completa.
func caseNoTerminal(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	dropRoot(t, caPrint(t))
	before := windowsNow(t)
	r := installAlone(t, env, "sem a CA no Windows")
	if it := r.item(caRef); r.code != int(domain.ExitFail) || it.State != domain.ItemAction {
		t.Errorf("install sem terminal: código %d com %s em %q, quer %d em %q\n%s",
			r.code, caRef, it.State, domain.ExitFail, domain.ItemAction, r.raw)
	}
	after := windowsNow(t)
	mustNotAsk(t, "o install sem terminal", before, after)
	if !slices.Equal(before.Roots, after.Roots) {
		t.Error("o install sem terminal mudou as raízes do Windows")
	}
	mustInstallAtTerminal(t, env, "completa o que faltou")
	if !slices.Contains(windowsNow(t).Roots, caPrint(t)) {
		t.Error("o install com terminal não devolveu a CA ao Windows")
	}
}

// dropRoot tira uma CA do Windows por fora do devstack.
func dropRoot(t *testing.T, thumbprint string) {
	t.Helper()
	win(t, winWait, "tirar a CA à mão", dropRootBody, winData{"thumb": thumbprint}, nil)
}

const dropRootBody = `
$store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
$store.Open('ReadWrite')
try { foreach ($c in $store.Certificates.Find('FindByThumbprint', (Get-Data 'thumb'), $false)) { $store.Remove($c) } }
finally { $store.Close() }
`

// caseNoInterop desliga o interop. Pergunta: o check diz "não verificado", e o
// install para antes de mexer no Windows? O kernel é o mesmo para todas as
// distros: o interop volta na limpeza.
func caseNoInterop(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	before := windowsNow(t)
	var switches []string
	for _, name := range []string{"/proc/sys/fs/binfmt_misc/WSLInterop", "/proc/sys/fs/binfmt_misc/WSLInterop-late"} {
		if _, err := os.Stat(name); err == nil {
			switches = append(switches, name)
		}
	}
	if len(switches) == 0 {
		t.Fatal("a distro não tem o binfmt do interop")
	}
	toggle := func(value string) {
		for _, name := range switches {
			if code, _, errb := runCmd(t, "sudo", "-n", "sh", "-c", `echo "$1" > "$2"`, "sh", value, name); code != 0 {
				t.Errorf("escrever %s em %s: %s", value, name, errb)
			}
		}
	}
	t.Cleanup(func() { toggle("1") })
	toggle("0")
	check := devstack(t, env, "check", "--project", fixtureDir())
	install := installAtTerminal(t, env, "sem interop")
	toggle("1")
	for what, r := range map[string]report{"check": check, "install": install} {
		t.Logf("%s sem interop: código %d\n%s", what, r.code, r.raw)
		if r.code != int(domain.ExitIncomplete) || r.item(caRef).State != domain.ItemUnverified || r.item(siteRef).State != domain.ItemUnverified {
			t.Errorf("%s sem interop: código %d, ca em %q e site em %q; quer %d e %q nos dois", what, r.code,
				r.item(caRef).State, r.item(siteRef).State, domain.ExitIncomplete, domain.ItemUnverified)
		}
	}
	after := windowsNow(t)
	mustNotAsk(t, "o install sem interop", before, after)
	if before.HostsSum != after.HostsSum || !slices.Equal(before.Roots, after.Roots) {
		t.Error("o Windows mudou com o interop desligado")
	}
}

const (
	siteTwo     = "fixture-b.test"
	siteTwoText = "<p>fixture-b</p>"
)

func projectTwo() string { return filepath.Join(home(), "fixture-b") }

// caseBeforeShutdown põe o segundo projeto, sem terminal. Pergunta: mudar um
// domínio depois da primeira vez não pede administrador? Deixa os dois de pé para
// o a2_shutdown.
func caseBeforeShutdown(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	writeText(t, filepath.Join(projectTwo(), ".devstack", "devstack.toml"), fmt.Sprintf(
		"schema = 1\n\n[project]\nid = \"fixture-b\"\n\n[sites.main]\ndomain = %q\nroot = \"public\"\ntemplate = \"static\"\n", siteTwo), 0o644)
	writeText(t, filepath.Join(projectTwo(), "public", "index.html"), siteTwoText+"\n", 0o644)
	before := windowsNow(t)
	if r := devstack(t, env, "project", "add", projectTwo()); r.code != int(domain.ExitOK) {
		t.Fatalf("project add do segundo: código %d\n%s", r.code, r.raw)
	}
	if r := installAlone(t, env, "segundo projeto"); r.code != int(domain.ExitOK) {
		t.Errorf("install do segundo projeto: código %d\n%s", r.code, r.raw)
	}
	mustNotAsk(t, "o domínio novo", before, windowsNow(t))
	mustSeeLock(t, siteName, siteText)
	mustSeeLock(t, siteTwo, siteTwoText)
	s := loadState(t)
	s.Boot = bootID(t)
	s.store(t)
}

// caseShutdown é o A2: depois do wsl --shutdown, que o workflow chamou, abrir a
// distro basta para os dois sites responderem em 60 s, os nomes resolverem dentro
// dela e o check sair 0. O boot_id diz se ela
// reiniciou mesmo; sem isso o caso não provaria nada.
func caseShutdown(t *testing.T, env suiteEnv) {
	t.Helper()
	if old := loadState(t).Boot; old == bootID(t) {
		t.Fatalf("a distro não reiniciou: o boot_id continua %s", old)
	}
	begin := time.Now()
	for _, name := range []string{siteName, siteTwo} {
		for {
			code, out, errb := windowsCurl(t, "https://"+name)
			if code == 0 && strings.Contains(out, "\n200 0 ") {
				break
			}
			if time.Since(begin) > 60*time.Second {
				t.Errorf("https://%s não respondeu ao Windows em 60 s: código %d, stderr %q", name, code, errb)
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		t.Logf("https://%s: %s depois de a suíte abrir; uptime da máquina do WSL: %s", name,
			time.Since(begin).Round(time.Millisecond), strings.TrimSpace(readText(t, "/proc/uptime")))
	}
	t.Logf("o /etc/hosts que o WSL refez, com o que a unit repôs:\n%s", readText(t, "/etc/hosts"))
	code, out, errb := runCmd(t, "systemctl", "show", "-p", "Result,ExecMainStatus,UnitFileState", "devstack-hosts.service")
	t.Logf("devstack-hosts.service: código %d, %s%s", code, out, errb)
	for _, name := range []string{siteName, siteTwo} {
		// Só pelo arquivo: o DNS do WSL pode responder com o hosts do Windows.
		if code, out, _ := runCmd(t, "getent", "-s", "files", "hosts", name); code != 0 || !strings.HasPrefix(out, "127.0.0.1 ") {
			t.Errorf("dentro da distro, %s não resolve pelo /etc/hosts: código %d, %q", name, code, out)
		}
	}
	mustSeeLock(t, siteName, siteText)
	mustSeeLock(t, siteTwo, siteTwoText)
	checkSiteUp(t)
	for _, dir := range []string{fixtureDir(), projectTwo()} {
		if r := devstack(t, env, "check", "--project", dir); r.code != int(domain.ExitOK) {
			t.Errorf("check de %s depois do shutdown: código %d\n%s", filepath.Base(dir), r.code, r.raw)
		}
	}
	unproved(t, "a suspensão da máquina", "o runner não suspende; a espera de 7 s pelo heartbeat velho fica com a pessoa")
}
