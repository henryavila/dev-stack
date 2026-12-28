# Tarefa devstack-sync (ADR 0029, itens 3 e 5): roda como SYSTEM, le o pedido
# da pessoa no registro a cada 5 s e reescreve so o bloco do devstack no hosts.
# O pedido e hostil ate prova em contrario: do texto dele, so o id, ja
# conferido, sai daqui.
# Texto so em ASCII (item 6).
#   -Sid    conta da pessoa: HKEY_USERS\<SID>\Software\devstack
#   -Clean  tira o bloco e sai; e o "desfazer" do setup.ps1
param([string]$Sid, [switch]$Clean)
$env:PSModulePath = [Environment]::SystemDirectory + '\WindowsPowerShell\v1.0\Modules'
Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# comum:inicio (igual em setup.ps1 e sync.ps1; um teste compara)
function Get-Reason($Record) {
    $text = $Record.Exception.GetBaseException().Message -replace '[\x00-\x1f]+', ' '
    return $text.Substring(0, [Math]::Min($text.Length, 500))
}

# Grava na pasta aprovada, onde so administrador e SYSTEM entram. O nome so
# aparece com o conteudo inteiro.
function Write-New([string]$Path, [byte[]]$Bytes) {
    [IO.File]::Delete("$Path.new")
    $out = [IO.FileStream]::new("$Path.new", 'CreateNew', 'Write', 'None')
    try {
        $out.Write($Bytes, 0, $Bytes.Length)
        $out.Flush($true)
    } finally { $out.Dispose() }
    if ([IO.File]::Exists($Path)) { [IO.File]::Replace("$Path.new", $Path, [NullString]::Value) }
    else { [IO.File]::Move("$Path.new", $Path) }
}
# comum:fim

function Read-All($Stream, [int]$Max) {
    if ($Stream.Length -gt $Max) { throw "arquivo com mais de $Max bytes" }
    $size = [int]$Stream.Length
    $bytes = [byte[]]::new($size)
    $Stream.Position = 0
    for ($n = 0; $n -lt $size; $n += $got) {
        $got = $Stream.Read($bytes, $n, $size - $n)
        if ($got -eq 0) { throw 'o arquivo mudou durante a leitura' }
    }
    return , $bytes
}

