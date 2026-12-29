# Instalador elevado (ADR 0029, item 4). O elevate.ps1, que vai na linha de
# comando, le este texto do registro da pessoa, confere o SHA-256 e o roda da
# memoria: ele nunca e aberto como arquivo. So ASCII.
#   -Mode install | untrust | undo   -Id do pedido, volta no resultado
#   -Sid da pessoa: os bytes vem de HKEY_USERS\<SID>\Software\devstack
#   -SyncHash e -CaHash: SHA-256 em hexadecimal; -CaHash vazio nao mexe na CA
# O resultado fica em HKLM\Software\devstack, valor "setup".
param([string]$Sid, [string]$Mode, [string]$Id, [string]$SyncHash, [string]$CaHash)
# Primeiro de tudo: modulo da pasta Documentos nao pode carregar aqui.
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

# Dono e gravacao so de SYSTEM e Administradores, por SID; os outros, no
# maximo $Mask (na pasta, nada; na chave, leitura).
function Assert-Owned([string]$What, $Acl, [string]$Right, [int]$Mask) {
    $type = [Security.Principal.SecurityIdentifier]
    $ours = 'S-1-5-18', 'S-1-5-32-544'
    $bad = $ours -cnotcontains $Acl.GetOwner($type).Value
    foreach ($rule in $Acl.GetAccessRules($true, $true, $type)) {
        if ($rule.AccessControlType -ne 'Allow' -or $ours -ccontains $rule.IdentityReference.Value) { continue }
        if (([int]$rule.$Right -band (-bnot $Mask)) -ne 0) { $bad = $true }
    }
    if ($bad) { throw "$What tem outro dono ou acesso de outra conta: como administrador, apague e rode de novo" }
}

function Assert-NoLink([string]$Path) {
    if (([int][IO.File]::GetAttributes($Path) -band 0x400) -ne 0) { throw "$Path e um link: como administrador, apague e rode de novo" }
}

# A chave e a pasta ja nascem fechadas, sem heranca.
function Open-Key {
    $acl = [Security.AccessControl.RegistrySecurity]::new()
    $acl.SetSecurityDescriptorSddlForm('O:BAG:BAD:P(A;CI;KA;;;SY)(A;CI;KA;;;BA)(A;CI;KR;;;BU)')
    $made = [Microsoft.Win32.Registry]::LocalMachine.CreateSubKey('Software\devstack', [Microsoft.Win32.RegistryKeyPermissionCheck]::ReadWriteSubTree, $acl)
    Assert-Owned 'HKLM\Software\devstack' $made.GetAccessControl() 'RegistryRights' 0x20019
    return $made
}

# A tarefa pode apagar uma copia do hosts entre a lista e a conferencia:
# arquivo que sumiu e pulado.
function Initialize-Folder {
    $acl = [Security.AccessControl.DirectorySecurity]::new()
    $acl.SetSecurityDescriptorSddlForm('O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)')
    [void][IO.Directory]::CreateDirectory($dir, $acl)
    Assert-NoLink $dir
    Assert-Owned $dir ([IO.Directory]::GetAccessControl($dir)) 'FileSystemRights' 0
    if ([IO.Directory]::GetDirectories($dir).Length -ne 0) { throw "ha pasta dentro de ${dir}: como administrador, apague e rode de novo" }
    foreach ($path in [IO.Directory]::GetFiles($dir)) {
        try {
            Assert-NoLink $path
            Assert-Owned $path ([IO.File]::GetAccessControl($path)) 'FileSystemRights' 0
        } catch { if ([IO.File]::Exists($path)) { throw } }
    }
}

# Le o valor uma vez; so devolve os bytes que conferem com a linha de comando.
function Read-Approved([string]$Name, [string]$Hash) {
    if ($Hash -cnotmatch '\A[0-9a-f]{64}\z') { throw "SHA-256 invalido para $Name" }
    $from = [Microsoft.Win32.Registry]::Users.OpenSubKey("$Sid\Software\devstack")
    if ($null -eq $from) { throw 'chave da pessoa ausente' }
    try { $bytes = $from.GetValue($Name) } finally { $from.Close() }
    if ($bytes -isnot [byte[]] -or $bytes.Length -gt 65536) { throw "valor $Name ausente, de outro tipo ou grande demais" }
    $sum = [Security.Cryptography.SHA256CryptoServiceProvider]::new().ComputeHash($bytes)
    if ([BitConverter]::ToString($sum).Replace('-', '').ToLowerInvariant() -cne $Hash) { throw "$Name nao confere com o SHA-256 pedido" }
    return , $bytes
}

function Set-Text([string]$Name, [string]$Text) { $key.SetValue($Name, $Text, [Microsoft.Win32.RegistryValueKind]::String) }

# O valor "ca" lista o que pusemos, e e gravado antes de por: queda no meio
# nao deixa CA sem dono. Sem $Cert, tira tudo o que esta nele, e so isso.
function Set-Ca($Cert) {
    $old = @(([string]$key.GetValue('ca')).Split("`n") -cmatch '\A[0-9A-F]{40}\z')
    $keep = ''
    if ($null -ne $Cert) { $keep = $Cert.Thumbprint }
    $store = [Security.Cryptography.X509Certificates.X509Store]::new('Root', 'LocalMachine')
    $store.Open('ReadWrite')
    try {
        if ($keep -cne '') {
            Set-Text 'ca' ([string]::Join("`n", @($keep) + $old))
            if ($store.Certificates.Find('FindByThumbprint', $keep, $false).Count -eq 0) { $store.Add($Cert) }
            $log.Add("CA $keep confiada")
        }
        foreach ($print in $old) {
            if ($print -ceq $keep) { continue }
            foreach ($c in $store.Certificates.Find('FindByThumbprint', $print, $false)) { $store.Remove($c) }
            $log.Add("CA $print retirada")
        }
    } finally { $store.Close() }
    if ($keep -ceq '') { $key.DeleteValue('ca', $false) } else { Set-Text 'ca' $keep }
}

