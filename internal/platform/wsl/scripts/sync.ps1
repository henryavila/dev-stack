# Tarefa devstack-sync (ADR 0029, itens 3 e 5): roda como SYSTEM, le o pedido
# do usuario a cada 5 s e reescreve so o bloco do devstack no arquivo hosts.
# O pedido e hostil ate prova em contrario. Texto so em ASCII (item 6).
#   -Folder64  pasta do pedido, em base64 de UTF-16LE
#   -Clean     tira o bloco e sai; e o "desfazer" do setup.ps1
param([string]$Folder64, [switch]$Clean)
$env:PSModulePath = [Environment]::SystemDirectory + '\WindowsPowerShell\v1.0\Modules'
Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# comum:inicio (igual em setup.ps1 e sync.ps1; um teste compara)
# Chamadas nativas so em memoria: Add-Type compilaria em %TEMP%, que e do usuario.
function Get-Native {
    $name = [Reflection.AssemblyName]::new('DevstackNative')
    $module = [AppDomain]::CurrentDomain.DefineDynamicAssembly($name, 'Run').DefineDynamicModule('DevstackNative')
    $type = $module.DefineType('DevstackNative', 'Public')
    $p = [IntPtr]
    $u = [uint32]
    $create = [Type[]]@($p, $u, $p, $p, $p, $u, $u, $u, $u, $p, $u)
    $info = [Type[]]@([Microsoft.Win32.SafeHandles.SafeFileHandle], [byte[]])
    foreach ($d in @(@('ntdll.dll', 'NtCreateFile', $create), @('kernel32.dll', 'GetFileInformationByHandle', $info))) {
        $method = $type.DefinePInvokeMethod($d[1], $d[0], 'Public, Static, PinvokeImpl',
            'Standard', [int], $d[2], 'Winapi', 'Unicode')
        $method.SetImplementationFlags('PreserveSig')
    }
    return $type.CreateType()
}

# Abre o que existe. $mem guarda, em ponteiros: OBJECT_ATTRIBUTES (0 a 5),
# UNICODE_STRING (6 e 7), IO_STATUS_BLOCK (8 e 9) e o HANDLE (10).
function Open-Nt([IntPtr]$Root, [string]$Name, [int]$Access, [int]$Share, [int]$Options, [int]$Flags) {
    $m = [Runtime.InteropServices.Marshal]
    $z = [IntPtr]::Size
    $text = $m::StringToHGlobalUni($Name)
    $mem = $m::AllocHGlobal(11 * $z)
    try {
        for ($i = 0; $i -lt 11; $i++) { $m::WriteIntPtr($mem, $i * $z, [IntPtr]::Zero) }
        $m::WriteInt32($mem, 0, 6 * $z)
        $m::WriteIntPtr($mem, $z, $Root)
        $m::WriteIntPtr($mem, 2 * $z, [IntPtr]::Add($mem, 6 * $z))
        $m::WriteInt32($mem, 3 * $z, $Flags)
        $m::WriteInt16($mem, 6 * $z, [int16](2 * $Name.Length))
        $m::WriteInt16($mem, 6 * $z + 2, [int16](2 * $Name.Length))
        $m::WriteIntPtr($mem, 7 * $z, $text)
        $status = $native::NtCreateFile([IntPtr]::Add($mem, 10 * $z), $Access, $mem, [IntPtr]::Add($mem, 8 * $z),
            [IntPtr]::Zero, 0, $Share, 1, $Options, [IntPtr]::Zero, 0)
        $handle = $null
        if ($status -ge 0) { $handle = [Microsoft.Win32.SafeHandles.SafeFileHandle]::new($m::ReadIntPtr($mem, 10 * $z), $true) }
        return @{ Status = '{0:X8}' -f $status; Handle = $handle }
    } finally {
        $m::FreeHGlobal($mem)
        $m::FreeHGlobal($text)
    }
}

