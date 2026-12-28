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
# Algum passo pediu algo ao Windows: ai o fim nunca diz "nada mudou".
$script:Requested = $false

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

# Passos, Windows Terminal e distro sao por conta. Elevar com a senha de outra
# conta instalaria tudo nela. Sem usuario no console (servico, CI, sessao
# remota), o UserName vem vazio e a instalacao segue.
function Assert-SessionAccount {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $console = [string](Get-CimInstance -ClassName Win32_ComputerSystem).UserName
    Write-Host ('Instalando na conta ' + $identity.Name)
    if ($console -eq '') {
        return
    }
    try {
        $account = New-Object Security.Principal.NTAccount($console)
        $same = $account.Translate([Security.Principal.SecurityIdentifier]).Value -eq $identity.User.Value
    } catch {
        $same = $console -eq $identity.Name
    }
    if ($same) {
        return
    }
    Write-Host ('Este PowerShell roda como ' + $identity.Name + ', mas a sessao do Windows e de ' + $console + '.')
    Write-Host 'Nada foi feito. Saidas:'
    Write-Host '  - entrar no Windows com uma conta que seja administradora e rodar de novo; ou'
    Write-Host '  - pedir a quem administra so a parte da maquina (wsl --install --no-distribution) e,'
    Write-Host ('    depois de reiniciar, rodar "wsl --install ' + $script:Distro + '" na sua conta, sem elevar.')
    exit 2
}

# Antes do Windows 11 (build 22000) o WSL tambem precisa do componente dele.
# Devolve Enabled, Disabled ou EnablePending: valores fixos, em qualquer lingua.
function Get-WslFeatureState {
    $names = @('VirtualMachinePlatform')
    $build = [int](Get-CimInstance -ClassName Win32_OperatingSystem).BuildNumber
    if ($build -lt 22000) {
        $names += 'Microsoft-Windows-Subsystem-Linux'
    }
    $result = 'Enabled'
    foreach ($name in $names) {
        $state = [string](Get-WindowsOptionalFeature -Online -FeatureName $name).State
        if ($state -eq 'EnablePending') {
            return 'EnablePending'
        }
        if ($state -ne 'Enabled') {
            $result = 'Disabled'
        }
    }
    return $result
}

# Sem chamar o wsl.exe, que sem o WSL pode esperar uma tecla: e nesta chave que
# o proprio WSL procura o pacote instalado (microsoft/WSL, GetMsiPackagePath em
# src/windows/common/wslutil.cpp; a chave nasce em msipackage/package.wix.in).
function Test-WslInstalled {
    $key = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Lxss\MSI'
    if (-not (Test-Path -Path $key)) {
        return $false
    }
    $folder = [string](Get-Item -Path $key).GetValue('InstallLocation')
    if ($folder -eq '') {
        return $false
    }
    return (Test-Path -Path (Join-Path -Path $folder -ChildPath 'wsl.exe'))
}

function Enable-Wsl {
    Write-Host '== WSL'
    $state = Get-WslFeatureState
    if ($state -eq 'EnablePending') {
        $script:Pending += 'terminar de ligar o WSL'
        return
    }
    if (($state -eq 'Enabled') -and (Test-WslInstalled)) {
        Write-Host 'WSL: ja esta ligado.'
        return
    }
    $script:Requested = $true
    $code = Invoke-Program 'wsl.exe' @('--install', '--no-distribution')
    if (($code -ne 0) -and ($code -ne 3010)) {
        throw ('wsl.exe --install --no-distribution saiu com o codigo ' + $code)
    }
    $script:Changes += 'WSL ligado'
    $state = Get-WslFeatureState
    if (($code -eq 3010) -or ($state -eq 'EnablePending')) {
        $script:Pending += 'terminar de ligar o WSL'
        return
    }
    if (($state -ne 'Enabled') -or (-not (Test-WslInstalled))) {
        throw 'o WSL nao ficou pronto; reinicie o Windows, rode "wsl --update" e rode de novo este script'
    }
}

function Test-WindowsTerminal {
    $package = Get-AppxPackage -Name 'Microsoft.WindowsTerminal'
    return ($null -ne $package)
}

# Numa conta nova o winget pode ainda nao estar registrado. O comando e o de
# learn.microsoft.com/windows/package-manager/winget/.
function Assert-Winget {
    if ($null -ne (Get-Command 'winget.exe' -ErrorAction SilentlyContinue)) {
        return
    }
    $script:Requested = $true
    try {
        Add-AppxPackage -RegisterByFamilyName -MainPackage 'Microsoft.DesktopAppInstaller_8wekyb3d8bbwe'
    } catch {
        Write-Host ('Registro do winget falhou: ' + $_.Exception.Message)
    }
    if ($null -eq (Get-Command 'winget.exe' -ErrorAction SilentlyContinue)) {
        throw 'winget ausente: instale o "Instalador de Aplicativo" pela Microsoft Store e rode de novo'
    }
    $script:Changes += 'winget registrado nesta conta'
}

