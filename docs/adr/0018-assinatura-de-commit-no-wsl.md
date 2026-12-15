# 0018. Assinatura de commit no WSL

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), M0 D03; decisões do operador: n.º 25)

## Contexto

A aprovação de um PR que muda caminho de governança é um commit vazio assinado pelo operador no topo da branch (ADR 0017). A assinatura só protege se a chave não puder ser usada por um agente. Por isso a chave é FIDO2 num token USB e exige toque físico. O operador trabalha no WSL, mas o token USB só é visto pelo Windows: o `ssh-keygen` do Linux não o alcança. É preciso uma ponte do git no WSL até o OpenSSH do Windows, sem deixar que o código de uma branch de PR vire essa ponte.

Este ADR registra o que está na `main`: `scripts/wsl-ssh-sign.sh`, `scripts/wsl-ssh-sign-install.sh`, `scripts/wsl-ssh-sign.versions` e `docs/signing.md`.

## Decisão

**Chave.** `ed25519-sk` gerada no token pelo `ssh-keygen.exe` do OpenSSH fixado, com `-O resident -O verify-required`: toque e PIN do token. O arquivo `id_ed25519_sk` do Windows é só um identificador e não assina sem o token. O `.github/allowed_signers` tem uma segunda chave, de reserva, num segundo token guardado offline; com o principal perdido, o operador aprova com a reserva e troca a chave perdida. Formato de cada linha: `<e-mail> namespaces="git" sk-ssh-ed25519@openssh.com AAAA...`.

**OpenSSH do Windows fixado** em `scripts/wsl-ssh-sign.versions`, só atribuições `nome="valor"`, lidas linha a linha e nunca por `source`. Os valores abaixo são os de 2026-12-15; a fonte é o arquivo:

| Chave | Valor |
|---|---|
| `openssh_version` | `10.4.0.0p1-Preview` (Win32-OpenSSH; desde a 9.8 toda release se chama Preview) |
| `openssh_file` | `OpenSSH-Win64-v10.4.0.0.msi` |
| `openssh_url` | a pasta da release no GitHub `PowerShell/Win32-OpenSSH` |
| `openssh_sha256` | `788d8643464a01eb63640a2fd746f9ed23d106b5a901a35f88dc8cd40e446ac9` |
| `openssh_banner` | `OpenSSH_for_Windows_10.4p1 Win32-OpenSSH-GitHub` |
| `openssh_dir` | `C:\Program Files\OpenSSH` |

O operador confere o SHA-256 do MSI antes de instalar (`docs/signing.md`). O script confere a versão pelo banner: o primeiro campo de `ssh.exe -V` da pasta fixada tem de ser igual a `openssh_banner`. O OpenSSH que vem com o Windows (`System32\OpenSSH`) não é usado.

**`wsl-ssh-sign.sh` é o `gpg.ssh.program`.**
- Só `-Y sign` vai ao Windows. Qualquer outra chamada (`verify`, `find-principals`, `check-novalidate`, `-l`) vai sem mudança ao `ssh-keygen` do Linux: o `git verify-commit` funciona no WSL sem o Windows. Na CI o script não entra: o verificador fixa `gpg.ssh.program=ssh-keygen` (ADR 0017).
- Para assinar: lê o `.versions`, confere a pasta e o banner, lê o `%TEMP%` do Windows por `cmd.exe`, cria nele uma pasta própria (`devstack-ssh-sign.XXXXXX`), copia a chave (e o par dela) e o conteúdo que o git entrega, converte os caminhos com `wslpath -w`, chama `ssh-keygen.exe -Y sign` e devolve o `.sig` ao lado do arquivo (sem os CR do Windows), ou no stdout quando o conteúdo veio do stdin. A pasta temporária é apagada no fim, com ou sem falha.
- Sai com o código do `ssh-keygen.exe`, ou 2 quando nada foi assinado por erro de uso, de ambiente ou de versão (diz qual esperava e qual achou).
- Com `user.signingkey` em forma `key::...`, o git passa `-U` e a chave precisa estar no `ssh-agent` do Windows; o caminho do arquivo é o recomendado.
- Recusa rodar (2) se a pasta dele, ou uma acima, tem `.git`: dentro do clone, trocar de branch trocaria o código que assina, que tem interop com o Windows e acesso ao token.

**Instalação fora do clone.** `wsl-ssh-sign-install.sh` lê `scripts/wsl-ssh-sign.sh`, `scripts/wsl-ssh-sign.versions` e `.github/allowed_signers` do banco de objetos do git num ref (`--ref`, padrão `origin/main`), nunca da árvore de trabalho, e os grava em `~/.local/share/devstack-dev/signing/` (`--dest`, caminho absoluto fora de qualquer repositório), com modos 0755 e 0644 e um arquivo `SOURCE` com o ref e o commit. O destino é um link trocado de uma vez; a instalação anterior é apagada. Com `--apply-git-config`, grava `gpg.format ssh`, `gpg.ssh.program` e `gpg.ssh.allowedSignersFile` em `--global`; sem ele, só imprime os comandos. Sai 2 sem algum dos três arquivos no ref.

