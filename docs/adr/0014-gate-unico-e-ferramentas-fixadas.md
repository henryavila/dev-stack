# 0014. Gate único e ferramentas fixadas

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Qualidade e governança, Governança protegida (AP-9), Marcos M0 D01; decisões do operador: n.º 19)

## Contexto

No mesh, o hook local, a CI e o que o agente rodava à mão eram coisas diferentes. Um passo podia passar num lugar e falhar no outro, e o "verde" não dizia o que tinha sido conferido. Ferramenta sem versão fixada muda o resultado sozinha: um lint novo acusa o que ontem passava, ou deixa de acusar. E o caminho mais curto para um gate vermelho era afrouxá-lo (AP-9).

Este ADR registra, depois do fato, o gate que já está na `main`.

## Decisão

**Um comando só.** `bash scripts/gate.sh` é o gate inteiro. O `pre-commit` e o `pre-push` (`scripts/hooks/`) o chamam sem argumentos. A CI (`.github/workflows/ci.yml`, job `gate`, em `push` para a `main` e em `pull_request`) faz o checkout com o histórico inteiro (`fetch-depth: 0`, para o `adversarial-review` achar a base, ADR 0013) e roda `bash scripts/tools.sh`, `bash scripts/ci-userns.sh` e depois `bash scripts/gate.sh --ci`. O `scripts/install-hooks.sh` aponta o `core.hooksPath` do clone para `scripts/hooks`.

**Passos, nesta ordem.** Todos rodam, mesmo que um falhe:

| Passo | O que faz |
|---|---|
| módulos Go | o `go.mod` e o `go.sum` estão completos e sem sobra: baixa os módulos do `go.mod` e os dos testes das dependências numa cópia do `go.mod` em `mktemp -d` (`go mod download -modfile ... all`) e roda `go mod tidy -diff` com `GOPROXY=off`; diferença é achado (1), falha de rede, de proxy ou do banco de somas é 2. Vem antes dos verificadores, porque o `check-nongoals` roda o `go list` com `GOPROXY=off` ([ADR 0024](0024-analisador-proprio-do-gate.md), item 7). O código mora em `scripts/gate/gatelint.sh`, biblioteca que o `gate.sh` carrega por `source`; sem ela, o gate sai 2 sem verificar nada (ADR 0021) |
| `check-terms`, `check-limits`, `check-coverage`, `check-nongoals`, `check-shell-lints`, `ai-context-lint`, `adversarial-review` | os verificadores de `scripts/` (ADRs 0016, 0015, 0020, 0024 e, os dois últimos, 0013; o `check-shell-lints` traz os lints de shell do D01, abaixo) |
| `shellcheck` | com `--norc`, sobre todo `.sh` rastreado, todo `scripts/hooks/*` e todo arquivo que o `shell_shebang` de `scripts/shell/shebang.sh` reconhece como shell (a lista fechada do ADR 0015; o `check-limits` usa a mesma função). `.ps1`, `.psm1` e `.psd1` são PowerShell pela extensão e não vão ao shellcheck, qualquer que seja o shebang. Arquivo rastreado que não pode ser lido, ou cujo `env` tem opção desconhecida, deixa o passo em 2. Sem a biblioteca, o gate sai 2 sem verificar nada (ADR 0021) |
| testes fora da raiz de `scripts/` | todo `*_test.sh` rastreado numa subpasta de `scripts/`, que nunca rodaria, é achado, com a mensagem de que o teste mora na raiz (ADR 0021, D05-24) |
| testes de scripts | cada `scripts/*_test.sh` da raiz de `scripts/`, um passo por arquivo ("teste scripts/<nome>"), na ordem dos nomes. Os arquivos rodam ao mesmo tempo, no máximo o menor entre 6 e o `nproc` (`nproc` que falha dá 1); não há opção nem variável de ambiente que mude o teto. Cada teste tem grupo de processos, stdin vazio e `TMPDIR` próprios, e grava stdout, stderr e código numa pasta de `mktemp -d`; o passo espera o teste, repete a saída dele e devolve o código dele. `mktemp` que falha, código não gravado ou que não é número dá 2. No fim, no erro e em INT, TERM ou HUP, o gate encerra os testes que ainda rodam e o grupo de processos de cada um (TERM e, 3 s depois, KILL) e apaga a pasta. Sinal que quem chamou o gate deixou ignorado (`nohup`, ou `&` sem job control no caso do INT) continua ignorado: o bash não põe trap nele. Nenhum outro passo roda ao mesmo tempo que eles. O código mora em `scripts/gate/tests.sh`, biblioteca que o `gate.sh` carrega por `source`; sem ela, o gate sai 2 sem verificar nada (ADR 0021) |
| pacotes permitidos | a pasta de cada `.go` rastreado (fora de `testdata/`) e a de cada pacote do grafo do `go list -deps -test ./...` de cada GOOS que fica dentro do repositório (fora a biblioteca padrão e o cache de módulos) precisam ser exatamente uma linha de `scripts/gate-packages.txt`, sem glob nem prefixo; symlink rastreado sob `internal/` ou `cmd/` é achado; `go list` ou `realpath` que falha, `GOROOT` ou `GOMODCACHE` sobre arquivo rastreado e lista inválida dão 2 (árvore fechada, ADR 0002, D05-28). O código do passo mora em `scripts/gate/packages.sh`, biblioteca que o `gate.sh` carrega por `source`; sem ela, o gate sai 2 sem verificar nada (ADR 0021) |
| arquivos Go fora do build | `.go` rastreado (fora de `testdata/`) que não entra em `GoFiles`, `CgoFiles`, `TestGoFiles` nem `XTestGoFiles` do `go list` de nenhum GOOS é achado |
| `go vet` | para GOOS `linux`, `darwin` e `windows` |
| `go test ./...` | só no sistema nativo |
| `golangci-lint run` | com `.golangci.yml`, para GOOS `linux`, `darwin` e `windows` |
| `gatelint` (compilação) | `go build` do `gatelint` com o GOOS nativo numa pasta de `mktemp -d`, apagada no fim; falha é 2 ([ADR 0024](0024-analisador-proprio-do-gate.md), item 8) |
| `gatelint` | o analisador próprio do gate sobre `./...`, para GOOS `linux`, `darwin` e `windows`; 0 e 1 passam, o resto vira 2 (ADR 0024, itens 9 a 11) |

