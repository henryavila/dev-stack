# 0002. Dependências entre pacotes, núcleo e teto por pacote

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Arquitetura › Dependência entre pacotes, Regras de código; Qualidade › Governo do escopo; decisões do operador: n.º 6, 19)

## Contexto

O motor antigo cresceu como arquivos-deus (AP-3: `site/sync.sh` com 1.600 linhas), com 93 globais `M_*` e 145 `APP_*` (AP-2), estados de unidade comparados como texto solto (AP-5) e estrutura inventada dentro de cartões de funcionalidade (AP-8). Sem regra de importação, a UI, o IO e as regras se misturam e o plano deixa de ser testável sem máquina. A decisão 19 fixa um teto de 15 mil linhas para o núcleo, mas a revisão do escopo apontou que ninguém disse o que conta como núcleo, e ninguém dividiu o teto por pacote.

## Decisão

**Ferramenta.** As regras de importação são conferidas pelo `depguard`, dentro do `golangci-lint` fixado em `scripts/tools.versions`, com a configuração em `.golangci.yml`. O `go-arch-lint` não é usado. O `depguard` compara o caminho absoluto do arquivo e não se ancora na raiz do módulo; por isso o passo "pacotes permitidos" do `scripts/gate.sh` complementa o lint. Ele recusa todo pacote com pasta no repositório que não é exatamente uma linha de `scripts/gate-packages.txt`, achado pela pasta dos `.go` rastreados e pelo grafo do `go list` (ver "Árvore fechada", abaixo).

**Tabela de importação** (código que não é teste). "`host`" é só a raiz `internal/host`; "`provider`" é só a raiz `internal/provider`.

| Pacote | Pode importar do módulo |
|---|---|
| `domain` | nada |
| `config`, `resolve`, `plan` | `domain` |
| `seal` ([ADR 0031](0031-cofre.md)) | `domain`; importado só por `provider/vault` |
| `vaultgit` ([ADR 0044](0044-pacote-vaultgit.md)) | `domain`, `host`; importado só por `provider/vault` |
| `vaultdisk` ([ADR 0046](0046-pacote-vaultdisk.md)) | `host`; importado só por `provider/vault` |
| `host` (e subpacotes que não sejam `real`) | `domain` |
| `host/real` | `domain`, `host`; importado só por `cmd/devstack` |
| `state` | `domain`, `host` |
| `provider` (raiz) | `domain` |
| `provider/*`, `platform/*` | `domain`, `host`, `provider`. Nunca outro `provider/*` ou `platform/*`, nem subpacote do próprio (`provider/tool` não importa `provider/tool/x`). O `provider/vault` importa também `seal`, `vaultgit` e `vaultdisk` |
| `app` | `domain`, `config`, `resolve`, `plan`, `state`, `host`, `provider` |
| `ui/*` | `app`, `domain` |
| `testkit` | `domain`, `host`, `provider` e os próprios subpacotes; importado só por `_test.go` |
| `cmd/devstack` | tudo, menos `seal`, `vaultgit` e `vaultdisk` |

- **Testes:** o `_test.go` de um pacote pode importar o que o pacote importa, o próprio pacote, os subpacotes dele e o `testkit`. Exceções: o `_test.go` da raiz `provider` não importa `provider/*`; o de `host` não importa `host/real`; os de `provider/*` e `platform/*` importam também qualquer `provider/*` e `platform/*`.
- `catalog/` e `packs/` são dados, sem Go; só `config` os lê.
- Pacote de topo novo só entra com ADR e com `scripts/gate-packages.txt` mudado no mesmo commit.
- **`app` importa `domain`** (decidido pelo operador em 2026-12-15, D05-31): os casos de uso usam os tipos que orquestram. O `.golangci.yml` já permitia; a linha de `app` acima e a tabela do escopo (`.ai/plans/2026-12-14-devstack-escopo.md`) passaram a citar `domain`. Só texto.

