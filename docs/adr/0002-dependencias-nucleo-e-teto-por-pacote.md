# 0002. Dependências entre pacotes, núcleo e teto por pacote

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Arquitetura › Dependência entre pacotes, Regras de código; Qualidade › Governo do escopo; decisões do operador: n.º 6, 19)

## Contexto

O motor antigo cresceu como arquivos-deus (AP-3: `site/sync.sh` com 1.600 linhas), com 93 globais `M_*` e 145 `APP_*` (AP-2), estados de unidade comparados como texto solto (AP-5) e estrutura inventada dentro de cartões de funcionalidade (AP-8). Sem regra de importação, a UI, o IO e as regras se misturam e o plano deixa de ser testável sem máquina. A decisão 19 fixa um teto de 15 mil linhas para o núcleo, mas a revisão do escopo apontou que ninguém disse o que conta como núcleo, e ninguém dividiu o teto por pacote.

## Decisão

**Ferramenta.** As regras de importação são conferidas pelo `depguard`, dentro do `golangci-lint` fixado em `scripts/tools.versions`, com a configuração em `.golangci.yml`. O `go-arch-lint` não é usado. O `depguard` compara o caminho absoluto do arquivo e não se ancora na raiz do módulo; por isso o passo "pacotes permitidos" do `scripts/gate.sh` complementa o lint. Ele recusa a pasta com `.go` que não é exatamente uma linha de `scripts/gate-packages.txt` (ver "Árvore fechada", abaixo).

**Tabela de importação** (código que não é teste). "`host`" é só a raiz `internal/host`; "`provider`" é só a raiz `internal/provider`.

| Pacote | Pode importar do módulo |
|---|---|
| `domain` | nada |
| `config`, `resolve`, `plan` | `domain` |
| `host` (e subpacotes que não sejam `real`) | `domain` |
| `host/real` | `domain`, `host`; importado só por `cmd/devstack` |
| `state` | `domain`, `host` |
| `provider` (raiz) | `domain` |
| `provider/*`, `platform/*` | `domain`, `host`, `provider`. Nunca outro `provider/*` ou `platform/*`, nem subpacote do próprio (`provider/tool` não importa `provider/tool/x`) |
| `app` | `config`, `resolve`, `plan`, `state`, `host`, `provider` |
| `ui/*` | `app`, `domain` |
| `testkit` | `domain`, `host`, `provider` e os próprios subpacotes; importado só por `_test.go` |
| `cmd/devstack` | tudo |

- **Testes:** o `_test.go` de um pacote pode importar o que o pacote importa, o próprio pacote, os subpacotes dele e o `testkit`. Exceções: o `_test.go` da raiz `provider` não importa `provider/*`; o de `host` não importa `host/real`; os de `provider/*` e `platform/*` importam também qualquer `provider/*` e `platform/*`.
- `catalog/` e `packs/` são dados, sem Go; só `config` os lê.
- Pacote de topo novo só entra com ADR e com `scripts/gate-packages.txt` mudado no mesmo commit.

**Árvore fechada** (decidido pelo operador em 2026-12-15, D05-28):
- cada linha de `scripts/gate-packages.txt` vira um pacote exato, sem o casamento `$e/*` que aceita qualquer subpasta;
- a lista nomeia os dez providers ([ADR 0001](0001-modelo-de-recursos-e-providers.md)), os três adaptadores (`platform/linux`, `platform/wsl`, `platform/macos`) e `ui/cli`;
- subpacote novo, como pacote de topo novo, pede ADR e uma linha na lista no mesmo commit.

