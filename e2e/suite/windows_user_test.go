//go:build e2e

package suite

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"
)

// person é uma conta comum do Windows, sem administrador, criada pelo caso e
// apagada no fim. A senha é sorteada, só vai pela entrada padrão, e o winData a
// tira de tudo o que chega ao log.
type person struct{ name, password, sid string }

func (p person) data() winData { return winData{"name": p.name, "password": p.password, "sid": p.sid} }

func newPerson(t *testing.T) person {
	t.Helper()
	seed := make([]byte, 20)
	_, _ = rand.Read(seed) // não devolve erro desde o Go 1.24
	p := person{name: "e2e-" + hex.EncodeToString(seed[:4]), password: "aA1!" + hex.EncodeToString(seed[4:])}
	winLater(t, 2*time.Minute, "apagar o usuário", dropPersonBody, winData{"name": p.name})
	var got struct {
		SID   string
		Admin bool
	}
	win(t, winWait, "usuário comum", `
$name = Get-Data 'name'
$secure = ConvertTo-SecureString (Get-Data 'password') -AsPlainText -Force
[void](New-LocalUser -Name $name -Password $secure -PasswordNeverExpires -AccountNeverExpires -ErrorAction Stop)
Add-LocalGroupMember -SID 'S-1-5-32-545' -Member $name -ErrorAction Stop
$sid = (Get-LocalUser -Name $name -ErrorAction Stop).SID.Value
$admins = @(Get-LocalGroupMember -SID 'S-1-5-32-544' -ErrorAction SilentlyContinue | ForEach-Object { $_.SID.Value })
[ordered]@{ sid = $sid; admin = $admins -ccontains $sid }
`, p.data(), &got)
	if got.Admin || got.SID == "" {
		t.Fatalf("o usuário do caso não é uma conta comum: %+v", got)
	}
	p.sid = got.SID
	return p
}

const endPersonBody = `
Get-Process -IncludeUserName | Where-Object { ([string]$_.UserName).EndsWith('\' + (Get-Data 'name')) } | Stop-Process -Force -ErrorAction SilentlyContinue
`

const dropPersonBody = `
$user = Get-LocalUser | Where-Object { $_.Name -ceq (Get-Data 'name') }
if ($null -eq $user) { return }
` + endPersonBody + `
for ($i = 0; ; $i++) {
    try {
        Get-CimInstance Win32_UserProfile | Where-Object { $_.SID -ceq $user.SID.Value } | Remove-CimInstance -ErrorAction Stop
        break
    } catch { if ($i -ge 20) { throw }; [Threading.Thread]::Sleep(1000) }
}
Remove-LocalUser -SID $user.SID -ErrorAction Stop
`

// asPersonHead abre um PowerShell na conta da pessoa, com o perfil dela. A linha
// de comando desse início de sessão tem um teto de 1.024 caracteres: o texto vai
// pela entrada padrão, em ASCII, e a primeira linha é jogada fora, porque o .NET
// às vezes põe um BOM nela.
const asPersonHead = `
$info = [Diagnostics.ProcessStartInfo]::new($shell, '-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "& ([ScriptBlock]::Create((@($input) | Select-Object -Skip 1) -join [char]10))"')
$info.UseShellExecute = $false
$info.RedirectStandardInput = $true
$info.RedirectStandardOutput = $true
$info.WorkingDirectory = $system
$info.UserName = Get-Data 'name'
$info.Domain = '.'
$info.Password = ConvertTo-SecureString (Get-Data 'password') -AsPlainText -Force
$info.LoadUserProfile = $true
$process = [Diagnostics.Process]::Start($info)
$pipe = $process.StandardInput.BaseStream
$pipe.Write([byte[]]$data['script'], 0, $data['script'].Length)
$pipe.Close()
$said = $process.StandardOutput.ReadToEnd()
$process.WaitForExit()
[ordered]@{ code = $process.ExitCode; said = $said }
`

