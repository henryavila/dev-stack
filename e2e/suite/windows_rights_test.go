//go:build e2e

package suite

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// ace é uma permissão de um SDDL: para quem e o quê.
type ace struct{ kind, rights, who string }

func acesOf(sddl string) []ace {
	var out []ace
	for _, m := range regexp.MustCompile(`\(([A-Z]+);[A-Z]*;([^;]*);[^;]*;[^;]*;([^;)]+)[^)]*\)`).FindAllStringSubmatch(sddl, -1) {
		out = append(out, ace{m[1], m[2], m[3]})
	}
	return out
}

// checkRights confere que o dono é SYSTEM ou Administradores e que ninguém mais
// tem direito fora dos de others.
func checkRights(t *testing.T, what, sddl string, others ...string) {
	t.Helper()
	if !strings.HasPrefix(sddl, "O:BA") && !strings.HasPrefix(sddl, "O:SY") {
		t.Errorf("%s: o dono não é SYSTEM nem Administradores: %s", what, sddl)
	}
	aces := acesOf(sddl)
	if len(aces) == 0 {
		t.Errorf("%s: sem permissão nenhuma no SDDL %q", what, sddl)
	}
	for _, a := range aces {
		if a.kind == "D" || a.who == "SY" || a.who == "BA" || slices.Contains(others, a.rights) {
			continue
		}
		t.Errorf("%s: a conta %s tem %s: %s", what, a.who, a.rights, sddl)
	}
}

// caseRights responde: quem é o dono do que o elevado e a tarefa criaram, com
// que permissão a pasta, a chave e a tarefa nasceram, e se a pessoa consegue
// mudar a tarefa sem elevar.
func caseRights(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	var got struct {
		Folder, Key, Task string
		Files             []struct{ Name, SDDL string }
	}
	win(t, winWait, "donos e permissões", `
$svc = New-Object -ComObject Schedule.Service
$svc.Connect()
$key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack')
[ordered]@{
    folder = [IO.Directory]::GetAccessControl($folder).GetSecurityDescriptorSddlForm('Owner, Access')
    key = $key.GetAccessControl().GetSecurityDescriptorSddlForm('Owner, Access')
    task = $svc.GetFolder('\').GetTask('devstack-sync').GetSecurityDescriptor(5)
    files = @([IO.Directory]::GetFiles($folder) | ForEach-Object {
        [ordered]@{ name = [IO.Path]::GetFileName($_); sddl = [IO.File]::GetAccessControl($_).GetSecurityDescriptorSddlForm('Owner, Access') } })
}
`, nil, &got)
	checkRights(t, "a pasta", got.Folder)
	if !strings.Contains(got.Folder, "D:P") {
		t.Errorf("a pasta herda permissão: %s", got.Folder)
	}
	checkRights(t, "a chave de HKLM", got.Key, "KR")
	if !slices.ContainsFunc(got.Files, func(f struct{ Name, SDDL string }) bool { return f.Name == "sync.ps1" }) {
		t.Errorf("a pasta não tem o sync.ps1: %+v", got.Files)
	}
	for _, f := range got.Files {
		checkRights(t, f.Name, f.SDDL)
	}
	// Ler e rodar não mudam a tarefa. O 0x1200a9 é o mesmo que FRFX.
	checkRights(t, "a tarefa", got.Task, "FR", "GR", "FX", "GX", "FRFX", "GRGX", "0x1200a9")
}

