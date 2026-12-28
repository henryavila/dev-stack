# 0011. CLI pública como API versionada

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: O arquivo do projeto, Contrato devstack ↔ projeto; Arquitetura, Regras de código; marcos M3 e M4, D33 e D41; prova A17; decisões do operador: n.º 8 e 17)

## Contexto

Hoje o código PHP da app-a chama caminhos do motor antigo: `machine/service/ensure.sh` para subir um serviço sob demanda, `machine/install.sh install --only=<step>` para rodar um step, e mensagens que ainda citam ferramentas antigas. Cada mudança de caminho no motor quebrava a aplicação. No sentido inverso, o motor chama o `doctor` do projeto e lê a saída dele.

Os dois lados precisam de um contrato que não dependa de onde os arquivos estão, que tenha formato de saída estável e que mude só de forma anunciada.

## Decisão

**Comandos públicos.** Quatro comandos formam a API que os projetos usam:

| Comando | Para quê |
|---|---|
| `devstack ensure --service=<nome> --json` | garante o serviço declarado de pé (start `demand`) e devolve o resultado |
| `devstack step run <id> --json` | roda um step declarado no `devstack.toml` do projeto |
| `devstack check` | observa o host contra o desejado, só leitura (ADR 0003) |
| `devstack doctor` | diagnóstico; chama o `doctor` do projeto e valida a saída dele; `--fix` só aplica efeito `start` (ADR 0003) |

- O projeto chama o binário `devstack` pelo PATH, nunca um caminho do repositório da devstack nem do estado do host.
- O preflight de prod é `devstack check --project . --profile=prod` (decisão 8). Só leitura; nunca roda código do projeto.
- A saída `--json` é o schema 1 e os códigos de saída são 0, 1 e 2 (2 = incompleto, "não verificado"), ambos do ADR 0006. Schema 1 é API versionada.
- **`devstack version --json` também é API estável** (decidido pelo operador em 2026-12-15, D05-43), com o schema 1. O hello do D07 o usa. **Implementado no D06:** `devstack version --json` em `cmd/devstack`, com o item de `app.Version`; conferido por `TestBinarioReal` e `TestRunJSON`.
- **De onde vem a versão** (decidido pelo operador em 2026-12-15, D05-102): de `runtime/debug.ReadBuildInfo`, com a versão do módulo principal e o `vcs.revision`, que são o que o item do `version` traz. Não há variável injetada por `-ldflags -X`, que seria variável de pacote mutável (AP-2, [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md)). **Implementado no D06:** `buildInfo()` em `cmd/devstack` lê `debug.ReadBuildInfo`; sem informação de build, o item sai `unverified` e o comando sai 2 (`TestVersion`).

**Chamada de volta.** O devstack roda o comando da seção `[doctor]` do projeto, que emite schema 1, e valida a saída. No `check` de desenvolvimento, o `doctor` do projeto só roda com `doctor.read_only = true` e dentro do `bwrap` (ADR 0003). Em prod, nunca roda.

**Concorrência.** `ensure` e `step run` mudam o host e passam pela trava global do ADR 0010; dois `ensure` ao mesmo tempo não duplicam nada. `check` não trava.
- **Chamada aninhada** (decidido pelo operador em 2026-12-15, D05-73): um step ou hook dentro de um `install` ou de um `doctor --fix` que chama `devstack ensure` recebe do pai um token de posse, emitido pelo `state` e válido só para a operação em curso, e não espera a trava que o pai segura. O desenho fica no [ADR 0010](0010-execucao-install-remove-ensure.md). **Ainda não implementado (D12).**

**O que é mudança de API.** Remover ou renomear um dos comandos públicos (os quatro da tabela e o `version --json`) ou uma flag deles, mudar o significado de um código de saída, ou mudar o schema 1 de forma que um leitor do schema 1 quebre. Essa mudança exige ADR novo e a atualização da regra `cli-api` no mesmo commit (`keeping-rules-current`, itens 2 e 4).

