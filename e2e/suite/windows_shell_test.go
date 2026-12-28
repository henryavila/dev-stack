//go:build e2e

package suite

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

const (
	windowsDisk = "/mnt/c"
	windowsExe  = windowsDisk + "/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"
	replyMark   = "#e2e-resposta#"

	// winWait é o prazo de uma chamada comum, com o antivírus olhando.
	winWait = 60 * time.Second
)

// winHead vem antes de todo texto. Os dados entram pela entrada padrão, um "nome
// base64" por linha, como no write.ps1 do produto: cada chamada da suíte prova de
// novo que o $input funciona com o -EncodedCommand através do interop. As raízes
// saem do registro, onde ficam as postas à mão: o repositório que o .NET abre
// junta as que o Windows baixa sozinho, a qualquer hora.
const winHead = `
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$env:PSModulePath = [Environment]::SystemDirectory + '\WindowsPowerShell\v1.0\Modules'
Set-StrictMode -Version 3.0
$data = @{}
foreach ($row in $input) { $n, $v = $row.Split(' '); $data[$n] = [Convert]::FromBase64String($v) }
$system = [Environment]::SystemDirectory
$shell = $system + '\WindowsPowerShell\v1.0\powershell.exe'
$folder = [Environment]::GetFolderPath('ProgramFiles') + '\devstack'
$hosts = $system + '\drivers\etc\hosts'
$task = @{ TaskName = 'devstack-sync'; TaskPath = '\'; ErrorAction = 'Stop' }
function Get-Data([string]$Name) {
    if ($data.ContainsKey($Name)) { return [Text.Encoding]::UTF8.GetString($data[$Name]) }
    return ''
}
function Get-Value([string]$Name) {
    return [string][Microsoft.Win32.Registry]::GetValue('HKEY_LOCAL_MACHINE\Software\devstack', $Name, '')
}
function Get-Status {
    $text = Get-Value 'status'
    if ($text -ceq '') { return $null }
    return ConvertFrom-Json $text
}
function Read-Hosts {
    $file = [IO.FileStream]::new($hosts, 'Open', 'Read', 'ReadWrite, Delete')
    try {
        $bytes = [byte[]]::new([int]$file.Length)
        [void]$file.Read($bytes, 0, $bytes.Length)
        return , $bytes
    } finally { $file.Dispose() }
}
function Get-Sum($Bytes) {
    return [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([byte[]]$Bytes)).Replace('-', '').ToLowerInvariant()
}
function Get-Roots {
    $key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('SOFTWARE\Microsoft\SystemCertificates\ROOT\Certificates')
    try { return $key.GetSubKeyNames() } finally { $key.Close() }
}
$doc = [ordered]@{ ok = $true; value = $null; error = '' }
try { $doc.value = & {
`

// winTail devolve tudo em base64, sem depender da codificação do console. O erro
// leva o identificador e o número, que não mudam com o idioma do Windows.
const winTail = `
} } catch {
    $doc.ok = $false
    $why = $_.Exception.GetBaseException()
    $doc.error = '{0} | {1} | 0x{2:X8} | {3}' -f $_.FullyQualifiedErrorId, $why.GetType().FullName, $why.HResult, $why.Message
}
$text = [Text.Encoding]::UTF8.GetBytes((ConvertTo-Json -InputObject $doc -Depth 6 -Compress))
[Console]::Out.WriteLine('#e2e-resposta#' + [Convert]::ToBase64String($text))
`

// winData são os valores de uma chamada. Nenhum vai na linha de comando.
type winData map[string]string

// hide tira a senha do texto que vai ao log, também quando o Windows a repete num
// erro.
func (d winData) hide(text string) string {
	if password := d["password"]; password != "" {
		text = strings.ReplaceAll(text, password, "***")
	}
	return text
}

// tryWin roda body no PowerShell 5.1 do Windows, na conta do runner, e põe em out
// o que ele devolve. O log leva a resposta inteira, também quando o caso passa.
func tryWin(t *testing.T, limit time.Duration, what, body string, in winData, out any) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	begin := time.Now()
	cmd := winCommand(ctx, winHead+body+winTail, in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	_, text, found := strings.Cut(stdout.String(), replyMark)
	raw, bad := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if !found || bad != nil {
		return fmt.Errorf("%s: o PowerShell não respondeu em %s: %v; stdout %q; stderr %q", what,
			time.Since(begin).Round(time.Millisecond), err, in.hide(stdout.String()), in.hide(stderr.String()))
	}
	t.Logf("%s (%s): %s", what, time.Since(begin).Round(time.Millisecond), in.hide(string(raw)))
	var doc struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
		Error string          `json:"error"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("%s: a resposta não é JSON: %w", what, err)
	}
	if !doc.OK {
		return errors.New(what + ": " + in.hide(doc.Error))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(doc.Value, out); err != nil {
		return fmt.Errorf("%s: a resposta tem outra forma: %w", what, err)
	}
	return nil
}

func win(t *testing.T, limit time.Duration, what, body string, in winData, out any) {
	t.Helper()
	if err := tryWin(t, limit, what, body, in, out); err != nil {
		t.Fatal(err)
	}
}

// winCommand parte do disco do Windows: de uma pasta do Linux o PowerShell trava.
func winCommand(ctx context.Context, script string, in winData) *exec.Cmd {
	var code []byte
	for _, unit := range utf16.Encode([]rune(script)) {
		code = binary.LittleEndian.AppendUint16(code, unit)
	}
	cmd := exec.CommandContext(ctx, windowsExe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand",
		base64.StdEncoding.EncodeToString(code))
	cmd.Dir = windowsDisk
	cmd.WaitDelay = 5 * time.Second
	var input strings.Builder
	for _, name := range slices.Sorted(maps.Keys(in)) {
		fmt.Fprintf(&input, "%s %s\n", name, base64.StdEncoding.EncodeToString([]byte(in[name])))
	}
	cmd.Stdin = strings.NewReader(input.String())
	return cmd
}

// winLater é o win das limpezas: roda com o caso já falhado, e a falha dele
// também falha o caso.
func winLater(t *testing.T, limit time.Duration, what, body string, in winData) {
	t.Helper()
	t.Cleanup(func() {
		if err := tryWin(t, limit, "limpeza: "+what, body, in, nil); err != nil {
			t.Error(err)
		}
	})
}

// winProgram roda um programa do Windows que não é o PowerShell.
func winProgram(t *testing.T, name string, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), winWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, windowsDisk+"/Windows/System32/"+name, args...)
	cmd.Dir = windowsDisk
	cmd.WaitDelay = 5 * time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s: %v", name, err)
	}
	return cmd.ProcessState.ExitCode(), out.String(), errb.String()
}