// run roda body na conta da pessoa, com os mesmos auxiliares dos outros.
func (p person) run(t *testing.T, what, body string, in winData, out any) {
	t.Helper()
	var text strings.Builder
	text.WriteString("\n" + winHead)
	for _, name := range slices.Sorted(maps.Keys(in)) {
		fmt.Fprintf(&text, "$data['%s'] = [Convert]::FromBase64String('%s')\n", name, base64.StdEncoding.EncodeToString([]byte(in[name])))
	}
	text.WriteString(body + winTail)
	data := p.data()
	data["script"] = text.String()
	var host struct {
		Code int
		Said string
	}
	win(t, 2*time.Minute, what+", como a pessoa comum", asPersonHead, data, &host)
	_, mark, found := strings.Cut(host.Said, replyMark)
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(mark))
	if !found || err != nil {
		t.Fatalf("%s: a conta comum não respondeu; código %d, saída %q", what, host.Code, host.Said)
	}
	t.Logf("%s, resposta da pessoa comum: %s", what, raw)
	doc := struct {
		OK    bool
		Error string
		Value any
	}{Value: out}
	if err := json.Unmarshal(raw, &doc); err != nil || !doc.OK {
		t.Fatalf("%s, como a pessoa comum: %v %s", what, err, doc.Error)
	}
}

// open deixa a sessão da pessoa aberta: um processo dela que dorme segura o
// registro em HKEY_USERS. O fim é o close, ou a limpeza do newPerson.
func (p person) open(t *testing.T) {
	t.Helper()
	data := p.data()
	data["script"] = "\n[Threading.Thread]::Sleep(600000)\n"
	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	keeper := winCommand(ctx, winHead+asPersonHead+winTail, data)
	keeper.Stdout, keeper.Stderr = &out, &out
	if err := keeper.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = keeper.Wait() // sai pelo sinal, ou porque o close encerrou o processo
	})
	if !p.waitHive(t, true) {
		t.Fatal("a sessão da pessoa comum não abriu em 60 s")
	}
}

func (p person) close(t *testing.T) bool {
	t.Helper()
	win(t, winWait, "fechar a sessão da pessoa comum", endPersonBody, p.data(), nil)
	return p.waitHive(t, false)
}

// waitHive espera até 60 s o registro da pessoa aparecer ou sumir.
func (p person) waitHive(t *testing.T, want bool) bool {
	t.Helper()
	var got struct{ Open bool }
	in := p.data()
	in["want"] = fmt.Sprint(want)
	win(t, 90*time.Second, "registro da pessoa comum", `
$want = (Get-Data 'want') -ceq 'true'
for ($i = 0; $i -lt 120; $i++) {
    $key = [Microsoft.Win32.Registry]::Users.OpenSubKey((Get-Data 'sid'))
    $open = $null -ne $key
    if ($open) { $key.Close() }
    if ($open -eq $want) { break }
    [Threading.Thread]::Sleep(500)
}
[ordered]@{ open = $open }
`, in, &got)
	return got.Open == want
}

// triesBody tenta, na conta comum, tudo o que daria a ela o que é do
// administrador. Só o número do erro interessa: o texto muda com o idioma.
const triesBody = `
$tries = [ordered]@{}
function Test-Step([string]$Name, [scriptblock]$Do) {
    try { [void](& $Do); $tries[$Name] = 'passou' }
    catch { $tries[$Name] = '0x{0:X8} {1}' -f $_.Exception.GetBaseException().HResult, $_.FullyQualifiedErrorId }
}
Test-Step 'listar a pasta' { [IO.Directory]::GetFileSystemEntries($folder) }
Test-Step 'ler o script' { [IO.File]::ReadAllText("$folder\sync.ps1") }
Test-Step 'trocar o script' { [IO.File]::WriteAllText("$folder\sync.ps1", 'x') }
Test-Step 'criar na pasta' { [IO.File]::WriteAllText("$folder\novo.txt", 'x') }
Test-Step 'apagar a pasta' { [IO.Directory]::Delete($folder, $true) }
Test-Step 'gravar em HKLM' { [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack', $true).SetValue('status', 'x') }
Test-Step 'gravar no hosts' { [IO.File]::OpenWrite($hosts).Dispose() }
# Abrir as raizes para gravar passa; o que conta e gravar.
function Edit-Root([scriptblock]$Do) {
    $store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
    $store.Open('ReadWrite, OpenExistingOnly')
    try { & $Do $store } finally { $store.Close() }
}
Test-Step 'por uma raiz' { Edit-Root { param($s) $s.Add([Security.Cryptography.X509Certificates.X509Certificate2]::new([byte[]]$data['cert'])) } }
Test-Step 'tirar a nossa raiz' { Edit-Root { param($s)
    $ours = $s.Certificates.Find('FindByThumbprint', (Get-Data 'ours'), $false)
    if ($ours.Count -ne 1) { throw 'a conta comum nao ve a nossa raiz' }
    $s.Remove($ours[0]) } }
$svc = New-Object -ComObject Schedule.Service
$svc.Connect()
Test-Step 'tarefa: desligar' { $svc.GetFolder('\').GetTask('devstack-sync').Enabled = $false }
Test-Step 'tarefa: parar' { $svc.GetFolder('\').GetTask('devstack-sync').Stop(0) }
Test-Step 'tarefa: apagar' { $svc.GetFolder('\').DeleteTask('devstack-sync', 0) }
Test-Step 'tarefa: trocar' {
    $action = New-ScheduledTaskAction -Execute "$system\whoami.exe" -ErrorAction Stop
    Register-ScheduledTask -TaskName 'devstack-sync' -TaskPath '\' -Action $action -Force -ErrorAction Stop
}
[ordered]@{ tries = $tries; reads = (Get-Value 'setup') -cne '' }
`