**Árvore fechada** (decidido pelo operador em 2026-12-15, D05-28):
- cada linha de `scripts/gate-packages.txt` vira um pacote exato, sem o casamento `$e/*` que aceita qualquer subpasta;
- a lista nomeia os dez providers ([ADR 0001](0001-modelo-de-recursos-e-providers.md)), os três adaptadores (`platform/linux`, `platform/wsl`, `platform/macos`) e `ui/cli`;
- subpacote novo, como pacote de topo novo, pede ADR e uma linha na lista no mesmo commit.

**Implementado** no cartão "gate-packages exato":
- O passo "pacotes permitidos" do `scripts/gate.sh` (código em `scripts/gate/packages.sh`, ADR 0021) junta os pacotes de duas fontes e recusa (código 1) cada um cuja pasta, relativa à raiz, não é igual, caractere a caractere, a uma linha da lista. Não há glob nem prefixo: `internal/provider/phpfpm`, `internal/provider/tool/sub`, `internal/domain/sub` e `cmd/devstack/sub` são achados.
  - **Pasta dos `.go` rastreados**, fora de `testdata/`.
  - **Grafo real:** `go list -mod=readonly -deps -test ./...` em cada GOOS do gate (`linux`, `darwin`, `windows`), no ambiente Go fixo do gate. Conta todo pacote cuja pasta (`Dir`) fica dentro da raiz do repositório, venha de onde vier: do módulo principal, de um módulo aninhado ligado por `replace` local (o `go list` dá `Module.Main=false` para ele) ou de um caminho criado por symlink. Pega o pacote que só existe porque alguém o importa, como um pacote ou módulo sob `testdata/` importado pelo `cmd/devstack` ou por um `_test.go`.
  - Ficam fora a biblioteca padrão (`.Standard`), o cache de módulos (`go env GOMODCACHE`) e toda pasta de fora do repositório (`replace` para fora). O `GOROOT` e o `GOMODCACHE` podem ficar dentro da raiz (o `.tools/` do repositório guarda o `GOROOT`), mas só se, resolvidos, não cobrem arquivo rastreado (`git ls-files` vazio na pasta); cobrindo, esconderiam pacotes do repositório e o passo sai 2.
  - A pasta que sai da raiz pelo caminho que o `go` dá, ou que tem componente `.` ou `..`, é resolvida com `realpath` (sem `-m`, que o do BSD não tem): um caminho de fora que é symlink para dentro do repositório conta pela pasta resolvida. Pasta com ponto no nome (`testdata/.x/`) fica dentro da raiz e conta sem passar pelo `realpath`. O `go` já limpa `..` do `replace`.
  - `realpath` que falha ou não imprime nada (na pasta de um pacote, do `GOROOT` ou do `GOMODCACHE`), pacote sem `Dir` e `go list` que falha: o passo sai 2. O pacote nunca sai da conta calado.
  - **Limite conhecido** (nota T1 da revisão do cartão): um `GOMODCACHE` vindo do ambiente, numa pasta não rastreada dentro da raiz, com um symlink para um `testdata/` rastreado e um `go.sum` forjado, tira o pacote da conta no hook local. A pasta do cache não cobre arquivo rastreado, então o `tracked_under` a aceita, e o `go list` dá ao pacote uma pasta dentro do cache, que o passo pula sem resolver o symlink. Na CI, o mesmo caso faz o `go list` falhar, e o passo sai 2. Fica registrado como limite: o caso pede montar o cache à mão no host local, e na CI o passo não sai 0.
