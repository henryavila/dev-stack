# 0001. Modelo de recursos e o mapa tipo ↔ provider

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Arquitetura › Modelo, Tipos de recurso e providers, Regras de código; decisões do operador: n.º 2, 6, 16)

## Contexto

O `machine/` e o mesh tinham tipos de módulo no plano, mas o interior de cada módulo era inventado por cartão: o `--fix` rodava o "install" de um módulo sem saber o que ele fazia (AP-6), e a arquitetura foi remendada três vezes depois das funcionalidades (AP-8). A revisão adversarial do escopo achou o mesmo risco no desenho novo: `worker` sem provider, um `phpfpm` sem tipo, units do systemd dentro do modelo.

A devstack precisa de um modelo único, em que todo recurso do host passa pelo mesmo ciclo e cada tipo tem exatamente um dono no código, antes que o primeiro cartão de funcionalidade invente o seu.

## Decisão

**Ciclo.** Todo recurso segue **desejado → observado → plano → aplicar**, como no Terraform e no Ansible.
- O estado desejado sai da configuração (`config`) e da união dos projetos com o perfil pessoal (`resolve`).
- O observado sai do `Observe()` de cada provider.
- O plano é a diferença entre os dois (`plan`). É **puro**: não faz IO e é testável sem máquina.
- Aplicar é chamar `Apply(action)` de cada provider, pelo executor (ADR 0010).
- Toda `Action` declara um `Effect`. Os valores e as regras do efeito ficam no ADR 0003.

**Tipos de domínio.** `internal/domain` define, puros e sem IO: `Requirement`, `Resource`, `State`, `Action` (com `Effect`), `Plan`, `Secret` (ADR 0004) e `Event`.

**Pureza de `plan`, `resolve` e `domain`** (decidido pelo operador em 2026-12-15, D05-29): uma regra do `depguard` nega a esses três pacotes a biblioteca padrão com IO (`os`, `os/exec`, `os/signal`, `net`, `net/http`, `syscall`, `io/ioutil`, mais as entradas que a regra 4 do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md) acrescenta, decididas pelo operador em 2026-12-15), com fixture no `scripts/depguard_test.sh`. A lista nega também o `golang.org/x/term`, que mexe no terminal como o `x/sys/unix` e que só o `internal/host/real` usa ([ADR 0031](0031-cofre.md), item 8; M2-03-fix). A lista é de pacotes negados: um pacote de IO esquecido nela passa. **Implementado** no cartão de lints do D06 (D05-27): a regra `purity` do `.golangci.yml` vale para os arquivos que não são teste desses três pacotes, e a regra `ports`, com a mesma lista, para `internal/provider/**` e `internal/platform/**`, inclusive teste (regra 6 do ADR 0023). Cada entrada casa o caminho exato (`os$`), e só as árvores de IO vêm com barra (`net/http/`). **O que deixa passar** ([ADR 0024](0024-analisador-proprio-do-gate.md)): a lista não tem `fmt`, `log` nem `log/slog`, e `fmt.Println`, `log.Printf` e `slog.Info` nesses pacotes ficam com a revisão (fechar isso é um lint novo, por ADR); um pacote de IO fora da lista passa, e com ele `unsafe` e `reflect`.

**Pacotes.** A árvore de partida de `internal/` está abaixo. As regras de importação estão no [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md).
- Pacote de topo novo pede ADR.
- **Árvore fechada** (decidido pelo operador em 2026-12-15, D05-28): subpacote novo também pede ADR e uma linha em `scripts/gate-packages.txt`. Cada linha da lista vira pacote exato, e a lista nomeia os dez providers da tabela abaixo, os três adaptadores e `ui/cli`. O detalhe está no ADR 0002.
- **Implementado** no cartão "gate-packages exato": o passo "pacotes permitidos" do `scripts/gate.sh` compara a pasta de cada pacote com pasta no repositório (dos `.go` rastreados e do grafo do `go list`) a uma linha da lista por igualdade, e a lista nomeia os pacotes da tabela abaixo, com os dez providers e os três adaptadores um a um (ver "Como é verificado").