**Implementado** no cartão "gate-packages exato":
- O passo "pacotes permitidos" do `scripts/gate.sh` junta as pastas dos `.go` rastreados e recusa (código 1) cada uma que não é igual, caractere a caractere, a uma linha da lista. Não há glob nem prefixo: `internal/provider/phpfpm`, `internal/provider/tool/sub`, `internal/domain/sub` e `cmd/devstack/sub` são achados.
- A lista tem os pacotes do núcleo do ADR 0001, os dez providers um a um, os três adaptadores e `ui/cli`. As raízes `internal/platform` e `internal/ui` não são pacotes.
- `.go` sob uma pasta `testdata/` não conta como pacote, como no `go`. Pasta sem `.go` não é pacote, e linha da lista sem `.go` ainda (os providers de hoje) não é achado.
- `cmd/` segue a mesma regra: só `cmd/devstack`. `e2e/` não está na lista; o harness Go do e2e (D05-74, ADR 0012) entra com o ADR dele e uma linha por pacote.
- Formato da lista: comentário (`#` depois de brancos opcionais) e linha só de brancos são ignorados. Qualquer outra linha tem que casar `^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$`. Linha com espaço ou tab (inclusive no fim ou no começo), CR, `./`, `..`, glob, barra no começo, no fim ou dobrada, ou comentário no fim da linha não é normalizada: é erro, e a linha repetida também. Com erro na lista o passo sai 2 sem conferir os pacotes e imprime só o número de cada linha ruim.

**Núcleo.** É o Go de `internal/`, sem `_test.go`, sem `internal/testkit/` e sem código gerado. Gerado é o `.go` cuja primeira linha que não é vazia nem `//go:build` casa com `^// Code generated .* DO NOT EDIT\.$`. `cmd/` fica fora. Conta-se a linha do arquivo, com comentários e brancos.
- **Teto total:** 15.000 linhas (decisão 19). Mudar o número exige ADR.
- **Teto por pacote:** não decidido. Ver "Em aberto".

**Regras de código sem ADR próprio:**
- **Sem estado global mutável (AP-2).** Nenhuma variável de pacote mutável; dependências entram por construtor (`Exec`, `FS`, `Clock`, `Lock`, `Platform`). Variável de ambiente só é lida em `cmd` e `config`, e nunca como costura de teste.
- **Vocabulários tipados (AP-5).** Estado de unidade, efeito e item são tipos enumerados definidos uma vez em `domain`. Literal comparado a campo de vocabulário é proibido.
- **Fonte única.** Schema JSON, help da CLI e tabelas do README são gerados do código; a CI falha se divergirem.
- **A UI não tem regra.** A CLI e a futura TUI consomem o mesmo fluxo de `Event` de `app`. O TTY é preservado: o motor nunca roda atrás de `| tee` (AP-13).
- As demais regras de código têm ADR próprio: efeito declarado (ADR 0003), `Secret` (ADR 0004), hook bash como exceção (ADR 0005), um dono por arquivo de estado (ADR 0008).

**Lints de AP-2, AP-5 e do motor atrás de `tee`** (decidido pelo operador em 2026-12-15, D05-27): entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06. O mesmo cartão traz os outros lints do D01 que faltam ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). **Ainda não implementado:** até esse cartão, nenhum lint confere essas três regras.

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Tabela de importação | `depguard` no `golangci-lint`, para GOOS `linux`, `darwin` e `windows` | existe |
| Fixtures da tabela | `scripts/depguard_test.sh`: o grafo permitido passa e cada importação proibida falha pela regra certa | existe |
| Pacote de topo novo | passo "pacotes permitidos" do `scripts/gate.sh` | existe |
| Subpacote novo (árvore fechada, D05-28) | o mesmo passo, com pacote exato; casos em `scripts/gate_test.sh`: árvore listada passa, subpacote fora da lista é achado, linha inválida da lista dá 2 | existe |
| Teto total do núcleo | `scripts/check-limits.sh` (`MAX_CORE=15000`) | existe |
| Teto por pacote | — | não existe; entra com a decisão em aberto |
| AP-2, AP-5, motor atrás de `tee` | lint com fixture negativa | não existe; entra no cartão de lints com o D06 (D05-27) |
| Fonte única | job da CI que regenera e compara | não existe; deve nascer no cartão que criar o primeiro gerador (o schema do `config`, no D12, é o primeiro previsto) |

