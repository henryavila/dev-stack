#Requires -Version 5.1
# Prepara o Windows para a devstack (ADR 0030, item 6): liga o WSL, instala o
# Windows Terminal e a distro Ubuntu-26.04. Cada passo pergunta antes se ja
# esta feito, e rodar de novo nao muda nada. Distro que ja existe nunca e
# tocada. So reinicia com -Reboot.
# Codigos: 0 pronto; 1 falhou; 2 falta reiniciar ou nao e administrador.
# Somente ASCII: o Windows PowerShell 5.1 le como ANSI o arquivo sem BOM, e o
# ASCII le igual em qualquer codificacao.
[CmdletBinding()]
param(
    [switch]$Reboot
)

Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'
# Sem isto o wsl.exe escreve em UTF-16. Nenhuma decisao le o texto dele.
$env:WSL_UTF8 = '1'

$script:Distro = 'Ubuntu-26.04'
$script:Changes = @()
$script:Pending = @()

# Roda o programa, mostra a saida dele e devolve o codigo. O "Continue" vale so
# aqui: no 5.1, stderr redirecionado de programa vira erro que interrompe.
function Invoke-Program([string]$Program, [string[]]$Arguments) {
    $ErrorActionPreference = 'Continue'
    & $Program @Arguments | Out-Host
    return $LASTEXITCODE
}

function Test-Administrator {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

# Enabled, Disabled ou EnablePending: valores fixos, em qualquer lingua.
function Get-VirtualMachineState {
    $feature = Get-WindowsOptionalFeature -Online -FeatureName VirtualMachinePlatform
    return [string]$feature.State
}

# O wsl.exe que vem no Windows sem o WSL instalado sai diferente de 0 aqui.
function Test-WslInstalled {
    $code = Invoke-Program 'wsl.exe' @('--version')
    return ($code -eq 0)
}

function Enable-Wsl {
    Write-Host '== WSL'
    $state = Get-VirtualMachineState
    if ($state -eq 'EnablePending') {
        $script:Pending += 'terminar de ligar o WSL'
        return
    }
    if (($state -eq 'Enabled') -and (Test-WslInstalled)) {
        Write-Host 'WSL: ja esta ligado.'
        return
    }
    $code = Invoke-Program 'wsl.exe' @('--install', '--no-distribution')
    if (($code -ne 0) -and ($code -ne 3010)) {
        throw ('wsl.exe --install --no-distribution saiu com o codigo ' + $code)
    }
    $script:Changes += 'WSL ligado'
    $state = Get-VirtualMachineState
    if (($code -eq 3010) -or ($state -eq 'EnablePending')) {
        $script:Pending += 'terminar de ligar o WSL'
        return
    }
    if (($state -ne 'Enabled') -or (-not (Test-WslInstalled))) {
        throw 'o WSL nao respondeu depois de instalado; reinicie o Windows e rode de novo'
    }
}

function Test-WindowsTerminal {
    $package = Get-AppxPackage -Name 'Microsoft.WindowsTerminal'
    return ($null -ne $package)
}

# Codigos do winget: doc/windows/package-manager/winget/returnCodes.md.
function Install-WindowsTerminal {
    Write-Host '== Windows Terminal'
    if (Test-WindowsTerminal) {
        Write-Host 'Windows Terminal: ja esta instalado.'
        return
    }
    if ($null -eq (Get-Command 'winget.exe' -ErrorAction SilentlyContinue)) {
        throw 'winget ausente: instale o "Instalador de Aplicativo" pela Microsoft Store e rode de novo'
    }
    $code = Invoke-Program 'winget.exe' @(
        'install', '--id', 'Microsoft.WindowsTerminal', '--exact', '--source', 'winget',
        '--silent', '--disable-interactivity',
        '--accept-package-agreements', '--accept-source-agreements')
    # Ja instalado: sem atualizacao aplicavel, mesma versao ou outra versao.
    $present = @(-1978335189, -1978335135, -1978334963)
    # Instalado, falta reiniciar para terminar.
    $finish = @(3010, -1978334967, -1978334965)
    # Nao instalado: reiniciar antes.
    $before = -1978334966
    if ($present -contains $code) {
        Write-Host 'Windows Terminal: o winget diz que ja esta instalado.'
    } elseif ($code -eq 0) {
        $script:Changes += 'Windows Terminal instalado'
    } elseif ($finish -contains $code) {
        $script:Changes += 'Windows Terminal instalado'
        $script:Pending += 'terminar a instalacao do Windows Terminal'
    } elseif ($code -eq $before) {
        $script:Pending += 'instalar o Windows Terminal'
    } else {
        throw ('winget install saiu com o codigo ' + $code)
    }
}

# A lista das distros do usuario e a do registro. O "wsl --list" sai diferente
# de 0 quando nao ha nenhuma, e a falha dele nao se distingue da lista vazia.
function Test-Distro {
    $root = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Lxss'
    if (-not (Test-Path -Path $root)) {
        return $false
    }
    foreach ($key in Get-ChildItem -Path $root) {
        if ([string]$key.GetValue('DistributionName') -eq $script:Distro) {
            return $true
        }
    }
    return $false
}

# --no-launch: registra sem abrir a janela que pede usuario e senha.
function Install-Distro {
    Write-Host ('== Distro ' + $script:Distro)
    if (Test-Distro) {
        Write-Host ($script:Distro + ': ja existe; nao foi tocada.')
        return
    }
    if ($script:Pending -contains 'terminar de ligar o WSL') {
        $script:Pending += ('instalar a distro ' + $script:Distro)
        return
    }
    $code = Invoke-Program 'wsl.exe' @('--install', $script:Distro, '--no-launch')
    if ($code -eq 3010) {
        $script:Pending += ('terminar de instalar a distro ' + $script:Distro)
        return
    }
    if ($code -ne 0) {
        throw ('wsl.exe --install ' + $script:Distro + ' saiu com o codigo ' + $code)
    }
    if (-not (Test-Distro)) {
        throw ('a distro ' + $script:Distro + ' nao apareceu depois de instalada')
    }
    $script:Changes += ('distro ' + $script:Distro + ' instalada')
}

function Show-Changes {
    Write-Host ''
    if ($script:Changes.Count -eq 0) {
        Write-Host 'nada mudou'
        return
    }
    Write-Host 'Mudou:'
    foreach ($item in $script:Changes) {
        Write-Host ('  - ' + $item)
    }
}

if (-not (Test-Administrator)) {
    Write-Host 'Abra o PowerShell como administrador e rode de novo. Nada foi feito.'
    exit 2
}

try {
    Enable-Wsl
    Install-WindowsTerminal
    Install-Distro
    Show-Changes
    if ($script:Pending.Count -eq 0) {
        Write-Host ('Pronto. Abra o ' + $script:Distro + ' no Windows Terminal; na primeira vez ele pede usuario e senha.')
        exit 0
    }
    Write-Host 'Falta reiniciar o Windows para:'
    foreach ($item in $script:Pending) {
        Write-Host ('  - ' + $item)
    }
    Write-Host 'Depois de reiniciar, rode de novo este script como administrador.'
    if ($Reboot) {
        Write-Host 'Reiniciando (-Reboot).'
        Restart-Computer
    }
    exit 2
} catch {
    Show-Changes
    Write-Host ('Falhou: ' + $_.Exception.Message)
    exit 1
}
