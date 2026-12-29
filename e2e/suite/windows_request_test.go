//go:build e2e

package suite

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// caseHostile grava pedidos que a tarefa tem de recusar. Pergunta: o hosts não
// muda, o código é 1, e a tarefa segue viva? O pedido é da conta da pessoa, que
// qualquer programa dela alcança.
func caseHostile(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	before := windowsNow(t)
	many := make([]string, 201)
	for i := range many {
		many[i] = fmt.Sprintf("n%d.test", i)
	}
	const wrongName = "pedido recusado: nome invalido na linha 2"
	for _, c := range []struct {
		name, kind string
		text       func(id string) string
		id         bool // o id é lido antes da recusa
		want       string
	}{
		{"outro domínio", "", func(id string) string { return requestText(id, "exemplo.com") }, true, wrongName},
		{"com endereço", "", func(id string) string { return requestText(id, "10.0.0.1 a.test") }, true, wrongName},
		{"maiúscula", "", func(id string) string { return requestText(id, "A.test") }, true, wrongName},
		{"CRLF", "", func(id string) string { return requestText(id, "a.test\r") }, true, wrongName},
		{"marcador", "", func(id string) string { return requestText(id, "# devstack:end", "10.0.0.1 a.test") }, true, wrongName},
		{"um bom e um ruim", "", func(id string) string { return requestText(id, "bom.test", "exemplo.com") }, true, "linha 3"},
		{"201 nomes", "", func(id string) string { return requestText(id, many...) }, true, "mais de 200 nomes"},
		{"sem quebra no fim", "", func(id string) string { return "devstack-1 " + id + "\na.test" }, true, "sem quebra de linha"},
		{"primeira linha", "", func(id string) string { return "devstack-2 " + id + "\na.test\n" }, false, "primeira linha invalida"},
		{"valor de texto", "text", func(id string) string { return requestText(id, "a.test") }, false, "nao e binario"},
		{"64 KiB e 1 byte", "", func(id string) string {
			text := requestText(id, "a.test")
			return text + strings.Repeat("a", 65537-len(text))
		}, false, "mais de 64 KiB"},
	} {
		id := newRequestID()
		t.Logf("pedido hostil: %s", c.name)
		got := askRaw(t, winData{"id": id, "kind": c.kind, "request": c.text(id)})
		if !c.id {
			id = ""
		}
		if got.Status.Code != 1 || got.Status.ID != id || !strings.Contains(got.Status.Error, c.want) {
			t.Errorf("%s: a tarefa respondeu %+v, quer código 1, id %q e %q", c.name, got.Status, id, c.want)
		}
		if !bytes.Equal(got.After, before.Hosts) {
			t.Errorf("%s: o hosts mudou para %q", c.name, got.After)
		}
	}
	if got := ask(t, siteName); got.Status.Code != 0 || !bytes.Equal(got.After, before.Hosts) {
		t.Errorf("o pedido bom depois dos hostis: %+v, hosts %q", got.Status, got.After)
	}
}

// caseRepeated apaga o bloco à mão. Perguntas: o mesmo pedido com id novo o traz
// de volta, e o install faz isso sem terminal, ou seja, sem administrador?
func caseRepeated(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	before := keepHosts(t)
	bare := bytes.Replace(before.Hosts, []byte(block(siteName)), nil, 1)
	if bytes.Equal(bare, before.Hosts) {
		t.Fatalf("o hosts não tem o bloco esperado: %q", before.Hosts)
	}
	setHosts(t, string(bare))
	if got := ask(t, siteName); got.Status.Code != 0 || !bytes.Contains(got.After, []byte(block(siteName))) {
		t.Errorf("o mesmo pedido com id novo: %+v, hosts %q", got.Status, got.After)
	}
	setHosts(t, string(bare))
	devstack(t, env, "check", "--project", fixtureDir()).mustFail(t, "check sem o bloco no Windows", siteRef)
	if r := installAlone(t, env, "bloco apagado à mão"); r.code != int(domain.ExitOK) {
		t.Errorf("install com o bloco apagado: código %d\n%s", r.code, r.raw)
	}
	after := windowsNow(t)
	mustNotAsk(t, "o install que repõe o bloco", before, after)
	if !bytes.Contains(after.Hosts, []byte(block(siteName))) {
		t.Errorf("o install não devolveu o bloco: %q", after.Hosts)
	}
	mustSeeLock(t, siteName, siteText)
}

