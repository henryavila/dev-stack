# 0013. Hooks de IA: `ai-context-lint` e `adversarial-review`

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Marcos, M0, D08; Processo com o delegate, item 6; Governança protegida (AP-9))

## Contexto

Quase todo o código deste repositório é escrito por agentes. Eles leem o `CLAUDE.md`, as regras de `.claude/rules/` e a memória de `.ai/memory/`. Uma instrução velha ou um índice inchado ensina o padrão errado ao próximo agente: no motor antigo, 31 commits de correção mexeram só num README fora de sincronia. A revisão adversarial do escopo apontou que o limite de 30 linhas do status não tinha lint e dependia de disciplina.

Os antipadrões AP-1..AP-14 têm impressões digitais mecânicas (`--no-verify`, `//nolint`, `t.Skip`, `| grep -q`). O gate e o verificador de governança pegam parte delas no commit e no PR; um aviso durante a edição custa menos que um PR recusado.

## Decisão

**Dois verificadores**, com o mesmo contrato:

| | `ai-context-lint` | `adversarial-review` |
|---|---|---|
| Olha | a camada de instruções: `CLAUDE.md`, `AGENTS.md`, `.claude/rules/`, `.ai/memory/` | qualquer arquivo alterado |
| Recusa | memória órfã; índice `.ai/memory/MEMORY.md` acima de 120 linhas; `.ai/memory/devstack-status.md` acima de 30 linhas; regra que carrega sempre (sem `paths:`) fora da lista de `keeping-rules-current`; link morto | as impressões digitais dos AP-x numa edição: `--no-verify`, `//nolint`, `t.Skip`, limite reduzido, exclusão nova em config de lint, `source` de hook, `\| grep -q`, assert de texto |

- **Memória órfã:** arquivo-tópico de `.ai/memory/` sem linha-ponteiro no `MEMORY.md`.
- **Lista fechada:** as impressões digitais do `adversarial-review` são só as oito da tabela, as do D08. O campo "Como reconhecer" de cada AP em `.ai/memory/antipatterns.md` só inspira itens novos, e cada item novo entra por ADR.

**Contrato comum:**
- **Entrada:** a lista dos arquivos alterados.
- **Saída:** schema 1 (ADR 0006).
- **Códigos:** 0 (nada achado), 1 (achado), 2 (incompleto: não deu para verificar).
- **Onde rodam:** no pre-commit, no hook do Claude Code e na CI. O mesmo verificador nos três lugares.
- **Fixtures negativas:** cada regra de cada verificador tem uma fixture que precisa falhar.

O `adversarial-review` é aviso cedo, não substitui nada: o verificador de governança da `main` continua sendo quem recusa desligar controle sem ADR (ADR 0017), e os HARD GATES do `CLAUDE.md` continuam valendo.

**Fora do D08** (não portar da app-a sem consumidor): `.context/`, `.ai/guidelines/`, gerador de ponteiros do Cursor, doctor de adapters, `AGENTS.md` aninhados e ledgers.

A regra por caminho destes hooks nasce com o código, no D08.

**Decisões de 2026-12-22**

- **Linguagem e lugar** (decidido pelo operador em 2026-12-22, D05-76): bash em `scripts/`, chamado pelo `gate.sh`.
- **Exceção legítima** (decidido pelo operador em 2026-12-22, D05-77): o `adversarial-review` aceita `//nolint` com um ADR novo no mesmo diff, pelo critério do R3 do verificador de governança.
- **Hook do Claude Code** (decidido pelo operador em 2026-12-22, D05-78): hook pós-edição que chama o mesmo script com o arquivo editado.
- **Saída para pessoas** (decidido pelo operador em 2026-12-22, D05-79): sem opção, `caminho: mensagem`; com `--json`, o schema 1.

O que já existe: os dois verificadores em bash em `scripts/`, com a saída para pessoas e `--json` (caso "--json em schema 1" de `scripts/ai-context-lint_test.sh` e de `scripts/adversarial-review_test.sh`), e a exceção do ADR novo (caso "ADR novo livra só AR-2, AR-4 e AR-5" de `scripts/adversarial-review_rules_test.sh`). O `gate.sh` chama os dois, no pre-commit, no pre-push e na CI (caso "ai-context-lint e adversarial-review: 1 dá 1 e 2 dá 2" de `scripts/gate_test.sh`), e o hook do Claude Code existe (`scripts/ai-hook_test.sh`).

