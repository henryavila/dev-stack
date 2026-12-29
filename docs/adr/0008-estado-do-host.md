# 0008. Estado do host: registry, journal, proveniência, origem, lock do host e dono único

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Arquitetura, Regras de código; Execução do `install`, `remove` e `ensure`; O arquivo do projeto, serviços únicos; Remoção; Decisões por padrão)

## Contexto

O uninstall do mesh não funciona e dá muito erro. No mesh, o menu e o auto-update gravavam o mesmo `config.env`, que o zsh lia com `set -u`; todo login quebrou (AP-14). O motor antigo também gravava estado dentro do projeto (`storage/dev-stack/run.mode`).

Uma operação que morre no meio precisa deixar rastro suficiente para a próxima convergir sem destruir nada, e um recurso que já existia antes do devstack (criado por outro instalador) não pode ser tratado como criado por ele.

## Decisão

**Lugar.** Todo o estado do host fica em `~/.local/state/devstack`. Nada de estado dentro do projeto.
- **Raiz por `XDG_STATE_HOME`** (decidido pelo operador em 2026-12-15, D05-61): o `cmd` lê `XDG_STATE_HOME` (padrão `~/.local/state`) e passa ao `state`, pelo construtor, a raiz `devstack` dentro dessa pasta; a leitura de ambiente fica no `cmd` (AP-2). Onde este ADR diz `~/.local/state/devstack`, vale a raiz resolvida assim. **Implementado:** o `state` recebe a raiz por `state.New` (M1-09), e o `cmd` lê a variável, ignorando o caminho relativo (M1-10, `TestBinarioPastaDoEstado`).

**Dono único.** Só o pacote `internal/state` escreve nesse diretório, com escrita atômica. Os outros pacotes leem e pedem mudanças pela API dele. `state` importa só `domain` e as interfaces de `host`.
- **O que o D06 entrega do `state`** (decidido pelo operador em 2026-12-15, D05-103, `state` no D06): só a interface, declarada no ADR 0023 com as outras assinaturas do D06. Nenhuma implementação até o D12, que traz registry, journal, origem e trava global (escopo). O cartão condicional do `state` sai da leva do D06.
- **Lint do AP-14** (decidido pelo operador em 2026-12-15, D05-27): o lint que recusa escrita no diretório do estado fora de `state` entra num cartão de gate próprio, com fixtures negativas, na mesma leva do D06, junto com os outros lints do D01 ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). **Implementado** no cartão de lints do D06: o L-AP14 do `gatelint` ([ADR 0024](0024-analisador-proprio-do-gate.md)) recusa literal de texto que contém `.local/state` em `.go` que não é teste, fora de `internal/state`, de `cmd/devstack` (que monta a raiz padrão, D05-61) e do próprio `gatelint`. O lint vê o caminho, não a escrita: ler o diretório fora do `state` também é achado, e o caminho chega aos outros pacotes pela API do `state`. **O que deixa passar:** o caminho montado aos pedaços (`".local" + "/state"`) ou vindo de fora (variável de ambiente, argumento), e o literal num teste.

**O que o `state` guarda:**

| Item | Conteúdo |
|---|---|
| Registry | projetos registrados por `devstack project add <pasta>`: a pasta e o `project.id` |
| Journal | cada ação, registrada antes e depois de aplicar |
| Proveniência | por recurso: a origem e o hash do que o devstack escreveu |
| Lock do host | a versão escolhida de cada serviço que só existe uma vez por máquina |

**Identidade do projeto** = pasta registrada + `project.id`. O remoto git não identifica (a app-a e a app-b dividem o mesmo remoto). Worktrees são checkouts do mesmo projeto; cada uma vira uma instância de worker, com o isolamento que o ADR de worker (M3) fecha.

**Origem.** Vocabulário tipado com dois valores, "criado" e "adotado", definido uma vez em `domain` (AP-5):
- só uma ação `create` com "antes" e sem "depois" no journal vale como "criado";
- qualquer outra ação interrompida (`start`, `rewrite`) mantém a origem que o recurso já tinha;
- recurso que já estava como o desejado, sem entrada no journal, ganha "adotado". É a adoção genérica: o `install` a faz, sem comando próprio, para qualquer instalador anterior.

