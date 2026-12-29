# Execução do que falta: M0 a M6, para um condutor de modelo menor

Escrito em 2026-12-23 e revisto em 2026-12-29, depois da auditoria do que foi entregue. Substitui o `archive/2026-12-15-m0-handoff.md`. O escopo `2026-12-14-devstack-escopo.md` continua a fonte de decisões e marcos; este plano diz em que ordem executar e o que já foi decidido.

**Quem conduz não desenha.** O operador delegou em 2026-12-23 as decisões difíceis ao orquestrador, que as fechou nos ADRs 0013 e 0025 e nos rascunhos de `.ai/research/2026-12-23-m1-desenho/` e `.ai/research/2026-12-23-m2-a-m6-desenho/`. Elas estão marcadas como decididas pelo orquestrador, e o aceite dos ADRs continua do operador.

**Onde está o quê:**

| O quê | Onde |
|---|---|
| Roteiro do condutor, script, cartões, lista do operador | `~/.local/share/devstack-orquestracao/2026-12-23-execucao/`, começando pelo `00-LEIA-PRIMEIRO.md` |
| Desenho do M1 (ADRs 0026 a 0030) | `.ai/research/2026-12-23-m1-desenho/` |
| Desenho do M2 ao M5 (ADRs 0031 a 0039) | `.ai/research/2026-12-23-m2-a-m6-desenho/` |
| O que a auditoria ensinou e virou regra | seção 7 |
| Decisões do D08 e do e2e no Windows | `docs/adr/0013-hooks-de-ia.md` e `docs/adr/0025-harness-do-e2e.md` |

Se este plano contradiz um ADR, vale o ADR. Se dois ADRs se contradizem, o condutor para e pergunta ao operador.

## 1. Estado

| Item | Estado em 2026-12-29 |
|---|---|
| M0 e M1 | código completo na `m1/d15`, com o gate e o e2e do container verdes; entram na `main` por um PR só |
| M2 (cofre) | 8 de 12 cartões na `m2/d20`; o M2-07 (captura) está pronto fora dela, com perda de dado a corrigir |
| M3 | 3 de 28 na `m3/d30`: catálogo, versão do PHP e o aviso no lugar do erro; falta trazer o fim do M1 |
| M4, M5 e M6 | desenhados, com cartões, sem código |
| Do operador | seção 3 |

Código do M2 e do M3 na `main`: nenhum. As duas branches são locais.

## 2. Ordem

**O operador mandou em 2026-12-28 fechar o M1 antes de seguir.** Desta revisão em diante, por decisão do orquestrador, o mesmo vale para cada branch da tabela: PR, CI verde e merge antes de a seguinte abrir. A regra anterior, de rodar a CI uma vez no fim do plano, deixou de valer: ela juntou 63 mil linhas num PR e adiou a primeira prova no Windows. Push, PR, merge, tag e release pedem o sim do operador, dado na conversa.

| # | Branch | Entrega | O que falta, na ordem | Fecha com |
|---|---|---|---|---|
| 1 | `m1/d15` | M0 e M1 | CI verde e merge; tag `v0.1.0` do operador | gate, `e2e-linux`, `e2e-wsl`, `instalador-wsl`, `consumidor`; depois da tag, `release-prova` |
| 2 | `m2/d20` | cofre | correção do M2-07; M2-09a (e2e do que já existe); M2-08; M2-09b; M2-10 | A1-M2, A4, A10 parte 1, A12 |
| 3 | `m2/limites` | gate de complexidade, cobertura e tamanho de tipo | um cartão, com ADR; divide o `internal/config` | gate |
| 4 | `m3/d30` | catálogo, PHP, composer | trazer a `main`; M3-FONTES; M3-02, M3-04 a M3-07 | A3, sem os sites |
| 5 | `m3/d31` | serviços, bancos, `ensure`, ociosidade | M3-10 a M3-18 | A10 parte 2, A13 itens 1 a 6 |
| 6 | `m3/d33` | steps, `doctor`, sandbox | M3-20 a M3-23 | A11 parte 2, A17-M3 |
| 7 | `m3/d32` | sites, workers, worktrees | M3-30 a M3-36 | A2 completa, A3, A13 itens 7 a 10 |
| 8 | `m4/d43`, `m4/d41` | remoção; produção e `update` | M4-01 a M4-03; M4-10 a M4-12 | A8, A14; A11 parte 3, A16 |
| 9 | `m5/d50`, `m5/d51` | arquivos e perfil; workstation | M5-01 a M5-04; M5-10 a M5-13 | A8b; A1-M5, A5, A19 |
| 10 | `m6/d60` | notas do Mac | M6-01 | — |

Os cartões do operador (M4-20 a M4-27, M5-20 e M6-02 a M6-05) vêm depois do código de que dependem e pedem a presença dele.

