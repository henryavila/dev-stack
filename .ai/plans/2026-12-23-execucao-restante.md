# Execução do que falta: M0 e M1, para um condutor de modelo menor

Escrito em 2026-12-23. Substitui o `archive/2026-12-15-m0-handoff.md`. O escopo `2026-12-14-devstack-escopo.md` continua a fonte de decisões e marcos; este plano diz em que ordem executar e o que já foi decidido.

**Quem conduz não desenha.** O operador delegou em 2026-12-23 as decisões difíceis ao orquestrador, que as fechou nos ADRs 0013 e 0025 e nos rascunhos de `.ai/research/2026-12-23-m1-desenho/`. Elas estão marcadas como decididas pelo orquestrador, e o aceite dos ADRs continua do operador.

**Onde está o quê:**

| O quê | Onde |
|---|---|
| Roteiro do condutor, script, cartões, lista do operador | `~/.local/share/devstack-orquestracao/2026-12-23-execucao/`, começando pelo `00-LEIA-PRIMEIRO.md` |
| Desenho do M1 (ADRs 0026 a 0030) | `.ai/research/2026-12-23-m1-desenho/` |
| Decisões do D08 e do e2e no Windows | `docs/adr/0013-hooks-de-ia.md` e `docs/adr/0025-harness-do-e2e.md` |

Se este plano contradiz um ADR, vale o ADR. Se dois ADRs se contradizem, o condutor para e pergunta ao operador.

## 1. Estado

| Item | Estado |
|---|---|
| D01 a D03, D05 | na `main`; o aceite dos ADRs é do operador |
| D04 (distro, sandbox) | medido; faltam o `create.sh --refresh` e a sonda do vsock, do operador |
| D06 (esqueleto Go) | no PR 1 (`m0/d06`), com o check `gate` verde; espera o merge do operador |
| D07 (e2e do hello) | na `m0/decisoes`: container 7 de 7 e distro WSL 9 de 9, medidos nesta máquina. Na CI, o `e2e-linux` nunca rodou, e o `e2e-wsl` não existe |
| D08 (hooks de IA) | desenhado, sem código |
| M1 | desenhado, sem código |
| Lista real de termos proibidos | não existe nesta máquina nem no GitHub. O 0 do `check-terms` até aqui não prova nada, e por isso a `m0/decisoes` não foi enviada |

## 2. Ordem

Cada linha é uma branch e um PR. A seguinte só abre quando o operador integrou a anterior na `main`.

| # | Branch | Entrega | Cartões | ADR que entra | Precisa de |
|---|---|---|---|---|---|
| 1 | `m0/decisoes` | fim do D07, D08 | M0-D08-LINT, M0-D08-REVIEW, M0-D08-FIO, M0-SHEBANG, M0-D07-CI | 0025 (já nela) | PR 1 integrado; lista de termos |
| 2 | `m1/d12` | núcleo | M1-01 a M1-11 | 0026 | M0 fechado; sim para abrir o M1 |
| 3 | `m1/d11` | verificador de consumidor | M1-14, M1-15 | 0027 | — |
| 4 | `m1/d13` | adaptador `linux` e providers | M1-20 a M1-28 | 0028 | — |
| 5 | `m1/d14` | adaptador `wsl` | M1-31 a M1-34 | 0029 | relatório do D10 |
| 6 | `m1/d15` | release, bootstrap, preflight, trailer, sinais (D15 e D16) | M1-40 a M1-47 | 0030 | — |

**Por que nesta ordem:** o D11 vem antes do primeiro cartão de funcionalidade, mas precisa do comando que o D12 entrega para ter o que provar. O `linux` vem antes dos providers, que o usam. O A1-M1 completo, do bootstrap ao cadeado, só fecha no fim, no M1-47.

**Por que o ADR entra com o código:** a regra R5 do verificador de governança exige ADR **novo no mesmo PR** que muda `internal/domain`, a raiz de `internal/host` ou o `go.mod`. ADR integrado antes faria o PR do código ser recusado. O `conduzir.sh base` copia o ADR certo no primeiro commit.