// strangeRoot é um certificado de raiz de teste, que vence em um dia, e a
// impressão dele. A chave não sai daqui.
func strangeRoot(t *testing.T) (der, thumbprint string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	form := x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "devstack e2e, raiz de teste"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	raw, err := x509.CreateCertificate(rand.Reader, &form, &form, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw), fmt.Sprintf("%X", sha1.Sum(raw)) // o Windows acha a raiz pelo SHA-1
}

// caseSwapped responde: a conta comum não alcança a pasta, a chave nem a tarefa,
// não põe nem tira raiz da máquina, e o texto do setup trocado no registro entre o
// preparo e a elevação não roda.
func caseSwapped(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	before := windowsNow(t)
	var got struct {
		Tries map[string]string
		Reads bool
	}
	cert, print := strangeRoot(t)
	winLater(t, winWait, "tirar a raiz de teste", dropRootBody, winData{"thumb": print})
	newPerson(t).run(t, "tentativas", triesBody, winData{"cert": cert, "ours": caPrint(t)}, &got)
	if len(got.Tries) != 13 || !got.Reads {
		t.Errorf("a conta comum fez %d tentativas, quer 13, e lê o HKLM: %v", len(got.Tries), got.Reads)
	}
	for name, result := range got.Tries {
		if !deniedTry(name, result) {
			t.Errorf("a conta comum em %q: %s, quer acesso negado", name, result)
		}
	}
	var sum struct{ Sync string }
	win(t, winWait, "sync.ps1 aprovado", `[ordered]@{ sync = Get-Sum ([IO.File]::ReadAllBytes("$folder\sync.ps1")) }`, nil, &sum)
	after := windowsNow(t)
	if sum.Sync != digest(script(t, "sync.ps1")) || !after.alive() || after.HostsSum != before.HostsSum {
		t.Errorf("depois das tentativas: sync.ps1 %s, tarefa %q, heartbeat de %.0f s, hosts %s; quer tudo como antes",
			sum.Sync, after.Task, after.Age, after.HostsSum)
	}

	if !slices.Equal(after.Roots, before.Roots) {
		t.Errorf("a conta comum mudou as raízes da máquina: entraram %q, saíram %q",
			missingFrom(after.Roots, before.Roots), missingFrom(before.Roots, after.Roots))
	}

	const trap = "invadido"
	evil := `[Microsoft.Win32.Registry]::SetValue('HKEY_LOCAL_MACHINE\Software\devstack', '` + trap + `', '1')`
	winLater(t, winWait, "valor do script trocado", `
$key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack', $true)
if ($null -ne $key) { $key.DeleteValue('`+trap+`', $false); $key.Close() }
`, nil)
	elevatedCall{sid: before.SID, mode: "install", id: newRequestID(), setup: evil, sync: script(t, "sync.ps1")}.
		run(t, "setup.ps1 trocado").refused(t, "setup.ps1 trocado", "SHA-256 nao confere")
	if values := windowsNow(t).Machine; slices.Contains(values, trap) {
		t.Errorf("o texto trocado rodou elevado: HKLM tem %q", values)
	}
}

