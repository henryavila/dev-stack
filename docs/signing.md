# Assinatura de aprovação pelo WSL

O operador aprova um PR empurrando um commit vazio assinado no topo da branch. O verificador da `main` roda `git verify-commit` nesse commit contra o `.github/allowed_signers`. A chave é FIDO2 (`ed25519-sk`), está num token USB que só o Windows enxerga e exige toque. No WSL, o git assina pelo `wsl-ssh-sign.sh`, que entrega o conteúdo ao `ssh-keygen.exe` do OpenSSH do Windows.

A versão do OpenSSH do Windows é fixada em `scripts/wsl-ssh-sign.versions`, com o SHA-256 do `ssh-keygen.exe` que ela instala. O script recusa assinar (código 2) com outra versão ou sem ela, e diz qual esperava e qual achou. Antes de cada assinatura ele também calcula o SHA-256 do `ssh-keygen.exe` da pasta fixada e recusa (código 2) se o hash é outro, se não consegue calculá-lo ou se o `.versions` não o traz preenchido.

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

Depois de instalar o MSI conferido, tire o SHA-256 do `ssh-keygen.exe` instalado, ainda no PowerShell:

```powershell
(Get-FileHash "C:\Program Files\OpenSSH\ssh-keygen.exe" -Algorithm SHA256).Hash.ToLower()
```

Esse valor vai em `openssh_keygen_sha256` no `.versions`. O arquivo versionado traz um marcador no lugar do hash, e enquanto ele não é trocado pelo valor o script sai 2 sem assinar. O primeiro valor entra no commit do bootstrap (seção 3). Trocar a versão do OpenSSH troca também esse valor, no mesmo commit, que é caminho de governança e pede aprovação assinada; a ordem da troca está na seção 7.

## 2. Gerar a chave no token

Ainda no PowerShell, com o token espetado:

```powershell
& "C:\Program Files\OpenSSH\ssh-keygen.exe" -t ed25519-sk -O resident -O verify-required -C "<principal>" -f "$env:USERPROFILE\.ssh\id_ed25519_sk"
```

O `<principal>` é o mesmo identificador da linha da chave no `.github/allowed_signers` (fim deste doc): o repositório é público, então use um que possa ser público, como um nome neutro ou o e-mail `noreply` do GitHub, nunca um e-mail da organização.

`resident` guarda a chave no token: noutra máquina, `ssh-keygen.exe -K` a recupera. `verify-required` pede o PIN do token além do toque. O arquivo `id_ed25519_sk` é só um identificador e não funciona sem o token.

Gere também a chave de reserva, no segundo token (seção 6).

## 3. Primeiro `allowed_signers` na main

O instalador da seção 4 exige o `.github/allowed_signers` no ref e sai 2 sem ele, e o padrão é `refs/remotes/origin/main`. Antes de a `main` ter o arquivo, não há de onde instalar o programa de assinatura para assinar o commit que o grava. O primeiro commit sai deste bootstrap, feito uma vez, antes de ligar o ruleset.

**Antes de tudo**, confira que o `git verify-commit` aceita um principal diferente do e-mail do committer. Isso não foi provado (ADR 0018, D05-93). A conferência não precisa do token: usa uma chave descartável num repositório temporário, com o `ssh-keygen` do Linux. Troque `<principal>` pelo que vai no `allowed_signers`:

```bash
t=$(mktemp -d)
ssh-keygen -q -t ed25519 -N '' -f "$t/chave"
printf '%s namespaces="git" %s\n' '<principal>' "$(cut -d' ' -f1,2 "$t/chave.pub")" >"$t/allowed_signers"
git init -q "$t/r"
git -C "$t/r" -c core.hooksPath=/dev/null -c user.name=teste -c user.email=outro@example.invalid \
  -c gpg.format=ssh -c gpg.ssh.program=ssh-keygen -c user.signingkey="$t/chave" \
  commit -q --allow-empty -S -m teste
git -C "$t/r" -c gpg.ssh.program=ssh-keygen -c gpg.ssh.allowedSignersFile="$t/allowed_signers" verify-commit HEAD
rm -rf "$t"
```

O `verify-commit` tem de sair 0 e citar o `<principal>`. Se ele recusar, pare e leve o caso ao ADR 0018 antes de gravar o arquivo.

1. Num clone com a `main` atualizada em checkout e a árvore limpa, grave o arquivo com a chave principal e a de reserva (formato no fim deste doc), troque o marcador de `openssh_keygen_sha256` em `scripts/wsl-ssh-sign.versions` pelo hash da seção 1 e faça o commit, ainda sem assinar:

   ```bash
   git fetch origin
   git status            # nada a commitar, na main igual à origin/main
   git add .github/allowed_signers scripts/wsl-ssh-sign.versions
   git commit -m "chore(governance): allowed_signers do operador e hash do ssh-keygen.exe"
   ```