# So "nao encontrada" quer dizer ausente; outro erro sobe. O texto do erro muda
# com a lingua do Windows, o identificador nao.
function Get-Task {
    try { return Get-ScheduledTask @task }
    catch { if ($_.FullyQualifiedErrorId -cnotlike 'CmdletizationQuery_NotFound*') { throw } }
}

function Wait-Task([bool]$Running) {
    for ($i = 0; $i -lt 60; $i++) {
        $now = Get-Task
        if (($null -ne $now -and $now.State -eq 'Running') -eq $Running) { return }
        if (-not $Running) { Stop-ScheduledTask @task }
        [Threading.Thread]::Sleep(500)
    }
    throw 'a tarefa devstack-sync nao mudou de estado em 30 s'
}

# ErrorAction vai em cada um: o modulo nao ve o $ErrorActionPreference daqui.
function Remove-Task {
    if ($null -eq (Get-Task)) { return }
    # Desligada antes, o gatilho de cada minuto nao a traz de volta.
    [void](Disable-ScheduledTask @task)
    Wait-Task $false
    Unregister-ScheduledTask @task -Confirm:$false
}

# Sem -Force: ele manteria a permissao de uma tarefa de mesmo nome que um
# usuario comum criasse antes. A velha sai; se outra aparecer, isto falha.
# O Agendador nao reinicia a tarefa que morreu. Quem a traz de volta e o gatilho
# de cada minuto, sem fim; com ela viva, o IgnoreNew faz dele nada.
function Install-Task {
    $line = "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$dir\sync.ps1`" -Sid $Sid"
    $action = New-ScheduledTaskAction -Execute $shell -Argument $line -WorkingDirectory $system @stop
    $boot = New-ScheduledTaskTrigger -AtStartup @stop
    $minute = New-ScheduledTaskTrigger -Once -At ([DateTime]::Now.AddMinutes(1)) -RepetitionInterval ([TimeSpan]::FromMinutes(1)) @stop
    $user = New-ScheduledTaskPrincipal -UserId 'S-1-5-18' -LogonType ServiceAccount -RunLevel Highest @stop
    $set = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew @stop
    Remove-Task
    [void](Register-ScheduledTask @task -Action $action -Trigger $boot, $minute -Principal $user -Settings $set)
    Start-ScheduledTask @task
    Wait-Task $true
    $log.Add('tarefa registrada')
}

# Le e confere tudo antes de mudar. A tarefa velha so para no fim.
function Install-All {
    $script = Read-Approved 'sync' $SyncHash
    $cert = $null
    if ($CaHash -cne '') { $cert = [Security.Cryptography.X509Certificates.X509Certificate2]::new([byte[]](Read-Approved 'ca' $CaHash)) }
    Write-New "$dir\sync.ps1" $script
    if ($null -ne $cert) { Set-Ca $cert }
    Install-Task
    Set-Text 'sync' $SyncHash
}

# Ficam o resultado, em HKLM, e o hosts.anterior, que a pessoa pode querer. A
# chave da pessoa e de quem a gravou.
function Remove-All {
    Remove-Task
    if ([IO.File]::Exists("$dir\sync.ps1")) {
        $said = & $shell -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$dir\sync.ps1" -Clean
        if ($LASTEXITCODE -ne 0) { throw "o bloco do arquivo hosts nao saiu: $said" }
    } else { $log.Add('sem sync.ps1: o arquivo hosts nao foi conferido') }
    Set-Ca $null
    $key.DeleteValue('sync', $false)
    $key.DeleteValue('status', $false)
    foreach ($path in [IO.Directory]::GetFiles($dir)) {
        if ([IO.Path]::GetFileName($path) -cne 'hosts.anterior') { [IO.File]::Delete($path) }
    }
    if ([IO.Directory]::GetFileSystemEntries($dir).Length -eq 0) { [IO.Directory]::Delete($dir) }
}

$system = [Environment]::SystemDirectory
$shell = "$system\WindowsPowerShell\v1.0\powershell.exe"
$dir = [Environment]::GetFolderPath('ProgramFiles') + '\devstack'
$stop = @{ ErrorAction = 'Stop' }
$task = @{ TaskName = 'devstack-sync'; TaskPath = '\'; ErrorAction = 'Stop' }
$log = [Collections.Generic.List[string]]::new()
$code = 1
$key = $null
try {
    $me = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
    if (-not $me.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'precisa de administrador' }
    if ($Id -cnotmatch '\A[a-z0-9-]{1,64}\z') { throw 'id invalido' }
    if ($Sid -cnotmatch '\AS-1-[0-9-]+\z') { throw 'SID invalido' }
    $key = Open-Key
    Initialize-Folder
    switch -CaseSensitive ($Mode) {
        'install' { Install-All }
        'untrust' { Set-Ca $null }
        'undo' { Remove-All }
        default { throw 'modo desconhecido' }
    }
    $code = 0
} catch { $log.Add('erro: ' + (Get-Reason $_)) }
$log.Add("EXIT=$code $Id")
try {
    if ($null -eq $key) { throw 'sem chave' }
    Set-Text 'setup' ([string]::Join("`n", $log))
} catch {
    # Sem chave confiavel nao ha onde gravar: a janela mostra o motivo por 20 s.
    foreach ($line in $log) { [Console]::Out.WriteLine($line) }
    [Threading.Thread]::Sleep(20000)
    $code = 1
}
exit $code
