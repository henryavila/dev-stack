# 0014. Gate único e ferramentas fixadas

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Qualidade e governança, Governança protegida (AP-9), Marcos M0 D01; decisões do operador: n.º 19)

## Contexto

No mesh, o hook local, a CI e o que o agente rodava à mão eram coisas diferentes. Um passo podia passar num lugar e falhar no outro, e o "verde" não dizia o que tinha sido conferido. Ferramenta sem versão fixada muda o resultado sozinha: um lint novo acusa o que ontem passava, ou deixa de acusar. E o caminho mais curto para um gate vermelho era afrouxá-lo (AP-9).

Este ADR registra, depois do fato, o gate que já está na `main`.

## Decisão

**Um comando só.** `bash scripts/gate.sh` é o gate inteiro. O `pre-commit` e o `pre-push` (`scripts/hooks/`) o chamam sem argumentos. A CI (`.github/workflows/ci.yml`, job `gate`, em `push` para a `main` e em `pull_request`) roda `bash scripts/tools.sh`, `bash scripts/ci-userns.sh` e depois `bash scripts/gate.sh --ci`. O `scripts/install-hooks.sh` aponta o `core.hooksPath` do clone para `scripts/hooks`.

**Passos, nesta ordem.** Todos rodam, mesmo que um falhe:

| Passo | O que faz |
|---|---|
| `check-terms`, `check-limits`, `check-coverage`, `check-nongoals` | os verificadores de `scripts/` (ADRs 0016, 0015 e 0020) |
| `shellcheck` | com `--norc`, sobre todo `.sh` rastreado, todo `scripts/hooks/*` e todo arquivo com shebang de `sh`, `bash`, `dash` ou `ksh` |
| testes fora da raiz de `scripts/` | todo `*_test.sh` rastreado numa subpasta de `scripts/`, que nunca rodaria, é achado, com a mensagem de que o teste mora na raiz (ADR 0021, D05-24) |
| testes de scripts | cada `scripts/*_test.sh` da raiz de `scripts/` |
| pacotes permitidos | a pasta de cada `.go` rastreado (fora de `testdata/`) e a de cada pacote do grafo do `go list -deps -test ./...` de cada GOOS que fica dentro do repositório (fora a biblioteca padrão e o cache de módulos) precisam ser exatamente uma linha de `scripts/gate-packages.txt`, sem glob nem prefixo; symlink rastreado sob `internal/` ou `cmd/` é achado; `go list` ou `realpath` que falha, `GOROOT` ou `GOMODCACHE` sobre arquivo rastreado e lista inválida dão 2 (árvore fechada, ADR 0002, D05-28). O código do passo mora em `scripts/gate/packages.sh`, biblioteca que o `gate.sh` carrega por `source`; sem ela, o gate sai 2 sem verificar nada (ADR 0021) |
| arquivos Go fora do build | `.go` rastreado (fora de `testdata/`) que não entra em `GoFiles`, `CgoFiles`, `TestGoFiles` nem `XTestGoFiles` do `go list` de nenhum GOOS é achado |
| `go vet` | para GOOS `linux`, `darwin` e `windows` |
| `go test ./...` | só no sistema nativo |
| `golangci-lint run` | com `.golangci.yml`, para GOOS `linux`, `darwin` e `windows` |

**Códigos de saída.** Cada passo sai 0 (passou), 1 (achou violação) ou outro código (incompleto). O gate sai 2 se algum passo saiu com código fora de 0 e 1, ou se faltou verificador, ferramenta, `go.mod` ou `.golangci.yml`; senão 1 se algum achou violação; senão 0. Fora da raiz de um repositório git, sai 2 sem verificar nada. O gate não escreve no repositório.

