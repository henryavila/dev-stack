# Leitura do Windows, na conta da pessoa (ADR 0029, itens 6, 8 e 9). So le.
# Vai inteiro na linha de comando. O que nao se conseguiu ler sai nulo; o que
# nao existe sai vazio. Nada do registro da pessoa e lido. So ASCII.
$ProgressPreference = 'SilentlyContinue'
$ErrorActionPreference = 'Stop'
$env:PSModulePath = [Environment]::SystemDirectory + '\WindowsPowerShell\v1.0\Modules'
Set-StrictMode -Version 3.0
$latin = [Text.Encoding]::GetEncoding(28591)

function Get-Part([scriptblock]$Do) {
    try { return & $Do } catch { return $null }
}

function Get-Text([string]$Name) {
    $key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack')
    if ($null -eq $key) { return '' }
    try { $value = $key.GetValue($Name) } finally { $key.Close() }
    if ($null -eq $value) { return '' }
    if ($value -isnot [string] -or $value.Length -gt 65536) { throw 'valor invalido' }
    return $value
}

function Get-Roots {
    $sha = [Security.Cryptography.SHA256CryptoServiceProvider]::new()
    $store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
    $store.Open('ReadOnly')
    try {
        $all = foreach ($c in $store.Certificates) { [BitConverter]::ToString($sha.ComputeHash($c.RawData)).Replace('-', '') }
    } finally { $store.Close() }
    return [string]::Join(' ', @($all))
}

# Do primeiro marcador ao ultimo, em linhas inteiras. O arquivo abre tambem
# enquanto a tarefa grava.
function Get-Block {
    try { $file = [IO.FileStream]::new([Environment]::SystemDirectory + '\drivers\etc\hosts', 'Open', 'Read', 'ReadWrite, Delete') }
    catch [IO.FileNotFoundException] { return '' }
    try {
        if ($file.Length -gt 33554432) { throw 'arquivo grande demais' }
        $text = [IO.StreamReader]::new($file, $latin, $false).ReadToEnd()
    } finally { $file.Dispose() }
    $block = [regex]::Match($text, '(?m)^[^\n]*# devstack:(?s:.*# devstack:)?[^\n]*').Value
    if ($block.Length -gt 131072) { throw 'bloco grande demais' }
    return [Convert]::ToBase64String($latin.GetBytes($block))
}

$doc = [ordered]@{
    now = [DateTime]::UtcNow.ToString("yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture)
    sid = Get-Part { [Security.Principal.WindowsIdentity]::GetCurrent().User.Value }
    sync = Get-Part { Get-Text 'sync' }
    status = Get-Part { Get-Text 'status' }
    setup = Get-Part { Get-Text 'setup' }
    ca = Get-Part { Get-Text 'ca' }
    roots = Get-Part { Get-Roots }
    hosts = Get-Part { Get-Block }
}
# Os bytes vao direto: trocar a codificacao do console mudaria o da pessoa.
$bytes = [Text.Encoding]::UTF8.GetBytes("`n#devstack-leitura-1#" + (ConvertTo-Json -InputObject $doc -Compress) + "`r`n")
$out = [Console]::OpenStandardOutput()
$out.Write($bytes, 0, $bytes.Length)
$out.Flush()
