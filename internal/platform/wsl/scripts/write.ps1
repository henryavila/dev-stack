# Escrita na conta da pessoa (ADR 0029, itens 4 e 5). Vai na linha de comando,
# com o read.ps1 colado depois: a resposta e o Windows como ficou. So ASCII.
# Os dados vem pela entrada padrao, um "nome base64" por linha:
#   sid               conta da pessoa: HKEY_USERS\<SID>\Software\devstack
#   setup, sync, ca   o que a elevacao le; saem do registro no fim
#   line              argumentos do PowerShell elevado; sem ele, nada eleva
#   request, want     o pedido de nomes, e como o status mostra o id dele
# Sai 3 se o pedido de administrador foi recusado, 4 se nao acabou em 5 min e
# 5 em outro erro, com o numero dele na saida: o codigo de saida so tem 8 bits.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 3.0
$ascii = [Text.Encoding]::ASCII
$data = @{}
foreach ($row in $input) {
    $name, $text = $row.Split(' ')
    $data[$name] = [Convert]::FromBase64String($text)
}

# Bloqueia ate a pessoa responder ao Windows, e depois ate o setup.ps1 acabar.
function Start-Elevated([string]$Line) {
    $until = [DateTime]::UtcNow.AddMinutes(5)
    $info = [Diagnostics.ProcessStartInfo]::new([Environment]::SystemDirectory + '\WindowsPowerShell\v1.0\powershell.exe', $Line)
    $info.UseShellExecute = $true
    $info.Verb = 'runas'
    $info.WorkingDirectory = [Environment]::SystemDirectory
    $process = [Diagnostics.Process]::Start($info)
    $left = [Math]::Max(0, ($until - [DateTime]::UtcNow).TotalMilliseconds)
    if ($process.WaitForExit([int]$left)) { return 0 }
    return 4
}

function Get-Status {
    return [string][Microsoft.Win32.Registry]::GetValue('HKEY_LOCAL_MACHINE\Software\devstack', 'status', '')
}

# Ate 30 s para o status deixar de ser o de antes: a tarefa nova deu sinal.
function Wait-Beat([string]$Before) {
    for ($i = 0; $i -lt 60 -and (Get-Status) -ceq $Before; $i++) { [Threading.Thread]::Sleep(500) }
}

# Ate 30 s pelo status deste pedido. O codigo 2 ainda pode mudar: a tarefa
# tenta de novo a cada volta.
function Wait-Status([string]$Want) {
    for ($i = 0; $i -lt 60; $i++) {
        [Threading.Thread]::Sleep(500)
        $status = Get-Status
        if ($status.Contains($Want) -and -not $status.Contains($Want + '2')) { return }
    }
}

$binary = [Microsoft.Win32.RegistryValueKind]::Binary
$code = 0
[int]$number = 0
$key = $null
try {
    $key = [Microsoft.Win32.Registry]::Users.CreateSubKey($ascii.GetString($data['sid']) + '\Software\devstack')
    foreach ($name in 'setup', 'sync', 'ca', 'request') {
        if ($data.ContainsKey($name)) { $key.SetValue($name, [byte[]]$data[$name], $binary) }
    }
    if ($data.ContainsKey('line')) {
        $before = Get-Status
        $code = Start-Elevated $ascii.GetString($data['line'])
        if ($code -eq 0 -and $data.ContainsKey('sync')) { Wait-Beat $before }
    }
    if ($data.ContainsKey('request')) { Wait-Status $ascii.GetString($data['want']) }
} catch {
    $code = 5
    $why = $_.Exception.GetBaseException()
    $number = $why.HResult
    if ($why -is [ComponentModel.Win32Exception]) { $number = $why.NativeErrorCode }
    if ($number -eq 1223) { $code = 3 }
} finally {
    if ($null -ne $key) {
        foreach ($name in 'setup', 'sync', 'ca') { $key.DeleteValue($name, $false) }
        $key.Close()
    }
}
if ($code -ne 0) {
    $number
    exit $code
}