## Consequências

- `config`, `resolve` e `plan` são testáveis sem máquina e sem fake de IO.
- Trocar a implementação real (`host/real`) ou o adaptador de plataforma não toca `app` nem os providers.
- Um provider não reutiliza código de outro: código comum vai para `domain` ou vira cartão próprio (AP-4).
- O `depguard` só vê importação; acoplamento por dado (o mesmo caminho escrito em dois pacotes) fica com o lint do AP-14 (ADR 0008).
- Com a árvore fechada, todo subpacote novo custa um ADR e uma linha na lista, inclusive os internos legítimos.
- Um `.go` escrito à mão com o cabeçalho de gerado forjado foge do núcleo e dos limites. Ver "Em aberto".

## Alternativas descartadas

- **`go-arch-lint`:** mais uma ferramenta a fixar e manter; o `depguard` já vem no `golangci-lint` do gate e cobre a tabela.
- **Só convenção, sem lint:** o mesh mostrou que regra sem verificador decai.
- **Teto só por arquivo:** 400 linhas por arquivo não impedem um pacote de engolir o orçamento inteiro.
- **Manter a árvore de `internal/` aberta abaixo das raízes listadas** (D05-28): custo zero, mas um `provider/phpfpm` (tipo sem ADR) ou um subpacote de `domain` entraria sem achado. A revisão do escopo já tinha achado um tipo sem provider (`worker`) e um provider sem tipo (`phpfpm`).
- **Cada lint chegar com o primeiro código que ele vigia** (D05-27): o código nasceria fora da regra e o lint chegaria com dívida.

## Em aberto

1. **Divisão do teto por pacote.** Proposta, não decidida (14.200 linhas distribuídas, 800 de reserva):

   | Pacote | Teto | Raciocínio |
   |---|---|---|
   | `domain` | 700 | tipos e enumerações, sem lógica |
   | `config` | 1.400 | TOML, fontes (`composer.json`, `package.json`, `.nvmrc`, `mise.toml`), precedência, perfis, locks |
   | `resolve` | 900 | união, interseção de faixas, conflitos |
   | `plan` | 700 | diferença desejado × observado |
   | `state` | 900 | registry, journal, origem, trava, escrita atômica |
   | `host` | 250 | só interfaces |
   | `host/real` | 800 | `Exec` com timeout e árvore de processos, `FS`, `Lock` |
   | `provider` (raiz) | 150 | interfaces |
   | `provider/*` | 4.500 no total, ≤ 700 cada | dez tipos; `php`, `vault` e `service` são os maiores |
   | `platform/*` | 2.000 no total | `linux` 1.000, `wsl` 900, `macos` 100 |
   | `app` | 1.300 | casos de uso finos |
   | `ui/*` | 600 | só a CLI até o M4 |

   Opções: (a) só o total, como hoje: custo zero, risco de um pacote crescer às custas dos outros sem sinal; (b) a tabela acima, conferida pelo `check-limits.sh`: custo de um ADR por ajuste, risco de os números serem chutes (não há base medida); (c) tetos por grupo (puros, adaptadores, `app`+`ui`): meio-termo. **Recomendação:** (b), revista por ADR no fim do M1 com os números medidos.
2. **`app` importa `domain`.** O `.golangci.yml` já permite, porque os casos de uso usam os tipos de `domain`. A tabela do escopo, seguida na Decisão acima, não cita `domain` na linha de `app`: código e escopo divergem. Recomendação: aceitar e incluir `domain` na linha de `app` ao aceitar este ADR. Alternativa: tirar a permissão do `.golangci.yml`, o que obrigaria `app` a não tocar nos tipos que ele mesmo orquestra.
3. **Cabeçalho de gerado forjado.** Recomendação: o gerador vive no repositório e o gate confere que todo `.go` com o cabeçalho é reproduzido por ele. Custo: um passo a mais no job de fonte única.
