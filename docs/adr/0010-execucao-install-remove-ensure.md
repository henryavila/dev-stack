# 0010. Execução de `install`, `remove` e `ensure`

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Arquitetura › Execução do `install`, `remove` e `ensure` (ADR 10), Remoção, Qualidade › Testes (casos de borda), Provas A8, A13, A14, A18; decisões do operador: n.º 13)

## Contexto

O uninstall do mesh não funciona e dá muito erro. A revisão do escopo achou que o `install` não tinha semântica de execução: sem trava global (só o `ensure` travava), sem dizer o que fica quando a ação N de M falha, nem quando o estado é gravado. Um teste do `machine/` ficou preso 2h46 num stub em laço; é o risco de executar processo sem timeout nem limpeza de filhos, que a porta `Exec` do desenho também não previa. Este ADR fixa como as operações que mudam o host rodam, param e retomam, e como a remoção decide o que tirar.

## Decisão

**Trava global.**
- Uma trava por host serializa toda operação que muda o host: `install`, `remove`, `ensure` e os verbos que aplicam ações. `check` não trava.
- A trava usa a porta `Lock` de `internal/host`, e o `state` é o dono dela (ADR 0008).
- Um processo morto não deixa a trava presa: depois de um `install` interrompido, o seguinte roda (A18).
- **Mecanismo** (decidido pelo operador em 2026-12-15, D05-67): `flock(2)` num arquivo do diretório de estado. O kernel solta a trava quando o processo morre, o que cumpre a A18 sem limpar trava velha.
- **Trava ocupada** (decidido pelo operador em 2026-12-15, D05-66): o `ensure` espera, com limite, porque o código do projeto o chama em paralelo (A13); `install` e `remove` falham na hora, dizendo qual operação segura a trava.
- **Chamada aninhada** (decidido pelo operador em 2026-12-15, D05-73): um step ou hook que roda dentro de um `install` ou de um `doctor --fix` pode chamar `devstack ensure` enquanto o pai segura a trava. O pai passa ao filho um token de posse, emitido pelo `state` e válido só para a operação em curso, e o `ensure` com token válido roda sem pedir a trava. O canal do token (variável de ambiente ou descritor herdado) se fixa com o código da trava. As opções descartadas estão no [ADR 0011](0011-cli-publica-como-api.md).
- **Implementado:** a porta `Lock` está em `internal/host`, e a trava com `flock`, em `internal/host/real` (`TestLockContrato`, `TestLockDoisProcessos`). O `install` a segura do começo ao fim, pela `Session` do `state` (M1-11). Ocupada, ele sai `fail` dizendo o comando dono, quando se sabe qual é (`TestInstallTravaOcupada`). A espera do `ensure` e o token de posse ainda não existem (M3).
- **Sinal durante o `install`** (decisão do executor no M1-11, a confirmar no aceite deste ADR): o primeiro sinal cancela a ação em andamento, e o devstack avisa no stderr que espera ela terminar. Um segundo SIGINT, SIGTERM ou SIGHUP não o encerra, porque morrer soltaria a trava com a ação ainda mudando o host. Nos comandos que só leem, o segundo sinal encerra na hora. Prova: `TestInstallSinal` e `TestInstallInterrompidoNoApply`.

**Journal.** O `state` grava cada ação **antes** e **depois** de aplicá-la, por escrita atômica em `~/.local/state/devstack` (ADR 0008).

**Falha no meio.**
- A ação N falha: o plano para ali. Não há rollback nem compensação. **Implementado (M1-11):** cada recurso que sobrou sai `skip` com o motivo (`TestInstallParaNoMeio`), e o estado gravado leva o `install` seguinte ao mesmo fim em cada ponto de queda (`TestInstallMorreNaAcao`, `TestInstallEstadoQueFalha`, `TestInstallFimQueFalha`).
- **Conferência no fim** (decisão do orquestrador no M1-11, a confirmar no aceite deste ADR): aplicar um recurso pode desfazer outro que já saiu `ok`. Se alguma ação foi aplicada, o `install` observa todos os recursos de novo depois do último e antes do `Finish`. O que deixou de estar como o pedido sai `fail`, com o id `confere/<recurso>`; o que não deu para observar sai `unverified`. Nos dois casos o `Finish` não é chamado. Sem ação aplicada, não há segunda observação. **Implementado (M1-11)** (`TestInstallConfereNoFim`).
- **Pasta de projeto que não existe mais** (decisão do orquestrador no M1-11, a confirmar no aceite deste ADR): o item é `warn`, e os outros seguem. Vale a pasta seguinte do mesmo id que existe, e o aviso diz qual (M1-LIMPEZA-3, `TestInstallWorktreeQueSumiu`); sem ela, o projeto é pulado. A dica manda registrar a pasta nova. Se todos sumiram, o resultado é o do registro vazio. Pasta sem permissão ou ilegível, e `devstack.toml` ausente numa pasta que existe, continuam impedindo o `install`. **Implementado (M1-11)** (`TestInstallPastaQueSumiu`).
- O journal diz o que foi feito. O próximo `install` recalcula o plano a partir do **observado**, não do journal.
- Ação `destructive` nunca roda sozinha numa retomada: o plano recalculado não a aplica sem o pedido explícito de quem roda.