// caseHostsText põe e tira o bloco em arquivos hosts de vários jeitos. Pergunta:
// o que está fora do bloco volta byte a byte, na mesma codificação, e o "só
// leitura" fica?
func caseHostsText(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	keepHosts(t)
	const first = "a.e2e.test"
	for _, c := range []struct{ name, text, join string }{
		{"ANSI", "127.0.0.1 localhost\r\n# caf\xe9\r\n", ""},
		{"UTF-8 com BOM", "\xef\xbb\xbf# caf\xc3\xa9\r\n10.9.8.7 outro.exemplo\r\n", ""},
		{"sem quebra no fim", "127.0.0.1 localhost", "\r\n"},
		{"só LF", "127.0.0.1 localhost\n# fim\n", ""},
		{"vazio", "", ""},
	} {
		t.Logf("hosts em %s", c.name)
		setHosts(t, c.text)
		want := c.text + block(first, "b.e2e.test") + "\r\n"
		if c.join != "" {
			want = c.text + c.join + block(first, "b.e2e.test")
		}
		if got := ask(t, first, "b.e2e.test"); got.Status.Code != 0 || string(got.After) != want {
			t.Errorf("%s, com o bloco: %+v, hosts %q, quer %q", c.name, got.Status, got.After, want)
		}
		if got := ask(t); got.Status.Code != 0 || string(got.After) != c.text {
			t.Errorf("%s, sem o bloco: %+v, hosts %q, quer %q", c.name, got.Status, got.After, c.text)
		}
	}

	setHosts(t, "127.0.0.1 localhost\r\n")
	win(t, winWait, "pôr o só leitura", `[IO.File]::SetAttributes($hosts, 'ReadOnly')`, nil, nil)
	if got := ask(t, first); got.Status.Code != 0 || !got.ReadOnly || !bytes.Contains(got.After, []byte(block(first))) {
		t.Errorf("hosts só leitura: %+v, só leitura depois = %v, hosts %q", got.Status, got.ReadOnly, got.After)
	}

	const wide = "1\x002\x007\x00"
	setHosts(t, wide)
	if got := ask(t, first); got.Status.Code != 2 || string(got.After) != wide {
		t.Errorf("hosts em UTF-16: %+v, hosts %q; quer código 2 e o arquivo como estava", got.Status, got.After)
	}
}

// caseHostsHeld prende o hosts e depois deixa uma gravação pela metade. Perguntas:
// preso, o código é 2, e a tarefa aplica quando ele é solto? Cortado, o texto
// antigo volta?
func caseHostsHeld(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	keepHosts(t)
	winLater(t, winWait, "tarefa de pé", startTaskBody, nil)
	id := newRequestID()
	var held struct{ Held, Freed taskStatus }
	win(t, 90*time.Second, "hosts preso por outro programa", heldBody,
		winData{"id": id, "request": requestText(id, "preso.e2e.test")}, &held)
	if held.Held.ID != id || held.Held.Code != 2 {
		t.Errorf("com o hosts preso, a tarefa respondeu %+v, quer código 2", held.Held)
	}
	if held.Freed.ID != id || held.Freed.Code != 0 {
		t.Errorf("com o hosts solto, a tarefa respondeu %+v, quer código 0", held.Freed)
	}
	if got := windowsNow(t).Hosts; !bytes.Contains(got, []byte(block("preso.e2e.test"))) {
		t.Errorf("o pedido não entrou depois de o hosts ser solto: %q", got)
	}

	old := string(windowsNow(t).Hosts)
	torn := strings.Repeat("\x00", len(old))
	var after struct{ Hosts []byte }
	win(t, 2*time.Minute, "gravação cortada", tornBody,
		winData{"old": old, "new": old + "# mais uma linha\r\n", "torn": torn}, &after)
	if string(after.Hosts) != old {
		t.Errorf("o hosts cortado ficou %q, quer o texto antigo %q", after.Hosts, old)
	}
}