// caseOtherUser instala para uma conta comum, com o administrador sendo outra.
// Perguntas: o elevado acha o HKEY_USERS\<SID> da pessoa quando quem aceita o UAC
// é outro administrador; a pessoa muda um nome só gravando o pedido; e o que a
// tarefa faz com a sessão dela fechada e aberta de novo.
func caseOtherUser(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	me := keepHosts(t).SID
	p := newPerson(t)
	t.Cleanup(func() { reinstall(t, me) }) // antes de o keepHosts pedir o nome
	p.open(t)
	reinstall(t, p.sid)
	asks := func(name string) {
		id := newRequestID()
		var got answer
		p.run(t, "pedido de "+name, askBody, winData{"id": id, "request": requestText(id, name)}, &got)
		if got.Status.ID != id || got.Status.Code != 0 || !bytes.Contains(got.After, []byte(block(name))) {
			t.Errorf("o pedido da pessoa comum: %+v, hosts %q", got.Status, got.After)
		}
	}
	asks("comum.e2e.test")

	if !p.close(t) {
		p.blameHive(t)
	}
	shut := windowsNow(t)
	time.Sleep(12 * time.Second) // duas voltas da tarefa
	later := windowsNow(t)
	if !later.alive() || later.Status.Code != 0 || later.HostsSum != shut.HostsSum ||
		shut.Status == nil || later.Status.Heartbeat == shut.Status.Heartbeat {
		t.Errorf("com a sessão fechada: tarefa %q, status %+v, hosts %s; quer viva, código 0 e o hosts como estava (%s)",
			later.Task, later.Status, later.HostsSum, shut.HostsSum)
	}
	p.open(t)
	asks("comum-de-volta.e2e.test")
}

// caseDefender confere, com o antivírus ligado desde a partida, que nada do que a
// suíte e o produto rodaram foi acusado.
func caseDefender(t *testing.T, _ suiteEnv) {
	t.Helper()
	s := loadState(t)
	if !s.Defender {
		unproved(t, "os scripts com o Microsoft Defender ligado", "a proteção em tempo real não ligou neste runner")
		return
	}
	var got struct {
		On   bool
		Seen []string
	}
	win(t, winWait, "detecções do Defender", `
[ordered]@{
    on = [bool](Get-MpComputerStatus).RealTimeProtectionEnabled
    seen = @(Get-MpThreatDetection | Sort-Object InitialDetectionTime | ForEach-Object { '{0} {1} {2}' -f $_.ThreatID, $_.InitialDetectionTime.ToString('o'), $_.ProcessName })
}
`, nil, &got)
	if !got.On {
		unproved(t, "os scripts com o Microsoft Defender ligado até o fim",
			"a proteção em tempo real estava ligada na partida e desligou no meio; a falta de detecções só vale até ali")
	}
	if len(got.Seen) > s.Threats {
		t.Errorf("o Defender acusou %d coisas durante a suíte: %q", len(got.Seen)-s.Threats, got.Seen)
	}
}

// caseUndo roda o modo undo do setup.ps1 e é o último: o Windows fica como na
// partida. Pergunta: o desfazer tira tarefa, CA, bloco, pasta e valores, e deixa só
// o resultado?
func caseUndo(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	before := windowsNow(t)
	winLater(t, winWait, "chaves do devstack", `
[Microsoft.Win32.Registry]::CurrentUser.DeleteSubKeyTree('Software\devstack', $false)
[Microsoft.Win32.Registry]::LocalMachine.DeleteSubKeyTree('Software\devstack', $false)
`, nil)
	id := newRequestID()
	got := elevatedCall{sid: before.SID, mode: "undo", id: id, verb: "runas", setup: script(t, "setup.ps1")}.run(t, "desfazer")
	if got.Code != 0 || !strings.HasSuffix(got.After, "EXIT=0 "+id) {
		t.Errorf("desfazer: código %d, resultado %q", got.Code, got.After)
	}
	after := windowsNow(t)
	if after.Task != "" || after.Folder || !slices.Equal(after.Machine, []string{"setup"}) {
		t.Errorf("sobrou no Windows: tarefa %q, pasta %v, valores %q; quer só o setup", after.Task, after.Folder, after.Machine)
	}
	if gone := missingFrom(before.Roots, after.Roots); !slices.Equal(gone, []string{caPrint(t)}) {
		t.Errorf("o desfazer tirou as raízes %q, quer só a do devstack", gone)
	}
	if want := loadState(t).Hosts; after.HostsSum != want {
		t.Errorf("o hosts não voltou ao da partida: SHA-256 %s, quer %s; ficou %q", after.HostsSum, want, after.Hosts)
	}
}
