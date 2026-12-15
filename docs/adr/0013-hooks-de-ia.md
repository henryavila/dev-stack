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

## Como é verificado

- **Os dois verificadores ainda não existem.** O D08 os entrega, pelo delegate, com as fixtures negativas.
- **Hoje:** o limite do status e do índice é cumprido à mão (`placement.md`); o `check-governance` já recusa desligar controle sem ADR; o `golangci-lint` com `nolintlint` exige linter e motivo em todo `//nolint`.
- **Depois do D08:** o gate (ADR 0014) roda os dois em todo commit, push e PR; as fixtures negativas provam que cada regra dispara.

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

1. **Linguagem e lugar.** Opções: (a) bash em `scripts/`, chamado pelo `gate.sh` como os `check-*`; (b) Go, num binário de ferramenta. Recomendação: (a), porque o gate e os hooks já são bash e os verificadores leem texto. Custo: limite de 400 linhas e testes em `scripts/*_test.sh`. Risco de (b): uma raiz de pacote nova no `gate-packages.txt` e um ADR.
2. **Exceção legítima.** Um `//nolint` com ADR no mesmo diff é aceito pelo verificador de governança. Recomendação: o `adversarial-review` aceita a mesma exceção, pelo mesmo critério (ADR novo no diff), para os dois não divergirem. Custo: reler a regra do R3. Risco de não aceitar: o agente aprende a contornar o hook.
3. **Hook do Claude Code.** O repositório ainda não tem `.claude/settings.json`. Recomendação: hook pós-edição que chama o mesmo script com o arquivo editado; o caminho do hook entra como caminho de governança (já é: `.claude/`).
4. **Saída para humano.** Schema 1 é JSON. Recomendação: os dois aceitam `--json` e, sem ele, imprimem `caminho: mensagem` como os `check-*`, para o gate ficar legível.
