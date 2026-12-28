package wsl

import (
	"regexp"
	"strings"
	"testing"
)

// O write.ps1 grava só na chave da pessoa, eleva antes de esperar e limpa sempre.
// O efeito só o Windows prova (M1-34).
func TestEscritaNaConta(t *testing.T) {
	_, main, found := strings.Cut(writeScript, "\n$binary = ")
	if !found {
		t.Fatal("sem o corpo do write.ps1")
	}
	inOrder(t, main,
		"[int]$number = 0\n", "$key = $null\ntry {\n", `::Users.CreateSubKey($ascii.GetString($data['sid']) + '\Software\devstack')`,
		"foreach ($name in 'setup', 'sync', 'ca', 'request') {", "$key.SetValue($name, [byte[]]$data[$name], $binary)",
		"$before = Get-Status\n", "$code = Start-Elevated ", "if ($code -eq 0 -and $data.ContainsKey('sync')) { Wait-Beat $before }",
		"Wait-Status ", "} catch {\n    $code = 5\n", "$number = $why.HResult\n",
		"if ($why -is [ComponentModel.Win32Exception]) { $number = $why.NativeErrorCode }", "if ($number -eq 1223) { $code = 3 }",
		"} finally {\n    if ($null -ne $key) {\n        foreach ($name in 'setup', 'sync', 'ca') { $key.DeleteValue($name, $false) }\n        $key.Close()\n    }\n}\n",
		"if ($code -ne 0) {\n    $number\n    exit $code\n}\n")
	inOrder(t, function(t, writeScript, "Start-Elevated"), "AddMinutes(5)", "SystemDirectory + '\\WindowsPowerShell\\v1.0\\powershell.exe', $Line)",
		"$info.UseShellExecute = $true", "$info.Verb = 'runas'", "::Start($info)", ".WaitForExit(", "{ return 0 }\n    return 4")
	inOrder(t, function(t, writeScript, "Wait-Status"), "$i -lt 60", "Sleep(500)", "$status = Get-Status",
		"if ($status.Contains($Want) -and -not $status.Contains($Want + '2')) { return }")
	inOrder(t, function(t, writeScript, "Wait-Beat"), "$i -lt 60 -and (Get-Status) -ceq $Before", "Sleep(500)")
	if n := strings.Count(writeScript, "::Start("); n != 1 {
		t.Errorf("abre %d processos", n)
	}
	if strings.Contains(writeScript, "DeleteSubKey") {
		t.Error("apaga a chave, onde mora o pedido de nomes")
	}
	// Quem lê o resultado é o read.ps1: o write.ps1 só diz o número do erro, que
	// o [int] garante que é número, nunca o texto.
	for _, said := range []string{"[Console]", "Write-", marker, "SetValue('", ".Message", "$_\n"} {
		if strings.Contains(writeScript, said) {
			t.Errorf("%q não pode aparecer", said)
		}
	}
}

// O cabeçalho diz os campos que o corpo lê, e só eles; os códigos de saída são
// os que o Go conhece.
func TestCabecalhoDaEscrita(t *testing.T) {
	head, body, _ := strings.Cut(writeScript, "\n$ErrorActionPreference")
	for _, name := range []string{"sid", "setup", "sync", "ca", "line", "request", "want"} {
		if !regexp.MustCompile(`(?m)^#   (\w+, )*` + name + `\b`).MatchString(head) {
			t.Errorf("o cabeçalho não fala de %q", name)
		}
		if !strings.Contains(body, "'"+name+"'") {
			t.Errorf("o corpo não lê %q", name)
		}
	}
	for _, found := range regexp.MustCompile(`\$data\['(\w+)'\]`).FindAllStringSubmatch(body, -1) {
		if !strings.Contains(head, found[1]) {
			t.Errorf("campo %q fora do cabeçalho", found[1])
		}
	}
	if codeRefused != 3 || codeSlow != 4 || !strings.Contains(head, "Sai 3 se o pedido de administrador foi recusado, 4 se nao acabou em 5 min e\n# 5 em outro erro, com o numero dele na saida: o codigo de saida so tem 8 bits.") {
		t.Error("os códigos do cabeçalho não são os do Go")
	}
}
