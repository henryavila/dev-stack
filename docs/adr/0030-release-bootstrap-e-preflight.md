# 0030. Release, bootstrap, preflight, `devstack.lock` e trailer `Entrega`

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum
- **Origem:** escopo v2, D15, D16, "Fluxo" e A9; ADRs [0007](0007-toml-schema-precedencia-e-locks.md) e 0011. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Decisão

1. **Release** por tag `v<maior>.<menor>.<correção>`, criada só pelo operador. O `release.yml` (`contents: write`, só nesse job) roda o gate, compila `linux-amd64` e `linux-arm64` com `CGO_ENABLED=0 -trimpath` e publica `devstack-linux-amd64`, `devstack-linux-arm64`, `SHA256SUMS`, `bootstrap.sh`, `fetch.sh` e `install-wsl.ps1`. A versão vem do git: o Go grava a tag em `Main.Version`. O job confere que `version --json` do binário diz a tag, senão falha antes de publicar.
   - **Implementado (M1-43).** `scripts/release-build.sh <tag> <pasta>` monta a pasta que o `.github/workflows/release.yml` publica:
     - sai 2 antes de compilar: tag fora de `vN.N.N` (sem zero à esquerda, como no lock do item 3), que não existe, que não aponta para o HEAD ou cujo commit não está na `origin/main`; árvore com mudança ou arquivo não rastreado; pasta de saída que já existe, ou sem a pasta acima dela;
     - sai 1, sem criar a pasta: compilação que falha, `Main.Version` de um dos binários (lida com `go version -m`) ou `version --json` do amd64 diferente da tag, e `bootstrap.sh` sem exatamente uma linha vazia de cada uma das três do item 2. O arm64 não é executado. Com duas tags no mesmo commit, o Go grava a maior, e a menor sai 1; `v2.0.0` ou maior sai 1 enquanto o módulo não terminar em `/v2`;
     - tudo sai de um clone temporário no commit da tag: arquivo que o `.git/info/exclude` esconde do `git status` não entra. A pasta é montada ao lado da de saída e renomeada uma vez; falha no meio não a deixa pela metade;
     - o `SHA256SUMS` traz o hash dos outros cinco arquivos. Sem `windows/install-wsl.ps1` no repositório, a pasta sai sem ele, com aviso. Dois clones da mesma tag dão os mesmos bytes.
     - Jobs: `build` (`contents: read`: gate, `release-build.sh`, artefato, sem cache de outra execução), `publicar`, `release-prova` e `release-prova-arm64` (os dois `contents: read`). O `publicar` é o único com `contents: write`: sem checkout e sem código do repositório, confere a tag, que o `SHA256SUMS` cita um a um os arquivos que sobem, os hashes e o commit da tag no GitHub contra o compilado, e chama `gh release create --verify-tag`. Release que já existe é erro, e nada é sobrescrito.
     - O commit da tag é lido em `commits/refs/tags/<tag>`, que devolve o commit da tag leve e da anotada; `commits/tags/<tag>` só acha a leve e respondia 422 à anotada (M1-REL). Por isso a `v0.1.0` ficou sem release: a tag não é movida nem apagada.
     - **`latest`:** o `bootstrap.sh` das pessoas sai de `releases/latest`. O `publicar` passa sempre `--latest=true` ou `--latest=false`: verdadeiro só se a tag é maior, pela ordem das versões, que toda release publicada (rascunho e pré-release não contam). Lista que não dá para ler, ou release publicada com tag fora de `vN.N.N`, é erro antes de publicar. As execuções do workflow entram numa fila só (`concurrency` com `queue: max`), sem cancelar nenhuma em curso.
     - **Limite:** a conferência de que o commit está na `main` mora no próprio commit da tag, como o `release.yml`: quem consegue criar uma tag `v*` num commit seu consegue tirá-la de lá. A proteção de verdade é uma regra do GitHub que só deixe o operador criar tag `v*`. É configuração do operador e **ainda não existe**.