- **Symlink:** todo symlink rastreado sob `internal/` ou `cmd/` é achado, importado ou não (o `./...` do `go` não segue symlink).
- A lista tem os pacotes do núcleo do ADR 0001, os dez providers um a um, os três adaptadores, `ui/cli`, o `seal` ([ADR 0031](0031-cofre.md)), o `vaultgit` ([ADR 0044](0044-pacote-vaultgit.md)) e o `vaultdisk` ([ADR 0046](0046-pacote-vaultdisk.md)). As raízes `internal/platform` e `internal/ui` não são pacotes.
- Pasta `testdata/` que ninguém importa não é pacote, como no `go`; importada, é pacote do grafo e é achado. Pasta sem `.go` não é pacote, e linha da lista sem `.go` ainda (os providers de hoje) não é achado.
- `cmd/` segue a mesma regra: só `cmd/devstack`. `e2e/` não está na lista; o harness Go do e2e (D05-74, ADR 0012) entra com o ADR dele e uma linha por pacote.
- Formato da lista: comentário (`#` depois de brancos opcionais) e linha só de brancos são ignorados. Qualquer outra linha tem que casar `^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`, conferida com `LC_ALL=C` (em outro locale, `[A-Za-z]` casaria letra acentuada). A última linha vale mesmo sem `\n`. Linha com espaço ou tab (inclusive no fim ou no começo), CR, `./`, `..`, glob, acento, barra no começo, no fim ou dobrada, ou comentário no fim da linha não é normalizada: é erro, e a linha repetida também. Byte NUL no arquivo é erro. Com erro na lista o passo sai 2 sem conferir os pacotes e imprime só o número de cada linha ruim.

**Núcleo.** É o Go de `internal/`, sem `_test.go`, sem `internal/testkit/` e sem código gerado. Gerado é o `.go` cuja primeira linha que não é vazia nem `//go:build` casa com `^// Code generated .* DO NOT EDIT\.$`. `cmd/` fica fora. Conta-se a linha do arquivo, com comentários e brancos.
- **Teto total:** 15.000 linhas (decisão 19). Mudar o número exige ADR.
- **Teto por pacote** (decidido pelo operador em 2026-12-15, D05-30): a tabela abaixo, 14.200 linhas distribuídas e 800 de reserva, conferida pelo `scripts/check-limits.sh`. Os números não têm base medida: a tabela é revista por ADR no fim do M1, com os números medidos, e cada ajuste antes disso também pede ADR. **Implementado (D06):** os números estão em `scripts/limits/ceilings.tsv`, lida pelo `check-limits.sh`, com a linha `gatelint` de 1.500 do [ADR 0024](0024-analisador-proprio-do-gate.md) (item 5), fora do núcleo. Conta-se como no teto total (`.go` sem `_test.go` e sem gerado), por pasta exata, como a árvore fechada: `provider` (raiz) e `provider/php` são pacotes diferentes, e o subpacote e o `testdata/` não somam no pai. A linha com `/*` soma os subpacotes diretos, e `provider/*` confere também cada um contra 700. Como no Go, `testdata/` e pasta que começa por `_` ou `.` não são subpacote: não somam no total nem têm o teto de cada. O achado diz o pacote, as linhas, o teto e o ADR (`internal/plan: 701 linhas de Go (teto 700, ADR 0002)`). Pacote sem linha (`cmd/devstack`, `internal/testkit`) não tem teto próprio; o total de 15.000 continua valendo. Tabela ausente, ilegível, vazia ou com linha fora do formato sai 2.

  | Pacote | Teto | Raciocínio |
  |---|---|---|
  | `domain` | 700 | tipos e enumerações, sem lógica |
  | `config` | 1.400 | TOML, fontes (`composer.json`, `package.json`, `.nvmrc`, `mise.toml`), precedência, perfis, locks |
  | `resolve` | 900 | união, interseção de faixas, conflitos |
  | `plan` | 700 | diferença desejado × observado |
  | `seal` | 800 | formato do cofre ([ADR 0031](0031-cofre.md)), pelo [ADR 0041](0041-tetos-redistribuidos.md). Com ele e o [ADR 0040](0040-tetos-por-pacote-medidos.md), são 14.900 linhas distribuídas e 100 de reserva |
  | `state` | 900 | registry, journal, origem, trava, escrita atômica |
  | `host` | 250 | só interfaces |
  | `host/real` | 800 | `Exec` com timeout e árvore de processos, `FS`, `Lock` |
  | `provider` (raiz) | 150 | interfaces |
  | `provider/*` | 4.500 no total, ≤ 700 cada | dez tipos; `php`, `vault` e `service` são os maiores |
  | `platform/*` | 2.000 no total | `linux` 1.000, `wsl` 900, `macos` 100 |
  | `app` | 1.300 | casos de uso finos |
  | `ui/*` | 600 | só a CLI até o M4 |
