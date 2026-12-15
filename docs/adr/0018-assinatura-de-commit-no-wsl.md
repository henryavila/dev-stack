# 0018. Assinatura de commit no WSL

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), M0 D03; decisões do operador: n.º 25)

## Contexto

A aprovação de um PR que muda caminho de governança é um commit vazio assinado pelo operador no topo da branch (ADR 0017). A assinatura só protege se a chave não puder ser usada por um agente. Por isso a chave é FIDO2 num token USB e exige toque físico. O operador trabalha no WSL, mas o token USB só é visto pelo Windows: o `ssh-keygen` do Linux não o alcança. É preciso uma ponte do git no WSL até o OpenSSH do Windows, sem deixar que o código de uma branch de PR vire essa ponte.

Este ADR registra o que está na `main`: `scripts/wsl-ssh-sign.sh`, `scripts/wsl-ssh-sign-install.sh`, `scripts/wsl-ssh-sign.versions` e `docs/signing.md`.

## Decisão

**Chave.** `ed25519-sk` gerada no token pelo `ssh-keygen.exe` do OpenSSH fixado, com `-O resident -O verify-required`: toque e PIN do token. O arquivo `id_ed25519_sk` do Windows é só um identificador e não assina sem o token. O `.github/allowed_signers` tem uma segunda chave, de reserva, num segundo token guardado offline; com o principal perdido, o operador aprova com a reserva e troca a chave perdida. Formato de cada linha: `<principal> namespaces="git" sk-ssh-ed25519@openssh.com AAAA...`.
- **O principal pode ser público** (decidido pelo operador em 2026-12-15, D05-93). O repositório é público, e o primeiro campo de cada linha do `allowed_signers` fica no histórico. O principal é um identificador que pode ser público (um nome neutro ou o e-mail `noreply` do GitHub), nunca um e-mail da organização; o mesmo vale para o `-C` da chave no `docs/signing.md`. **Não provado:** que o `git verify-commit` aceita um principal diferente do e-mail do committer. Antes de gravar o primeiro `allowed_signers`, o operador confere isso com um commit assinado; se não aceitar, o principal volta à decisão.

**OpenSSH do Windows fixado** em `scripts/wsl-ssh-sign.versions`, só atribuições `nome="valor"`, lidas linha a linha e nunca por `source`. Os valores abaixo são os de 2026-12-15; a fonte é o arquivo:

| Chave | Valor |
|---|---|
| `openssh_version` | `10.4.0.0p1-Preview` (Win32-OpenSSH; desde a 9.8 toda release se chama Preview) |
| `openssh_file` | `OpenSSH-Win64-v10.4.0.0.msi` |
| `openssh_url` | a pasta da release no GitHub `PowerShell/Win32-OpenSSH` |
| `openssh_sha256` | `788d8643464a01eb63640a2fd746f9ed23d106b5a901a35f88dc8cd40e446ac9` |
| `openssh_banner` | `OpenSSH_for_Windows_10.4p1 Win32-OpenSSH-GitHub` |
| `openssh_dir` | `C:\Program Files\OpenSSH` |
| `openssh_keygen_sha256` | marcador até o operador gravar o SHA-256 do `ssh-keygen.exe` instalado (D05-13) |

