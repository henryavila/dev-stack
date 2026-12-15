# Assinatura de aprovação pelo WSL

O operador aprova um PR empurrando um commit vazio assinado no topo da branch. O verificador da `main` roda `git verify-commit` nesse commit contra o `.github/allowed_signers`. A chave é FIDO2 (`ed25519-sk`), está num token USB que só o Windows enxerga e exige toque. No WSL, o git assina pelo `wsl-ssh-sign.sh`, que entrega o conteúdo ao `ssh-keygen.exe` do OpenSSH do Windows.

A versão do OpenSSH do Windows é fixada em `scripts/wsl-ssh-sign.versions`. O script recusa assinar (código 2) com outra versão ou sem ela, e diz qual esperava e qual achou.

**Nada do PR roda no host do operador.** O programa de assinatura, o `.versions` e o `allowed_signers` que o git usa ficam numa cópia instalada fora do clone, tirada da `main` conferida. Nunca aponte `gpg.ssh.program` nem `gpg.ssh.allowedSignersFile` para o clone: lá, trocar de branch troca o código que assina, que tem interop com o Windows e acesso ao token, e troca as chaves que o `verify-commit` aceita. O script recusa rodar (código 2) de dentro de um repositório git.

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

Gere também a chave de reserva, no segundo token (seção 6).

## 3. Primeiro `allowed_signers` na main

O instalador da seção 4 exige o `.github/allowed_signers` no ref e sai 2 sem ele. Antes de instalar, e antes de ligar o ruleset, o operador grava na `main` um commit dele com o arquivo, já com a chave principal e a de reserva (formato no fim deste doc), e o empurra.

Esse primeiro commit não tem como ser conferido pelo verificador de aprovação assinada: ainda não existe `allowed_signers` na `main` contra o qual verificá-lo. A confiança nele vem só de ser o operador quem o grava, antes de o ruleset existir. Daí em diante, mudar o arquivo é mudar caminho de governança e exige aprovação assinada por uma chave que já está nele.

## 4. Instalar o programa de assinatura no WSL

No clone da devstack, confira o que a `main` traz e instale a partir dela:

```bash
git fetch origin
git log -p origin/main -- scripts/wsl-ssh-sign.sh scripts/wsl-ssh-sign.versions scripts/wsl-ssh-sign-install.sh .github/allowed_signers
bash <(git show origin/main:scripts/wsl-ssh-sign-install.sh) --apply-git-config
git config --global user.signingkey /mnt/c/Users/<usuario-windows>/.ssh/id_ed25519_sk
```

O instalador roda da `main` (por `git show`, não da árvore de trabalho), lê os três arquivos do ref (`--ref`, padrão `origin/main`) pelo banco de objetos do git e os copia para `~/.local/share/devstack-dev/signing/` (`--dest` muda a pasta, que precisa ficar fora de qualquer repositório). A troca é atômica e a instalação anterior é apagada. Sem `--apply-git-config`, ele só imprime os `git config --global` de `gpg.format`, `gpg.ssh.program` e `gpg.ssh.allowedSignersFile`.

Reinstale só depois de conferir na `main` uma mudança num desses arquivos, como uma chave nova no `allowed_signers` ou outra versão do OpenSSH.

`commit.gpgsign true` assina todo commit e pede toque em cada um. Para assinar só a aprovação, deixe `commit.gpgsign false`. Com `user.signingkey` em forma `key::...`, o git passa `-U` e a chave precisa estar no `ssh-agent` do Windows; o caminho do arquivo (a privada ou o `.pub`) é o recomendado.

O script copia o conteúdo e a chave para uma pasta própria no `%TEMP%` do Windows e a apaga no fim, mesmo em falha. A verificação (`git verify-commit`, `git log --show-signature`) roda com o `ssh-keygen` do Linux, sem o Windows. A distro dos agentes não tem interop com o Windows: lá o script não assina.

## 5. Aprovar um PR

Aprove a partir de um clone com a `main` em checkout e a árvore limpa (`git status` sem nada). Revise e aprove sem fazer checkout da branch, para que nenhum hook nem arquivo do PR rode:

```bash
git fetch origin
git diff origin/main...origin/<branch-do-pr>
aprov=$(git commit-tree -S "origin/<branch-do-pr>^{tree}" -p origin/<branch-do-pr> -m "aprova: <titulo do PR>")
git verify-commit "$aprov"
git push origin "$aprov:refs/heads/<branch-do-pr>"
```

O commit de aprovação tem a mesma árvore do topo revisado. Se alguém empurrou na branch depois do `fetch`, o push é recusado: revise de novo. Qualquer commit empurrado depois da aprovação a invalida.

Com os hooks do gate instalados (`core.hooksPath=scripts/hooks`), o `git push` da aprovação roda o `pre-push` da árvore de trabalho. O fluxo é seguro porque a árvore está na `main` limpa: por isso nunca aprove de um clone com a branch do PR, ou qualquer outra, em checkout.

## 6. Chave de reserva

Gere uma segunda chave, do mesmo jeito, num segundo token. A pública dela entra no `.github/allowed_signers`. Guarde o token offline, longe do principal. Se o principal se perder, aprove com a reserva e troque a chave perdida no `allowed_signers`.

## `.github/allowed_signers`

É do operador. Só o operador o muda, num commit dele, e o verificador usa sempre a versão da `main`; a cópia local vem do instalador, também da `main`. Formato, uma chave por linha:

```text
<e-mail> namespaces="git" sk-ssh-ed25519@openssh.com AAAA...
```