2. **`bootstrap.sh`** (só bash, curl e apt; ≤ 150 linhas): instala `git` e `gh` se faltam, baixa o binário da arquitetura, confere o SHA-256 e o põe em `~/.local/bin/devstack` por renomeação atômica.
   - No repositório, `version`, `sha256_amd64` e `sha256_arm64` ficam vazias, e sem elas o script sai 2. O job da release preenche as três linhas na cópia publicada.
   - `DEVSTACK_BINARY=<arquivo>` com `DEVSTACK_SHA256=<hash>` usa o binário local; um sem o outro sai 2. É o que o e2e de PR usa.
   - SHA diferente: sai 1, apaga o que baixou, não toca no binário instalado.
   - Todo o corpo fica dentro de `main() { … }; main "$@"`, e o arquivo inteiro depois do shebang, dentro de um grupo `{ … }` que fecha na última linha: um download cortado de `curl | bash`, em qualquer byte antes dessa chave, é erro de sintaxe e não executa nada, seja qual for o nome das funções.
   - URL fixa: `https://github.com/henryavila/dev-stack/releases/latest/download/bootstrap.sh`.
   - **Implementado (M1-40).** Fora das funções e do `main "$@"` só há atribuições: as três linhas acima e a `base_url` da release, na coluna 0 e com o valor entre aspas duplas. O que segue vale no código:
     - sai 2 antes de mexer na máquina: linha vazia ou fora do formato, sistema que não é Linux em x86_64 ou arm64, argumento, `HOME` que não é caminho absoluto, `DEVSTACK_BINARY` e `DEVSTACK_SHA256` incompletas (uma definida e vazia conta como dada, e nunca cai na release), arquivo local ilegível ou hash fora do formato;
     - `sudo apt-get` só para o que falta. Root roda o `apt-get` direto. Sem `sudo`, ou com `sudo` sem senha guardada e sem `/dev/tty`, sai 1 com o comando. Sem `curl` e com download pela frente, também. O comando mostrado a quem já é root vem sem `sudo`. Programa instalado é o que o `type -P` acha: função exportada não conta;
     - nenhum programa lê a entrada padrão, que no `curl | bash` é o próprio script;
     - o `curl` só aceita https, também no redirecionamento; `file://` só serve à cópia dos testes. O temporário `.devstack.*` fica em `~/.local/bin`, sem permissão de execução até o hash conferir, e é apagado em toda saída, inclusive em HUP, INT, PIPE e TERM (não em `SIGKILL`, que deixa o temporário e o binário antigo intacto);
     - o `curl` que não consegue gravar (código 23) dá mensagem de disco, com a pasta; as outras falhas dele, de internet;
     - `~/.local/bin` fora do `PATH`: o script diz o que fazer e não muda o `.bashrc`. As barras do fim do `HOME` são tiradas.
3. **`.devstack/devstack.lock`** é TOML:

   ```toml
   schema = 1

   [devstack]
   version = "v0.1.0"

   [devstack.sha256]
   linux-amd64 = "<64 hex>"
   linux-arm64 = "<64 hex>"
   ```

   A seção de runtimes entra com o `devstack update`, no M4. O `fetch.sh` a ignora, como a toda seção que não é `[devstack]` nem `[devstack.sha256]`, também `[[lista]]`. Para isso, o cabeçalho usa só nomes simples (letras, dígitos, `_`, `-` e ponto), sem aspas, espaço nem comentário, e o lock não tem texto em várias linhas: os dois saem 2. Linha que começa com `[` é lida como cabeçalho: nenhuma linha de valor começa assim, e a que não tem a forma de um sai 2. Até o M4 quem escreve o lock é a fixture.
   - **Implementado (M1-42).** O `config` lê o lock (entra em `config.Files()`) e ganha os dois únicos nomes novos: `type Lock struct{ Version string }` e o campo `Project.Lock`, zerado sem lock. Os hashes são conferidos na forma e não são guardados.
     - O `config` aceita e recusa o mesmo que o `fetch.sh` do item 4: as duas seções na forma acima, sem comentário, CR, BOM, espaço a mais ou chave repetida; outra seção é ignorada, para um binário velho diante de um lock novo dizer que a versão é outra, e não reclamar do formato. Prova: `TestLockDoisLeitores`, a mesma tabela pelos dois.
     - **Uma diferença:** acima de 64 KiB o `config` recusa, como no `devstack.toml` (ADR 0007), e o `fetch.sh` não tem teto. Lock que não é arquivo comum é item `unverified`; link é seguido, nos dois.
     - Lock fora da forma é `fail` em **qualquer** perfil, e também no `validate` e no `install`. A mensagem diz a linha e o que se esperava, sem citar o conteúdo. Prova: `TestLoadLockProblems` e `TestCheckLock`.
     - `check --profile prod` emite `devstack/version` antes dos recursos: `ok` se `Main.Version` é igual, caractere a caractere, à versão do lock; `fail` se é outra (pseudo-versão e `+dirty` são outra) ou se não há lock; `unverified` se o binário não traz versão (vazia ou `(devel)`). Com o binário fora de `project.devstack`, o item sai junto do da faixa. Nos outros perfis o lock não é exigido. Prova: `TestCheckLock` e `TestCheckLockComFaixa`.
