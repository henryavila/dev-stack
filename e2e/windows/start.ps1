# Partida dos casos que mudam o Windows (ADR 0025, item 9), chamada pelo job
# e2e-wsl antes do run.sh --windows. Confere que o runner esta sem nada do
# devstack, libera as portas 80 e 443 e poe a politica de execucao do Windows de
# uso pessoal. So ASCII: o PowerShell 5.1 le arquivo sem BOM como ANSI.
#
# A trava e a mesma do hosted.sh e vem antes de tudo: fora do runner hospedado,
# sai 2 sem ler nem mudar nada.
# Codigo: 0 pronto; 1 havia algo do devstack; 2 trava, ou nao deu para conferir.
Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

if ($env:GITHUB_ACTIONS -cne 'true' -or $env:RUNNER_ENVIRONMENT -cne 'github-hosted' -or
    [Environment]::UserName -cne 'runneradmin' -or -not [IO.Directory]::Exists('C:\hostedtoolcache\windows')) {
    [Console]::Error.WriteLine('e2e/windows: este script muda o Windows e so roda no runner hospedado do GitHub; nada foi feito')
    exit 2
}

# O que o devstack deixaria nesta maquina, uma linha por achado.
function Get-Leftover {
    $hosts = [Environment]::SystemDirectory + '\drivers\etc\hosts'
    if ([IO.File]::ReadAllText($hosts).Contains('# devstack:')) { 'bloco no arquivo hosts' }
    foreach ($store in 'LocalMachine', 'CurrentUser') {
        foreach ($cert in Get-ChildItem "Cert:\$store\Root") {
            if ($cert.Subject -clike '*devstack*') { "CA em $store\Root: " + $cert.Thumbprint }
        }
    }
    foreach ($task in Get-ScheduledTask) {
        if ($task.TaskName -like '*devstack*') { 'tarefa ' + $task.TaskName }
    }
    foreach ($hive in 'HKLM', 'HKCU') {
        if (Test-Path "${hive}:\Software\devstack") { "chave ${hive}\Software\devstack" }
    }
    $folder = [Environment]::GetFolderPath('ProgramFiles') + '\devstack'
    if ([IO.Directory]::Exists($folder)) { "pasta $folder" }
}

# A imagem do runner pode trazer um servidor web de pe, que ficaria com a porta
# do site no lado do Windows.
function Stop-WebServer {
    foreach ($name in 'W3SVC', 'Apache', 'nginx') {
        $service = Get-Service -Name $name -ErrorAction SilentlyContinue
        if ($null -eq $service) { continue }
        [Console]::WriteLine("servico ${name}: " + $service.Status)
        if ($service.Status -ne 'Stopped') { Stop-Service -Name $name -Force }
    }
}

try {
    $found = @(Get-Leftover)
    foreach ($line in $found) { [Console]::WriteLine("sobra do devstack: $line") }
    if ($found.Length -ne 0) { exit 1 }
    [Console]::WriteLine('o Windows esta sem CA, bloco, tarefa, chave nem pasta do devstack')
    Stop-WebServer
    # Pelo registro: o Set-ExecutionPolicy da erro quando outro escopo vence.
    $policy = 'HKLM:\SOFTWARE\Microsoft\PowerShell\1\ShellIds\Microsoft.PowerShell'
    Set-ItemProperty -Path $policy -Name ExecutionPolicy -Value Restricted
    [Console]::WriteLine('politica de execucao do PowerShell 5.1: ' + (Get-ExecutionPolicy -Scope LocalMachine))
} catch {
    [Console]::Error.WriteLine('e2e/windows: ' + $_.FullyQualifiedErrorId + ': ' + $_.Exception.Message)
    exit 2
}
exit 0