// caseTask responde: o que o Agendador guardou, o State é um tipo e não um texto
// do idioma, qual é o identificador de "tarefa não encontrada", em quanto tempo
// vem o primeiro heartbeat, a forma do status que o write.ps1 procura, e se o
// gatilho de cada minuto traz a tarefa de volta quando o PowerShell dela é morto.
func caseTask(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	winLater(t, winWait, "tarefa de pé", startTaskBody, nil)
	var got struct {
		StateNumber, BeatMs         int
		StateType, State, User, Max string
		Missing, Raw                string
		Triggers                    []string
	}
	win(t, 90*time.Second, "tarefa", taskBody, nil, &got)
	// Repetição sem duração é sem fim.
	slices.Sort(got.Triggers)
	if want := []string{"MSFT_TaskBootTrigger||", "MSFT_TaskTimeTrigger|PT1M|"}; !slices.Equal(got.Triggers, want) || got.Max != "PT0S" {
		t.Errorf("gatilhos %q, com limite %s; quer %q e PT0S", got.Triggers, got.Max, want)
	}
	if got.User != "SYSTEM" && got.User != "S-1-5-18" {
		t.Errorf("a tarefa roda como %q, quer SYSTEM", got.User)
	}
	if got.StateNumber != 4 || !strings.HasSuffix(got.StateType, "StateEnum") {
		t.Errorf("o State é %s do tipo %s, com o número %d; quer um enum, com 4", got.State, got.StateType, got.StateNumber)
	}
	if !strings.HasPrefix(got.Missing, "CmdletizationQuery_NotFound") {
		t.Errorf("a tarefa que não existe dá o erro %q, e o setup.ps1 espera CmdletizationQuery_NotFound", got.Missing)
	}
	if got.BeatMs < 0 || got.BeatMs > 30000 {
		t.Errorf("o primeiro heartbeat veio em %d ms, quer até 30000", got.BeatMs)
	}
	if !regexp.MustCompile(`"id":"[a-z0-9-]*","code":[012],`).MatchString(got.Raw) {
		t.Errorf("o status não tem a forma que o write.ps1 procura: %s", got.Raw)
	}
	var again struct {
		Ms, Old, New int
		Last         string
	}
	win(t, 4*time.Minute, "matar o PowerShell da tarefa", killTaskBody, nil, &again)
	if again.New == 0 || again.New == again.Old {
		t.Errorf("a tarefa não voltou em %d ms depois de o PowerShell dela morrer (último resultado %s)", again.Ms, again.Last)
	}
	unproved(t, "sair e entrar na sessão do Windows com a tarefa rodando", "o runner não tem sessão interativa; o usuario_comum_pede fecha e reabre o registro da pessoa, que é o que a tarefa vê")
}

const startTaskBody = `
[void](Enable-ScheduledTask @task)
if ((Get-ScheduledTask @task).State -ne 'Running') { Start-ScheduledTask @task }
`

const taskBody = `
$now = Get-ScheduledTask @task
$missing = 'nenhum'
try { [void](Get-ScheduledTask -TaskName 'devstack-nao-existe' -TaskPath '\' -ErrorAction Stop) } catch { $missing = $_.FullyQualifiedErrorId }
$info = [ordered]@{
    triggers = @($now.Triggers | ForEach-Object {
        $every = ''
        $for = ''
        if ($null -ne $_.Repetition) { $every = $_.Repetition.Interval; $for = $_.Repetition.Duration }
        '{0}|{1}|{2}' -f $_.CimClass.CimClassName, $every, $for })
    max = [string]$now.Settings.ExecutionTimeLimit; user = [string]$now.Principal.UserId
    state = $now.State.ToString(); statenumber = [int]$now.State; statetype = $now.State.GetType().FullName
    missing = $missing; raw = Get-Value 'status'; beatms = -1
}
Stop-ScheduledTask @task
for ($i = 0; $i -lt 60 -and (Get-ScheduledTask @task).State -eq 'Running'; $i++) { [Threading.Thread]::Sleep(500) }
$key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack', $true)
$key.DeleteValue('status', $false)
$key.Close()
$clock = [Diagnostics.Stopwatch]::StartNew()
Start-ScheduledTask @task
while ($clock.ElapsedMilliseconds -lt 40000) {
    if ((Get-Value 'status') -cne '') { $info.beatms = [int]$clock.ElapsedMilliseconds; break }
    [Threading.Thread]::Sleep(100)
}
$info
`

const killTaskBody = `
function Find-Loop {
    $all = @(Get-CimInstance Win32_Process -Filter "Name='powershell.exe'" | Where-Object { ([string]$_.CommandLine).Contains('\devstack\sync.ps1') })
    if ($all.Length -eq 0) { return 0 }
    return [int]$all[0].ProcessId
}
$old = Find-Loop
if ($old -eq 0) { throw 'nao achei o PowerShell da tarefa' }
Stop-Process -Id $old -Force
$clock = [Diagnostics.Stopwatch]::StartNew()
$new = 0
while ($new -eq 0 -and $clock.ElapsedMilliseconds -lt 120000) {
    [Threading.Thread]::Sleep(2000)
    $new = Find-Loop
    if ($new -eq $old) { $new = 0 }
}
[ordered]@{ old = $old; new = $new; ms = [int]$clock.ElapsedMilliseconds; last = '0x{0:X8}' -f (Get-ScheduledTaskInfo @task).LastTaskResult }
`

// elevation é o que se vê de um comando elevado.
type elevation struct {
	Code, Ms, Chars int
	Text            string
	Before, After   string // o valor setup de HKLM
}