4. **`preflight/fetch.sh --project <pasta> [--base-url <url>]`:** lê versão e hash do lock, imprime no stdout só o caminho do binário e sai 0.
   - Cache em `${XDG_CACHE_HOME:-$HOME/.cache}/devstack/<versão>/<plataforma>/devstack`. O hash é conferido **a cada uso**; cache adulterado é apagado e baixado de novo, e sem rede sai 1.
   - Baixa para um temporário na mesma pasta, confere e só então renomeia.
   - Lê o lock com `awk` que aceita só a forma acima; linha desconhecida nessas duas seções, versão ou hash fora do formato saem 2.
   - `--base-url` aceita `https://` e `file://`; o padrão é a release do GitHub.
   - **Implementado (M1-41).** O binário é pedido em `<base>/<versão>/devstack-<plataforma>`:
     - nas duas seções a forma é estrita e na ordem: comentário, CRLF, espaço diferente e repetição saem 2; linha vazia e falta da quebra de linha final passam;
     - sai 1 quando não há binário conferido: download que falha, SHA-256 diferente, `sha256sum` que falha (sem apagar nada), link simbólico ou pasta no lugar do binário no cache. Sai 2 por argumento, lock, plataforma, `HOME` ou ferramenta que falta;
     - o cache é criado só para o dono (0700);
     - o binário adulterado é trocado por renomeação; se o download falha, ele é movido, conferido de novo e só então apagado. Temporário de processo morto é apagado depois de uma hora.
5. **Depois de cada release**, o job `release-prova` roda o `bootstrap.sh` publicado num container limpo e confere a versão; depois repete com um hash trocado e exige código 1 e nenhum binário instalado.
   - **Implementado (M1-43).** `scripts/release-prova.sh <url base> <versão>` baixa `<url base>/<versão>/bootstrap.sh` e o roda pela entrada padrão, com `HOME` temporário. Na segunda execução, os dois hashes viram zeros, a recusa tem de citar o SHA-256 (o download que falha também sai 1) e nenhum arquivo pode sobrar no `HOME`. Sai 0, 1 (a release não passou) ou 2 (não deu para verificar). O container é a imagem do `e2e/linux/Containerfile`, por digest, só com `curl` e `ca-certificates` a mais. O `release-prova` roda em x86_64, e o `release-prova-arm64`, igual, no runner `ubuntu-26.04-arm`: é a única execução do binário arm64.
6. **`windows/install-wsl.ps1 [-Reboot]`:** exige administrador; liga o WSL (`wsl --install --no-distribution`), instala o Windows Terminal pelo `winget` se falta e o `Ubuntu-26.04`. Pode rodar de novo sem mudar nada. No runner, a prova é a segunda execução sair 0 sem mudança; a máquina zerada fica com a A7.
   - **Implementado (M1-44):** cada passo confere antes se já está feito; sem administrador ou com reboot pendente sai 2, falha sai 1; a distro é registrada com `--no-launch`; só reinicia com `-Reboot`. Recusa, com código 2, a conta elevada diferente da conta da sessão do Windows e, com código 1, a distro registrada com `State` diferente de 1 (instalação pela metade), sem tocar nela.