- **Números que valem:** os de `scripts/limits/ceilings.tsv`. A tabela acima é a de 2026-12-15. O [ADR 0040](0040-tetos-por-pacote-medidos.md) e o [ADR 0041](0041-tetos-redistribuidos.md) trocam os de `domain` (900), `config` (1.800), `resolve` (400), `plan` (300), `provider/*` (4.000 no total, ≤ 700 cada), `platform/*` (2.980) e `ui/*` (400). O teto total continua 15.000.
- **Mudança posterior:** o [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) sobe o teto total para 21.000 e troca os tetos por pacote; os 15.000 e os números por pacote deste ADR são história. O [ADR 0044](0044-pacote-vaultgit.md) acrescenta o `vaultgit` (300) e muda o teto do `app` (2.100). O [ADR 0046](0046-pacote-vaultdisk.md) acrescenta o `vaultdisk` (640) e muda os do `vaultgit` (500), do `provider/vault` (2.620) e de `provider/*` (2.940). O [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe o teto total para 26.000 e troca os tetos por pacote.
- **Cabeçalho de gerado forjado** (decidido pelo operador em 2026-12-15, D05-33): limite aceito até existir código gerado, na posição do [ADR 0015](0015-limites-e-cobertura.md). Um `.go` escrito à mão com o cabeçalho de gerado foge do núcleo e dos limites; a recusa fica com o verificador de governança, que recusa linha nova com esse cabeçalho sem ADR no mesmo PR ([ADR 0017](0017-governanca-protegida.md)). A conferência de que todo gerado é reproduzido pelo gerador volta à decisão quando o primeiro gerador entrar. Só texto.

**Regras de código sem ADR próprio:**
- **Sem estado global mutável (AP-2).** Nenhuma variável de pacote mutável; dependências entram por construtor (`Exec`, `FS`, `Clock`, `Lock`, `Platform`). Variável de ambiente só é lida em `cmd` e `config`, e nunca como costura de teste.
- **Vocabulários tipados (AP-5).** Estado de unidade, efeito e item são tipos enumerados definidos uma vez em `domain`. Literal comparado a campo de vocabulário é proibido.
- **Fonte única.** Schema JSON, help da CLI e tabelas do README são gerados do código; a CI falha se divergirem.
- **A UI não tem regra.** A CLI e a futura TUI consomem o mesmo fluxo de `Event` de `app`. O TTY é preservado: o motor nunca roda atrás de `| tee` (AP-13).
- As demais regras de código têm ADR próprio: efeito declarado (ADR 0003), `Secret` (ADR 0004), hook bash como exceção (ADR 0005), um dono por arquivo de estado (ADR 0008).

**Lints de AP-2, AP-5 e do motor atrás de `tee`** (decidido pelo operador em 2026-12-15, D05-27): entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06. O mesmo cartão traz os outros lints do D01 que faltam ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). **Implementado** no cartão de lints do D06: o AP-2 nos lints L-AP2a (variável de pacote, atribuição a variável de pacote fora da declaração, estado global do `log` e do `slog`) e L-AP2b (ambiente do processo e resolução pelo `PATH`) do `gatelint`, o AP-5 no L-AP5 do `gatelint`, e o `tee` no L-AP13 de shell do `scripts/check-shell-lints.sh` (`| tee`) e no L-AP13 do `gatelint` (`os.Stdout.Fd()` e `os.Stdout.Stat()`). **O que deixam passar** ([ADR 0024](0024-analisador-proprio-do-gate.md)):
  - nenhum segue fluxo de dado;
  - L-AP2a: a atribuição só é vista pelo nome da variável; passam a escrita indexada ou por campo numa variável de outro pacote (`pkg.M["k"] = v`, `pkg.S.F = v`), a escrita por ponteiro (`p := &pkg.X; *p = v`), a mudança por `reflect` ou `unsafe` e outro estado global de biblioteca além das cinco funções de log;
  - L-AP2b: passam `os.Getwd` (pode ler o `PWD`), `os/user` (pode ler `USER` e `HOME`), o `exec.Cmd` montado à mão com `Path` sem barra, `os.MkdirTemp("", ...)` e `os.CreateTemp("", ...)` (leem o `TMPDIR`), a leitura de `/proc/self/environ` como arquivo e o `exec.Cmd` com `Env` nulo, que passa o ambiente inteiro ao filho;
  - L-AP5: passam o texto de vocabulário guardado numa `string` sem tipo (`if s == "read"`) e a conversão de uma variável `string` (`domain.Effect(s)`);
  - L-AP13: o do `gatelint` não vê o `| tee`, que fica com o de shell; o de shell lê o texto sem parser e não vê o `tee` num comando montado em variável ou passado a `bash -c`, `sh -c` ou `xargs`.