**Ambiente fixo.** O gate apaga `GOOS` e `GOARCH` do chamador e exporta `GOTOOLCHAIN=local`, `GOFLAGS=''`, `GOENV=off`, `GOWORK=off`, com `.tools/bin` na frente do `PATH`. Também apaga oito variáveis do git (`GIT_DIR`, `GIT_INDEX_FILE`, `GIT_WORK_TREE`, `GIT_COMMON_DIR`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_PREFIX`, `GIT_NAMESPACE`), que o git exporta dentro de um hook, para os testes de `scripts/` não agirem sobre o repositório. Outra `GIT_*` do ambiente passa.

**Ferramentas fixadas.** `scripts/tools.versions` é a única fonte, com versão, arquivo, URL e SHA-256 de cada uma, para `linux-amd64`:

| Ferramenta | Versão | Uso |
|---|---|---|
| Go | 1.27.5 | toolchain (o `go.mod` declara `go 1.27.5`) |
| golangci-lint | 2.16.0 | lint de Go |
| shellcheck | 0.12.0 | lint de shell |
| shfmt | 3.15.0 | parser de `.sh` do `check-limits` (não formata nada) |

O `scripts/tools.sh` baixa para `.tools/` (fora do git) e confere o SHA-256 de cada arquivo antes de extrair, inclusive o que já estava no cache. Hash diferente apaga o arquivo e sai 1. Host que não é Linux x86_64, arquivo de versões ausente e declaração incompleta saem 2 antes de qualquer efeito (D05-20, abaixo). Variáveis do ambiente com os mesmos nomes das chaves são apagadas antes de ler o arquivo. As actions da CI são fixadas por SHA de commit.
- **Validar a declaração antes de qualquer efeito** (decidido pelo operador em 2026-12-15, D05-20): o `tools.sh` valida a declaração inteira (`TOOLS` e as quatro chaves de cada ferramenta) logo depois de ler o arquivo, antes de criar pasta ou baixar. **Implementado:** depois do `source` do arquivo de versões e antes do primeiro `mkdir`, o `tools.sh` confere `TOOLS`, que cada nome de ferramenta dá um nome de variável válido e que `<ferramenta>_version`, `_file`, `_url` e `_sha256` de cada uma existem e não são vazias; a falha sai 2 com "declaração incompleta". Verificado no caso "declaração inválida no fim não baixa nem cria nada" do `scripts/tools_test.sh`: com a primeira ferramenta completa e a linha inválida no fim (chave vazia, chave ausente, ferramenta sem chaves, nome inválido), o `curl` falso não é chamado e o `--dest` (nem o pai dele) não é criado.

**Lint de Go.** `.golangci.yml` no formato v2: o conjunto `standard` mais `depguard`, `dupl` (limiar 150), `funlen` (ADR 0015) e `nolintlint` com `require-specific` e `require-explanation`. Todo `//nolint` nomeia o linter e diz o motivo; a exigência de ADR para cada um fica com o verificador de governança (ADR 0017). Só o cabeçalho canônico de gerado exclui um arquivo (`generated: strict`). Sem teto de achados (`max-issues-per-linter: 0`, `max-same-issues: 0`). As regras do `depguard` e a lista de pacotes permitidos seguem a tabela de dependência do ADR 0002; um pacote novo muda `scripts/gate-packages.txt` no mesmo commit do ADR que o cria.

**Lints do D01 que faltam** (decidido pelo operador em 2026-12-15, D05-27). O escopo pede no gate os lints de plataforma, caminho absoluto, segredo, AP-2, AP-5, AP-14, motor atrás de `tee` e assert de texto, e as regras portadas do mesh: sem `eval`, sem `grep -q` em pipe e sem caminho de outro repositório.
- Todos entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06.
- Plataforma e caminho absoluto ficam proibidos fora de `internal/platform/` ([ADR 0009](0009-contrato-de-plataforma.md)).
- O segredo é vigiado por um analisador próprio, não pelo `forbidigo` ([ADR 0004](0004-tipo-secret.md)).
- **Ainda não implementado:** nenhum deles está hoje no `.golangci.yml` nem em `scripts/`.

**O que a CI pede do runner** (decidido pelo operador em 2026-12-15, D05-82, no [ADR 0019](0019-distro-dos-agentes.md)). Os testes de `scripts/` incluem a suíte do ambiente da distro dos agentes, que precisa de user namespace sem privilégio e de `binfmt_misc` por namespace. A imagem do runner traz `kernel.apparmor_restrict_unprivileged_userns=1`, que barra os dois, e o gate da CI dava 1 em quatro casos dessa suíte. Antes do gate, o passo `bash scripts/ci-userns.sh`:
- grava `kernel.apparmor_restrict_unprivileged_userns=0` com `sudo -n sysctl -w`, se a chave existe e não está em 0, e relê o valor; `sysctl` ausente, chave ausente, gravação recusada ou sem efeito só avisam;
- prova com as duas sondas do `userns_ok` de `scripts/agent-distro_testlib.sh` (`binfmt_misc` montado num namespace, com `unshare -rmn`, e `unshare --map-user=4242 --map-group=0 true`) mais o `unshare -rm` do caso do reexec da suíte (`unshare -rm true`);
- sai 1, dizendo qual sonda falhou e o erro dela, se alguma falhar; o job para antes do gate.

O passo não recebe segredo e não muda o `runs-on` nem o `permissions: contents: read`. O gate não libera nada sozinho: num host local com a mesma restrição, a suíte falha até o operador liberar.

**Imagem do runner fixada** (decidido pelo operador em 2026-12-15, D05-19). O git, o bash, o awk e o compilador C do gate vêm da imagem do runner, e também a restrição de user namespace que o `ci-userns.sh` libera (D05-82). O job `gate` do `ci.yml` fixa `runs-on: ubuntu-26.04`, a imagem em que o `ubuntu-latest` já roda e em que a CI ficou verde em 2026-12-15. Os dois jobs do `governance.yml`, hoje em `ubuntu-24.04`, sobem para `ubuntu-26.04` junto, para os verificadores e o gate rodarem na mesma imagem. Trocar a imagem passa a ser um PR explícito, nos dois workflows ao mesmo tempo. **Implementado:** o job `gate` do `ci.yml` e os dois jobs do `governance.yml` estão em `runs-on: ubuntu-26.04`. O caso "ci.yml e governance.yml fixam a mesma imagem, sem -latest" do `scripts/gate_test.sh` lê os dois arquivos e recusa imagens diferentes entre eles ou um rótulo `-latest`. Que a imagem existe e a CI fica verde nela, só a CI do GitHub prova, depois do push.

**`--ci`.** Pula só o `check-terms`, que na CI roda no job `terms-verifier` pelo `pull_request_target`, com o verificador da `main` e o segredo da lista (ADR 0016). O job `gate` roda código do PR e não recebe segredo. `--ci` só é aceito com `GITHUB_ACTIONS=true`; fora disso o gate sai 2. Os hooks nunca passam `--ci`. Flag desconhecida sai 2.

## Como é verificado

- `scripts/gate_test.sh`: códigos 0, 1 e 2, verificador ou ferramenta ausente, falha que não para os outros passos, `--ci` só na CI e só sem o `check-terms`, `ci.yml` sem o segredo, a mesma imagem fixada nos dois workflows, teste em subpasta de `scripts/` como achado (ADR 0021), shellcheck com `--norc`, hook sem extensão e shebang.
- `scripts/gate-packages_test.sh` e `scripts/gate-packages-grafo_test.sh`: pacotes permitidos (pacote exato, symlink, formato da lista e auxiliar ausente; grafo do `go list`; ADR 0002).
- `scripts/gate-go_test.sh`: `funlen`, `nolintlint`, `dupl`, `depguard`, gerado, `GOFLAGS`, `GOENV` e `go.work` do chamador ignorados, os três GOOS, `.go` fora do build, `go.mod` e `.golangci.yml` ausentes, `go list` que falha, sem teto de achados.
- `scripts/tools_test.sh` (hash errado, cache adulterado, plataforma, declaração incompleta, declaração inválida no fim sem nenhum efeito, link quebrado) e `scripts/hooks_test.sh` (os hooks chamam o gate sem argumento e sem `GIT_DIR` nem `GIT_INDEX_FILE`).
- Os lints do D01 que faltam ainda não têm verificador; cada um chega com fixture negativa no cartão de lints com o D06 (D05-27).
- `scripts/ci-userns_test.sh`: o `ci-userns.sh` com `sudo`, `sysctl` e `unshare` falsos no `PATH` (chave em 1, em 0 e ausente; `sysctl` ausente; gravação recusada ou sem efeito na releitura; cada sonda que falha; argumento) e com o `unshare` real.
- `scripts/ci-userns-step_test.sh`: lê o `ci.yml` como texto, sem parser YAML. Job é chave de dois espaços sob `jobs:`; passo é item `- ` sob o `steps:` do job. A coluna das chaves é a do primeiro caractere depois do `- ` (em `-   run: x`, a do `r`): contam a chave da linha do item e as das linhas seguintes nessa coluna, e linha mais funda (sob `with:`, por exemplo) não é do passo. Chave é texto que casa com `^[A-Za-z0-9_-]+:`; linha do passo que não casa (`"if"` entre aspas, a merge key `<<: *x`, linha entre o `- ` e a coluna das chaves) conta como chave desconhecida. O comando é um `run:` de uma linha. Confere que o passo do `ci-userns.sh` está no job `gate`, antes do `gate.sh --ci`, só com as chaves `run` e `name`, e recusa as mutações: passo removido, depois do gate, em outro job antes do `gate`; com `if:`, `continue-on-error:` ou `working-directory:`, também entre aspas; com `<<:`; `-   run:` com `if:` na coluna das chaves; e `run:` sob o `with:` de outra action. Passo em fluxo ou `run: |` não é lido, e o caso falha fechado.
- Que o `sysctl` grava de verdade no runner e que as sondas passam lá, só a CI prova.
- O verificador de governança (ADR 0017) recusa PR que tire uma linha de comando do `gate.sh`, apague um hook ou um job, ou acrescente exclusão ao `.golangci.yml` sem ADR novo. Pela decisão D05-94, ainda não implementada, a conferência do `gate.sh` passa a ser por passo: recusa o passo cujo nome some.

## Consequências

- O hook, a CI e o agente rodam o mesmo comando e veem o mesmo resultado, salvo o `check-terms`, que na CI muda de job.
- Trocar uma versão é mudar `scripts/tools.versions`, com o SHA-256 novo, num PR de governança.
- O gate só roda completo num host Linux x86_64: em outro, as ferramentas faltam e ele sai 2. O `check-coverage` também sai 2 num Linux sem compilador C quando um pacote medido usa cgo ou importa `net` (ADR 0015).
- O `go test` roda só no GOOS nativo. Os outros GOOS passam por `go vet` e `golangci-lint`, sem executar teste.
- O gate roda todos os passos sempre: fica lento à medida que os testes de scripts crescem.
- A CI depende de `sudo` sem senha no runner, que os runners hospedados do GitHub dão. Num runner sem ele, ou com outra restrição de user namespace, o passo do `ci-userns.sh` falha antes do gate e diz o motivo.
- O cartão de lints é um cartão a mais no M0, mas o código Go do D06 nasce já sob os lints.
- Com a imagem fixada (D05-19), a CI só muda de resultado por commit; em troca, a imagem envelhece até alguém trocá-la num PR.

## Alternativas descartadas

- **Um script por contexto (hook, CI).** É o desvio do mesh: dois "verdes" que não conferem a mesma coisa.
- **Ferramentas do `PATH` do sistema.** A versão muda com a máquina e com o tempo; o resultado deixa de ser reproduzível.
- **Parar no primeiro passo vermelho.** Esconde os outros achados e obriga a rodar o gate várias vezes.
- **Cada lint do D01 chegar com o primeiro código que ele vigia** (D05-27): menos trabalho agora, mas o código nasceria fora da regra e o lint chegaria com dívida.
- **Descobrir a declaração incompleta só ao chegar à ferramenta** (D05-20): o erro sai 2 do mesmo jeito, mas depois de um download inútil e de pastas criadas à toa.
- **`check-terms` no job `gate` da CI.** O job roda código do PR; dar a ele o segredo da lista permitiria a um PR vazá-la.
- **Fixar `ubuntu-24.04` no `ci.yml`** (D05-19, a recomendação original): trocaria a imagem em que o gate já roda verde pela anterior, sem ganho.
- **Manter `ubuntu-latest`** (D05-19): a CI mudaria de resultado sem commit.
- **Fixar só o `ci.yml` e deixar o `governance.yml` na 24.04** (D05-19): o gate e os verificadores rodariam em imagens diferentes, com git e awk diferentes.

## Em aberto

Nenhum item. O único que havia (D05-19, imagem do runner) foi decidido pelo operador em 2026-12-15 e está na Decisão. O aceite deste ADR é do operador.