function Get-Now {
    return [DateTime]::UtcNow.ToString("yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture)
}

# Um SetValue e atomico: quem le ve o texto velho ou o novo.
function Write-Status($State) {
    $doc = [ordered]@{ heartbeat = Get-Now; id = $State.Id; code = $State.Code; error = $State.Error }
    $key = [Microsoft.Win32.Registry]::LocalMachine.OpenSubKey('Software\devstack', $true)
    if ($null -eq $key) { throw 'sem a chave do devstack em HKLM' }
    try { $key.SetValue('status', (ConvertTo-Json -InputObject $doc -Compress), [Microsoft.Win32.RegistryValueKind]::String) }
    finally { $key.Close() }
}

# Devolve os bytes do pedido, lidos uma vez, ou nada: sem chave, sem valor ou
# com a sessao da pessoa fechada nao ha pedido novo. A chave nao fica aberta,
# para nao prender o registro da pessoa na saida dela.
function Read-Request {
    $key = [Microsoft.Win32.Registry]::Users.OpenSubKey("$Sid\Software\devstack")
    if ($null -eq $key) { return }
    try { $value = $key.GetValue('request') } finally { $key.Close() }
    if ($null -eq $value) { return }
    if ($value -isnot [byte[]]) { throw 'pedido recusado: o valor nao e binario' }
    if ($value.Length -gt 65536) { throw 'pedido recusado: mais de 64 KiB' }
    return , $value
}

function Get-RequestId([string]$Text) {
    $first = $Text.Split("`n")[0]
    if ($first -cnotmatch '\Adevstack-1 [a-z0-9-]{1,64}\z') { throw 'pedido recusado: primeira linha invalida' }
    return $first.Substring(11)
}

# O tamanho vem antes da expressao: sem ele, uma linha de 64 KiB a faria
# voltar atras por minutos e pararia o laco.
function Test-Name([string]$Name) {
    if ($Name.Length -gt 253) { return $false }
    return $Name -cmatch '\A[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test\z'
}

function Get-RequestNames([string]$Text) {
    $lines = $Text.Split("`n")
    if ($lines[$lines.Length - 1].Length -ne 0) { throw 'pedido recusado: sem quebra de linha no fim' }
    if ($lines.Length -gt 202) { throw 'pedido recusado: mais de 200 nomes' }
    $names = [Collections.Generic.List[string]]::new()
    for ($i = 1; $i -lt $lines.Length - 1; $i++) {
        if (-not (Test-Name $lines[$i])) { throw 'pedido recusado: nome invalido na linha ' + ($i + 1) }
        if (-not $names.Contains($lines[$i])) { $names.Add($lines[$i]) }
    }
    return , $names.ToArray()
}

# De texto para texto. Cada caractere e um byte do arquivo (Latin-1), entao o
# que esta fora do bloco volta identico em ANSI ou UTF-8, com ou sem BOM.
function Get-HostsText([string]$Text, [string[]]$Names) {
    if ($Text.IndexOf([char]0) -ge 0) { throw 'arquivo hosts em UTF-16 ou binario: nada foi escrito' }
    $marks = [regex]::Matches($Text, '(?m)(?<=^|\A\xEF\xBB\xBF)[ \t]*# devstack:(begin|end)[ \t]*(?=\r?$)')
    $block = ''
    if ($Names.Length -gt 0) {
        $block = "# devstack:begin`r`n127.0.0.1 " + [string]::Join("`r`n127.0.0.1 ", $Names) + "`r`n# devstack:end"
    }
    if ($marks.Count -eq 0) {
        if ($block -ceq '') { return $Text }
        if ($Text.Length -eq 0 -or $Text -cmatch '(\n|\A\xEF\xBB\xBF)\z') { return $Text + $block + "`r`n" }
        return $Text + "`r`n" + $block
    }
    if ($marks.Count -ne 2 -or $marks[0].Groups[1].Value -cne 'begin' -or $marks[1].Groups[1].Value -cne 'end') {
        throw 'marcadores do devstack sem par no arquivo hosts: nada foi escrito'
    }
    $head = $Text.Substring(0, $marks[0].Index)
    $tail = $Text.Substring($marks[1].Index + $marks[1].Length)
    if ($block -cne '') { return $head + $block + $tail }
    if ($tail.Length -gt 0) { return $head + ($tail -creplace '\A\r?\n', '') }
    return $head -creplace '\r\n\z', ''
}

# Uma escrita so, com o espaco ja reservado: disco cheio falha antes dela.
function Write-Stream($Stream, [byte[]]$Bytes) {
    $Stream.SetLength([Math]::Max($Stream.Length, $Bytes.Length))
    $Stream.Position = 0
    $Stream.Write($Bytes, 0, $Bytes.Length)
    $Stream.SetLength($Bytes.Length)
    $Stream.Flush($true)
}

# Abre o hosts sem deixar outro gravar no meio e devolve o "so leitura". Preso
# por outro programa: a volta falha, e a proxima tenta de novo.
function Use-Hosts([scriptblock]$Do) {
    $attr = [int][IO.File]::GetAttributes($hosts)
    if (($attr -band 0x400) -ne 0) { throw 'o arquivo hosts e um link: nada foi escrito' }
    $locked = ($attr -band 1) -ne 0
    if ($locked) { [IO.File]::SetAttributes($hosts, [IO.FileAttributes](($attr -band 0x3126) -bor 0x80)) }
    try {
        $file = [IO.FileStream]::new($hosts, 'Open', 'ReadWrite', 'Read')
        try { & $Do $file } finally { $file.Dispose() }
    } finally {
        if ($locked) { [IO.File]::SetAttributes($hosts, [IO.FileAttributes]($attr -band 0x3127)) }
    }
}

# hosts.bak existe so enquanto uma gravacao esta aberta: ele sai primeiro.
function Clear-Journal {
    [IO.File]::Delete("$dir\hosts.bak")
    [IO.File]::Delete("$dir\hosts.new")
}

# A gravacao parou no meio? So se cada pedaco e do texto velho, do novo ou
# zeros. Qualquer outra coisa foi editada por alguem depois.
function Test-Torn([string]$Now, [string]$Old, [string]$New) {
    if ($Now.Length -ne $Old.Length -and $Now.Length -ne $New.Length) { return $false }
    if ($New.Length -lt $Old.Length) { $New += $Old.Substring($New.Length) }
    for ($i = 0; $i -lt $Now.Length; $i += 512) {
        if ($i -lt $Old.Length -and [string]::CompareOrdinal($Now, $i, $Old, $i, 512) -eq 0) { continue }
        if ($i -lt $New.Length -and [string]::CompareOrdinal($Now, $i, $New, $i, 512) -eq 0) { continue }
        if ($Now.IndexOf([char]0, $i, [Math]::Min(512, $Now.Length - $i)) -lt 0) { return $false }
    }
    return $true
}

# Volta o hosts de uma gravacao que a queda do processo ou da maquina cortou.
function Repair-Hosts {
    if (-not [IO.File]::Exists("$dir\hosts.bak")) { return }
    if ([IO.File]::Exists($hosts)) {
        $oldBytes = [IO.File]::ReadAllBytes("$dir\hosts.bak")
        $oldText = $latin.GetString($oldBytes)
        $newText = $latin.GetString([IO.File]::ReadAllBytes("$dir\hosts.new"))
        Use-Hosts {
            param($file)
            $now = $latin.GetString((Read-All $file 33554432))
            if ([string]::Equals($now, $oldText) -or [string]::Equals($now, $newText)) { return }
            if (Test-Torn $now $oldText $newText) {
                Write-Stream $file $oldBytes
                return
            }
            Write-New "$dir\hosts.anterior" $oldBytes
        }
    }
    Clear-Journal
}

function Update-Hosts([string[]]$Names) {
    if (-not [IO.File]::Exists($hosts)) {
        if ($Names.Length -eq 0) { return }
        [IO.File]::Open($hosts, [IO.FileMode]::CreateNew).Dispose()
    }
    $changed = Use-Hosts {
        param($file)
        $before = Read-All $file 33554432
        $text = $latin.GetString($before)
        $next = Get-HostsText $text $Names
        if ([string]::Equals($text, $next)) { return $false }
        $after = $latin.GetBytes($next)
        Write-New "$dir\hosts.new" $after
        Write-New "$dir\hosts.bak" $before
        try { Write-Stream $file $after } catch { Write-Stream $file $before; throw }
        return $true
    }
    if (-not $changed) { return }
    Clear-Journal
    Clear-DnsCache
}

function Clear-DnsCache {
    try {
        $info = [Diagnostics.ProcessStartInfo]::new("$system\ipconfig.exe", '/flushdns')
        $info.UseShellExecute = $false
        $info.CreateNoWindow = $true
        $process = [Diagnostics.Process]::Start($info)
        if (-not $process.WaitForExit(15000)) { $process.Kill() }
        $process.Dispose()
    } catch { return }
}

# Uma volta. Codigo 0: aplicado; 1: pedido recusado; 2: o Windows nao deixou,
# e a proxima volta tenta de novo. Pedido igual ao ultimo nao e refeito.
function Invoke-Round($State) {
    $id = ''
    $sum = ''
    $code = 2
    $reason = ''
    try {
        Repair-Hosts
        $code = 1
        $bytes = Read-Request
        if ($null -eq $bytes) {
            if ($State.Id -ceq '') { $State.Code = 0; $State.Error = '' }
            return
        }
        $sum = 'lido:' + [Convert]::ToBase64String($bytes)
        if ([string]::Equals($sum, $State.Sum)) { return }
        $text = $latin.GetString($bytes)
        $id = Get-RequestId $text
        $names = Get-RequestNames $text
        $code = 2
        Update-Hosts $names
        $code = 0
    } catch { $reason = Get-Reason $_ }
    if ($code -eq 2) { $sum = '' }
    $State.Id = $id
    $State.Code = $code
    $State.Error = $reason
    $State.Sum = $sum
}

$system = [Environment]::SystemDirectory
$dir = [Environment]::GetFolderPath('ProgramFiles') + '\devstack'
$hosts = "$system\drivers\etc\hosts"
$latin = [Text.Encoding]::GetEncoding(28591)

# So roda da pasta aprovada, como SYSTEM; o -Clean, tambem como administrador.
$me = [Security.Principal.WindowsIdentity]::GetCurrent()
$admin = [Security.Principal.WindowsPrincipal]::new($me).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if ($me.User.Value -cne 'S-1-5-18' -and -not ($Clean -and $admin)) { exit 2 }
if (-not [string]::Equals($PSScriptRoot, $dir, [StringComparison]::OrdinalIgnoreCase)) { exit 2 }

if ($Clean) {
    try {
        Repair-Hosts
        Update-Hosts @()
        exit 0
    } catch {
        [Console]::WriteLine((Get-Reason $_))
        exit 1
    }
}

if ($Sid -cnotmatch '\AS-1-[0-9-]+\z') { exit 2 }
$state = @{ Id = ''; Code = 0; Error = ''; Sum = '' }
while ($true) {
    # Sem status nao ha onde contar o erro: a proxima volta refaz tudo.
    try {
        Invoke-Round $state
        Write-Status $state
    } catch { $state.Sum = '' }
    $Error.Clear()
    [Threading.Thread]::Sleep(5000)
}