**Origem de um recurso** (gravada no estado do host, ADR 0008):

| Situação no journal e no host | Origem |
|---|---|
| `create` com "antes" e "depois" | criado |
| `create` com "antes" e sem "depois" (interrompido) | criado |
| ação que falhou com `host.ErrNoRoot`: o comando não rodou (M1-LIMPEZA-3) | a de antes do `Begin`; sem nenhuma, fica sem |
| ação que falhou com `domain.ErrNeedsUser`: só anda com a pessoa, e parte dela pode já ter sido feita (M1-33). O item sai `action` (`TestInstallParaNoMeio`, `TestOrigemDoQueEsperou`) | a de qualquer falha: `create` é criado, e o resto mantém a que tinha |
| `start` ou `rewrite` interrompido | mantém a origem que o recurso já tinha |
| recurso já igual ao desejado, sem entrada no journal | adotado |

**Timeout.** Toda chamada da porta `Exec` tem limite. Estourar o limite ou cancelar encerra o processo e toda a árvore de filhos.
- **Sem padrão implícito** (decidido pelo operador em 2026-12-15, D05-68): cada chamada declara o seu limite, e o provider o declara junto com os comandos de observação ([ADR 0003](0003-efeitos-executor-so-leitura-e-sandbox.md), D05-36). **Implementado no D06:** `host.Call.Limit`, sem valor padrão, e `host.ErrNoLimit`, que toda implementação devolve com `Limit <= 0` antes de rodar; o fake do `testkit` e o `host/real` provam a recusa com a mesma tabela (`TestExecContrato`), e o `host/real`, o encerramento no limite sem root (`TestExecEncerraArvore`).
- **Chamada de root** (decisão do orquestrador em 2026-12-27, no M1-03, a confirmar no aceite deste ADR). A árvore inteira só tem encerramento garantido sem root. Com root, o devstack não manda sinal nenhum, e quem age é o `timeout` do [ADR 0026](0026-nucleo-do-m1.md), item 3, que roda como root. A premissa anterior, de que o processo comum não pode mandar sinal ao sudo, era falsa (M1-PROD): medido com o sudo 1.9.17p2, ele roda com o uid real da pessoa e aceita o sinal dela. O SIGKILL o mata com o comando de root ainda vivo, e a trava era solta com ele mudando o host. O Ctrl+C do terminal também não chega ao sudo, porque cada processo roda em grupo próprio (`TestRootSemSinal`).
  - **Limite aceito:** o SIGTERM vai ao grupo, mas o SIGKILL do `--kill-after` pode não alcançar um neto que ignora o SIGTERM, e ele sobrevive ao limite. Com o `timeout` do GNU, acontece quando o comando morre no SIGTERM e o neto não; com o do uutils, sempre.
  - **Cancelamento:** não interrompe o comando. Ele termina sozinho, ou pelo `timeout` no limite, e só então o `Run` volta, porque quem chamou soltaria a trava com ele ainda mudando o host (`TestExecRootCancelado`). O teto é o limite da chamada mais 10 segundos, contados do começo; se ele passar e o processo estiver vivo, o erro diz isso com o pid (`TestRootSemSinal`).
  - **Conferência do sudo:** o `sudo -n true` também não recebe sinal. Ele não muda o host; o teto dele é o menor entre o limite da chamada e 10 segundos, e, passado o teto, o erro traz o pid e o comando não roda (`TestConferenciaPresa`).
  - **Comando que não rodou:** o `timeout` diz isso com 125, 126 ou 127, e os três voltam como erro, com o código e o stderr no `Result`. Um comando de root que saia por conta própria com um deles também é lido como erro (`TestExecRootNaoRodou`).
- **Chamada com terminal** (`host.Call.TTY`, [ADR 0031](0031-cofre.md), item 8). O processo tem de ficar no grupo do terminal para ler dele, e por isso não ganha grupo próprio.
  - **Limite aceito:** no limite ou no cancelamento, o SIGTERM e o SIGKILL vão só ao processo, e um neto dele pode sobreviver.
  - **Limite aceito:** programa que toma o primeiro plano do terminal e é encerrado no limite não o devolve, e a pergunta seguinte fica sem terminal.
  - **Implementado no M2-03,** em `internal/host/real`: os três fluxos ligados a `/dev/tty`, sem captura da saída, e o estado do terminal devolvido no fim (`TestExecTTY`); o encerramento no limite (`TestExecTTYLimite`); `Stdin`, `Root`, a porta de leitura e a máquina sem terminal recusados antes de rodar (`TestExecTTYRecusa`).