**Um cartão por vez.** Vários mudam as mesmas tabelas de docs e o mesmo `cmd/devstack`; em paralelo, cada integração teria conflito.

## 3. Fechar o M0

O M0 fecha quando tudo isto é verdade:

1. Os cinco cartões da linha 1 estão integrados, e `gate`, `e2e-linux` e `e2e-wsl` estão verdes no SHA final do PR.
2. O operador fez os itens 1 a 7 da lista dele (`OPERADOR.md`).
3. O workflow `governance` roda e passa no PR.
4. `.ai/memory/devstack-status.md` e a seção "Estado" do `CLAUDE.md` dizem isso.

**Se o `e2e-wsl` falhar no GitHub:** compare com o `d07-experimento.yml`, que rodou. Falha do hello em si reabre o D06 (regra N15 do escopo).

## 4. Fechar o M1

| Prova | Onde | Cartão |
|---|---|---|
| A1-M1: do bootstrap ao cadeado | runner Windows e container | M1-34, M1-47 |
| A2, parte 1: site volta depois do `wsl --shutdown` | runner Windows | M1-34 |
| A9: preflight falha fechado | `scripts/preflight-fetch_test.sh` | M1-41 |
| A11, parte 1: `check` não muda o host | container | M1-27 |
| A18: `install` interrompido converge | container | M1-27 |
| Aceite do D10 | relatório e CI da app-a | operador |
| Aceite do D11: job seguinte encontra o Windows limpo | runner Windows | M1-34 |
| Aceite do D15: bootstrap contra a release publicada | `release-prova` | M1-43, depois da tag do operador |

**Firewall e `.wslconfig`** estão no escopo do D14 e não têm cartão: nenhum teste pede. Se o A1-M1 passar, o condutor pergunta ao operador se os tira do escopo. Se falhar por rede, para e pede desenho.

**O que mudou no M1 em relação ao texto dos ADRs aceitos:** a espera da trava, o token para a chamada aninhada, o lock do host e a sandbox `bwrap` passam para o M3. Só o `ensure`, o `step` e o `doctor` os usam, e nenhum existe antes.

## 5. Do M2 ao M6

Não têm cartões, de propósito: o desenho de cada um depende do código do anterior. **O condutor não os desenha.** No fim de cada marco ele para e pede ao operador uma sessão de desenho com um modelo forte, que entrega o mesmo que este plano: ADR, cartões e linhas no `cartoes.tsv`.

| Marco | O ADR de abertura fecha | Depende do operador |
|---|---|---|
| M2 Cofre | recipients, identidade, recuperação, saída com rotação, `apply` seguro | sim de abertura; guarda da chave de recuperação |
| M3 PHP, serviços, workers | isolamento por worktree, `singleton`, regra de sudoers e polkit do `ensure`, trava com espera e token, `bwrap`, formato do step | sim de abertura |
| M4 Migração dos apps | remoção e as flags dela, máquina das provas assistidas | sim; cartões nos repositórios da org |
| M5 Perfil pessoal | `files`, `profile.toml` e `profile.lock` | sim |
| M6 Aposentar o mesh | nada novo | sim, item por item: apaga coisa desta máquina |

## 6. Riscos que o condutor vigia

| Sinal | O que fazer |
|---|---|
| Segundo `major` na mesma entrega, ou terceira execução de um cartão | parar; o problema é o cartão ou o desenho |
| Fake e real discordam no container | o fake está errado: volta para o cartão que o criou, antes de seguir |
| Executor pede para subir limite, tirar teste ou mudar `.golangci.yml` | recusar; se não há outro jeito, operador |
| Número de ADR ocupado na `main` | parar; não renumerar |
| O runner Windows muda ou falha três vezes em 30 dias sem causa nossa | ADR 0025, item 9: volta a discussão da VM |