| Pacote | Responsabilidade |
|---|---|
| `cmd/devstack` | `main`: monta as dependências e chama `app` |
| `internal/domain` | tipos puros |
| `internal/config` | TOML → `Requirement`; lê `catalog/` e `packs/`; schema JSON gerado das structs |
| `internal/resolve` | união dos projetos e do perfil pessoal → desejado; conflitos (puro) |
| `internal/plan` | desejado × observado → ações com efeito (puro) |
| `internal/state` | dono único do estado do host, do registry e do journal (ADR 0008) |
| `internal/provider` | interfaces na raiz; um subpacote por tipo de recurso |
| `internal/host` | portas: interfaces e os tipos de valor das assinaturas delas, sem implementação nem IO ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), escolha 4): `Exec` (com timeout), `FS`, `Clock`, `Lock`, `Platform` |
| `internal/host/real` | implementação real das portas |
| `internal/platform/{linux,wsl,macos}` | adaptadores de plataforma ([ADR 0009](0009-contrato-de-plataforma.md)) |
| `internal/app` | casos de uso: `validate`, `install`, `check`, `remove`, `doctor`, `ensure`, `step`, `vault`, `identity`, `project`, `profile`, `files`, `version` |
| `internal/ui/cli` | CLI: texto e `--json` schema 1, a partir de eventos (ADR 0006) |
| `internal/testkit` | fakes compartilhados (um por ferramenta) e o harness de contrato |

`catalog/` (recursos declarativos) e `packs/` (modelos de worker, como `packs/laravel/`) são dados em TOML, sem Go.

**Um provider por tipo, sem sobra nem falta.** Cada provider expõe `Observe()` e `Apply(action)`.

| Tipo | Provider | O que cobre |
|---|---|---|
| `package` | `provider/package` | pacote do sistema (apt), pelo adaptador de plataforma |
| `tool` | `provider/tool` | drivers mise e release do GitHub com SHA; os runtimes genéricos são `tool`; observar confere que o binário roda |
| `php` | `provider/php` | versão da Sury, FPM e socket por versão, extensões, `mise link` |
| `service` | `provider/service` | serviço do sistema, pelo gestor de serviços da plataforma |
| `worker` | `provider/worker` | serviço de usuário por projeto ou worktree, pelo mesmo gestor |
| `site` | `provider/site` | vhost do nginx, certificado e hosts |
| `ca` | `provider/ca` | CA local e a confiança dela no host |
| `file` | `provider/file` | modos `overwrite`, `once` e `managed_block`, com permissões, backup e marcador |
| `vault-item` | `provider/vault` | destinos do cofre |
| `step` | `provider/step` | hook do projeto ou do catálogo (ADR 0005) |

- O PHP é o único runtime com tipo próprio, por causa do FPM (decisão 2). Os outros runtimes são `tool`.
- Units do systemd, launchd e caminhos do sistema são detalhe do adaptador de plataforma, nunca do modelo.
- **Catálogo declarativo, com drivers em Go:** pacote apt; release do GitHub com SHA; ferramenta do mise; serviço do sistema e de usuário; arquivo. Hook bash só onde não há driver (ADR 0005).
- Remoção por provider: [ADR 0010](0010-execucao-install-remove-ensure.md).
- **Tipo ↔ provider conferido** (decidido pelo operador em 2026-12-15, D05-35): o harness de contrato do `testkit`, que já lista os providers registrados para a regra de remoção, compara essa lista com a enumeração de tipos de `domain` e falha na diferença, tipo sem provider ou provider sem tipo, salvo os tipos da lista `pending` do teste de contrato, que só encolhe: tipo pendente que ganha provider falha até sair dela ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), escolha 3, decidida pelo operador em 2026-12-15). A lista chega ao `testkit` pelo pacote que compõe o registro ([ADR 0012](0012-estrategia-de-testes.md), D05-106). **Implementado no D06:** o passo 1 do `testkit.Contract`, com a `pending()` de `cmd/devstack/contract_test.go`, que lista os dez tipos no D06; conferido por `TestTipos`. **Implementado (M1-23):** `provider/package` (pacote Go `pkg`) e `provider/service`, registrados em `providers()`, saíram da `pending()`, que lista oito tipos; os dois passam pelo harness (`TestContract`). Um `service` com a versão fora da faixa pedida é recusado sem instalar nem migrar (`TestServicoCreate`, `TestServicoRewrite`). **Implementado (M2-05):** `provider/vault`, registrado em `providers()`, saiu da `pending()`, que lista quatro tipos (`php`, `worker`, `file` e `step`), e passa pelo harness (`TestContract`).

