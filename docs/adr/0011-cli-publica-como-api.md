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

**Chamada de volta.** O devstack roda o comando da seção `[doctor]` do projeto, que emite schema 1, e valida a saída. No `check` de desenvolvimento, o `doctor` do projeto só roda com `doctor.read_only = true` e dentro do `bwrap` (ADR 0003). Em prod, nunca roda.

**Concorrência.** `ensure` e `step run` mudam o host e passam pela trava global do ADR 0010; dois `ensure` ao mesmo tempo não duplicam nada. `check` não trava.

**O que é mudança de API.** Remover ou renomear um dos quatro comandos ou uma flag deles, mudar o significado de um código de saída, ou mudar o schema 1 de forma que um leitor do schema 1 quebre. Essa mudança exige ADR novo e a atualização da regra `cli-api` no mesmo commit (`keeping-rules-current`, itens 2 e 4).

**Fonte única.** O help da CLI é gerado do código; a CI falha se o help versionado divergir.

**Camada de UI.** `internal/ui/cli` só formata: texto ou `--json` schema 1, a partir do fluxo de `Event` que `internal/app` emite. A UI não tem regra de negócio; a TUI, depois do M4 (decisão 17), consome o mesmo fluxo. `ui/*` importa só `app` e `domain`. O TTY é preservado: o motor nunca roda atrás de `| tee` (AP-13).

**Casos de uso** ficam em `internal/app`: `validate`, `install`, `check`, `remove`, `doctor`, `ensure`, `step`, `vault`, `identity`, `project`, `profile`, `files` e `version`. Só os quatro da tabela acima são API pública estável neste ADR.

## Como é verificado

- **Imports de `ui` e `app`:** o `depguard` do `.golangci.yml` já tem as regras desses pacotes.
- **Contrato nos dois sentidos:** a prova A17, com um projeto-fixture Laravel no M3 (D33) e com a app-a no M4.
- **Preflight:** as provas A16 (M4) e A11 parte 3 (M4).
- **`ensure` concorrente:** a prova A13, item 3 (M3).
- **Help gerado:** o passo da CI que compara o help ainda não existe; nasce no D12, com a CLI.
- **Saída `--json`:** testes golden contra o schema 1, no D12 e no D33.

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

## Em aberto

1. **Política de transição.** O escopo diz "API versionada", mas não diz como se anuncia uma mudança. Recomendação: semver do devstack; mudança de API só em versão maior, com o comando antigo aceito e avisando por uma versão menor antes. Custo: manter dois caminhos por um tempo. Risco sem política: a app-a quebra num deploy.
2. **`devstack version --json` entra na API estável?** O hello do D07 o usa. Recomendação: sim, com o mesmo schema 1. Custo baixo.
3. **Flags de `step run` e `doctor`.** O escopo não fixa `--project`, `--profile` e `--json` em todos os quatro. Recomendação: os quatro aceitam `--project <pasta>` (padrão: a pasta atual) e `--json`; `--profile` só no `check`. Decidir no D12.
4. **Nome do serviço em `ensure`.** Recomendação: o id da seção `services` do `devstack.toml` (`mysql`, `postgres`), validado contra o catálogo.
5. **Chamada aninhada.** Um step ou hook que roda dentro de um `install` ou de um `doctor --fix` pode chamar `devstack ensure` enquanto o processo pai segura a trava global. Com uma trava ingênua, o filho espera o pai e o pai espera o filho. Opções: (a) o processo que segura a trava passa ao filho um token de posse (por env ou descritor herdado), e o `ensure` com token válido roda sem pedir a trava; (b) o `ensure` dentro de operação em curso só observa e sai 2 se o serviço não estiver de pé; (c) a trava é reentrante por árvore de processos. Recomendação: (a), com o token emitido pelo `state` e válido só para a operação em curso; o desenho fica no ADR 0010. Custo: um canal a mais entre pai e filho. Risco de (b): o step que precisa do banco falha dentro do `install`. Risco de (c): detectar a árvore de processos depende da plataforma.