O operador confere o SHA-256 do MSI antes de instalar (`docs/signing.md`). O script confere a versão pelo banner: o primeiro campo de `ssh.exe -V` da pasta fixada tem de ser igual a `openssh_banner`. O OpenSSH que vem com o Windows (`System32\OpenSSH`) não é usado.
- **Hash do `ssh-keygen.exe` instalado** (decidido pelo operador em 2026-12-15, D05-13). O `.versions` guarda também o SHA-256 do `ssh-keygen.exe` da pasta fixada, e o script o confere a cada assinatura, antes de chamá-lo; com hash diferente, não assina e sai 2, como na versão errada. Fecha um `ssh-keygen.exe` trocado na pasta com o mesmo banner. Custa uma linha no `.versions` e um hash por assinatura. **Implementado:** a chave é `openssh_keygen_sha256`, obrigatória no `.versions`. Depois de conferir a pasta e o banner, o script calcula o SHA-256 do `ssh-keygen.exe` com o `/usr/bin/sha256sum`, por caminho absoluto para um falso no `PATH` não responder o hash fixado, e o compara ao fixado, sem diferença de maiúsculas. Nos três casos de recusa, sai 2 sem chamar o `ssh-keygen.exe`, e a mensagem diz:
  - com hash diferente, o esperado e o encontrado;
  - com valor que não é um SHA-256 (o marcador versionado, até o operador preencher), o valor lido e o `docs/signing.md`;
  - sem conseguir calculá-lo, o arquivo que não foi lido.

  A conferência usa o `.versions` da cópia instalada, que o instalador já copia do ref. O primeiro valor vem do binário instalado do MSI conferido, pelo `Get-FileHash` do `docs/signing.md` (seção 1), e entra no commit do bootstrap (seção 3). Numa troca de versão, o valor novo sai do MSI extraído com `msiexec /a`, sem instalar, e o MSI novo só é instalado depois do merge do `.versions`, que a versão antiga assina (`docs/signing.md`, seção 7). **Não provado:**
  - o hash do `ssh-keygen.exe` real, que é do operador;
  - o intervalo entre o hash e a chamada, em que um administrador do Windows ainda poderia trocar o arquivo;
  - as DLLs da pasta fixada: o hash cobre só o `ssh-keygen.exe`, e o operador confere o que o MSI instala (a lista de arquivos da extração, na seção 7 do `docs/signing.md`).
  - que o `ssh-keygen.exe` extraído pelo `msiexec /a` tem o mesmo hash do instalado; o operador confere depois de instalar (`docs/signing.md`, seção 7, passo 5).
- **Trocar a versão basta o `.versions`** (decidido pelo operador em 2026-12-15, D05-14). A decisão deste ADR é usar o OpenSSH do Windows fixado e conferido; o número mora no `.versions`, que é caminho de governança e só muda com aprovação assinada. Trocar a versão não pede ADR novo. A tabela acima vale como registro da data.

**`wsl-ssh-sign.sh` é o `gpg.ssh.program`.**
- Só `-Y sign` vai ao Windows. Qualquer outra chamada (`verify`, `find-principals`, `check-novalidate`, `-l`) vai sem mudança ao `ssh-keygen` do Linux: o `git verify-commit` funciona no WSL sem o Windows. Na CI o script não entra: o verificador fixa `gpg.ssh.program=ssh-keygen` (ADR 0017).
- Para assinar: lê o `.versions`, confere a pasta, o banner e o hash do `ssh-keygen.exe`, lê o `%TEMP%` do Windows por `cmd.exe`, cria nele uma pasta própria (`devstack-ssh-sign.XXXXXX`), copia a chave (e o par dela) e o conteúdo que o git entrega, converte os caminhos com `wslpath -w`, chama `ssh-keygen.exe -Y sign` e devolve o `.sig` ao lado do arquivo (sem os CR do Windows), ou no stdout quando o conteúdo veio do stdin. A pasta temporária é apagada no fim, com ou sem falha.
- Sai com o código do `ssh-keygen.exe`, ou 2 quando nada foi assinado por erro de uso, de ambiente ou de versão (diz qual esperava e qual achou).
- Com `user.signingkey` em forma `key::...`, o git passa `-U` e a chave precisa estar no `ssh-agent` do Windows; o caminho do arquivo é o recomendado.
- Recusa rodar (2) se a pasta dele, ou uma acima, tem `.git`: dentro do clone, trocar de branch trocaria o código que assina, que tem interop com o Windows e acesso ao token.