7. **Trailer `Entrega: <id>`** (D16) em todo commit que não é merge: `D12`, `D13` … ou `avulso`. O hook `commit-msg` confere na hora, e o passo `trailer` do job `gate` confere `base..head` do PR. Vale para commits feitos depois da data gravada no script.
   - **Implementado (M1-45).** `scripts/check-trailer.sh --message <arquivo>` e `--range <base>..<head>` leem com `git interpret-trailers --parse`, sem a configuração do usuário, do repositório nem de comando (no `--message`, só o caractere de comentário vem dela: a última definida entre `core.commentChar` e `core.commentString`, como no git). A linha `---` não encerra a mensagem. Com `core.commentChar=auto` o git escolhe o caractere pela mensagem e não o diz ao hook: se não for `#`, os comentários do editor escondem o trailer, e a recusa cita a causa. Sai 0, 1 (commit sem o trailer certo) ou 2 (uso, arquivo, intervalo ou clone raso). Nada da mensagem é impresso.
     - Ids: `D` com dois dígitos, `M` com dígito, hífen e dois dígitos (o cartão, como `M1-45`) ou `avulso`; um trailer `Entrega` só, com essa grafia.
     - **Data de início:** `trailer_since=2026-12-29T00:00:00Z`, comparada com a data do **committer**; a do próprio instante já vale. Mora só no `check-trailer.sh`, de onde o `sinais.sh` a lê. Não é a data do commit que criou a regra: havia branches paralelas com commits sem o trailer, ainda por integrar, que a CI recusaria.
     - O hook `scripts/hooks/commit-msg` chama o `--message`; com o arquivo `MERGE_HEAD` (`git rev-parse --git-path`, também numa worktree ligada), o merge passa; uma branch ou tag com esse nome não. Sem o script, o commit é recusado. Só vale numa árvore de trabalho cuja branch já traz o hook, e o `--amend` de um merge pede o trailer, porque já não há `MERGE_HEAD`.
     - O git não roda o `commit-msg` em `revert --no-edit`, `cherry-pick` nem `rebase` sem `reword`: nesses, só a CI recusa. O `rebase` renova a data do committer, e um commit anterior à data de início, rebaseado depois dela, passa a precisar do trailer.
     - O passo `trailer` do job `gate` confere `base..head` do PR, sem os merges. Não tem `if:`: com `GITHUB_EVENT_NAME` diferente de `pull_request`, o `--range` sai 0. Push direto na `main` e a mensagem de um squash feito no GitHub não são conferidos.
8. **Sinais** (D16): `scripts/sinais.sh` calcula os da tabela do escopo com `git log` e `gh api`, e `sinais.yml` roda toda segunda, com `issues: write`. Cada sinal tem no máximo uma issue aberta, com a etiqueta `sinal`. O que não dá para calcular é escrito como "não medido", nunca como verde.
   - **Implementado (M1-46).** `scripts/sinais.sh [--json] [--abrir] [--hoje AAAA-MM-DD]`, com os sinais em `scripts/sinais/`, escreve dez linhas `nome<TAB>valor<TAB>limite<TAB>estado` (`ok`, `alerta`, `não medido`); o `--help` diz o que cada uma conta. Sai 0 (tudo ok), 1 (algum alerta) ou 2 (algum sinal não medido, issue que não abriu ou uso errado; o 2 vence o 1). O `--json` é o schema 1 (ADR [0006](0006-saida-schema-1-e-codigos-de-saida.md)), com `ok`, `fail` e `unverified`.
     - Commits: os alcançáveis do `HEAD`, em UTC; o merge não conta, e sim os que ele traz. Clone raso é "não medido", e commit que o git não lê também.
     - Janelas: a de 30 dias é pela data do committer, com hoje. A de 7 dias (arquivo corrigido, commits num dia e crescimento) são os 7 dias completos antes de hoje, sem hoje, para a execução de segunda cobrir de segunda a domingo. O commit entra nela pela data em que chegou à `main` (a do primeiro commit first-parent que o trouxe); o dia cheio de commits num dia continua o do committer, com todos os commits dele.
     - O gerado fora do núcleo sai do `scripts/limits/measure.awk`, o mesmo do `check-limits.sh`.
     - `--abrir`: título `sinal: <nome>`, etiqueta `sinal`, o dono do repositório como responsável, e no corpo só o nome, o valor e o limite. Não cria se o mesmo autor já tem uma issue aberta com o título, com ou sem a etiqueta (PR não conta), se não sabe o autor ou se a lista falha; nunca fecha nem edita. O autor é `github-actions[bot]` na CI e, fora dela, o `login` de `gh api user`. O filtro é no cliente, pelo `user.login`. Que o `GITHUB_TOKEN` assina com esse login não foi conferido na documentação nem na API: se for outro, a issue se repete a cada semana. A saída e a issue não levam título de commit, nome de arquivo, e-mail nem texto da API.
     - Onde o escopo não dá número: a janela de 30 dias para commits só de docs, estrutura sem ADR e custo por entrega (que só conta os commits com data de committer a partir da data do item 7: sem nenhum, diz isso e é `ok`; com a maioria sem o trailer, "não medido"; como no item 7, commit com dois trailers `Entrega` conta como sem); e2e verde é o `e2e.yml` de um push na `main`; PR espera enquanto o head não tem o check `e2e-wsl` verde, contado da abertura do PR.
     - "Estrutura sem ADR" roda o `check-governance.sh` em cada entrada na `main` (first-parent) contra o pai dela. O sinal dos testes estáticos é o `testes-estaticos-shell`: os `scripts/*_test.sh` com `L-TXT` do `check-shell-lints.sh` sobre todos eles. **Os testes em Go não são medidos.**
     - O `.github/workflows/sinais.yml` roda toda segunda às 12h UTC e por `workflow_dispatch`; além de `issues: write`, só permissões de leitura. O job fica vermelho só com código 2; com alerta e a issue aberta, fica verde, e a issue é o aviso. Uma execução por vez (`concurrency`), para duas não abrirem a mesma issue. Saída do script que não passa pelo fim dele é 2.
     - Prova: `scripts/sinais_git_test.sh`, `scripts/sinais_checks_test.sh` e `scripts/sinais_api_test.sh`, com datas fixas e `gh` falso. Nenhuma issue foi aberta na API de verdade.