// heldBody deixa os outros lerem, como faz um editor ou um antivírus.
const heldBody = `
$file = [IO.FileStream]::new($hosts, 'Open', 'Read', 'Read')
function Wait-Code([int]$Code) {
    $now = $null
    for ($i = 0; $i -lt 100; $i++) {
        [Threading.Thread]::Sleep(250)
        $now = Get-Status
        if ($null -ne $now -and [string]$now.id -ceq (Get-Data 'id') -and $now.code -eq $Code) { break }
    }
    return $now
}
try {
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Software\devstack')
    $key.SetValue('request', [byte[]]$data['request'], 'Binary')
    $key.Close()
    $held = Wait-Code 2
} finally { $file.Dispose() }
[ordered]@{ held = $held; freed = Wait-Code 0 }
`

// tornBody faz o que uma queda no meio da gravação deixaria: as duas cópias na
// pasta e o arquivo com zeros. A tarefa fica desligada enquanto isso, para o
// gatilho de cada minuto não a iniciar no meio.
const tornBody = `
Stop-ScheduledTask @task
for ($i = 0; $i -lt 60 -and (Get-ScheduledTask @task).State -eq 'Running'; $i++) { [Threading.Thread]::Sleep(500) }
[void](Disable-ScheduledTask @task)
[IO.File]::WriteAllBytes("$folder\hosts.new", [byte[]]$data['new'])
[IO.File]::WriteAllBytes("$folder\hosts.bak", [byte[]]$data['old'])
[IO.File]::WriteAllBytes($hosts, [byte[]]$data['torn'])
[void](Enable-ScheduledTask @task)
Start-ScheduledTask @task
for ($i = 0; $i -lt 120; $i++) {
    [Threading.Thread]::Sleep(250)
    if (-not [IO.File]::Exists("$folder\hosts.bak")) { break }
}
[ordered]@{ hosts = [Convert]::ToBase64String((Read-Hosts)); left = @([IO.Directory]::GetFiles($folder) | ForEach-Object { [IO.Path]::GetFileName($_) }) }
`

// caseWindowsCA troca, tira e devolve a CA. Perguntas: a troca deixa uma só no
// Windows, a retirada só leva a nossa, e o 5.1 lê o certificado em PEM?
func caseWindowsCA(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	first := windowsNow(t)
	oldPrint := caPrint(t)
	must(t, "rm", dataDir()+"/ca/ca.key")
	mustInstallAtTerminal(t, env, "CA sem chave")
	swapped := windowsNow(t)
	newPrint := caPrint(t)
	if newPrint == oldPrint {
		t.Fatal("a CA não nasceu de novo; o caso não prova a troca")
	}
	added, gone := missingFrom(swapped.Roots, first.Roots), missingFrom(first.Roots, swapped.Roots)
	if strings.Join(added, " ") != newPrint || strings.Join(gone, " ") != oldPrint || swapped.CA != newPrint {
		t.Errorf("na troca entraram %q, saíram %q e o valor ca é %q; quer entrar %s e sair %s", added, gone, swapped.CA, newPrint, oldPrint)
	}
	mustSeeLock(t, siteName, siteText)

	var pem struct{ Print string }
	win(t, winWait, "certificado em PEM no 5.1", `
[ordered]@{ print = [Security.Cryptography.X509Certificates.X509Certificate2]::new([byte[]]$data['pem']).Thumbprint }
`, winData{"pem": readText(t, dataDir()+"/ca/ca.crt")}, &pem)
	if pem.Print != newPrint {
		t.Errorf("o 5.1 leu do PEM a impressão %q, quer %q", pem.Print, newPrint)
	}

	id := newRequestID()
	got := elevatedCall{sid: swapped.SID, mode: "untrust", id: id, verb: "runas", setup: script(t, "setup.ps1")}.run(t, "retirada da CA")
	bare := windowsNow(t)
	if got.Code != 0 || bare.CA != "" || strings.Join(missingFrom(swapped.Roots, bare.Roots), " ") != newPrint {
		t.Errorf("retirada: código %d, resultado %q, valor ca %q, saíram %q; quer sair só %s",
			got.Code, got.After, bare.CA, missingFrom(swapped.Roots, bare.Roots), newPrint)
	}
	code, out, errb := windowsCurl(t, "https://"+siteName)
	if code == 0 {
		t.Errorf("sem a CA, o curl.exe ainda aceitou o site: %s", out)
	}
	t.Logf("sem a CA, o curl.exe saiu %d: %s", code, errb)
	mustInstallAtTerminal(t, env, "devolve a CA")
	mustSeeLock(t, siteName, siteText)
}