**Cartões novos desta revisão**

| Cartão | O que faz |
|---|---|
| M2-09a | e2e de `identity`, `apply` e `status` no container, o que a `m2/d20` já entrega. Vem antes do M2-08, porque os M2-01 a M2-06 fecharam sem e2e, contra o HARD GATE |
| M2-09b | o resto do M2-09: `capture`, `recipients` e `rotated` |
| M2-LIMITES | `cyclop` 15, `gocognit` 20, tamanho de tipo e arquivo mais curto; cobertura de 90% nos pacotes de lógica que hoje não são medidos; `internal/config` dividido, porque está a 2 linhas do teto |
| M3-FONTES | tira três regressões do M3-03: `python` e `uv` pedidos só por outra ferramenta, perfil que desliga `runtimes`, e `composer.json` que não se lê. Traz o teste da regra 2 da seção 7 |

**Até três cartões ao mesmo tempo** (operador, 2026-12-27), da mesma branch e sem arquivo em comum; o `conduzir.sh preparar` recusa o resto. A integração é uma por vez, com o gate inteiro.

**Por que o ADR entra com o código:** a regra R5 do verificador de governança exige ADR **novo no mesmo PR** que muda `internal/domain`, a raiz de `internal/host` ou o `go.mod`. O `conduzir.sh base` copia o ADR certo no primeiro commit.

## 3. O que falta do operador

Nada disto impede o código dos marcos seguintes, mas sem os três primeiros a governança não protege a `main`:

1. Política de Actions que aceite `pull_request_target`; hoje o `governance` não parte (ADR 0017).
2. `allowed_signers`, hash do `ssh-keygen.exe` e o programa de assinatura (`docs/signing.md`).
3. Regra de proteção da `main` e da tag `v*`, com os checks `gate`, `governance-verifier` e `terms-verifier`.
4. Distro do agente: `create.sh --refresh` e a sonda do vsock.
5. Aceite dos ADRs.
6. Tag `v0.1.0`. Sem release, o passo a passo do README não funciona para ninguém.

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

## 5. ADR de cada entrega, do M2 ao M6

Desenhados e com cartões desde 2026-12-23. Os ADRs estão em `.ai/research/2026-12-23-m2-a-m6-desenho/`. A ordem e o que falta estão na seção 2; os números de linha desta tabela são os antigos.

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
| Recurso pedido sem provider, pacote sem folga, fixture com declaração a mais | seção 7: não integra |

## 7. O que a auditoria de 2026-12-28 ensinou

Sete auditores leram o código e o rodaram. O núcleo está bom; os defeitos vieram do processo. Cada linha virou regra do condutor, do cartão ou da revisão.

| # | O que aconteceu | Regra |
|---|---|---|
| 1 | 63 mil linhas sem CI, e o Windows, a única plataforma de desenvolvimento prometida, nunca provado | PR e CI ao fim de cada branch. Prova que só a CI dá não fica pendente para a branch seguinte |
| 2 | O `config` passou a pedir PHP e `python` antes de existir quem os instale, e o `install` de todos os projetos parava | Pedido novo no `config` entra no mesmo cartão que o provider que o atende. Um teste passa por todo tipo e nome que o `config` emite e exige um provider que o conheça |
| 3 | A fixture do e2e declarava o `acl` e escondia que o site não o pedia | Fixture só declara o que o README manda a pessoa escrever. Dependência do sistema quem pede é o provider, e o caso confere que a máquina começa sem ela |
| 4 | Seis cartões do cofre fecharam sem e2e | O e2e da área nasce com o primeiro cartão que dá para usar, não no fim do marco |
| 5 | Três caminhos de perda de dado no cofre, um deles achado só na auditoria | Cartão que grava ou apaga dado da pessoa traz a tabela estado local × estado do cofre × última aplicação, com um teste por célula. A revisão tenta perder o dado, e a correção ganha revisão nova |
| 6 | Pacote no teto travou um merge por uma linha | Antes de abrir o cartão, o pacote que ele muda tem 10% de folga; sem ela, dividir vem primeiro, em cartão próprio. O teto não sobe para caber |
| 7 | README e SPEC diziam que nada existia | O fechamento de cada branch atualiza o README, seguido à risca por um revisor que não conhece o projeto |
| 8 | PowerShell que roda elevado só tinha teste de texto | Script do Windows é ao menos interpretado no runner antes de o caso que o usa rodar |
| 9 | Sinais do próprio plano estourados: 42% de commits `fix`, 57 arquivos com 3 ou mais correções | Uma auditoria curta, só leitura, antes do PR de cada marco. Achado de perda de dado ou regressão bloqueia; o resto vai para a lista de limpeza |