## Como entra

Primeiro commit da `m1/d15`, com a linha no índice, linhas nas regras `gate` e `config-state`, e a linha da raiz (`bootstrap.sh`, `preflight/`, `windows/`) na tabela "Onde fica cada coisa" do `CLAUDE.md`. Autoriza os `if:` dos workflows novos (R3).

## Como é verificado

`scripts/bootstrap_test.sh` (download, hash, corte em cada byte, renomeação, disco cheio, sinais, https e o teto de 150 linhas, que o `check-limits` não cobra), `scripts/bootstrap-apt_test.sh` (pacotes, com `sudo` e `apt-get` falsos) e `scripts/preflight-fetch_test.sh`, com `file://` e `curl` real: hash certo, trocado, cache válido sem rede, adulterado, troca de versão, processo morto no meio do download (A9); a forma do lock, a concorrência e as falhas ficam em `scripts/preflight-fetch-lock_test.sh`, `scripts/preflight-fetch-concurrency_test.sh` e `scripts/preflight-fetch-failures_test.sh`. O job `instalador-wsl` do `e2e.yml` roda o `install-wsl.ps1` duas vezes no Windows PowerShell 5.1: a segunda tem de sair 0 e dizer `nada mudou`. `scripts/check-trailer_test.sh` cobre o trailer com datas fixas e o hook real em repositórios temporários. `scripts/release-build_test.sh` compila de verdade num clone temporário com uma tag, e o `bootstrap.sh`, o `fetch.sh` e o `release-prova.sh` reais instalam o resultado por `file://`; `scripts/release-prova_test.sh` traz os defeitos que a prova acusa, entre eles o `bootstrap.sh` que não confere o hash; `scripts/release-workflow_test.sh` compara o job `publicar` inteiro, confere gatilho, permissões, dependências e ordem dos passos do `release.yml`, com as mutações que tem de acusar, e roda o passo que publica com um `gh` falso. O job `release-prova` na primeira release.

## Consequências

- O operador só cria a tag; o resto é do workflow.
- Um release quebrado fica publicado até o operador o apagar: o `release-prova` avisa, não desfaz.

## Alternativas descartadas

- **Versão por `-ldflags -X`:** variável de pacote mutável (ADR 0011, D05-102).
- **Só `SHA256SUMS`, sem hash fixado no script:** quem troca o binário troca o arquivo de hashes junto.
- **Lock em JSON:** o arquivo é lido e revisado por pessoas no projeto.

**Mudança posterior:** o [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) passa o limiar de núcleo do sinal `crescimento` para mais de 26.000 linhas.

## Em aberto

Nenhum item.