# Codigos do winget: doc/windows/package-manager/winget/returnCodes.md.
function Install-WindowsTerminal {
    Write-Host '== Windows Terminal'
    if (Test-WindowsTerminal) {
        Write-Host 'Windows Terminal: ja esta instalado.'
        return
    }
    Assert-Winget
    $script:Requested = $true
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
# Devolve $null sem a distro; senao o State dela, ou -1 sem o valor.
function Get-DistroState {
    $root = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Lxss'
    if (-not (Test-Path -Path $root)) {
        return $null
    }
    foreach ($key in Get-ChildItem -Path $root) {
        if ([string]$key.GetValue('DistributionName') -eq $script:Distro) {
            return [int]$key.GetValue('State', -1)
        }
    }
    return $null
}

# So State 1 e distro instalada: LxssDistributionStateInstalled, em
# src/windows/service/inc/wslservice.idl de microsoft/WSL.
function Assert-DistroComplete([int]$State) {
    if ($State -eq 1) {
        return
    }
    Write-Host ('A distro ' + $script:Distro + ' esta registrada, mas nao esta pronta (State ' + $State + '). Nao foi tocada.')
    Write-Host 'Reinicie o Windows e rode de novo. Se continuar, guarde o que for preciso dela e remova com'
    Write-Host ('"wsl --unregister ' + $script:Distro + '". ATENCAO: isso apaga todos os dados dessa distro.')
    throw ('a distro ' + $script:Distro + ' esta pela metade')
}

# --no-launch: registra sem abrir a janela que pede usuario e senha.
function Install-Distro {
    Write-Host ('== Distro ' + $script:Distro)
    $state = Get-DistroState
    if ($null -ne $state) {
        Assert-DistroComplete $state
        Write-Host ($script:Distro + ': ja existe; nao foi tocada.')
        return
    }
    if ($script:Pending -contains 'terminar de ligar o WSL') {
        $script:Pending += ('instalar a distro ' + $script:Distro)
        return
    }
    $script:Requested = $true
    $code = Invoke-Program 'wsl.exe' @('--install', $script:Distro, '--no-launch')
    if ($code -eq 3010) {
        $script:Pending += ('instalar a distro ' + $script:Distro)
        return
    }
    if ($code -ne 0) {
        throw ('wsl.exe --install ' + $script:Distro + ' saiu com o codigo ' + $code)
    }
    # Com componente faltando, o wsl.exe liga o componente, nao instala a distro
    # e sai 0 (InstallPrerequisites, em src/windows/common/WslClient.cpp).
    $state = Get-DistroState
    if ($null -eq $state) {
        if ((Get-WslFeatureState) -eq 'EnablePending') {
            $script:Pending += ('instalar a distro ' + $script:Distro)
            return
        }
        throw ('a distro ' + $script:Distro + ' nao apareceu depois de instalada')
    }
    Assert-DistroComplete $state
    $script:Changes += ('distro ' + $script:Distro + ' instalada')
}

function Show-Changes {
    Write-Host ''
    if ($script:Changes.Count -eq 0) {
        if ($script:Requested) {
            Write-Host 'nenhuma mudanca confirmada'
            return
        }
        Write-Host 'nada mudou'
        return
    }
    Write-Host 'Mudou:'
    foreach ($item in $script:Changes) {
        Write-Host ('  - ' + $item)
    }
}

function Show-Pending {
    if ($script:Pending.Count -eq 0) {
        return
    }
    Write-Host 'Falta reiniciar o Windows para:'
    foreach ($item in $script:Pending) {
        Write-Host ('  - ' + $item)
    }
    Write-Host 'Depois de reiniciar, rode de novo este script como administrador.'
}

if (-not (Test-Administrator)) {
    Write-Host 'Abra o PowerShell como administrador e rode de novo. Nada foi feito.'
    exit 2
}

try {
    Assert-SessionAccount
    Enable-Wsl
    Install-WindowsTerminal
    Install-Distro
    Show-Changes
    if ($script:Pending.Count -eq 0) {
        Write-Host ('Pronto. Abra o ' + $script:Distro + ' no Windows Terminal; na primeira vez ele pede usuario e senha.')
        exit 0
    }
    Show-Pending
    if ($Reboot) {
        Write-Host 'Reiniciando (-Reboot).'
        Restart-Computer
    }
    exit 2
} catch {
    Show-Changes
    Write-Host ('Falhou: ' + $_.Exception.Message)
    Show-Pending
    exit 1
}