**Fluxo de aprovação** (`docs/signing.md`): de um clone com a `main` limpa em checkout, sem fazer checkout da branch do PR, `git commit-tree -S "<branch>^{tree}" -p <branch>`, `git verify-commit` e `git push` do commit para a branch. A árvore é a do topo revisado, então o commit é vazio. Nenhum hook nem arquivo do PR roda.
- **`commit-tree -S`, não `commit -S --allow-empty`** (decidido pelo operador em 2026-12-15, D05-15). O escopo descrevia a aprovação como `git commit -S --allow-empty` no topo da branch. Vale o código e o doc: o `commit-tree` dá o mesmo commit vazio sem checkout da branch do PR, então nenhum hook nem arquivo do PR roda. O escopo (`.ai/plans/2026-12-14-devstack-escopo.md`) passou a citar o `commit-tree`.

## Como é verificado

- `scripts/wsl-ssh-sign_test.sh`: assinatura por arquivo (caminho com espaço) e por stdin, `-f <chave>.pub`, `-U`, recusa dentro de repositório git, código do `ssh-keygen.exe` repassado e `%TEMP%` limpo, `.sig` ausente, versão errada, OpenSSH ausente, `.versions` incompleto ou com código (não executa), `verify` e `find-principals` repassados, e `git commit -S` pelo script seguido de `git verify-commit` saindo 0.
- `scripts/wsl-ssh-sign-install_test.sh`: ref inexistente, instalação do ref e não da árvore, modos, troca do link, destino dentro de repositório ou pasta real, link adulterado, e aprovação de branch de PR (por checkout e por `commit-tree -S`) sem rodar script, hook nem chave do PR.
- Os falsos do Windows (`wslpath`, `cmd.exe`, `ssh.exe`, `ssh-keygen.exe`) ficam em `scripts/wsl-ssh-sign_testlib.sh`; o `PATH` dos casos não tem `/mnt`. O gate roda as duas suítes (ADR 0014).
- O aceite real do D03 (um commit assinado a partir do WSL passa no `verify-commit` do verificador e um não assinado é recusado) é assistido pelo operador, com o token.

## Consequências

- O agente, sem interop (ADR 0019), não chega ao `ssh-keygen.exe` nem ao token. O operador assina com toque, um commit por vez.
- O código que assina e a lista de chaves aceitas mudam só quando o operador reinstala a partir da `main` conferida.
- Trocar a versão do OpenSSH passa por mudar o `.versions` na `main` (caminho de governança), instalar o MSI novo e reinstalar. Se isso pede também ADR novo está em aberto.
- O conteúdo e o identificador da chave passam por uma pasta do `%TEMP%` do Windows durante a assinatura.

## Alternativas descartadas

- **Chave em arquivo no WSL:** qualquer processo do usuário a lê, e não há toque.
- **OpenSSH embutido no Windows:** versão decidida pelo Windows Update, sem fixação.
- **Programa de assinatura apontado para o clone:** trocar de branch trocaria o código que assina.
- **PGP ou X.509:** o verificador só aceita assinatura SSH (ADR 0017).
- **Aprovar com `git commit -S --allow-empty`** (D05-15): pede checkout da branch do PR, e os hooks e arquivos dela rodariam no host do operador.

## Em aberto

1. **Hash do OpenSSH instalado.** O `openssh_sha256` é do MSI e só é conferido à mão, antes da instalação. O script confere o banner do `ssh.exe`, não o binário do `ssh-keygen.exe`. (a) manter; (b) guardar no `.versions` o SHA-256 do `ssh-keygen.exe` instalado e conferi-lo a cada assinatura. **Recomendação:** (b): custa uma linha a mais no `.versions` e um hash por assinatura, e fecha um `ssh-keygen.exe` trocado na pasta com o mesmo banner. O risco de (a) é baixo, porque a pasta fica em `Program Files` e trocá-la pede administrador.
2. **Trocar a versão do OpenSSH pede ADR novo?** (a) não: a decisão deste ADR é usar o OpenSSH do Windows fixado e conferido pelo banner, e o número mora no `.versions`, que é caminho de governança e só muda com aprovação assinada; (b) sim: cada troca ganha um ADR que substitui este. **Recomendação:** (a). Custo: a tabela acima envelhece e vale só como registro da data. O risco é uma troca de versão sem revisão de desenho, o que a assinatura do operador mitiga.
3. **Bootstrap do primeiro commit assinado** (D05-92). O instalador sai 2 sem o `.github/allowed_signers` no ref, e o padrão é `origin/main`. Antes de a `main` ter o arquivo, o operador não tem como instalar o programa de assinatura para assinar o commit que o grava. O caminho que fecha é instalar com `--ref <sha local>` do commit que traz o arquivo, conferido antes, e depois assiná-lo com `git commit --amend -S`. O `docs/signing.md` (seção 3) não descreve isso. **Recomendação:** documentar o bootstrap no `docs/signing.md`, com a conferência do commit local antes do `--ref`. Custo: só texto. Risco: o `--ref` local instala o que está no clone, e só a conferência do operador garante que é o que ele revisou.
4. **O primeiro campo do `allowed_signers` é público** (D05-93). O repositório é público, e a linha de cada chave começa pelo principal; o formato acima diz `<e-mail>`. **Recomendação:** usar um principal que possa ser público (um nome neutro ou o e-mail `noreply` do GitHub), nunca um e-mail da organização, e trocar o `<e-mail>` do formato e do `-C` do `docs/signing.md` por esse principal. Custo: texto aqui e no `docs/signing.md`, e conferir que o `git verify-commit` aceita um principal diferente do e-mail do committer. Risco de não decidir: o endereço da primeira coluna fica público no histórico do repositório.