// elevatedCall monta o pedido como o produto faz: os seis valores por posição,
// depois do elevate.ps1. Um campo vazio não é gravado no registro da pessoa.
type elevatedCall struct {
	sid, mode, id       string
	setup, sync, ca     string // os bytes gravados
	setupHash, syncHash string // vazios: os dos scripts de verdade
	caHash              string // vazio: o de ca, ou nenhum
	verb                string // runas, como o produto; vazio lê a janela pelo stdout
}

func (c elevatedCall) run(t *testing.T, what string) elevation {
	t.Helper()
	if c.setupHash == "" {
		c.setupHash = digest(script(t, "setup.ps1"))
	}
	if c.syncHash == "" {
		c.syncHash = digest(script(t, "sync.ps1"))
	}
	if c.caHash == "" && c.ca != "" {
		c.caHash = digest(c.ca)
	}
	line := `-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "` + script(t, "elevate.ps1") +
		" '" + strings.Join([]string{c.sid, c.setupHash, c.mode, c.id, c.syncHash, c.caHash}, "' '") + `'"`
	in := winData{"sid": c.sid, "line": line, "verb": c.verb}
	for name, value := range map[string]string{"setup": c.setup, "sync": c.sync, "ca": c.ca} {
		if value != "" {
			in[name] = value
		}
	}
	var got elevation
	win(t, 4*time.Minute, what, elevateBody, in, &got)
	return got
}

const elevateBody = `
$line = Get-Data 'line'
$names = @('setup', 'sync', 'ca' | Where-Object { $data.ContainsKey($_) })
$before = Get-Value 'setup'
$text = ''
$key = $null
if ($names.Length -gt 0) { $key = [Microsoft.Win32.Registry]::Users.CreateSubKey((Get-Data 'sid') + '\Software\devstack') }
try {
    foreach ($name in $names) { $key.SetValue($name, [byte[]]$data[$name], 'Binary') }
    $info = [Diagnostics.ProcessStartInfo]::new($shell, $line)
    $info.WorkingDirectory = $system
    if ((Get-Data 'verb') -ceq 'runas') { $info.UseShellExecute = $true; $info.Verb = 'runas' }
    else { $info.UseShellExecute = $false; $info.RedirectStandardOutput = $true }
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $process = [Diagnostics.Process]::Start($info)
    if (-not $info.UseShellExecute) { $text = $process.StandardOutput.ReadToEnd() }
    if (-not $process.WaitForExit(180000)) { throw 'o comando elevado nao acabou em 180 s' }
    $ms = [int]$clock.ElapsedMilliseconds
} finally {
    if ($null -ne $key) {
        foreach ($name in $names) { $key.DeleteValue($name, $false) }
        $key.Close()
    }
}
[ordered]@{ code = $process.ExitCode; ms = $ms; text = $text; before = $before; after = Get-Value 'setup'; chars = $line.Length + $shell.Length + 3 }
`

// reinstall é a instalação elevada para a conta dada, sem mexer na CA. O id tem o
// tamanho máximo, para a linha ficar perto do teto.
func reinstall(t *testing.T, sid string) elevation {
	t.Helper()
	id := digest(newRequestID())
	got := elevatedCall{sid: sid, mode: "install", id: id, verb: "runas",
		setup: script(t, "setup.ps1"), sync: script(t, "sync.ps1")}.run(t, "instalação elevada")
	if got.Code != 0 || !strings.HasSuffix(got.After, "\nEXIT=0 "+id) {
		t.Errorf("instalação elevada: código %d, resultado %q", got.Code, got.After)
	}
	return got
}

// refused confere a recusa que aparece só na janela: 20 s de mensagem, código 1 e
// nada em HKLM.
func (got elevation) refused(t *testing.T, what, why string) {
	t.Helper()
	if got.Code != 1 || got.Ms < 19000 || got.Before != got.After {
		t.Errorf("%s: código %d em %d ms, resultado de %q para %q; quer 1, a mensagem por 20 s e nada em HKLM",
			what, got.Code, got.Ms, got.Before, got.After)
	}
	if !strings.Contains(got.Text, why) {
		t.Errorf("%s: a janela diz %q, quer %q", what, got.Text, why)
	}
}