# Abre um arquivo sem seguir link em parte nenhuma do caminho: o proprio
# Windows recusa (OBJ_DONT_REPARSE, 0x1000), sem espera por oplock (0x100).
# Devolve nada se o arquivo nao existe. Em uso: tenta por 5 s.
function Open-Plain([string]$Path, [int]$Access, [int]$Share) {
    if ($Path -cnotmatch '\A[A-Za-z]:(\\[^\\/:*?"<>|\x00-\x1f]+)+\z') { throw "caminho recusado: $Path" }
    for ($i = 0; $i -lt 20; $i++) {
        $root = Open-Nt ([IntPtr]::Zero) ('\GLOBAL??\' + $Path.Substring(0, 3)) 0x1000A0 7 0x21 0x40
        if ($root.Status -cne '00000000') { throw "disco de $Path nao abriu: NTSTATUS " + $root.Status }
        try {
            $file = Open-Nt ($root.Handle.DangerousGetHandle()) ($Path.Substring(3)) $Access $Share 0x600160 0x1040
        } finally { $root.Handle.Dispose() }
        if ('C0000034', 'C000003A', 'C000000F' -ccontains $file.Status) { return }
        if ($file.Status -ceq '00000000') {
            try { return Get-PlainStream $file.Handle $Path $Access } catch { $file.Handle.Dispose(); throw }
        }
        if ($null -ne $file.Handle) { $file.Handle.Dispose() }
        if ('00000108', 'C0000043', 'C0000054', 'C0000056' -cnotcontains $file.Status) { break }
        [Threading.Thread]::Sleep(250)
    }
    if ($file.Status -ceq 'C000050B') { throw "ha um link no caminho de $Path" }
    throw "$Path nao abriu (em uso ou sem acesso): NTSTATUS " + $file.Status
}

# Confere no arquivo ja aberto: nem pasta, dispositivo, link ou arquivo da
# nuvem; e, no que so se le (o que e do usuario), nenhum outro nome (hard link).
function Get-PlainStream($Handle, [string]$Path, [int]$Access) {
    $info = [byte[]]::new(52)
    if ($native::GetFileInformationByHandle($Handle, $info) -eq 0) { throw "$Path nao deu os atributos" }
    if (([BitConverter]::ToInt32($info, 0) -band 0x441450) -ne 0) { throw "$Path nao e um arquivo comum" }
    if (($Access -band 3) -eq 0) { return $Handle }
    if (($Access -band 3) -eq 1 -and [BitConverter]::ToInt32($info, 40) -ne 1) { throw "$Path tem outro nome (hard link)" }
    $mode = 'Read'
    if (($Access -band 2) -ne 0) { $mode = 'ReadWrite' }
    return [IO.FileStream]::new($Handle, [IO.FileAccess]$mode, 4096, $false)
}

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

# Existe e esta livre? Quem so le um arquivo nosso pode por nele um oplock que
# prenderia Delete e Replace sem prazo; aqui ele e quebrado sem esperar.
function Test-Free([string]$Path) {
    $file = Open-Plain $Path 0x110080 7
    if ($null -eq $file) { return $false }
    $file.Dispose()
    return $true
}

# Grava na pasta aprovada, onde so administrador e SYSTEM criam nomes.
function Write-New([string]$Path, [byte[]]$Bytes, [bool]$Durable = $true) {
    if (Test-Free "$Path.new") { [IO.File]::Delete("$Path.new") }
    $out = [IO.FileStream]::new("$Path.new", 'CreateNew', 'Write', 'None')
    try {
        $out.Write($Bytes, 0, $Bytes.Length)
        $out.Flush($Durable)
    } finally { $out.Dispose() }
    if (Test-Free $Path) { [IO.File]::Replace("$Path.new", $Path, [NullString]::Value) }
    else { [IO.File]::Move("$Path.new", $Path) }
}
# comum:fim

function Get-Reason($Record) {
    $text = $Record.Exception.GetBaseException().Message -replace '[\x00-\x1f]+', ' '
    return $text.Substring(0, [Math]::Min($text.Length, 500))
}

function Get-Now {
    return [DateTime]::UtcNow.ToString("yyyy-MM-dd'T'HH:mm:ss'Z'", [Globalization.CultureInfo]::InvariantCulture)
}

# O log nunca derruba o laco. Se a rotacao falha, nada e escrito: nao cresce.
function Write-Log([string]$Text) {
    try {
        $path = "$dir\sync.log"
        $line = $utf8.GetBytes((Get-Now) + " $Text`r`n")
        $file = Open-Plain $path 0x100083 7
        if ($null -ne $file -and $file.Length -ge 1048576) {
            $file.Dispose()
            if (Test-Free "$path.1") { [IO.File]::Delete("$path.1") }
            [IO.File]::Move($path, "$path.1")
            $file = $null
        }
        if ($null -eq $file) { Write-New $path $line $false; return }
        try {
            $file.Position = $file.Length
            $file.Write($line, 0, $line.Length)
        } finally { $file.Dispose() }
    } catch { return }
}

function Write-Status($State) {
    $doc = [ordered]@{ heartbeat = Get-Now; id = $State.Id; code = $State.Code; error = $State.Error }
    $json = (ConvertTo-Json -InputObject $doc -Compress) + "`n"
    Write-New "$dir\status.json" ($utf8.GetBytes($json)) $false
}

# Devolve os bytes do pedido, lidos uma vez, ou nada se ele nao existe.
function Read-Request {
    $file = Open-Plain "$folder\hosts.txt" 0x100081 7
    if ($null -eq $file) { return }
    try { return , (Read-All $file 65536) } finally { $file.Dispose() }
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

# Abre o hosts sem deixar outro gravar no meio e devolve o "so leitura".
function Use-Hosts([scriptblock]$Do) {
    $attr = [int][IO.File]::GetAttributes($hosts)
    if (($attr -band 0x400) -ne 0) { throw 'o arquivo hosts e um link: nada foi escrito' }
    $locked = ($attr -band 1) -ne 0
    if ($locked) { [IO.File]::SetAttributes($hosts, [IO.FileAttributes](($attr -band 0x3126) -bor 0x80)) }
    try {
        $file = Open-Plain $hosts 0x100083 1
        if ($null -eq $file) { throw 'o arquivo hosts sumiu' }
        try { & $Do $file } finally { $file.Dispose() }
    } finally {
        if ($locked) { [IO.File]::SetAttributes($hosts, [IO.FileAttributes]($attr -band 0x3127)) }
    }
}

# hosts.bak existe so enquanto uma gravacao esta aberta: ele sai primeiro.
function Clear-Journal {
    foreach ($path in "$dir\hosts.bak", "$dir\hosts.new") {
        if (Test-Free $path) { [IO.File]::Delete($path) }
    }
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
                Write-Log 'hosts: gravacao cortada; voltou a copia'
                return
            }
            Write-New "$dir\hosts.anterior" $oldBytes
            Write-Log 'hosts: editado depois de uma gravacao cortada; a copia ficou em hosts.anterior'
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
    } catch { Write-Log ('ipconfig: ' + (Get-Reason $_)) }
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
    if ($State.Id -cne $id -or $State.Code -ne $code -or $State.Error -cne $reason) {
        Write-Log "pedido=$id code=$code $reason"
    }
    $State.Id = $id
    $State.Code = $code
    $State.Error = $reason
    $State.Sum = $sum
}

