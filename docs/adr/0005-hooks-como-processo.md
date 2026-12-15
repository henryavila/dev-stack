# 0005. Hooks como processo

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Termos; Regras de código, "Catálogo declarativo" e "Hook bash é exceção"; "`check` e prod só leitura (ADR 3)"; O arquivo do projeto, `steps` e contrato devstack ↔ projeto; Execução, "Timeout"; M0, D01 e D08; decisões do operador: n.º 19)

## Contexto

Hook é o script de um `step` do projeto ou do catálogo (`catalog/`, `packs/`), rodado pelo devstack. No motor antigo, hooks eram detectados pelo nome do arquivo (`check.sh`, `install.sh`, `step.sh` e outros), carregados por `source` e devolviam itens por um canal lateral. O resultado:

- o hook herdava funções, globais e o `set -x` de quem o chamou, e uma senha vazou no trace (AP-1);
- 362 `source` e 93 globais `M_*` lidas fora da biblioteca: estado global de shell em toda parte (AP-2);
- `cmd | grep -q` com `pipefail` dava falso negativo em cerca de metade dos casos (AP-12);
- arquivos-deus de 1.500 linhas (AP-3).

O núcleo em Go resolve isso dentro do núcleo. O risco que sobra é o catálogo voltar a ser "hooks bash" como regra.

## Decisão

1. **Hook é exceção.** Só existe onde não há driver em Go. Os drivers cobrem: pacote apt; release do GitHub com SHA; ferramenta do mise; serviço do sistema e de usuário; arquivo. Um hook que repete um driver é recusado na revisão.
2. **Processo separado, nunca `source`.** O devstack executa o hook como processo filho, pela porta `Exec`. Nenhum código carrega um hook por `source` ou `.`.
3. **Entrada** por variáveis de ambiente ou JSON.
4. **Saída** em schema 1 (ADR [0006](0006-saida-schema-1-e-codigos-de-saida.md)), com os códigos 0, 1 e 2 desse ADR.
5. **Tamanho:** no máximo 150 linhas por hook bash. Mudar o número exige ADR (decisão 19).
6. **shellcheck obrigatório** em todo hook.
7. **`check` sempre sem sudo.** O `step.check` e o `doctor` do projeto rodam no `bwrap` no `check` de desenvolvimento e nunca rodam em prod (ADR [0003](0003-efeitos-executor-so-leitura-e-sandbox.md)).
8. **Timeout:** como toda chamada da porta `Exec`, o hook tem limite de tempo, e cancelar encerra a árvore de processos filhos (ADR 0010).
9. **TTY preservado:** o motor nunca roda atrás de `| tee` (AP-13).
10. **Escrita:** no projeto, o hook escreve só as saídas do seu step. No host, nunca escreve em `~/.local/state/devstack`, que tem o pacote `state` como dono único (AP-14).
11. **Forma do `step` no TOML:** `check` + `run` ou `script`, com `after`. `run` é um comando; `script` é um arquivo do projeto (por exemplo, `.devstack/steps/*.sh`).

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Hook bash com mais de 150 linhas | `scripts/check-limits.sh`, para todo `.sh` rastreado sob `catalog/` ou `packs/` | existe na `main` |
| shellcheck | passo `shellcheck` do `scripts/gate.sh`, sobre todo `.sh` rastreado e todo arquivo com shebang de sh, bash, dash ou ksh | existe na `main` |
| `source` de hook, `\| grep -q` | `adversarial-review` (impressões digitais de AP-1 e AP-12) | D08 |
| Hook como processo, entrada, saída, timeout | teste de contrato do provider `step` contra o real | D33 |
| `step.check` sem sudo e sem mudar o host | A11 parte 2 | M3 |
| Contrato nos dois sentidos com o `doctor` do projeto | A17 | M3 e M4 |

## Consequências

- O hook não herda nada do motor: um `set -x` ou uma função com o mesmo nome não vaza entre os dois.
- Cada hook paga o custo de um processo e de montar a entrada, e precisa emitir JSON válido.
- O teto de 150 linhas empurra lógica grande para um driver em Go, que tem teste de contrato.
- **Limite aceito:** os verificadores do gate só veem este repositório. Os hooks de projeto (`.devstack/steps/` da app-a, por exemplo) não passam pelo `check-limits` nem pelo shellcheck daqui; ficam com a CI do próprio projeto.
- **Limite do `check-limits`:** ele mede o teto de 150 só em arquivos `.sh`. Um hook sob `catalog/` ou `packs/` sem extensão, com shebang, passa pelo shellcheck mas não pelo teto (ver "Em aberto").

## Alternativas descartadas

- **Hook carregado por `source`.** É o AP-1: herda estado e vazou senha.
- **Hook como regra, com drivers como exceção.** Repete o mesh: o catálogo vira bash sem teste de contrato.
- **Plugin em Go carregado em tempo de execução.** Quebra o binário estático (decisão 6) e põe código de terceiros no processo do motor.

## Em aberto

1. **Formato exato da entrada.** O escopo diz "env/JSON" sem fixar. Opções: (a) JSON no stdin, com um envelope versionado; (b) só variáveis `DEVSTACK_*`; (c) as duas. Recomendação: (a), com o mesmo número de schema da saída, e env só para o mínimo que o shell usa sem `jq` (pasta do projeto, id do step). Risco de (b): listas e mapas viram texto que cada hook reinterpreta.
2. **Sudo no `run` e no `script`.** O escopo só fixa o `check` sem sudo. Opções: (a) nenhum hook chama sudo; o que precisa de privilégio vira driver, pelas regras de sudoers e polkit que o devstack instala; (b) o `run` pode chamar sudo. Recomendação: (a). Custo: alguns steps viram driver em Go. Risco de (b): o hook vira um caminho de elevação sem efeito declarado (ADR 0003).
3. **Código fora de 0, 1 e 2.** Recomendação: o devstack trata qualquer outro código, morte por sinal ou timeout como 2, "não verificado", como o `scripts/gate.sh` já faz com os seus passos. Risco de tratar como 1: um hook que quebrou parece um achado real do projeto.
4. **Saída que não é schema 1 válido.** Recomendação: o item sai 2 e a mensagem cita o hook; a saída bruta não é repetida, porque pode conter segredo.
5. **Hook sem extensão `.sh` no teto de 150 linhas.** Opções: (a) exigir a extensão `.sh` em todo hook de `catalog/` e `packs/`; (b) estender o `check-limits` aos arquivos com shebang. Recomendação: (a), conferida pelo `check-limits` quando o primeiro hook entrar. Custo: uma regra a mais no verificador.
6. **Hook de catálogo em PowerShell.** O escopo fala só de hook bash. Recomendação: não permitir até haver consumidor; a parte Windows fica no adaptador `wsl` (ADR 0009).