**Códigos de saída.** Cada passo sai 0 (passou), 1 (achou violação) ou outro código (incompleto). O gate sai 2 se algum passo saiu com código fora de 0 e 1, ou se faltou verificador, ferramenta, `go.mod` ou `.golangci.yml`; senão 1 se algum achou violação; senão 0. Fora da raiz de um repositório git, sai 2 sem verificar nada. O gate não escreve no repositório.

**Ambiente fixo.** O gate apaga `GOOS` e `GOARCH` do chamador e exporta `GOTOOLCHAIN=local`, `GOFLAGS=''`, `GOENV=off`, `GOWORK=off`, com `.tools/bin` na frente do `PATH`. Também apaga oito variáveis do git (`GIT_DIR`, `GIT_INDEX_FILE`, `GIT_WORK_TREE`, `GIT_COMMON_DIR`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_PREFIX`, `GIT_NAMESPACE`), que o git exporta dentro de um hook, para os testes de `scripts/` não agirem sobre o repositório. Outra `GIT_*` do ambiente passa.

**Ferramentas fixadas.** `scripts/tools.versions` é a única fonte, com versão, arquivo, URL e SHA-256 de cada uma, para `linux-amd64`:

| Ferramenta | Versão | Uso |
|---|---|---|
| Go | 1.27.5 | toolchain (o `go.mod` declara `go 1.27.5`) |
| golangci-lint | 2.16.0 | lint de Go |
| shellcheck | 0.12.0 | lint de shell |
| shfmt | 3.15.0 | parser de `.sh` do `check-limits` (não formata nada) |

O `scripts/tools.sh` baixa para `.tools/` (fora do git) e confere o SHA-256 de cada arquivo antes de extrair, inclusive o que já estava no cache. Hash diferente apaga o arquivo e sai 1. Host que não é Linux x86_64, arquivo de versões ausente e declaração incompleta ou inválida saem 2 antes de qualquer efeito (D05-20, abaixo). Variáveis do ambiente com os mesmos nomes das chaves são apagadas antes de ler o arquivo. As actions da CI são fixadas por SHA de commit.
- **Validar a declaração antes de qualquer efeito** (decidido pelo operador em 2026-12-15, D05-20): o `tools.sh` valida a declaração inteira (`TOOLS` e as quatro chaves de cada ferramenta) logo depois de ler o arquivo, antes de criar pasta ou baixar. **Implementado:** antes do primeiro `mkdir`, em duas etapas, e cada falha sai 2.
  - Antes do `source`, toda linha que não é comentário nem vazia (vazia é só espaço e tab: `\r`, `\f` e `\v` não são branco; a última linha conta mesmo sem quebra) tem de ser atribuição simples de `TOOLS` ou de `<nome>_version`, `_file`, `_url` ou `_sha256`, com o valor entre aspas duplas, sem `$`, crase, `\` nem aspas dentro: o `source` só atribui, e uma linha de comando não roda. Senão, "declaração inválida".
  - Depois do `source`: `TOOLS` não vazio ("declaração incompleta"); cada nome de ferramenta em `[A-Za-z][A-Za-z0-9_-]*`; as quatro chaves de cada uma presentes e não vazias ("declaração incompleta"); `_version` e `_file` como nome simples (`[A-Za-z0-9][A-Za-z0-9._+-]*`, sem `/` e sem começar por `.` ou `-`), porque viram caminho em `.tools/`; `_url` `https://` ou `file://` (a dos testes) terminada em `/`, sem espaço; `_sha256` com 64 caracteres hexadecimais minúsculos. Senão, "declaração inválida".

  Verificado em `scripts/tools-declaracao_test.sh`, sem rede e com um `curl` falso que só registra a chamada: em cada caso, com a primeira ferramenta válida e o defeito na última linha, o código é 2, o `curl` não é chamado e o `--dest` (nem o pai dele) não é criado. Os casos: "declaração incompleta no fim não baixa nem cria nada" (chave vazia, ausente, ferramenta sem chaves); "SHA, arquivo, versão, URL ou nome em formato errado no fim sai 2 sem efeito" (`nao-hex`, hash truncado, longo ou com maiúscula, `../../fora`, `a/b.tar.gz`, `.oculto`, versão com `/`, `http://`, URL sem `/` no fim ou com espaço, caminho sem esquema, nomes `x.y`, `-x` e `../x`); "linha que não é atribuição simples sai 2 antes do source" (espaço em volta do `=`, nome sozinho, `touch <arquivo>`, também sem quebra de linha no fim, `$(...)`, crase, `\`, sem aspas, aspas simples, `export`, `PATH=`, `;`, espaço antes do nome, linha só com `\r`, `\f` ou `\v`, `\r` antes de um comentário e `\r` depois da atribuição; o arquivo do `touch` não é criado). O controle aceita comentário recuado com espaço ou tab e linha só com espaço e tab. O controle "declaração válida, com comentários, chega ao download" prova que as fixtures só falham pelo defeito.

**Lint de Go.** `.golangci.yml` no formato v2: o conjunto `standard` mais `depguard`, `dupl` (limiar 150), `funlen` (ADR 0015) e `nolintlint` com `require-specific` e `require-explanation`. Todo `//nolint` nomeia o linter e diz o motivo; a exigência de ADR para cada um fica com o verificador de governança (ADR 0017). Só o cabeçalho canônico de gerado exclui um arquivo (`generated: strict`). Sem teto de achados (`max-issues-per-linter: 0`, `max-same-issues: 0`). As regras do `depguard` e a lista de pacotes permitidos seguem a tabela de dependência do ADR 0002; um pacote novo muda `scripts/gate-packages.txt` no mesmo commit do ADR que o cria.

**Lints do D01 que faltam** (decidido pelo operador em 2026-12-15, D05-27). O escopo pede no gate os lints de plataforma, caminho absoluto, segredo, AP-2, AP-5, AP-14, motor atrás de `tee` e assert de texto, e as regras portadas do mesh: sem `eval`, sem `grep -q` em pipe e sem caminho de outro repositório.
- Todos entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06.
- Plataforma e caminho absoluto ficam proibidos fora de `internal/platform/` ([ADR 0009](0009-contrato-de-plataforma.md)).
- O segredo é vigiado por um analisador próprio, não pelo `forbidigo` ([ADR 0004](0004-tipo-secret.md)).
- **Implementado** no cartão de lints do D06 ([ADR 0024](0024-analisador-proprio-do-gate.md)): os de Go são os lints do `gatelint` (L-AP2a, L-AP2b, L-PORT, L-CGO, L-AP5, L-SEC, L-PLAT, L-ABS, L-AP14, L-AP13 e L-TXT), nos passos "gatelint"; a pureza (D05-29) é regra do `depguard`; os de shell (L-EVAL, L-GREPQ, L-TXT e L-AP13 de shell) são do `scripts/check-shell-lints.sh`. O caminho de outro repositório fica de fora até ter definição ([ADR 0012](0012-estrategia-de-testes.md), D05-101). O `gatelint` sai 2 quando falta o tipo `Secret` com o método `Reveal` em `internal/domain` (falha fechada, ADR 0024, item 11).

**O que a CI pede do runner** (decidido pelo operador em 2026-12-15, D05-82, no [ADR 0019](0019-distro-dos-agentes.md)). Os testes de `scripts/` incluem a suíte do ambiente da distro dos agentes, que precisa de user namespace sem privilégio e de `binfmt_misc` por namespace. A imagem do runner traz `kernel.apparmor_restrict_unprivileged_userns=1`, que barra os dois, e o gate da CI dava 1 em quatro casos dessa suíte. Antes do gate, o passo `bash scripts/ci-userns.sh`:
- grava `kernel.apparmor_restrict_unprivileged_userns=0` com `sudo -n sysctl -w`, se a chave existe e não está em 0, e relê o valor; `sysctl` ausente, chave ausente, gravação recusada ou sem efeito só avisam;
- prova com as duas sondas do `userns_ok` de `scripts/agent-distro_testlib.sh` (`binfmt_misc` montado num namespace, com `unshare -rmn`, e `unshare --map-user=4242 --map-group=0 true`) mais o `unshare -rm` do caso do reexec da suíte (`unshare -rm true`);
- sai 1, dizendo qual sonda falhou e o erro dela, se alguma falhar; o job para antes do gate.

O passo não recebe segredo e não muda o `runs-on` nem o `permissions: contents: read`. O gate não libera nada sozinho: num host local com a mesma restrição, a suíte falha até o operador liberar.

**Imagem do runner fixada** (decidido pelo operador em 2026-12-15, D05-19). O git, o bash, o awk e o compilador C do gate vêm da imagem do runner, e também a restrição de user namespace que o `ci-userns.sh` libera (D05-82). O job `gate` do `ci.yml` fixa `runs-on: ubuntu-26.04`, a imagem em que o `ubuntu-latest` já roda e em que a CI ficou verde em 2026-12-15. Os dois jobs do `governance.yml`, que estavam em `ubuntu-24.04`, sobem para `ubuntu-26.04` junto, para os verificadores e o gate rodarem na mesma imagem. Trocar a imagem passa a ser um PR explícito, nos dois workflows ao mesmo tempo. **Implementado:** o job `gate` do `ci.yml` e os dois jobs do `governance.yml` estão em `runs-on: ubuntu-26.04`. O caso "ci.yml e governance.yml fixam a mesma imagem, sem -latest" do `scripts/gate_test.sh` lê os dois arquivos como texto, sem parser YAML, e recusa fechado o que foge da forma simples: toda linha fora de comentário que tem `runs-on` (sem aspas, entre aspas, com tag ou como chave complexa) tem de ser `runs-on: <imagem>`, com a imagem na mesma linha, sem aspas, lista, âncora nem expressão; chave entre aspas com escape (`\`) ou chave com tag (`!`) é achado, porque pode esconder um `runs-on`; o `governance.yml` tem dois `runs-on`; e a imagem é uma só, `ubuntu-*`, sem `-latest`. O caso "runs-on sem imagem na linha, -latest ou imagens diferentes são achado" prova a conferência em fixtures, com cada variante num segundo job do `ci.yml`, ao lado de um job `gate` válido, para a recusa vir da linha e não da contagem: lista em bloco na linha seguinte, só comentário, `[...]`, `${{ ... }}`, `*âncora`, aspas no valor, espaço antes do `:`, `"runs-on":`, `'runs-on':`, `!!str runs-on:`, `? runs-on`, `{runs-on: ...}`, `"runs\u002Don":`, `"run\x73-on":`, uma chave com tag, `-latest`, outra imagem e um job só são recusados; o controle, com comentário no fim da linha, `runs-on` comentado e um valor com aspas e `\` fora de chave, passa. A leitura como texto tem dois limites conhecidos: uma chave entre aspas duplas quebrada com `\` em várias linhas (`"runs-\` e `on": ...` na linha seguinte) escapa, porque nenhuma linha sozinha tem `runs-on` nem fecha as aspas antes do `:`; e um texto `runs-on` dentro de um bloco `run: |` é recusado como se fosse a chave, o que falha fechado (o autor reescreve o comando). Que a imagem existe e a CI fica verde nela, só a CI do GitHub prova, depois do push.

**`--ci`.** Pula só o `check-terms`, que na CI roda no job `terms-verifier` pelo `pull_request_target`, com o verificador da `main` e o segredo da lista (ADR 0016). O job `gate` roda código do PR e não recebe segredo. `--ci` só é aceito com `GITHUB_ACTIONS=true`; fora disso o gate sai 2. Os hooks nunca passam `--ci`. Flag desconhecida sai 2.

## Como é verificado

- `scripts/gate_test.sh`: códigos 0, 1 e 2, verificador ou ferramenta ausente, falha que não para os outros passos, `--ci` só na CI e só sem o `check-terms`, `ci.yml` sem o segredo, a mesma imagem fixada nos dois workflows, teste em subpasta de `scripts/` como achado (ADR 0021), shellcheck com `--norc`, hook sem extensão e shebang (as formas do ADR 0015, inclusive `env -Sbash`, `env VAR=1 bash`, BOM e shebang longo), arquivo ilegível (2) e biblioteca do shebang ausente (2).
- `scripts/gate-parallel_test.sh`: os testes de `scripts/` ao mesmo tempo, com testes falsos: dois que só terminam se o outro começou, o teto (com `nproc` falso e com as `OMP_*` no ambiente), `nproc` que falha, a vaga aberta que sobe o próximo, a ordem e a saída de cada passo, os códigos 1, 2 e 3, teste morto por sinal ou sem código, `mktemp` que falha, o stdin do gate que não chega aos testes, TERM, INT, HUP e saída por erro no meio sem processo nem pasta sobrando (também com teste que ignora o TERM), biblioteca ausente (2) e nenhum teste rastreado (0).
- `scripts/gate-packages_test.sh` e `scripts/gate-packages-grafo_test.sh`: pacotes permitidos (pacote exato, symlink, formato da lista e auxiliar ausente; grafo do `go list`; ADR 0002).
- `scripts/gate-go_test.sh`: `funlen`, `nolintlint`, `dupl`, `depguard`, gerado, `GOFLAGS`, `GOENV` e `go.work` do chamador ignorados, os três GOOS, `.go` fora do build, `go.mod` e `.golangci.yml` ausentes, `go list` que falha, sem teto de achados.
- `scripts/tools_test.sh` (hash errado, cache adulterado, plataforma, link quebrado), `scripts/tools-declaracao_test.sh` (declaração incompleta ou inválida, sem nenhum efeito; os dois carregam `scripts/tools_testlib.sh`) e `scripts/hooks_test.sh` (os hooks chamam o gate sem argumento e sem `GIT_DIR` nem `GIT_INDEX_FILE`).
- Os lints do D01 (D05-27): os testes do `gatelint` (fixtures em `t.TempDir()`, cada lint com o caso que viola, 1, o que cumpre, 0, e o que quebra, 2, e o `main` com os três códigos, o pacote `.test` fora, a deduplicação e a falha fechada sem `Secret`), o `scripts/check-shell-lints_test.sh` e o `scripts/depguard_test.sh`; desligar cada regra derruba o teste dela.
- `scripts/gate-gatelint_test.sh`: os passos "módulos Go" e "gatelint", sem rede (proxy de arquivo em `scripts/gate/testdata/modproxy`, `GOSUMDB=off` e `GOMODCACHE` próprio): `go.mod` e `go.sum` completos dão 0, `go.sum` sem a linha `h1` ou ausente e `require` sobrando dão 1, cache e proxy vazios dão 2, e em todos a árvore e o `TMPDIR` ficam como estavam; o `gatelint` recebe o GOOS de cada passo, 0 e 1 passam, outro código vira 2, e o que não compila dá 2 na compilação e nos três passos.
- `scripts/ci-userns_test.sh`: o `ci-userns.sh` com `sudo`, `sysctl` e `unshare` falsos no `PATH` (chave em 1, em 0 e ausente; `sysctl` ausente; gravação recusada ou sem efeito na releitura; cada sonda que falha; argumento) e com o `unshare` real.
- `scripts/ci-userns-step_test.sh`: lê o `ci.yml` como texto, sem parser YAML. Job é chave de dois espaços sob `jobs:`; passo é item `- ` sob o `steps:` do job. A coluna das chaves é a do primeiro caractere depois do `- ` (em `-   run: x`, a do `r`): contam a chave da linha do item e as das linhas seguintes nessa coluna, e linha mais funda (sob `with:`, por exemplo) não é do passo. Chave é texto que casa com `^[A-Za-z0-9_-]+:`; linha do passo que não casa (`"if"` entre aspas, a merge key `<<: *x`, linha entre o `- ` e a coluna das chaves) conta como chave desconhecida. O comando é um `run:` de uma linha. Confere que o passo do `ci-userns.sh` está no job `gate`, antes do `gate.sh --ci`, só com as chaves `run` e `name`, e recusa as mutações: passo removido, depois do gate, em outro job antes do `gate`; com `if:`, `continue-on-error:` ou `working-directory:`, também entre aspas; com `<<:`; `-   run:` com `if:` na coluna das chaves; e `run:` sob o `with:` de outra action. Passo em fluxo ou `run: |` não é lido, e o caso falha fechado.
- Que o `sysctl` grava de verdade no runner e que as sondas passam lá, só a CI prova.
- O verificador de governança (ADR 0017) recusa PR que tire um passo do `gate.sh` (pelo nome do `run_step`, D05-94), apague um hook ou um job, ou acrescente exclusão ao `.golangci.yml` sem ADR novo.

## Consequências

- O hook, a CI e o agente rodam o mesmo comando e veem o mesmo resultado, salvo o `check-terms`, que na CI muda de job.
- Trocar uma versão é mudar `scripts/tools.versions`, com o SHA-256 novo, num PR de governança.
- O gate só roda completo num host Linux x86_64: em outro, as ferramentas faltam e ele sai 2. O `check-coverage` também sai 2 num Linux sem compilador C quando um pacote medido usa cgo ou importa `net` (ADR 0015).
- O `go test` roda só no GOOS nativo. Os outros GOOS passam por `go vet` e `golangci-lint`, sem executar teste.
- O gate roda todos os passos sempre. Os testes de scripts rodam ao mesmo tempo, com teto: o tempo deles cresce com a soma dividida pelo teto e nunca fica abaixo do arquivo mais lento.
- Um teste de `scripts/` divide a máquina com os outros: nada de caminho fixo em `/tmp`, porta fixa ou escrita no repositório. O `TMPDIR` próprio também separa a trava do `golangci-lint` (`$TMPDIR/golangci-lint.lock`), que sai 3 quando outro processo a segura por 5 s.
- O que um teste esquece no `TMPDIR` some com a pasta do gate, sem aviso. O processo que um teste põe em outro grupo de processos não é encerrado pelo gate; é o teste que o fecha.
- A CI depende de `sudo` sem senha no runner, que os runners hospedados do GitHub dão. Num runner sem ele, ou com outra restrição de user namespace, o passo do `ci-userns.sh` falha antes do gate e diz o motivo.
- O cartão de lints é um cartão a mais no M0, mas o código Go do D06 nasce já sob os lints.
- O gate passa a depender de um módulo de fora (`golang.org/x/tools`): a primeira execução numa máquina precisa de rede para baixá-lo, e sem rede o passo "módulos Go" sai 2 ([ADR 0024](0024-analisador-proprio-do-gate.md)).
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