$system = [Environment]::SystemDirectory
$dir = [Environment]::GetFolderPath([Environment+SpecialFolder]::ProgramFiles) + '\devstack'
$hosts = "$system\drivers\etc\hosts"
$utf8 = [Text.UTF8Encoding]::new($false)
$latin = [Text.Encoding]::GetEncoding(28591)

# So roda da pasta aprovada, como SYSTEM; o -Clean, tambem como administrador.
$me = [Security.Principal.WindowsIdentity]::GetCurrent()
$admin = [Security.Principal.WindowsPrincipal]::new($me).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if ($me.User.Value -cne 'S-1-5-18' -and -not ($Clean -and $admin)) { exit 2 }
if (-not [string]::Equals($PSScriptRoot, $dir, [StringComparison]::OrdinalIgnoreCase)) { exit 2 }
$native = Get-Native

if ($Clean) {
    try {
        Repair-Hosts
        Update-Hosts @()
        exit 0
    } catch {
        Write-Log ('clean: ' + (Get-Reason $_))
        exit 1
    }
}

$folder = [Text.Encoding]::Unicode.GetString([Convert]::FromBase64String($Folder64))
$state = @{ Id = ''; Code = 0; Error = ''; Sum = '' }
while ($true) {
    try { Invoke-Round $state } catch { Write-Log ('volta: ' + (Get-Reason $_)) }
    try { Write-Status $state } catch { Write-Log ('status: ' + (Get-Reason $_)) }
    $Error.Clear()
    [Threading.Thread]::Sleep(5000)
}