- **Biblioteca do analisador** (decidido pelo operador em 2026-12-15, D05-96): o analisador próprio do cartão de lints usa `golang.org/x/tools/go/analysis`, em versão fixada, e mora numa raiz própria fora do núcleo, com linha no `scripts/gate-packages.txt`. A dependência, o lugar (pacote `gatelint` na raiz), a ligação ao gate e a versão ficam no [ADR 0024](0024-analisador-proprio-do-gate.md), proposto. **Implementado** no cartão de lints do D06: `golang.org/x/tools` v0.54.0 no `go.mod`, só no `gatelint` (regras `gatelint` e `x-tools` do `depguard`).
- **Exceções do lint do AP-2** (decidido pelo operador em 2026-12-15, D05-99): o lint aceita duas formas de variável de pacote que não mudam depois de iniciadas, o erro sentinela `var ErrX = errors.New(...)` e a conferência de interface `var _ I = (*T)(nil)`. A exceção do lint de plataforma, do mesmo item, está no [ADR 0009](0009-contrato-de-plataforma.md). **Implementado** no L-AP2a do `gatelint`: `ErrX` só com nome que começa por `Err` e `errors.New` com literal; `var _ I = (*T)(nil)` só com o `nil` convertido.
- **O que é vocabulário para o lint do AP-5** (decidido pelo operador em 2026-12-15, D05-100): todo tipo nomeado de `domain` com tipo de base `string` ou inteiro, sem lista mantida à mão. **Implementado** no L-AP5 do `gatelint`, que lê os tipos do pacote `domain` carregado; sem esse pacote, o `gatelint` sai 2.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Tabela de importação | `depguard` no `golangci-lint`, para GOOS `linux`, `darwin` e `windows` | existe |
| Fixtures da tabela | `scripts/depguard_test.sh`: o grafo permitido passa e cada importação proibida falha pela regra certa; o `seal` importado por `app`, `cmd`, outro provider, `platform` e `e2e/suite` falha (regra `seal-importers`), e o mesmo vale para o `vaultgit` e o `vaultdisk` (regras `vaultgit-importers` e `vaultdisk-importers`) | existe |
| Pacote de topo novo | passo "pacotes permitidos" do `scripts/gate.sh` | existe |
| Subpacote novo (árvore fechada, D05-28) | o mesmo passo, com pacote exato, grafo do `go list` e symlink; casos em `scripts/gate-packages_test.sh` (árvore listada passa, subpacote e raiz fora da lista são achados, symlink é achado, linha inválida, acento em todo locale e NUL dão 2, última linha sem `\n` vale, auxiliar ausente dá 2) e em `scripts/gate-packages-grafo_test.sh` (`testdata/` importado no `cmd`, só no `windows` e por `_test.go`, módulo aninhado por `replace`, `replace` com `..`, por symlink de fora e em `testdata/.x/` são achados; `go list` que falha, pacote sem `Dir` (por um `go` falso), `realpath` que falha ou sai vazio, e `GOROOT` ou `GOMODCACHE` sobre arquivo rastreado dão 2; pasta com `..` é resolvida; biblioteca padrão e cache de módulos dentro da raiz sem arquivo rastreado e `replace` para fora ficam fora) | existe |
| Teto total do núcleo | `scripts/check-limits.sh` (`MAX_CORE=26000`, [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md)) | existe |
| Teto por pacote | `scripts/check-limits.sh` com `scripts/limits/ceilings.tsv`; casos em `scripts/check-limits-go_test.sh` (cada pacote exato e o `gatelint` no teto passam e uma linha acima falha; `provider/*` no total e em cada um, `ui/*` e `platform/*` no total; subpacote, pai, `testdata/`, `_test.go` e gerado não contam; `testdata/`, `_x` e `.x` fora da soma de `ui/*` e `provider/*`; tabela ausente, ilegível ou fora do formato sai 2) | existe (D05-30) |
| AP-2, AP-5, motor atrás de `tee` | L-AP2a, L-AP2b, L-AP5 e L-AP13 do `gatelint` (passos "gatelint" do gate, um por GOOS) e L-AP13 de shell do `scripts/check-shell-lints.sh`; fixtures que violam (1), que cumprem (0) e que quebram (2) nos testes do `gatelint` e no `scripts/check-shell-lints_test.sh`, e desligar cada regra derruba o teste dela | existe (cartão de lints do D06) |
| Fonte única | job da CI que regenera e compara | não existe; deve nascer no cartão que criar o primeiro gerador (o schema do `config`, no D12, é o primeiro previsto) |