**Lock do host.** Para um serviço único por máquina, o `resolve` calcula a interseção das faixas de todos os pedidos:
- versão instalada dentro da interseção: usa a instalada;
- nenhuma instalada: instala a maior versão disponível na interseção e a grava no lock do host;
- sem interseção: o `install` para e explica quem pediu o quê;
- nunca migra dados entre versões maiores sozinho.

**Remoção.** O `state` guarda o que estas regras precisam:
1. Só sai o que o próprio devstack criou, com origem e hash registrados.
2. Nada sai sem plano: `remove` mostra o plano e aplicar exige `--apply`.
3. Contagem de referências: item pedido por outro projeto registrado ou pelo perfil pessoal não sai.
4. Pacotes apt, dados e recursos "adotados" nunca saem por padrão: exigem flag própria e confirmação por item.
5. Arquivo só sai se o hash bater; editado à mão, o devstack avisa e mantém.
6. Todo provider com `Apply` de criação tem a remoção testada no contrato ou declara que não remove ([0012](0012-estrategia-de-testes.md)).
7. Remover é idempotente e continua depois de uma falha, com um relatório único no fim.

A trava global e a retomada pelo journal são do ADR 0010.

**Decisões de 2026-12-22**

- **Formato** (decidido pelo operador em 2026-12-22, D05-60): JSON, um arquivo por item da tabela, com um campo `schema`. Só o pacote `state` migra de uma versão para outra. **Implementado (M1-09)** para `projects.json`, `journal.json` e `origins.json`, com `schema` 1: arquivo cortado, com chave repetida ou de outra caixa, com campo ou valor desconhecido ou de outro schema é erro e fica como estava (`TestArquivoRuim`). Registro de `projects.json` com pasta ou pasta git comum não normalizada (`/a/`, `/a/../b`) também é erro. O `schema` é conferido antes das chaves: o arquivo de um formato maior é dito pelo número dele (`TestSchemaAntesDasChaves`). O arquivo do lock do host ainda não existe.
- **`project.id` repetido** (decidido pelo operador em 2026-12-22, D05-62): o `project add` recusa o segundo registro com o mesmo id em outra pasta que não seja worktree do mesmo repositório. **Implementado (M1-09)** em `Session.AddProject`, pela pasta git comum (`TestAddProject`), e no comando `project add` (M1-10, `TestBinarioWorktree`).
- **Uma pasta, um registro** (decidido pelo orquestrador em 2026-12-27, M1-09): registrar a mesma pasta com `project.id` novo troca o id e a pasta git comum do registro dela, no mesmo lugar, salvo se o id novo já é de outra pasta que não é worktree do mesmo repositório. Dois registros da mesma pasta fariam o projeto conflitar consigo mesmo na união; um `projects.json` que já os traga é erro. **Implementado (M1-09)** (`TestAddProjectTrocaID`, `TestArquivoRuim`).
- **Pasta git comum do mesmo registro** (decidido pelo orquestrador, M1-LIMPEZA-GO): registrar a mesma pasta com o mesmo id e outra pasta git comum, não vazia, atualiza o registro; vazia não apaga a que há, e o registro igual não grava nada. Se uma worktree registrada com o mesmo id deixar de casar com a nova, é o erro de id repetido, sem gravar, salvo se o `.git` dela já aponta para a nova ("Principal movido", abaixo). Vale no lugar do "repetir a mesma pasta não faz nada" do [ADR 0026](0026-nucleo-do-m1.md), item 6. **Implementado** (`TestAddProjectPastaGit`).
- **Projeto que mudou de pasta** (decidido pelo orquestrador, M1-LIMPEZA-3): o `project add` de um id registrado noutra pasta que **não existe mais** tira esse registro e põe o novo; os recursos e as origens continuam. Só o "não existe" conta: sem permissão ou qualquer outro erro mantém a recusa. Entre worktrees, só saem as que sumiram, e a que sobrou e vinha primeiro continua primeiro. Um link pendente, na pasta ou acima, também mantém o registro (decisão do executor). **Implementado** (`TestAddProjectPastaQueSumiu`, `TestAddProjectTrocaInterrompida`).
- **Principal movido** (decidido pelo orquestrador, M1-LIMPEZA-3-fix2): um registro vivo do mesmo id com outra pasta git comum só deixa de barrar quando a pasta dele é hoje worktree do repositório que se registra: `<pasta>/.git` é um arquivo comum cuja única linha, `gitdir: <caminho>` (relativo é resolvido a partir da pasta), aponta para dentro de `<pasta git comum nova>/worktrees/`. Aí o registro dele recebe a pasta git nova, na mesma gravação. Arquivo ausente, ilegível, pasta no lugar dele, texto fora do formato ou caminho de outro repositório barram, também com o principal ausente ou o disco desmontado: um clone alheio não entra. Se barra e a pasta git comum do registro vivo não existe mais, a dica manda rodar `git worktree repair` no repositório movido e registrar de novo. **Implementado** (`TestAddProjectWorktreeReligada`, `TestAddProjectGitPasta`, `TestAddProjectRecusaNaoReliga`, `TestProjectAddDicaDoRepair`, `TestBinarioRepoMovido`, `TestBinarioRepoMovidoSemRepair`, `TestBinarioCloneAlheio`).
- **Ação sem root** (decidido pelo orquestrador, M1-LIMPEZA-3): a ação que falhou com `host.ErrNoRoot` não rodou, e a origem volta a ser a de antes do `Begin`; um `create` sem `sudo` não deixa "criado". Vale sobre o resultado do `Apply` inteiro: se o provider mudou algo antes do comando de root, o recurso é depois "adotado", e não sai sozinho. Uma queda antes de o `Done` chegar ao disco ainda deixa a ação aberta, retomada como interrompida. **Implementado** (`TestDoneSemRoot`, `TestDoneSemRootInterrompido`).
- **Retenção do journal** (decidido pelo operador em 2026-12-22, D05-63): ficam as entradas da última operação completa e de todas as incompletas. **Implementado (M1-09)** em `Session.Finish`, na forma do [ADR 0026](0026-nucleo-do-m1.md), item 6: ficam as entradas da operação atual e as que não terminaram bem, de qualquer operação (`TestFinishPoda`).

