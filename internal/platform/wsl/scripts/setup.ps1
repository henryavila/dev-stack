# Instalador elevado (ADR 0029, item 4). O elevate.ps1, que vai na linha de
# comando, le este texto do registro da pessoa, confere o SHA-256 e o roda da
# memoria: ele nunca e aberto como arquivo. So ASCII.
#   -Mode install | untrust | undo   -Id do pedido, volta no setup.log
#   -Folder64: pasta do pedido, em base64 de UTF-16LE
#   -SyncHash e -CaHash: SHA-256 em hexadecimal; -CaHash vazio nao mexe na CA
param([string]$Mode, [string]$Id, [string]$Folder64, [string]$SyncHash, [string]$CaHash)
# Primeiro de tudo: modulo da pasta Documentos nao pode carregar aqui.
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

# Dono e gravacao so de SYSTEM e Administradores, por SID; os outros, no
# maximo leitura e execucao (0x1200A9).
function Assert-Owned([string]$Path, $Acl) {
    $sid = [Security.Principal.SecurityIdentifier]
    $ours = 'S-1-5-18', 'S-1-5-32-544'
    $bad = $ours -cnotcontains $Acl.GetOwner($sid).Value
    if (([int][IO.File]::GetAttributes($Path) -band 0x400) -ne 0) { $bad = $true }
    foreach ($rule in $Acl.GetAccessRules($true, $true, $sid)) {
        if ($rule.AccessControlType -ne 'Allow' -or $ours -ccontains $rule.IdentityReference.Value) { continue }
        if (([int]$rule.FileSystemRights -band (-bnot 0x1200A9)) -ne 0) { $bad = $true }
    }
    if ($bad) { throw "$Path e link, tem outro dono ou outra conta grava nele: como administrador, apague $dir" }
}

# A pasta ja nasce fechada, sem a heranca de Program Files.
function Initialize-Folder {
    $acl = [Security.AccessControl.DirectorySecurity]::new()
    $acl.SetSecurityDescriptorSddlForm('O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)')
    [void][IO.Directory]::CreateDirectory($dir, $acl)
    Assert-Owned $dir ([IO.Directory]::GetAccessControl($dir))
    if ([IO.Directory]::GetDirectories($dir).Length -ne 0) { throw "ha pasta dentro de ${dir}: como administrador, apague $dir" }
    foreach ($path in [IO.Directory]::GetFiles($dir)) { Assert-Owned $path ([IO.File]::GetAccessControl($path)) }
}

# Le uma vez; so devolve os bytes que conferem com o hash da linha de comando.
function Read-Approved([string]$Name, [string]$Hash) {
    if ($Hash -cnotmatch '\A[0-9a-f]{64}\z') { throw "SHA-256 invalido para $Name" }
    $file = Open-Plain "$folder\$Name" 0x100081 7
    if ($null -eq $file) { throw "$Name nao esta na pasta de pedidos" }
    try { $bytes = Read-All $file 262144 } finally { $file.Dispose() }
    $sum = [Security.Cryptography.SHA256CryptoServiceProvider]::new().ComputeHash($bytes)
    if ([BitConverter]::ToString($sum).Replace('-', '').ToLowerInvariant() -cne $Hash) { throw "$Name nao confere com o SHA-256 pedido" }
    return , $bytes
}

# ca.txt lista o que pusemos, e e gravado antes de por: queda no meio nao
# deixa CA sem dono. Sem $Cert, tira tudo o que esta nele, e so isso.
function Set-Ca($Cert) {
    $file = "$dir\ca.txt"
    $old = @()
    if ([IO.File]::Exists($file)) { $old = @([IO.File]::ReadAllText($file).Split("`n") -cmatch '\A[0-9A-F]{40}\z') }
    $keep = ''
    if ($null -ne $Cert) { $keep = $Cert.Thumbprint }
    $store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
    $store.Open('ReadWrite')
    try {
        if ($keep -cne '') {
            Write-New $file ([Text.Encoding]::ASCII.GetBytes([string]::Join("`n", @($keep) + $old) + "`n"))
            if ($store.Certificates.Find('FindByThumbprint', $keep, $false).Count -eq 0) { $store.Add($Cert) }
            $log.Add("CA $keep confiada")
        }
        foreach ($print in $old) {
            if ($print -ceq $keep) { continue }
            foreach ($c in $store.Certificates.Find('FindByThumbprint', $print, $false)) { $store.Remove($c) }
            $log.Add("CA $print retirada")
        }
    } finally { $store.Close() }
    if ($keep -ceq '') { [IO.File]::Delete($file) }
    else { Write-New $file ([Text.Encoding]::ASCII.GetBytes("$keep`n")) }
}