## Consequências

- `config`, `resolve` e `plan` são testáveis sem máquina e sem fake de IO.
- Trocar a implementação real (`host/real`) ou o adaptador de plataforma não toca `app` nem os providers.
- Um provider não reutiliza código de outro: código comum vai para `domain` ou vira cartão próprio (AP-4).
- O `depguard` só vê importação; acoplamento por dado (o mesmo caminho escrito em dois pacotes) fica com o lint do AP-14 (ADR 0008).
- Com a árvore fechada, todo subpacote novo custa um ADR e uma linha na lista, inclusive os internos legítimos.
- Um `.go` escrito à mão com o cabeçalho de gerado forjado foge do núcleo e dos limites. É limite aceito até existir código gerado (D05-33); a recusa fica com a governança (ADR 0017).
- Com o teto por pacote (D05-30), um pacote que cresce além do seu pede ADR, mesmo com folga no total; os números são revistos no fim do M1.

## Alternativas descartadas

- **`go-arch-lint`:** mais uma ferramenta a fixar e manter; o `depguard` já vem no `golangci-lint` do gate e cobre a tabela.
- **Só convenção, sem lint:** o mesh mostrou que regra sem verificador decai.
- **Teto só por arquivo:** 400 linhas por arquivo não impedem um pacote de engolir o orçamento inteiro.
- **Manter a árvore de `internal/` aberta abaixo das raízes listadas** (D05-28): custo zero, mas um `provider/phpfpm` (tipo sem ADR) ou um subpacote de `domain` entraria sem achado. A revisão do escopo já tinha achado um tipo sem provider (`worker`) e um provider sem tipo (`phpfpm`).
- **Cada lint chegar com o primeiro código que ele vigia** (D05-27): o código nasceria fora da regra e o lint chegaria com dívida.
- **Só o teto total** (D05-30): custo zero, mas um pacote cresce às custas dos outros sem sinal.
- **Tetos por grupo** (puros, adaptadores, `app` e `ui`) (D05-30): meio-termo, sem sinal de qual pacote do grupo cresceu.
- **Tirar do `.golangci.yml` a permissão de `app` importar `domain`** (D05-31): `app` não poderia tocar nos tipos que ele mesmo orquestra.
- **Gerador no repositório e gate que confere que todo gerado é reproduzido por ele** (D05-33, a recomendação original deste ADR): um passo a mais no job de fonte única, que ainda não existe; sem código gerado, não há o que reproduzir.
- **Lista de tipos de vocabulário mantida à mão** (D05-100): um tipo novo esquecido na lista escaparia do lint do AP-5.

## Em aberto

Nenhum item. Os três que havia (D05-30, teto por pacote; D05-31, `app` importa `domain`; D05-33, cabeçalho de gerado forjado) foram decididos pelo operador em 2026-12-15 e estão na Decisão; o D05-30 foi implementado no D06. O aceite deste ADR é do operador.