// caseElevation responde: o runas leva a linha inteira, o exit do setup.ps1 chega
// como código do processo, a segunda instalação passa na conferência de dono, e a
// chave ausente mostra a mensagem por 20 s.
func caseElevation(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	sid := windowsNow(t).SID
	got := reinstall(t, sid)
	t.Logf("a linha elevada teve %d caracteres", got.Chars)

	id := newRequestID()
	bad := elevatedCall{sid: sid, mode: "install", id: id, verb: "runas",
		setup: script(t, "setup.ps1"), sync: "outro texto"}.run(t, "sync.ps1 que não confere")
	if bad.Code != 1 || !strings.HasSuffix(bad.After, "\nEXIT=1 "+id) || !strings.Contains(bad.After, "sync nao confere") {
		t.Errorf("sync.ps1 trocado: código %d, resultado %q; quer 1 e o motivo", bad.Code, bad.After)
	}

	// Com os maiores valores de cada campo. Se o runas cortasse a linha, o
	// PowerShell pararia num erro de sintaxe, sem os 20 s da mensagem.
	long := strings.Repeat("a", 64)
	gone := elevatedCall{sid: "S-1-5-21" + strings.Repeat("-4294967295", 4), mode: "install", id: long, setupHash: long, syncHash: long, caHash: long}
	gone.verb = "runas"
	far := gone.run(t, "linha mais longa, pelo runas")
	far.refused(t, "linha mais longa", "")
	// O tamanho sai do elevate.ps1 e dos maiores valores, como no
	// TestComandoElevadoCabe do produto; 2.000 é o teto do ADR 0029, item 4.
	want := len(`"C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -NonInteractive`+
		` -ExecutionPolicy Bypass -Command "`+script(t, "elevate.ps1")+` '' '' '' '' '' ''"`) +
		len(gone.sid) + len(gone.mode) + 4*len(long)
	if far.Chars != want || want > 2000 {
		t.Errorf("a linha mais longa teve %d caracteres, quer %d, e o teto é 2000", far.Chars, want)
	}
	gone.verb = ""
	gone.run(t, "chave ausente, com a janela lida").refused(t, "chave ausente", "chave ausente")
	unproved(t, "recusar o UAC (erro 1223) e deixar o prompt expirar", "o runner não mostra o prompt")
}

// caseKilledCall mata do lado do Linux uma chamada que espera o processo elevado.
// Perguntas: o que resta do lado do Windows, e a chamada seguinte, só com o sid,
// limpa o registro da pessoa?
func caseKilledCall(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	sid := windowsNow(t).SID
	const sleeper = "devstack-e2e-864223"
	winLater(t, winWait, "processo que dorme", `
Get-CimInstance Win32_Process -Filter "Name='powershell.exe'" | Where-Object { ([string]$_.CommandLine).Contains('`+sleeper+`') } |
    ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
`, nil)
	call := winCommand(t.Context(), script(t, "write.ps1"), winData{
		"sid": sid, "setup": "x", "sync": "y",
		"line": `-NoProfile -NonInteractive -Command "[Threading.Thread]::Sleep(60000); '` + sleeper + `'"`,
	})
	if err := call.Start(); err != nil {
		t.Fatal(err)
	}
	waiting := func() bool { return slices.Contains(windowsNow(t).Person, "setup") }
	for i := 0; !waiting(); i++ {
		if i > 20 {
			_ = call.Process.Kill()
			t.Fatal("o write.ps1 não gravou no registro da pessoa")
		}
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(3 * time.Second) // o elevado já nasceu
	if err := call.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = call.Wait() // o erro é o do sinal
	time.Sleep(3 * time.Second)
	var left struct{ Elevated, Writer int }
	win(t, winWait, "processos que sobraram", `
$all = @(Get-CimInstance Win32_Process -Filter "Name='powershell.exe'")
[ordered]@{
    elevated = @($all | Where-Object { ([string]$_.CommandLine).Contains('`+sleeper+`') }).Length
    writer = @($all | Where-Object { ([string]$_.CommandLine).Contains('-EncodedCommand') -and $_.ProcessId -ne $PID }).Length
}
`, nil, &left)
	t.Logf("depois de o Linux matar a chamada: %d elevado e %d chamada ainda no Windows; no registro da pessoa, %q",
		left.Elevated, left.Writer, windowsNow(t).Person)

	clean := winCommand(t.Context(), script(t, "write.ps1"), winData{"sid": sid})
	if out, err := clean.CombinedOutput(); err != nil {
		t.Errorf("a chamada que só limpa: %v: %s", err, out)
	}
	if got := windowsNow(t).Person; !slices.Equal(got, []string{"request"}) {
		t.Errorf("depois da chamada que só limpa, o registro da pessoa tem %q, quer só o request", got)
	}
}