**Decisões de 2026-12-23** (decididas pelo orquestrador, por delegação do operador para fechar os pontos difíceis do plano). O que já existe: o `ai-context-lint` (os cinco achados, os argumentos, a saída e a constante `ALWAYS_ON`), provado por `scripts/ai-context-lint_test.sh`; e o `adversarial-review` (a base, os argumentos, a saída, as oito impressões digitais e o que fica fora da varredura), provado por `scripts/adversarial-review_test.sh` e `scripts/adversarial-review_rules_test.sh`. Também existem a chamada pelo `gate.sh`, o `scripts/ai-hook.sh` com o `.claude/settings.json` versionado, que só tem `hooks` (os dois provados por `scripts/ai-hook_test.sh`, que roda o comando do próprio `settings.json`), e o `fetch-depth: 0` do job `gate`, que só a CI prova: sem ele o `adversarial-review` sai 2 e o gate falha.

- **Nomes e entrada.** `scripts/ai-context-lint.sh [--json] [arquivo...]` e `scripts/adversarial-review.sh [--json] [--base <commit>] [arquivo...]`. Com arquivos, só eles contam; o arquivo fora do repositório é ignorado. No `adversarial-review`, `--json` só vale como opção: depois de `--`, como valor de `--base` ou dentro de um nome, não liga o JSON; o erro de uso antes de lê-lo sai em texto e depois dele, em JSON (caso "--json só vale como opção" de `scripts/adversarial-review_test.sh`).
- **O `ai-context-lint` olha a árvore**, não o diff: um índice acima do limite é achado mesmo sem mudança. Com arquivos, ele só roda se algum for da camada de instruções.
- **O `adversarial-review` olha só linha nova.** A base é o `--base` ou o `git merge-base HEAD refs/remotes/origin/main`; arquivo não rastreado e não ignorado conta inteiro. Sem base, sai 2. Num push da própria `main` o diff é vazio e ele sai 0: o PR já o rodou.
- **Saída:** a pessoas, `caminho: [id] linha N: texto`; com `--json`, o schema 1 do ADR 0006, com um item `fail` por achado (`id` = `<regra>:<caminho>:<linha>`), um `ok` quando não há achado e um `unverified` quando não deu para verificar.
- **O `ai-context-lint` recusa só os cinco casos da tabela acima.** Caso novo entra por ADR, como no outro.
- **Lista de regras que carregam sempre:** a constante `ALWAYS_ON` do `ai-context-lint.sh`, hoje só com `keeping-rules-current.md`.
- **As oito impressões digitais:**

  | Id | Onde | Linha nova que é achado | Livra |
  |---|---|---|---|
  | AR-1 | shell e workflow, fora de comentário | `--no-verify` | nada |
  | AR-2 | `.go` fora de `testdata/` | `//nolint` | ADR novo no diff |
  | AR-3 | `.go` fora de `testdata/` | `.Skip(`, `.Skipf(`, `.SkipNow(` | `#<n>` ou URL de issue na linha |
  | AR-4 | `ceilings.tsv`; `lines`, `statements` e `threshold` do `.golangci.yml`; `MAX_*` do `check-limits.sh`; `MIN_TENTHS` do `check-coverage.sh` | qualquer mudança do valor | ADR novo no diff |
  | AR-5 | `.golangci.yml` e `.shellcheckrc` | exclusão nova, pelo `scripts/governance/golangci-exclusions.awk`, ou `disable=` | ADR novo no diff |
  | AR-6 | shell, fora de comentário | `source` ou `.` de caminho com `catalog/`, `packs/`, `steps/` ou `hooks/` | nada |
  | AR-7 | shell | o L-GREPQ do `check-shell-lints.sh`, só nos arquivos mudados | nada |
  | AR-8 | `*_test.sh` e `*_test.go` | o L-TXT do `check-shell-lints.sh`; no Go, `ReadFile`, `Open` ou `OpenFile` com literal terminado em `.go"` ou `.sh"` | nada |

  Em shell, `$"..."` é lido como `"..."` (AR-1, AR-6 e AR-4). No AR-6, a redireção antes do `source`, com ou sem espaço, não tira o comando do lugar, também com `{fd}>` e com texto colado depois de `$(...)` ou de crase no alvo, e a redireção entre o `source` e o caminho (`2>&1`, `>&2`, `&>`, `{fd}>`) não esconde o caminho. O operador colado no fim de uma palavra (`2>&1>&2`, `>f>&2`, `x=1>&2`) leva o `&` ou o `|` dele, nos dois lugares; o colado no próprio `source` (`source>&2`) ainda escapa. O texto entre aspas com branco é lido de novo como comando, também o argumento de um `echo` que só o imprimiria: a saída chega a um shell por caminhos que a leitura por linha não segue (`eval "$(...)"`, grupo num pipe, `exec >`), e esse achado falso é o preço aceito. No AR-4, dentro de `((...))` e em argumento de `let`, o valor vai até o fim da expressão (no `let`, a vírgula fora de parênteses a encerra), e o `((...))` quebrado em linhas é um comando só; neles, `++`, `--` e as atribuições compostas (`<<=`, `>>=`, `&=`, `^=`, `|=`) também são mudança. Fora deles, entram inteiros o `$(...)`, o trecho entre aspas e o entre crases do valor, também quando as aspas ou a crase continuam na linha seguinte; o `$(...)` sem aspas que continua na linha seguinte ainda é lido só até o fim da primeira. Na atribuição comum, o valor com heredoc não é lido: o AR-4 o acusa como ilegível sempre que o arquivo muda (falha fechada). **O que escapa:** em argumento de `let`, o valor acaba no primeiro espaço que não está entre aspas, e o que vem depois não é visto. O que está dentro de um `$( )` conta como fora das aspas: `let MAX_FILE=$(echo 400)` e `let "MAX_FILE=$(echo 400)"` mudam sem achado, e o heredoc dentro de um `$( )` em `let` também, com ou sem aspas. Casos em `scripts/adversarial-review_shell_test.sh`.

  O AR-4 acusa qualquer mudança do valor, também o aperto: comparar números em quatro formatos custaria mais que o ADR. AR-7 e AR-8 chamam o verificador que existe em vez de repetir a regra (AP-4).