**Fonte única.** O help da CLI é gerado do código; a CI falha se o help versionado divergir.

**Camada de UI.** `internal/ui/cli` só formata: texto ou `--json` schema 1, a partir do fluxo de `Event` que `internal/app` emite. A UI não tem regra de negócio; a TUI, depois do M4 (decisão 17), consome o mesmo fluxo. `ui/*` importa só `app` e `domain`. O TTY é preservado: o motor nunca roda atrás de `| tee` (AP-13).

**Casos de uso** ficam em `internal/app`: `validate`, `install`, `check`, `remove`, `doctor`, `ensure`, `step`, `vault`, `identity`, `project`, `profile`, `files` e `version`. Só os quatro da tabela acima e o `version --json` (D05-43) são API pública estável neste ADR.

**Decisões de 2026-12-22**

- **Política de transição** (decidido pelo operador em 2026-12-22, D05-70): a CLI segue semver. Mudança de API só em versão maior, e o comando antigo é aceito, com aviso, por uma versão menor antes.
- **Flags** (decidido pelo operador em 2026-12-22, D05-71): `ensure`, `step run`, `check` e `doctor` aceitam `--project <pasta>` (padrão: a pasta atual) e `--json`; `--profile` só existe no `check`. **Implementado no `check`** (M1-11): `--project`, `--profile` e `--json`; `ensure`, `step run` e `doctor` ainda não existem.
- **Nome do serviço em `ensure`** (decidido pelo operador em 2026-12-22, D05-72): o id da seção `services` do `devstack.toml` (`mysql`, `postgres`), validado contra o catálogo. **Ainda não implementado (M3).**

## Como é verificado

- **Imports de `ui` e `app`:** o `depguard` do `.golangci.yml` já tem as regras desses pacotes.
- **Contrato nos dois sentidos:** a prova A17, com um projeto-fixture Laravel no M3 (D33) e com a app-a no M4.
- **Preflight:** as provas A16 (M4) e A11 parte 3 (M4).
- **`ensure` concorrente:** a prova A13, item 3 (M3).
- **Help gerado:** **Implementado no D12:** o `usage` e [`docs/cli.md`](../cli.md) saem da tabela de comandos de `cmd/devstack`; `TestDocCLI`, que o `go test` do gate roda (local e CI), falha na diferença e regenera com `-update`.
- **Saída `--json`:** testes golden contra o schema 1, no D12 e no D33.
- **`version --json`** (D05-43, D05-102): teste do binário real do `cmd` (`TestBinarioReal`), desde o D06, e o hello do D07.

## Consequências

- A app-a troca caminhos do `machine/` por quatro comandos estáveis e deixa de quebrar quando o devstack muda por dentro.
- O devstack fica preso aos quatro comandos: renomear custa um ADR e uma transição anunciada.
- Os projetos dependem do binário no PATH, inclusive no servidor de prod; o `preflight/fetch.sh` o entrega fixado.
- A TUI futura não reescreve regra: só lê eventos.

## Alternativas descartadas

- **Projeto chamando scripts do motor por caminho:** é o acoplamento de hoje, que quebra a cada mudança de caminho.
- **Biblioteca ou daemon com socket:** a app-a é PHP, e um daemon traria um processo a mais para manter vivo; a CLI com `--json` basta.
- **Saída em texto livre para o projeto ler:** o projeto acabaria fazendo parse de mensagens em português.
- **`ensure --port=<n>`:** a porta é detalhe do serviço; o projeto declara o serviço pelo nome.
- **`version` fora da API estável** (D05-43): o hello do D07 dependeria de uma saída sem contrato.
- **Versão por `-ldflags -X`** (D05-102): pede uma variável de pacote mutável, que o lint do AP-2 recusa.
- **`ensure` aninhado que só observa e sai 2 se o serviço não estiver de pé** (D05-73): o step que precisa do banco falharia dentro do `install`.
- **Trava reentrante por árvore de processos** (D05-73): detectar a árvore depende da plataforma.

## Em aberto

Nenhum item.
