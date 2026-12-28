# Execução do que falta: M0 a M6, para um condutor de modelo menor

Escrito em 2026-12-23. Substitui o `archive/2026-12-15-m0-handoff.md`. O escopo `2026-12-14-devstack-escopo.md` continua a fonte de decisões e marcos; este plano diz em que ordem executar e o que já foi decidido.

**Quem conduz não desenha.** O operador delegou em 2026-12-23 as decisões difíceis ao orquestrador, que as fechou nos ADRs 0013 e 0025 e nos rascunhos de `.ai/research/2026-12-23-m1-desenho/` e `.ai/research/2026-12-23-m2-a-m6-desenho/`. Elas estão marcadas como decididas pelo orquestrador, e o aceite dos ADRs continua do operador.

**Onde está o quê:**

| O quê | Onde |
|---|---|
| Roteiro do condutor, script, cartões, lista do operador | `~/.local/share/devstack-orquestracao/2026-12-23-execucao/`, começando pelo `00-LEIA-PRIMEIRO.md` |
| Desenho do M1 (ADRs 0026 a 0030) | `.ai/research/2026-12-23-m1-desenho/` |
| Desenho do M2 ao M5 (ADRs 0031 a 0039) | `.ai/research/2026-12-23-m2-a-m6-desenho/` |
| Decisões do D08 e do e2e no Windows | `docs/adr/0013-hooks-de-ia.md` e `docs/adr/0025-harness-do-e2e.md` |

Se este plano contradiz um ADR, vale o ADR. Se dois ADRs se contradizem, o condutor para e pergunta ao operador.

## 1. Estado

| Item | Estado |
|---|---|
| D01 a D03, D05 | na `main`; o aceite dos ADRs é do operador |
| D04 (distro, sandbox) | medido; faltam o `create.sh --refresh` e a sonda do vsock, do operador |
| D06 (esqueleto Go) | na `main` desde 2026-12-25, pelo PR 1 (`m0/d06`), com o check `gate` verde |
| D07 (e2e do hello) | na `m0/decisoes`: container 7 de 7 e distro WSL 9 de 9, medidos nesta máquina. Os jobs `e2e-linux` e `e2e-wsl` existem e nunca rodaram na CI |
| D08 (hooks de IA) | na `m0/decisoes`, ligado no gate, na CI e no Claude Code (2026-12-27) |
| M1 a M6 | desenhados, com cartões, sem código |
| Lista real de termos proibidos | montada em 2026-12-25 pelo orquestrador, a pedido do operador, no arquivo padrão desta máquina. Com ela, a árvore, os commits novos e o PR 1 dão 0. O segredo `FORBIDDEN_TERMS` está no GitHub desde 2026-12-25 |

## 2. Ordem

**Desde 2026-12-27, por ordem do operador:** só teste local a cada etapa, e a CI uma vez, no fim do plano. As branches se empilham: cada uma sai da anterior, local, sem push nem PR. No fim, um PR único leva a última à `main`. Os marcos M1 a M6 abrem em sequência, sem novo sim. Onde este plano pede PR, merge ou CI verde entre branches, vale esta ordem.

| # | Branch | Entrega | Cartões | ADR que entra | Precisa de |
|---|---|---|---|---|---|
| 1 | `m0/decisoes` | fim do D07, D08 | M0-D08-LINT, M0-D08-REVIEW, M0-D08-FIO, M0-SHEBANG, M0-D07-CI, M0-GATE-PAR, M0-LIMPEZA | 0025 (já nela) | PR 1 e segredo `FORBIDDEN_TERMS`: feitos em 2026-12-25 |
| 2 | `m1/d12` | núcleo | M1-01 a M1-11 | 0026 | M0 fechado |
| 3 | `m1/d11` | verificador de consumidor | M1-14, M1-15 | 0027 | — |
| 4 | `m1/d13` | adaptador `linux` e providers | M1-20 a M1-28 | 0028 | — |
| 5 | `m1/d14` | adaptador `wsl` | M1-31 a M1-34 | 0029 | [relatório do D10](../research/2026-12-27-d10-wsl-do-motor-antigo/README.md), feito; o desenho do 0029 é revisto por ele antes de abrir |
| 6 | `m1/d15` | release, bootstrap, preflight, trailer, sinais (D15 e D16) | M1-40 a M1-47 | 0030 | — |

**Por que nesta ordem:** o D11 vem antes do primeiro cartão de funcionalidade, mas precisa do comando que o D12 entrega para ter o que provar. O `linux` vem antes dos providers, que o usam. O A1-M1 completo, do bootstrap ao cadeado, só fecha no fim, no M1-47.

**Por que o ADR entra com o código:** a regra R5 do verificador de governança exige ADR **novo no mesmo PR** que muda `internal/domain`, a raiz de `internal/host` ou o `go.mod`. ADR integrado antes faria o PR do código ser recusado. O `conduzir.sh base` copia o ADR certo no primeiro commit.

**Até três cartões ao mesmo tempo** (operador, 2026-12-27), da mesma branch e sem arquivo em comum; o `conduzir.sh preparar` recusa o resto. A integração é uma por vez, com o gate inteiro.

## 3. Fechar o M0

O M0 fecha quando tudo isto é verdade:

1. Os sete cartões da linha 1 estão integrados (feito em 2026-12-27), e `gate`, `e2e-linux` e `e2e-wsl` estão verdes no SHA final do PR.
2. O operador fez os itens 1 a 7 da lista dele (`OPERADOR.md`).
3. O workflow `governance` roda e passa no PR.
4. `.ai/memory/devstack-status.md` e a seção "Estado" do `CLAUDE.md` dizem isso.

**Se o `e2e-wsl` falhar no GitHub:** compare com o `d07-experimento.yml`, que rodou. Falha do hello em si reabre o D06 (regra N15 do escopo).

## 4. Fechar o M1

| Prova | Onde | Cartão |
|---|---|---|
| A1-M1: do bootstrap ao cadeado | runner Windows e container | M1-34, M1-47 |
| A2, parte 1: site volta depois do `wsl --shutdown` | runner Windows | M1-34 |
| A9: preflight falha fechado | `scripts/preflight-fetch_test.sh`, `-lock_test.sh`, `-concurrency_test.sh` e `-failures_test.sh` | M1-41 |
| A11, parte 1: `check` não muda o host | container | M1-27 |
| A18: `install` interrompido converge | container | M1-27 |
| Aceite do D10 | relatório e CI da app-a | operador |
| Aceite do D11: job seguinte encontra o Windows limpo | runner Windows | M1-34 |
| Aceite do D15: bootstrap contra a release publicada | `release-prova` | M1-43, depois da tag do operador |

**Firewall e `.wslconfig`** estão no escopo do D14 e não têm cartão: nenhum teste pede. Se o A1-M1 passar, o condutor pergunta ao operador se os tira do escopo. Se falhar por rede, para e pede desenho.

**O que mudou no M1 em relação ao texto dos ADRs aceitos:** a espera da trava, o token para a chamada aninhada, o lock do host e a sandbox `bwrap` passam para o M3. Só o `ensure`, o `step` e o `doctor` os usam, e nenhum existe antes.

## 5. Do M2 ao M6

Desenhados e com cartões desde 2026-12-23. Os ADRs estão em `.ai/research/2026-12-23-m2-a-m6-desenho/`. Os marcos abrem em sequência (operador, 2026-12-27).

| # | Branch | Entrega | Cartões | ADR | Provas |
|---|---|---|---|---|---|
| 7 | `m2/d20` | cofre | M2-01 a M2-10 | 0031 | A1-M2, A4, A10 parte 1, A12 |
| 8 | `m3/d30` | catálogo, PHP, composer | M3-01 a M3-07 | 0032 | A3 (sem os sites) |
| 9 | `m3/d31` | serviços, bancos, `ensure`, ociosidade | M3-10 a M3-18 | 0033 | A10 parte 2, A13 itens 1 a 6 |
| 10 | `m3/d33` | steps, `doctor`, sandbox | M3-20 a M3-23 | 0034 | A11 parte 2, A17-M3 |
| 11 | `m3/d32` | sites, workers, worktrees | M3-30 a M3-36 | 0035 | A2 completa, A3, A13 itens 7 a 10 |
| 12 | `m4/d43` | remoção | M4-01 a M4-03 | 0036 | A8, A14 |
| 13 | `m4/d41` | produção, `update` | M4-10 a M4-12 | 0037 | A11 parte 3, A16 |
| 14 | outros repositórios | app-a, app-b, app-c, cofre do time, saída do motor antigo | M4-20 a M4-27, do operador | — | A1-M4, A17-M4, aceite do D41 |
| 15 | `m5/d50` | arquivos e perfil | M5-01 a M5-04 | 0038 | A8b |
| 16 | `m5/d51` | workstation, cofre pessoal | M5-10 a M5-13 | 0039 | A1-M5, A5, A19 |
| 17 | repositório pessoal | vira o perfil | M5-20, do operador | — | A5 e A19 reais |
| 18 | `m6/d60` | notas do Mac | M6-01 | — | — |
| 19 | esta máquina e o GitHub | máquina nova, arquivar, limpar | M6-02 a M6-05, do operador | — | A7, A15 |

**Diferenças de ordem para o escopo:** o D33 vem antes do D32, porque o worker do Laravel precisa do `vendor/` que um step cria. O filtro por máquina do cofre passa do M2 para o M5, com o nome da máquina.

**O que protege de um desenho feito antes do código.** Estes textos supõem nomes que o M1 ainda vai criar. O `conduzir.sh base` confere a lista de premissas contra a `main` e para se uma falta. Ele acha nome ausente; não acha nome igual com outro comportamento. Isso quem acha é o teste de cada cartão e a revisão.

**Cartões do operador** não passam pelo runner: mudam repositório da org, dados reais ou apagam coisa. O condutor os segue com ele e grava a prova.

## 6. Riscos que o condutor vigia

| Sinal | O que fazer |
|---|---|
| Segundo `major` na mesma entrega, ou terceira execução de um cartão | parar; o problema é o cartão ou o desenho |
| Fake e real discordam no container | o fake está errado: volta para o cartão que o criou, antes de seguir |
| Executor pede para subir limite, tirar teste ou mudar `.golangci.yml` | recusar; se não há outro jeito, operador |
| Número de ADR ocupado na `main` | parar; não renumerar |
| O runner Windows muda ou falha três vezes em 30 dias sem causa nossa | ADR 0025, item 9: volta a discussão da VM |