**Remoção** (o comando `remove` chega no M4; `project remove` também):
1. Só remove o que a devstack criou, registrado no estado do host com a origem e o hash do que foi escrito.
2. Nada sai sem plano: `remove` mostra o plano, e aplicar exige `--apply`.
3. Contagem de referências: item pedido por outro projeto registrado ou pelo perfil pessoal não sai.
4. Pacotes apt, dados (bancos, diretórios de dados de serviço) e recursos com origem "adotado" nunca saem por padrão: exigem flag própria e confirmação por item.
5. `file` só sai se o hash bater. Editado à mão, a devstack avisa e mantém.
6. Todo provider com `Apply` de criação tem a remoção testada no contrato, ou declara que não remove. O harness de contrato do `testkit` lista os providers registrados e recusa o que não tiver nenhum dos dois, desde o primeiro provider (M1).
7. Remover é idempotente e continua depois de uma falha, com um relatório único no fim.

A diferença é intencional: o `install` para na primeira falha, porque a ação seguinte pode depender dela; o `remove` continua, porque tirar um item não depende de tirar outro, e parar no meio deixaria mais resto.

**Decisões de 2026-12-22**

- **Fim da árvore de processos** (decidido pelo operador em 2026-12-22, D05-69): cada processo roda em grupo próprio. No limite, o devstack manda SIGTERM ao grupo, espera 5 segundos e manda SIGKILL. **Implementado no M1-03,** em `internal/host/real`: `TestExecEncerraArvore` prova que o neto morre, também o que ignora o SIGTERM, e `TestExecTermAntesDoKill`, que ele tem tempo de terminar. Os 5 segundos correm inteiros, mesmo quando o líder do grupo já morreu. O processo que sai do grupo por conta própria (`setsid`) não é alcançado. Isso vale sem root; os limites da chamada de root estão em "Timeout", acima.
- **Flags de remoção** (decidido pelo operador em 2026-12-22, D05-88): `--include-packages`, `--include-data` e `--include-adopted`, mais a confirmação por item no TTY; sem TTY, recusa. Valem também para o `destructive` na retomada. Um ADR do M4 as acrescenta à CLI pública do 0011, quando o `remove` for desenhado.

## Como é verificado

| O quê | Prova | Marco |
|---|---|---|
| Retomada, origem e `destructive` | A18: processo morto entre aplicar e gravar; o `install` seguinte converge, `create` interrompido fica "criado", `rewrite` sobre adotado fica "adotado", nada `destructive` roda | M1 |
| Timeout da árvore de processos | caso de borda: processo sem root que trava e cria filhos é encerrado inteiro (`TestExecEncerraArvore`, em `internal/host/real`) | existe desde o M1-03 |
| Trava com `ensure` concorrente | A13 (3): dois `ensure` ao mesmo tempo não duplicam | M3 |
| Trava ocupada: o `install` falha na hora | `TestInstallTravaOcupada` e `TestInstallSinal` | existe desde o M1-11 |
| Trava ocupada: o `ensure` espera, e o aninhado usa o token de posse; o `remove` falha | testes do `state` e do `app` | M3 e M4 |
| Remoção por referência, apt e dados, idempotência | A8 | M4 |
| Adotado não sai sem flag | A14 | M4 |
| `file` editado à mão fica | A8b | M5 |
| Provider sem remoção nem declaração | harness de contrato do `testkit` | existe desde o D06 (`testkit.Contract`, passo 2; `TestRemocao`) |

Existem o do provider sem remoção (D06), o do timeout (M1-03) e o da trava ocupada no `install` (M1-11); os outros nascem com o código que provam.

## Consequências

- Um `install` interrompido se conserta rodando `install` de novo; não há comando de reparo.
- Sem rollback, uma falha pode deixar o host num meio-termo até o próximo `install`. É aceito: o observado é a verdade, e o rollback do mesh era uma fonte de erro.
- A trava impede dois `install` paralelos, inclusive de projetos diferentes. Operações longas bloqueiam o `ensure` que o código do projeto chama.
- Remover fica conservador: o que a devstack não sabe que criou nunca sai sem pedido explícito.

## Alternativas descartadas

- **Rollback transacional:** muitos recursos não têm desfazer seguro (pacote apt, banco); compensar errado é pior que parar.
- **Retomar pelo journal, sem observar:** o host muda entre as execuções; o journal diz o que foi tentado, não o que existe.
- **Trava por recurso:** dois planos concorrentes podem disputar o mesmo serviço único; uma trava global é simples e suficiente para uma máquina de dev.
- **Remover pelo desejado, sem origem nem hash:** a devstack não saberia separar o que criou do que já existia ou foi editado à mão.
- **Todos esperarem a trava** (D05-66): esconderia um `install` travado.
- **Arquivo com PID** (D05-67): pede detectar PID morto e reuso de PID.
- **Um limite padrão global para o `Exec`**, por exemplo 10 minutos (D05-68): mais simples e mais fácil de errar.

## Em aberto

Nenhum item.