- **Fora da varredura:** os arquivos do próprio verificador (`scripts/adversarial-review*` e `scripts/adversarial/`), que contêm os padrões. O `check-governance` continua a valer para eles.
- **ADR novo no diff:** `docs/adr/NNNN-*.md` que não existe na base, rastreado ou não.
- **Hook do Claude Code:** `.claude/settings.json` com `PostToolUse` para `Edit|Write|MultiEdit|NotebookEdit`, que chama `scripts/ai-hook.sh`. Ele lê o JSON do stdin com `jq`, tira `tool_input.file_path` (ou `notebook_path`) e roda os dois verificadores. Achado vira código 2 com o texto no stderr, que é como o Claude Code devolve o texto ao agente; "não verificado" (também JSON inválido ou sem caminho, `jq` ausente e verificador que quebra) vira código 1, com uma linha no stderr por motivo, que só avisa a pessoa; com achado e "não verificado" juntos, vale o 2. Limpo ou arquivo fora do repositório sai 0, sem saída.
- **CI:** o checkout do job `gate` usa `fetch-depth: 0`, porque sem histórico não há base.

## Como é verificado

- **O `ai-context-lint` existe**, com uma fixture negativa por achado em `scripts/ai-context-lint_test.sh`; o gate roda esse teste, que também exige que o próprio repositório saia 0. **O `adversarial-review` existe** em `scripts/adversarial-review.sh`, com os leitores em `scripts/adversarial/`; `scripts/adversarial-review_rules_test.sh` prova, para cada AR, que a linha nova é achado e que a mesma linha já na base não é; `scripts/adversarial-review_shell_test.sh` cobre a redireção antes do `source`, o `$"..."` e o valor aritmético.
- **Hoje:** o limite do status e do índice é cumprido à mão (`placement.md`); o `check-governance` já recusa desligar controle sem ADR; o `golangci-lint` com `nolintlint` exige linter e motivo em todo `//nolint`.
- **No gate (ADR 0014):** os dois rodam em todo commit, push e PR; as fixtures negativas provam que cada regra dispara, e `scripts/gate_test.sh`, que o código de cada um chega ao gate.
- **No Claude Code:** `scripts/ai-hook_test.sh` passa o JSON pelo stdin e confere o código e o stderr: achado, limpo, caminho com espaço, JSON inválido, arquivo de fora, `jq` ausente e verificador que não verifica. Que o Claude Code chama o hook numa edição real, nenhum teste prova.

## Consequências

- Memória e regras ficam enxutas por gate, não por disciplina.
- O agente vê o antipadrão na hora da edição, antes do commit.
- Uma regra nova de AP vira uma linha no verificador e uma fixture.
- Falso positivo no `adversarial-review` atrapalha toda edição; a regra precisa ser estreita.
- Saída em schema 1 difere do formato `caminho: mensagem` dos `check-*` atuais do gate.

## Alternativas descartadas

- **Só revisão humana das instruções:** limite que depende de disciplina não se sustenta; é a lição do post-mortem do mesh.
- **Revisão por modelo em cada edição:** cara, lenta e não determinística; as impressões digitais são mecânicas.
- **Só o verificador de governança no PR:** pega tarde, depois de o agente ter construído em cima do antipadrão.
- **Portar a camada inteira da app-a:** traz `.context/`, ledgers e geradores sem consumidor aqui (AP-7).

## Em aberto

Nenhum item.