2. Confira o commit local, que é o que o instalador vai copiar: o pai tem de ser a `origin/main`, o commit só pode trazer o `allowed_signers` e a linha `openssh_keygen_sha256` do `.versions`, com o hash que você tirou, e os três arquivos instalados têm de ser os que você revisou.

   ```bash
   sha=$(git rev-parse HEAD)
   git log --oneline refs/remotes/origin/main.."$sha"     # um commit só
   git show --stat "$sha"                    # só .github/allowed_signers e scripts/wsl-ssh-sign.versions
   git show "$sha" -- scripts/wsl-ssh-sign.versions   # só a linha openssh_keygen_sha256
   git show "$sha":.github/allowed_signers
   git log -p "$sha" -- scripts/wsl-ssh-sign.sh scripts/wsl-ssh-sign.versions scripts/wsl-ssh-sign-install.sh
   ```

3. Instale a partir desse commit, pelo `--ref`, e aponte a chave:

   ```bash
   bash <(git show "$sha":scripts/wsl-ssh-sign-install.sh) --ref "$sha" --apply-git-config
   git config --global user.signingkey /mnt/c/Users/<usuario-windows>/.ssh/id_ed25519_sk
   ```

4. Assine o mesmo commit, confira a assinatura e empurre:

   ```bash
   git commit --amend --no-edit -S
   git verify-commit HEAD
   git push origin HEAD:main
   ```

   O `--amend` muda o SHA, mas não a árvore: o `allowed_signers` instalado é o mesmo do commit assinado.

5. Reinstale a partir da `origin/main` (seção 4), para o arquivo `SOURCE` da instalação apontar para o commit que está no remoto.

O `--ref` local instala o que está no clone: só a conferência do passo 2 garante que é o que você revisou. Esse primeiro commit também não tem como ser conferido pelo verificador de aprovação assinada: ainda não existe `allowed_signers` na `main` contra o qual verificá-lo. A confiança nele vem só de ser o operador quem o grava, antes de o ruleset existir. Daí em diante, mudar o arquivo é mudar caminho de governança e exige aprovação assinada por uma chave que já está nele.

## 4. Instalar o programa de assinatura no WSL

No clone da devstack, confira o que a `main` traz e instale a partir dela:

```bash
git fetch origin
git show-ref --verify refs/remotes/origin/main   # sai com erro se o ref remoto não existe: pare
git log -p refs/remotes/origin/main -- scripts/wsl-ssh-sign.sh scripts/wsl-ssh-sign.versions scripts/wsl-ssh-sign-install.sh .github/allowed_signers
bash <(git show refs/remotes/origin/main:scripts/wsl-ssh-sign-install.sh) --apply-git-config
git config --global user.signingkey /mnt/c/Users/<usuario-windows>/.ssh/id_ed25519_sk
```

O instalador roda da `main` (por `git show`, não da árvore de trabalho), lê os três arquivos do ref (`--ref`, padrão `refs/remotes/origin/main`) pelo banco de objetos do git e os copia para `~/.local/share/devstack-dev/signing/` (`--dest` muda a pasta, que precisa ficar fora de qualquer repositório). A troca é atômica e a instalação anterior é apagada. Sem `--apply-git-config`, ele só imprime os `git config --global` de `gpg.format`, `gpg.ssh.program` e `gpg.ssh.allowedSignersFile`.

**Use sempre o nome completo do ref.** Quem tem push no remoto pode empurrar uma tag chamada `origin/main` para um commit dele, e o `git fetch origin` a traz. O git resolve o nome curto `origin/main` pela tag antes de `refs/remotes/`, e o único sinal é um `warning: refname 'origin/main' is ambiguous`: o `git show origin/main:...` rodaria o instalador dele, junto da chave de assinatura. Por isso os comandos deste doc usam `refs/remotes/origin/...`, e o instalador aceita no `--ref` só um nome completo (`refs/...`) que existe exatamente assim, ou um SHA completo; um nome curto sai 2. Se algum comando do git mostrar `refname ... is ambiguous`, pare e confira as tags (`git show-ref --tags`). O `git show-ref --verify` antes dos outros comandos confere que o ref remoto existe exatamente com esse nome: sem ele, o git cairia numa tag `refs/tags/refs/remotes/origin/main`. Se ele falhar, pare e não rode o instalador.

Reinstale só depois de conferir na `main` uma mudança num desses arquivos, como uma chave nova no `allowed_signers` ou outra versão do OpenSSH. O hash do `ssh-keygen.exe` é conferido contra o `.versions` da cópia instalada: um valor novo na `main` só vale depois de reinstalar.

`commit.gpgsign true` assina todo commit e pede toque em cada um. Para assinar só a aprovação, deixe `commit.gpgsign false`. Com `user.signingkey` em forma `key::...`, o git passa `-U` e a chave precisa estar no `ssh-agent` do Windows; o caminho do arquivo (a privada ou o `.pub`) é o recomendado.