**Instalação fora do clone.** `wsl-ssh-sign-install.sh` lê `scripts/wsl-ssh-sign.sh`, `scripts/wsl-ssh-sign.versions` e `.github/allowed_signers` do banco de objetos do git num ref (`--ref`, padrão `refs/remotes/origin/main`), nunca da árvore de trabalho, e os grava em `~/.local/share/devstack-dev/signing/` (`--dest`, caminho absoluto fora de qualquer repositório), com modos 0755 e 0644 e um arquivo `SOURCE` com o ref e o commit. O destino é um link trocado de uma vez; a instalação anterior é apagada. Com `--apply-git-config`, grava `gpg.format ssh`, `gpg.ssh.program` e `gpg.ssh.allowedSignersFile` em `--global`; sem ele, só imprime os comandos. Sai 2 sem algum dos três arquivos no ref.
- **Ref só por nome completo ou SHA completo.** Quem tem push no remoto pode empurrar uma tag `origin/main` para um commit dele, e o `git fetch` do operador a traz; o git resolve o nome curto `origin/main` pela tag antes de `refs/remotes/`, só com um aviso de ambiguidade, e o instalador rodaria e instalaria o código dele junto da chave. Por isso o padrão é `refs/remotes/origin/main`, e o `--ref` aceita só um nome completo (`refs/...`), lido pelo `git show-ref --verify` exato, ou um SHA completo no tamanho do formato do repositório (`git rev-parse --show-object-format`: 40 hexadecimais em sha1, 64 em sha256, porque num repositório sha1 64 hexadecimais seriam lidos como nome de ref); um nome curto, um SHA de outro tamanho ou um nome completo que não existe exatamente assim (que o `rev-parse` resolveria por uma tag `refs/tags/refs/...`) saem 2. O `docs/signing.md` usa `refs/remotes/origin/...` em todo comando que lê do remoto, inclusive no `git show` que roda o instalador e na aprovação, e antes deles roda `git show-ref --verify` nesses refs, para parar se um não existe (o `git show` cairia na tag `refs/tags/refs/remotes/...`).
- **Bootstrap do primeiro commit assinado** (decidido pelo operador em 2026-12-15, D05-92). Antes de a `main` ter o `.github/allowed_signers`, o padrão `refs/remotes/origin/main` sai 2, e o operador não tem como instalar o programa para assinar o commit que grava o arquivo. O `docs/signing.md` (seção 3) descreve o caminho: o operador confere o commit local que traz o arquivo, instala com `--ref <sha local>`, assina esse commit com `git commit --amend -S`, confere com `git verify-commit` e depois reinstala da `origin/main`. O `--ref` local instala o que está no clone: só a conferência do operador garante que é o que ele revisou.

**Fluxo de aprovação** (`docs/signing.md`): de um clone com a `main` limpa em checkout, sem fazer checkout da branch do PR, `git commit-tree -S "<branch>^{tree}" -p <branch>`, `git verify-commit` e `git push` do commit para a branch. A árvore é a do topo revisado, então o commit é vazio. Nenhum hook nem arquivo do PR roda.
- **`commit-tree -S`, não `commit -S --allow-empty`** (decidido pelo operador em 2026-12-15, D05-15). O escopo descrevia a aprovação como `git commit -S --allow-empty` no topo da branch. Vale o código e o doc: o `commit-tree` dá o mesmo commit vazio sem checkout da branch do PR, então nenhum hook nem arquivo do PR roda. O escopo (`.ai/plans/2026-12-14-devstack-escopo.md`) passou a citar o `commit-tree`.

## Como é verificado