## Como é verificado

- **Imports do `state`:** o `depguard` (regras `state` e `state-test` do `.golangci.yml`) já existe.
- **Dono único (AP-14):** o L-AP14 do `gatelint`, nos passos "gatelint" do gate. Existe (cartão de lints do D06). Os testes provam o literal recusado num pacote qualquer e aceito em `internal/state`, em `cmd/devstack`, no `gatelint` e em teste, e desligar a regra ou uma exceção derruba o teste.
- **Origem e retomada:** **implementado (M1-09)** em `internal/state`: `TestResolveOpen` tem a tabela da retomada, `TestDone` a origem por efeito, e `TestQuedaEmCadaEscrita` interrompe um `install` em cada escrita, e a retomada em cada escrita dela, e confere que o que já existia nunca fica "criado" e que a `Session` recusa gravar depois de uma escrita que falhou; a prova A18 (M1) mata o processo entre aplicar e gravar.
- **Remoção:** o harness de contrato do `testkit` (D06) recusa provider sem remoção testada nem declaração; as provas A8 (M4), A8b (M5) e A14 (M4, adoção).
- **Lock do host:** a prova A13, itens 4 e 5 (M3).

## Consequências

- `remove` fica seguro por construção: sem registro de origem, nada sai.
- A migração do `machine/` não precisa de comando de adoção; o `install` adota o que já está igual.
- Todo provider paga o custo de declarar hash e origem do que escreve.
- O `state` é ponto único de escrita: precisa de API estável para quem lê, e mudar o formato dele exige migração.
- Recurso adotado fica no host depois de um `remove` sem flag. É o limite aceito.

## Alternativas descartadas

- **Estado dentro do projeto:** some com `git clean`, se mistura com worktrees e é o que o motor antigo fazia.
- **Cada provider com o seu arquivo de estado:** volta aos dois escritores do AP-14.
- **Remover pelo observado, sem proveniência:** remove o que outro instalador criou.
- **Comando `adopt` explícito:** descartado pelo operador; a adoção genérica no `install` cobre qualquer instalador.
- **Remoto git como identidade:** a app-a e a app-b dividem o remoto.
- **Ignorar `XDG_STATE_HOME`** (D05-61): o estado ficaria fora do lugar que o usuário configurou.
- **O `state` ler `XDG_STATE_HOME` ele mesmo** (D05-61): leitura de ambiente fora de `cmd` e `config` (AP-2).
- **O mínimo do `state` já no D06** (D05-103), como o construtor com a raiz e a escrita atômica: código sem consumidor até o D12, escrito antes do desenho do journal.

## Em aberto

Nenhum item.
