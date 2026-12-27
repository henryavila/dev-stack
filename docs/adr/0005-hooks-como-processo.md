# 0005. Hooks como processo

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Termos; Regras de código, "Catálogo declarativo" e "Hook bash é exceção"; "`check` e prod só leitura (ADR 3)"; O arquivo do projeto, `steps` e contrato devstack ↔ projeto; Execução, "Timeout"; M0, D01 e D08; decisões do operador: n.º 19)

## Contexto

Hook é o script de um `step` do projeto ou do catálogo (`catalog/`, `packs/`), rodado pelo devstack. Os dois sistemas em bash que vieram antes mostram o que dá errado quando o hook não é processo.

No motor antigo (`machine/` do App-A), hooks eram detectados pelo nome do arquivo (`check.sh`, `install.sh`, `step.sh` e outros), carregados por `source` e devolviam itens por um canal lateral:

- o hook herdava funções, globais e o `set -x` de quem o chamou, e senhas vazaram no trace (AP-1);
- 93 globais `M_*` eram lidas fora da biblioteca, e funções devolviam resultado por global (AP-2);
- arquivos-deus de 1.500 linhas, como o `doctor.sh` (AP-3).

No mesh, o mesmo estado global de shell:

- 362 `source` e funções sem namespace: o `fail()` de uma biblioteca sobrescrevia o de outra (AP-2);
- `cmd | grep -q` com `pipefail` dava falso negativo em cerca de metade dos casos (AP-12).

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
12. **Extensão do hook** (decidido pelo operador em 2026-12-15, D05-22). O `check-limits` e o shellcheck do `gate.sh` escolhem os arquivos de jeitos diferentes: um hook sem extensão, com shebang, escapa do teto de 150 linhas, e um `catalog/x.SH` sem shebang escapa do shellcheck. Todo hook de `catalog/` e `packs/` usa a extensão `.sh`, em minúsculas, conferida pelo `check-limits` quando o primeiro hook entrar; fora do catálogo, o shell sem extensão passa a ser medido pelo shebang ([ADR 0015](0015-limites-e-cobertura.md)). **Implementado em parte:** o `check-limits` já mede pelo shebang de shell o arquivo sem `.sh`, com a mesma função do shellcheck (`scripts/shell/shebang.sh`, ADR 0015) e os tetos do `.sh`, e em `catalog/` ou `packs/` com o de 150; um hook sem extensão, com shebang, não escapa mais do teto (caso em `scripts/check-limits-sh_test.sh`). **Ainda não implementado:** a exigência do `.sh` minúsculo no catálogo, que entra com o primeiro hook; não há hook em `catalog/` nem em `packs/` ainda.

**Decisões de 2026-12-22**

- **Formato da entrada** (decidido pelo operador em 2026-12-22, D05-45), que fixa o item 3: JSON no stdin, com um envelope versionado; por env vai só o mínimo que o shell usa sem ler JSON (a pasta do projeto e o id do step). **Ainda não implementado (M3, com o primeiro step).**
- **Sem sudo** (decidido pelo operador em 2026-12-22, D05-46): nenhum hook chama sudo, nem no `run` e no `script`. O que precisa de privilégio vira driver em Go, pelas regras de sudoers e polkit que o devstack instala.
- **Hook que quebra** (decidido pelo operador em 2026-12-22, D05-47): código fora de 0, 1 e 2, morte por sinal e fim do tempo saem 2, "não verificado". **Ainda não implementado (M3, com o primeiro step).**
- **Saída inválida** (decidido pelo operador em 2026-12-22, D05-48): se a saída não é schema 1 válido, o item sai 2 e a mensagem cita o hook. A saída bruta não é repetida, porque pode conter segredo. **Ainda não implementado (M3, com o primeiro step).**
- **PowerShell** (decidido pelo operador em 2026-12-22, D05-85): o catálogo não aceita hook em PowerShell até haver consumidor; a parte Windows fica no adaptador `wsl` ([ADR 0009](0009-contrato-de-plataforma.md)).

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Hook bash com mais de 150 linhas | `scripts/check-limits.sh`, para todo `.sh` rastreado sob `catalog/` ou `packs/` e todo arquivo sem `.sh` com shebang de shell nessas pastas (critério do ADR 0015) | existe na `main` |
| shellcheck | passo `shellcheck` do `scripts/gate.sh`, sobre todo `.sh` rastreado e todo arquivo com shebang de shell (o mesmo critério do `check-limits`, ADR 0015) | existe na `main` |
| `source` de hook, `\| grep -q` | `adversarial-review` (AR-6 e AR-7, ADR 0013), no gate e no hook do Claude Code | existe desde o D08 |
| Hook como processo, entrada, saída, timeout | teste de contrato do provider `step` contra o real | D33 |
| `step.check` sem sudo e sem mudar o host | A11 parte 2 | M3 |
| Contrato nos dois sentidos com o `doctor` do projeto | A17 | M3 e M4 |

## Consequências

- O hook não herda nada do motor: um `set -x` ou uma função com o mesmo nome não vaza entre os dois.
- Cada hook paga o custo de um processo e de montar a entrada, e precisa emitir JSON válido.
- O teto de 150 linhas empurra lógica grande para um driver em Go, que tem teste de contrato.
- **Limite aceito:** os verificadores do gate só veem este repositório. Os hooks de projeto (`.devstack/steps/` da app-a, por exemplo) não passam pelo `check-limits` nem pelo shellcheck daqui; ficam com a CI do próprio projeto.
- **Limite dos verificadores:** o teto de 150 e o shellcheck escolhem os arquivos de jeitos diferentes. O hook sem extensão, com shebang, já é medido pelos dois; um `catalog/x.SH` sem shebang ainda escapa do shellcheck até a regra da extensão (Decisão 12, D05-22) entrar no `check-limits`.

## Alternativas descartadas

- **Hook carregado por `source`.** É o AP-1: herda estado e vazou senha.
- **Hook como regra, com drivers como exceção.** Repete o mesh: o catálogo vira bash sem teste de contrato.
- **Alinhar os dois verificadores em vez de exigir `.sh` no hook** (D05-22): fecharia os dois buracos com duas regras, e um nome só fecha com uma.
- **Plugin em Go carregado em tempo de execução.** Quebra o binário estático (decisão 6) e põe código de terceiros no processo do motor.

## Em aberto

Nenhum item.