- `scripts/wsl-ssh-sign_test.sh`: assinatura por arquivo (caminho com espaço) e por stdin, `-f <chave>.pub`, `-U`, recusa dentro de repositório git, código do `ssh-keygen.exe` repassado e `%TEMP%` limpo, `.sig` ausente, versão errada, OpenSSH ausente, `.versions` incompleto ou com código (não executa), hash do `ssh-keygen.exe` certo (também em maiúsculas), errado, não preenchido (o `.versions` versionado), ausente do `.versions` ou impossível de calcular, `ssh-keygen.exe` ausente, `sha256sum` falso no `PATH` que não faz um `ssh-keygen.exe` trocado assinar, `verify` e `find-principals` repassados, e `git commit -S` pelo script seguido de `git verify-commit` saindo 0.
- `scripts/wsl-ssh-sign-install_test.sh`: ref inexistente, instalação do ref e não da árvore, tag `origin/main` trazida pelo fetch apontando para outro commit (o padrão instala a `main`; nome curto, SHA abreviado, tag de 64 hexadecimais num repositório sha1 e nome completo que só existe como tag saem 2; SHA completo instala), modos, troca do link, destino dentro de repositório ou pasta real, link adulterado, e aprovação de branch de PR (por checkout e por `commit-tree -S`) sem rodar script, hook nem chave do PR.
- Os falsos do Windows (`wslpath`, `cmd.exe`, `ssh.exe`, `ssh-keygen.exe`) ficam em `scripts/wsl-ssh-sign_testlib.sh`, que grava no `.versions` dos casos o hash do `ssh-keygen.exe` falso; o `PATH` dos casos não tem `/mnt`. O gate roda as duas suítes (ADR 0014).
- O aceite real do D03 (um commit assinado a partir do WSL passa no `verify-commit` do verificador e um não assinado é recusado) é assistido pelo operador, com o token, depois de gravar o hash do `ssh-keygen.exe` (D05-13) e reinstalar.

## Consequências

- O agente, sem interop (ADR 0019), não chega ao `ssh-keygen.exe` nem ao token. O operador assina com toque, um commit por vez.
- O código que assina e a lista de chaves aceitas mudam só quando o operador reinstala a partir da `main` conferida.
- Trocar a versão do OpenSSH passa por mudar o `.versions` na `main` (caminho de governança), instalar o MSI novo e reinstalar, sem ADR novo (D05-14). A troca não tem revisão de desenho; a assinatura do operador a mitiga.
- O primeiro commit assinado sai do bootstrap com `--ref` local (D05-92), e a confiança nele vem da conferência do operador, como a do primeiro `allowed_signers` (ADR 0017).
- O conteúdo e o identificador da chave passam por uma pasta do `%TEMP%` do Windows durante a assinatura.

## Alternativas descartadas

- **Chave em arquivo no WSL:** qualquer processo do usuário a lê, e não há toque.
- **OpenSSH embutido no Windows:** versão decidida pelo Windows Update, sem fixação.
- **Programa de assinatura apontado para o clone:** trocar de branch trocaria o código que assina.
- **PGP ou X.509:** o verificador só aceita assinatura SSH (ADR 0017).
- **Aprovar com `git commit -S --allow-empty`** (D05-15): pede checkout da branch do PR, e os hooks e arquivos dela rodariam no host do operador.
- **Conferir só o banner e o hash do MSI** (D05-13): um `ssh-keygen.exe` trocado na pasta, com o mesmo banner, assinaria; o risco é baixo, porque a pasta fica em `Program Files` e trocá-la pede administrador, mas o custo de fechar é uma linha.
- **ADR novo a cada troca de versão do OpenSSH** (D05-14): o desenho não muda com o número, e o `.versions` já pede aprovação assinada.
- **E-mail da organização como principal** (D05-93): o endereço ficaria público no histórico do repositório.
- **Deixar o bootstrap sem documentar** (D05-92): o operador não teria como assinar o commit que grava o primeiro `allowed_signers`.

## Em aberto

Nenhum item. Os quatro que havia (D05-13, 14, 92 e 93) foram decididos pelo operador em 2026-12-15 e estão na Decisão; o D05-13 está implementado e espera o operador gravar o hash do `ssh-keygen.exe`, e o D05-93 pede ao operador uma conferência antes do uso. O aceite deste ADR é do operador.