O script copia o conteúdo e a chave para uma pasta própria no `%TEMP%` do Windows e a apaga no fim, mesmo em falha. A verificação (`git verify-commit`, `git log --show-signature`) roda com o `ssh-keygen` do Linux, sem o Windows. A distro dos agentes não tem interop com o Windows: lá o script não assina.

## 5. Aprovar um PR

Aprove a partir de um clone com a `main` em checkout e a árvore limpa (`git status` sem nada). Revise e aprove sem fazer checkout da branch, para que nenhum hook nem arquivo do PR rode:

```bash
git fetch origin
git show-ref --verify refs/remotes/origin/main refs/remotes/origin/<branch-do-pr>   # erro: pare
git diff refs/remotes/origin/main...refs/remotes/origin/<branch-do-pr>
aprov=$(git commit-tree -S "refs/remotes/origin/<branch-do-pr>^{tree}" -p refs/remotes/origin/<branch-do-pr> -m "aprova: <titulo do PR>")
git verify-commit "$aprov"
git push origin "$aprov:refs/heads/<branch-do-pr>"
```

Os nomes completos evitam a tag ambígua da seção 4, e o `git show-ref --verify` confere que os dois refs remotos existem; se ele falhar, pare e não aprove. O commit de aprovação tem a mesma árvore do topo revisado. Se alguém empurrou na branch depois do `fetch`, o push é recusado: revise de novo. Qualquer commit empurrado depois da aprovação a invalida.

Com os hooks do gate instalados (`core.hooksPath=scripts/hooks`), o `git push` da aprovação roda o `pre-push` da árvore de trabalho. O fluxo é seguro porque a árvore está na `main` limpa: por isso nunca aprove de um clone com a branch do PR, ou qualquer outra, em checkout.

## 6. Chave de reserva

Gere uma segunda chave, do mesmo jeito, num segundo token. A pública dela entra no `.github/allowed_signers`. Guarde o token offline, longe do principal. Se o principal se perder, aprove com a reserva e troque a chave perdida no `allowed_signers`.

## 7. Trocar a versão do OpenSSH

O `.versions` novo só entra na `main` com uma aprovação assinada, e quem assina é o OpenSSH ainda instalado, conferido contra o `.versions` da cópia instalada. Instalar o MSI novo antes do merge troca o banner e o hash, e o script passa a recusar (código 2) justamente a assinatura da aprovação. Por isso o hash do `ssh-keygen.exe` novo sai do MSI extraído, sem instalar, e o MSI só é instalado depois do merge.

1. Baixe o MSI novo e confira o SHA-256 dele, como na seção 1.
2. Extraia o MSI numa pasta temporária, sem instalar, e tire o hash do `ssh-keygen.exe` extraído:

   ```powershell
   $msi = "<openssh_file novo>"
   $dir = Join-Path $env:TEMP "openssh-extraido"
   Start-Process msiexec -ArgumentList "/a `"$msi`" /qn TARGETDIR=`"$dir`"" -Wait
   Get-ChildItem $dir -Recurse -Filter ssh-keygen.exe | Get-FileHash -Algorithm SHA256 | ForEach-Object { $_.Hash.ToLower(); $_.Path }
   Get-ChildItem $dir -Recurse | Select-Object FullName   # o que o MSI instala, DLLs incluídas
   ```

   Tem de sair um `ssh-keygen.exe` só. A extração (`/a`) copia os arquivos do MSI sem instalar nada nem mexer em `Program Files`. Confira também a lista de arquivos: o hash cobre só o `ssh-keygen.exe`, não as DLLs da mesma pasta.
3. Abra o PR que muda no `.versions` todas as chaves da versão (`openssh_version`, `openssh_file`, `openssh_url`, `openssh_sha256`, `openssh_banner` e `openssh_keygen_sha256`).
4. Aprove o PR (seção 5) com o OpenSSH antigo ainda instalado e a cópia instalada ainda da `main` antiga: os dois batem, e a assinatura passa.
5. Depois do merge, instale o MSI novo (seção 1) e confira que o `Get-FileHash` do `ssh-keygen.exe` instalado é o mesmo da extração. Se não for, o script recusa assinar: volte ao passo 2.
6. Reinstale o programa de assinatura a partir da `origin/main` (seção 4) e assine um commit de teste, conferido com `git verify-commit`.

Entre os passos 5 e 6, a versão instalada é a nova e a cópia ainda espera a antiga: o script recusa assinar até a reinstalação. Apague a pasta extraída no fim.

## `.github/allowed_signers`

É do operador. Só o operador o muda, num commit dele, e o verificador usa sempre a versão da `main`; a cópia local vem do instalador, também da `main`. Formato, uma chave por linha:

```text
<principal> namespaces="git" sk-ssh-ed25519@openssh.com AAAA...
```

O `<principal>` é público, como todo o arquivo: um nome neutro ou o e-mail `noreply` do GitHub, nunca um e-mail da organização (ADR 0018, D05-93).