function Get-Task { Get-ScheduledTask -TaskName $task.TaskName -TaskPath '\' -ErrorAction SilentlyContinue }

function Wait-Task([bool]$Running) {
    for ($i = 0; $i -lt 60; $i++) {
        $now = Get-Task
        if (($null -ne $now -and $now.State -eq 'Running') -eq $Running) { return }
        [Threading.Thread]::Sleep(500)
    }
    throw 'a tarefa devstack-sync nao mudou de estado em 30 s'
}

# ErrorAction vai em cada um: o modulo nao ve o $ErrorActionPreference daqui.
function Remove-Task {
    if ($null -eq (Get-Task)) { return }
    Stop-ScheduledTask @task
    Wait-Task $false
    Unregister-ScheduledTask @task -Confirm:$false
}

# Sem -Force: ele manteria a permissao de uma tarefa de mesmo nome que um
# usuario comum criasse antes. A velha sai; se outra aparecer, isto falha.
function Install-Task {
    $line = "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$dir\sync.ps1`" -Folder64 " +
        [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($folder))
    $action = New-ScheduledTaskAction -Execute $shell -Argument $line -WorkingDirectory $system @stop
    $trigger = New-ScheduledTaskTrigger -AtStartup @stop
    $user = New-ScheduledTaskPrincipal -UserId 'S-1-5-18' -LogonType ServiceAccount -RunLevel Highest @stop
    $set = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval ([TimeSpan]::FromMinutes(1)) -MultipleInstances IgnoreNew @stop
    Remove-Task
    [void](Register-ScheduledTask @task -Action $action -Trigger $trigger -Principal $user -Settings $set)
    Start-ScheduledTask @task
    Wait-Task $true
    $log.Add('tarefa registrada')
}

# Le e confere tudo antes de mudar. A tarefa velha so para no fim.
function Install-All {
    $script = Read-Approved 'sync.ps1' $SyncHash
    $cert = $null
    if ($CaHash -cne '') { $cert = [Security.Cryptography.X509Certificates.X509Certificate2]::new([byte[]](Read-Approved 'ca.pem' $CaHash)) }
    Write-New "$dir\sync.ps1" $script
    if ($null -ne $cert) { Set-Ca $cert }
    Install-Task
}

# Ficam a pasta, o setup.log e a copia que a pessoa pode querer.
function Remove-All {
    Remove-Task
    if ([IO.File]::Exists("$dir\sync.ps1")) {
        & $shell -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$dir\sync.ps1" -Clean
        if ($LASTEXITCODE -ne 0) { throw "o bloco do arquivo hosts nao saiu: veja $dir\sync.log" }
    }
    Set-Ca $null
    foreach ($path in [IO.Directory]::GetFiles($dir)) {
        if ('setup.log', 'hosts.anterior' -cnotcontains [IO.Path]::GetFileName($path)) { [IO.File]::Delete($path) }
    }
}

$system = [Environment]::SystemDirectory
$shell = "$system\WindowsPowerShell\v1.0\powershell.exe"
$dir = [Environment]::GetFolderPath('ProgramFiles') + '\devstack'
$stop = @{ ErrorAction = 'Stop' }
$task = @{ TaskName = 'devstack-sync'; TaskPath = '\'; ErrorAction = 'Stop' }
$log = [Collections.Generic.List[string]]::new()
$code = 1
$ready = $false
try {
    $me = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
    if (-not $me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'precisa de administrador' }
    if ($Id -cnotmatch '\A[a-z0-9-]{1,64}\z') { throw 'id invalido' }
    Initialize-Folder
    $ready = $true
    $native = Get-Native
    $folder = [Text.Encoding]::Unicode.GetString([Convert]::FromBase64String($Folder64))
    switch -CaseSensitive ($Mode) {
        'install' { Install-All }
        'untrust' { Set-Ca $null }
        'undo' { Remove-All }
        default { throw 'modo desconhecido' }
    }
    $code = 0
} catch { $log.Add('erro: ' + ($_.Exception.GetBaseException().Message -replace '[\x00-\x1f]+', ' ')) }
$log.Add("EXIT=$code $Id")
try {
    if (-not $ready) { throw 'sem log' }
    Write-New "$dir\setup.log" ([Text.UTF8Encoding]::new($false).GetBytes([string]::Join("`n", $log) + "`n"))
} catch {
    # Sem pasta confiavel nao ha log: a janela mostra o motivo por 20 s.
    foreach ($line in $log) { [Console]::Out.WriteLine($line) }
    [Threading.Thread]::Sleep(20000)
    $code = 1
}
exit $code
