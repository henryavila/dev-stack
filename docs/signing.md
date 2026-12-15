# Assinatura de aprovação pelo WSL

O operador aprova um PR empurrando um commit vazio assinado no topo da branch. O verificador da `main` roda `git verify-commit` nesse commit contra o `.github/allowed_signers`. A chave é FIDO2 (`ed25519-sk`), está num token USB que só o Windows enxerga e exige toque. No WSL, o git assina pelo `scripts/wsl-ssh-sign.sh`, que entrega o conteúdo ao `ssh-keygen.exe` do OpenSSH do Windows.

A versão do OpenSSH do Windows é fixada em `scripts/wsl-ssh-sign.versions`. O script recusa assinar (código 2) com outra versão ou sem ela, e diz qual esperava e qual achou.

## 1. Instalar o OpenSSH fixado no Windows

Os valores de versão, arquivo, URL, SHA-256 e pasta estão em `scripts/wsl-ssh-sign.versions`. No PowerShell:

```powershell
$msi = "OpenSSH-Win64-v10.4.0.0.msi"   # openssh_file
Invoke-WebRequest "https://github.com/PowerShell/Win32-OpenSSH/releases/download/10.4.0.0p1-Preview/$msi" -OutFile $msi
(Get-FileHash $msi -Algorithm SHA256).Hash   # tem de ser igual a openssh_sha256
msiexec /i $msi
& "C:\Program Files\OpenSSH\ssh.exe" -V    # começa com openssh_banner
```

Se o hash não bate, apague o arquivo e não instale. O OpenSSH que vem com o Windows (`C:\Windows\System32\OpenSSH`) não é o fixado e o script não o usa.

## 2. Gerar a chave no token

Ainda no PowerShell, com o token espetado:

```powershell
& "C:\Program Files\OpenSSH\ssh-keygen.exe" -t ed25519-sk -O resident -O verify-required -C "<seu e-mail>" -f "$env:USERPROFILE\.ssh\id_ed25519_sk"
```

`resident` guarda a chave no token: noutra máquina, `ssh-keygen.exe -K` a recupera. `verify-required` pede o PIN do token além do toque. O arquivo `id_ed25519_sk` é só um identificador e não funciona sem o token.

## 3. Configurar o git no WSL

```bash
git config --global gpg.format ssh
git config --global user.signingkey /mnt/c/Users/<usuario-windows>/.ssh/id_ed25519_sk
git config --global gpg.ssh.program <clone da devstack>/scripts/wsl-ssh-sign.sh
git config --global gpg.ssh.allowedSignersFile <clone da devstack>/.github/allowed_signers
```

`commit.gpgsign true` assina todo commit e pede toque em cada um. Para assinar só a aprovação, deixe `commit.gpgsign false` e use `-S`. Com `user.signingkey` em forma `key::...`, o git passa `-U` e a chave precisa estar no `ssh-agent` do Windows; o caminho do arquivo é o recomendado.

O script copia o conteúdo e o identificador da chave para uma pasta própria no `%TEMP%` do Windows e a apaga no fim, mesmo em falha. A verificação (`git verify-commit`, `git log --show-signature`) roda com o `ssh-keygen` do Linux, sem o Windows. A distro dos agentes não tem interop com o Windows: lá o script não assina.

## 4. Aprovar um PR

Depois de revisar a branch do PR:

```bash
git switch <branch-do-pr> && git pull --ff-only
git commit -S --allow-empty -m "aprova: <titulo do PR>"
git verify-commit HEAD
git push
```

Qualquer commit empurrado depois da aprovação a invalida: aprove de novo no novo topo.

## 5. Chave de reserva

Gere uma segunda chave, do mesmo jeito, num segundo token. A pública dela entra no `.github/allowed_signers`. Guarde o token offline, longe do principal. Se o principal se perder, aprove com a reserva e troque a chave perdida no `allowed_signers`.

## `.github/allowed_signers`

É do operador. Só o operador o muda, num commit dele, e o verificador usa sempre a versão da `main`. Formato, uma chave por linha:

```text
<e-mail> namespaces="git" sk-ssh-ed25519@openssh.com AAAA...
```