## Como é verificado

- **Pacotes:** o passo "pacotes permitidos" do `scripts/gate.sh` recusa pacote que não é exatamente uma linha de `scripts/gate-packages.txt`, de topo ou subpacote: um `internal/provider/phpfpm`, um `internal/provider/tool/sub` ou qualquer pacote com pasta no repositório que o grafo do `go list` alcança (inclusive um módulo aninhado em `testdata/` ligado por `replace`) é achado (código 1), e também todo symlink rastreado sob `internal/` ou `cmd/`. Existe. Os casos estão em `scripts/gate-packages_test.sh` e `scripts/gate-packages-grafo_test.sh`; o detalhe fica no ADR 0002.
- **Importações:** `depguard`, pelo [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md). Existe.
- **Plano puro:** regras `purity` e `ports` do `depguard` (D05-29). Existe. O `scripts/depguard_test.sh` prova que `os`, `os/user`, `os/exec`, `net/http/httptest` e `net/rpc/jsonrpc` em `domain`, `plan` e `resolve` são achado, que `os`, `os/exec` e `syscall` num provider e num adaptador de `platform`, inclusive em teste, também são, e que `net/url` e `os` num teste de `plan` passam (casamento exato). A cobertura ≥ 90% de `plan`, `resolve` e `config` (`scripts/check-coverage.sh`) mede teste, não pureza.
- **Tipo ↔ provider um para um:** passo 1 do harness do `testkit` (`TestTipos`), desde o D06 (D05-35).
- **Efeito declarado:** passo 5 do harness do `testkit` (`TestEfeitos`), desde o D06.

## Consequências

- Todo recurso novo cabe num dos dez tipos ou pede um ADR que crie o tipo e o provider.
- O plano é testado por tabela e golden, sem máquina; os providers concentram todo o IO.
- Um tipo a mais custa um ADR, um subpacote e um fake no `testkit`. É o preço de não repetir o AP-8.
- Com a árvore fechada (D05-28), todo subpacote novo de `internal/` custa um ADR e uma linha no `scripts/gate-packages.txt`, inclusive os internos legítimos. O gate recusa o subpacote que não está na lista.
- `catalog/` e `packs/` crescem sem Go: framework fica fora do núcleo (não-objetivo `NG-framework` do `docs/SPEC.md`).

## Alternativas descartadas

- **Scripts por módulo (o modelo do `machine/`):** sem plano nem efeito, o `--fix` não sabia o que cada "install" fazia (AP-6).
- **Provider por ferramenta (nginx, redis, mysql):** multiplica providers e espalha a lógica do gestor de serviços; o tipo `service` com dados no catálogo cobre todos.
- **Units do systemd no modelo:** prenderia o modelo ao Linux e impediria o adaptador `macos` (ADR 0009).
- **Deixar a árvore de `internal/` aberta abaixo das raízes listadas** (D05-28): um provider sem tipo, como `provider/phpfpm`, entraria sem ADR e sem achado do gate.
- **Lista de permissão da biblioteca padrão pura** (D05-29): mais segura que a lista de negados, porque um pacote esquecido fica proibido, mas mais cara de manter a cada pacote puro que um código novo pede.
- **Mapa tipo ↔ provider sem verificador** (D05-35): o achado da revisão (`worker` sem provider) voltaria em silêncio.

## Em aberto

Nenhum item. Os dois que havia (D05-29, pureza de `plan`, `resolve` e `domain`, e D05-35, tipo ↔ provider) foram decididos pelo operador em 2026-12-15 e estão na Decisão, implementados no D06. O aceite deste ADR é do operador.
