# 0021. Modos de script e auxiliares do gate

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Qualidade e governança, Marcos M0 D01; decisões do operador: nenhuma) e o código do M0 em `scripts/`

## Contexto

O git guarda o bit de execução no índice (100755 ou 100644). Um hook em 100644 não roda, e o git só avisa no stderr: o gate some sem barulho. Uma biblioteca em 100755 convida a ser executada sozinha, fora do contexto que a carrega por `source`. E o gate cresceu com programas awk e bibliotecas de shell ao lado dos verificadores; sem uma regra, não fica claro o que é script de entrada e o que é parte interna de um verificador.

Este ADR registra, depois do fato, a convenção que `scripts/modes_test.sh` confere e a organização de `scripts/` na `main`.

## Decisão

**Modos no índice** (em `scripts/` e em `scripts/hooks/`; as outras subpastas ficam fora):

| Arquivo | Modo | Por quê |
|---|---|---|
| `scripts/hooks/*` | 100755 | o git chama o hook direto |
| `scripts/*.sh` com shebang (`#!` na primeira linha do blob do índice) | 100755 | roda direto: `bash scripts/x.sh` ou `./scripts/x.sh` |
| `scripts/*_testlib.sh` | 100644 | biblioteca dos testes, carregada por `source` |
| `scripts/*.sh` sem shebang | 100644 | não roda sozinho |

O shebang é lido do blob do índice, como o modo: um script apagado da árvore e ainda no índice não trava o `commit -a`.

**Auxiliares do verificador.** O que mora numa subpasta de `scripts/` ligada a um verificador, ou ao próprio `gate.sh`, é dado ou biblioteca dele, nunca ponto de entrada:

| Pasta | Conteúdo | Quem usa |
|---|---|---|
| `scripts/limits/` | `measure.awk` | `check-limits.sh` (`awk -f`) |
| `scripts/nongoals/` | `rules.txt` (tabela), `rules.awk`, `scan.awk`, `gomod.awk`; `test-helpers.sh` | `check-nongoals.sh`; o `test-helpers.sh` só pelos testes, por `source` |
| `scripts/governance/` | `controls.sh`, `paths.sh` (bibliotecas por `source`), os `.awk`, `disabling-lines.tsv`; `test-fixture.sh` | `check-governance.sh` (ADR 0017); o `test-fixture.sh` só pelos testes |
| `scripts/terms/` | `objects.sh` (biblioteca por `source`, só no modo `--objects`) | `check-terms.sh` (ADR 0016) |
| `scripts/gate/` | `packages.sh` (biblioteca por `source`: o passo "pacotes permitidos", ADR 0002) | `gate.sh` (ADR 0014) |

Nessas pastas, os `.sh`, `.awk`, `.txt` e `.tsv` estão em 100644. Os arquivos de dados da raiz de `scripts/` (`tools.versions`, `gate-packages.txt`, `wsl-ssh-sign.versions`) também.

**Os auxiliares andam com o verificador.** O verificador acha o auxiliar pelo caminho do próprio script (`dirname "${BASH_SOURCE[0]}"`; o `check-terms.sh` usa `${BASH_SOURCE[0]%/*}`, que dá a mesma pasta), nunca pelo diretório atual. Esse caminho é o da chamada: se o verificador é chamado por um link simbólico, a pasta é a do link, não a do alvo (o `pwd -P` do `check-nongoals.sh` resolve a pasta, não o link do arquivo). Um `terms/objects.sh` (ou outro auxiliar) posto ao lado de um link é o que carrega; quem chama o verificador por link responde pela pasta do link. Na CI, o `terms-verifier` chama `../verifier/scripts/check-terms.sh`, e o caminho é o do checkout do verificador da base, nunca o do PR (ADR 0016). Sem o auxiliar, nada passa: o `check-limits.sh` e o `check-nongoals.sh` saem 2, e o `check-terms.sh --objects` também; o `gate.sh` sem `gate/packages.sh` sai 2 antes de qualquer passo; o `check-governance.sh` morre no `source` com código 1, que recusa o PR (a mudança para 2 está decidida, abaixo). Mudar a tabela `nongoals/rules.txt` é mudar o `docs/SPEC.md` no mesmo commit (ADR 0020).

**O que o gate faz com cada tipo** (ADR 0014):
- shellcheck em todo `.sh`, inclusive nas subpastas, e em `scripts/hooks/*`;
- limites de linhas e de função nos `.sh` das subpastas também (ADR 0015); os `.awk` ficam fora;
- só os `scripts/*_test.sh` da raiz de `scripts/` rodam como teste.

**Decididos pelo operador para as subpastas:**
- **Teste em subpasta** (decidido pelo operador em 2026-12-15, D05-24): o gate recusa `*_test.sh` em subpasta de `scripts/`, que hoje passa pelo shellcheck e nunca roda, sem aviso. Todo teste mora na raiz, como hoje. **Ainda não implementado:** entra, com um caso de teste, na próxima leva de código; hoje não há nenhum.
- **Nome das bibliotecas de teste das subpastas** (decidido pelo operador em 2026-12-15, D05-25): `nongoals/test-helpers.sh` e `governance/test-fixture.sh` ficam com os nomes de hoje, porque moram na subpasta do verificador. O padrão `*_testlib.sh` vale para a raiz de `scripts/`.
- **`check-governance.sh` sem `governance/`** (decidido pelo operador em 2026-12-15, D05-26): o verificador confere as bibliotecas antes do `source` e sai 2, "incompleto", como o `gate.sh` e o `check-terms.sh`. **Ainda não implementado:** hoje ele sai 1, falha fechada com mensagem que engana; a mudança entra na próxima leva de código.

## Como é verificado

`scripts/modes_test.sh`, rodado pelo gate como teste de scripts. Ele confere o repositório real e, para provar que acusa, um repositório temporário com script em 100644, biblioteca em 100755 e hook em 100644 (achados) e script certo, `.sh` sem shebang em 100644 e subpasta (sem achado). Também prova que um script apagado com `rm` não trava o `commit -a`. O verificador de governança recusa hook que perde o bit de execução sem ADR (ADR 0017).

## Consequências

- Hook ou script de entrada sem bit de execução para o gate antes do commit.
- Uma biblioteca nova de teste na raiz de `scripts/` segue o nome `*_testlib.sh`, para o `modes_test.sh` exigir 100644. Nas subpastas, as duas bibliotecas de teste de hoje mantêm o nome (D05-25).
- O auxiliar não é testado como ponto de entrada; a cobertura dele vem dos testes do verificador que o usa.

## Alternativas descartadas

- **Tudo em 100755.** Uma biblioteca executada sozinha roda sem o estado de quem a carrega, e o erro aparece longe da causa.
- **Inferir o modo do conteúdo no gate, sem teste.** O modo do índice é o que vai para o clone de outra pessoa; o teste confere o índice.
- **O gate rodar `scripts/**/*_test.sh`** (D05-24): mais flexível, mas muda a organização que os verificadores já seguem.
- **Renomear as bibliotecas de teste das subpastas para `*_testlib.sh`** (D05-25): um padrão só, ao custo de mexer nos `source` de oito testes, sem fechar brecha.
- **Deixar o `check-governance.sh` sair 1 sem `governance/`** (D05-26): o PR é recusado de qualquer forma, mas a mensagem diz "recusado" quando nada foi verificado.
- **Auxiliares na raiz de `scripts/`.** Misturaria pontos de entrada com dados e bibliotecas, e cada um pediria uma exceção na regra de modos.

## Em aberto

1. **Subpastas fora da conferência de modos.** O `modes_test.sh` pula toda subpasta de `scripts/`, inclusive `scripts/agent-distro/`, que tem scripts de entrada em 100755 (ADR 0019). As bibliotecas de `scripts/governance/` têm shebang e estão em 100644, o oposto da regra da raiz.
   - Opção A, estender a conferência: `scripts/agent-distro/*.sh` em 100755, todo o resto das subpastas em 100644 (recomendada): custa poucas linhas no teste; fecha a brecha de um auxiliar virar executável.
   - Opção B, manter como está: sem custo; a regra das subpastas fica só neste ADR e na revisão.
