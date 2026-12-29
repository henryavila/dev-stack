# 0021. Modos de script e auxiliares do gate

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Qualidade e governança, Marcos M0 D01; decisões do operador: nenhuma) e o código do M0 em `scripts/`

## Contexto

O git guarda o bit de execução no índice (100755 ou 100644). Um hook em 100644 não roda, e o git só avisa no stderr: o gate some sem barulho. Uma biblioteca em 100755 convida a ser executada sozinha, fora do contexto que a carrega por `source`. E o gate cresceu com programas awk e bibliotecas de shell ao lado dos verificadores; sem uma regra, não fica claro o que é script de entrada e o que é parte interna de um verificador.

Este ADR registra, depois do fato, a convenção que `scripts/modes_test.sh` confere e a organização de `scripts/` na `main`.

## Decisão

**Modos no índice** (em `scripts/`, em `scripts/hooks/` e nos scripts da instalação; as outras subpastas seguem a lista de entradas do D05-23, abaixo):

| Arquivo | Modo | Por quê |
|---|---|---|
| `scripts/hooks/*` | 100755 | o git chama o hook direto |
| `scripts/*.sh` com shebang (`#!` na primeira linha do blob do índice) | 100755 | roda direto: `bash scripts/x.sh` ou `./scripts/x.sh` |
| `scripts/*_testlib.sh` | 100644 | biblioteca dos testes, carregada por `source` |
| `scripts/*.sh` sem shebang | 100644 | não roda sozinho |
| `bootstrap.sh` e `preflight/fetch.sh` | 100755 | a pessoa ou a CI os roda direto ([ADR 0030](0030-release-bootstrap-e-preflight.md)) |
| o resto de `preflight/` | 100644 | dado ou biblioteca |

As duas últimas linhas são a lista fechada `ROOT_ENTRIES` do `modes_test.sh` (M1-40), a única parte fora de `scripts/`. Caminho que não está no índice não é achado. Entrada nova fora de `scripts/` muda a lista e esta tabela no mesmo commit.

O shebang é lido do blob do índice, como o modo: um script apagado da árvore e ainda no índice não trava o `commit -a`.

**Subpastas com lista de entradas** (decidido pelo operador em 2026-12-15, D05-23). O `modes_test.sh` passa a conferir também as subpastas de `scripts/`, por uma lista de entradas:
- em 100755, só os pontos de entrada da distro dos agentes ([ADR 0019](0019-distro-dos-agentes.md)): `scripts/agent-distro/create.sh`, `setup.sh`, `verify.sh` e `vsock-probe.sh`;
- em 100644, todo o resto das subpastas, inclusive `scripts/agent-distro/verify-sondas.sh` (biblioteca do `verify.sh`), `scripts/terms/` e `scripts/gate/`;
- `scripts/hooks/` segue a linha própria da tabela acima.

Uma entrada nova numa subpasta muda a lista no mesmo commit. **Implementado:** a lista é o `AGENT_DISTRO_ENTRIES` do `scripts/modes_test.sh`, comparada por igualdade com o caminho abaixo de `scripts/agent-distro/`; todo outro arquivo de subpasta de `scripts/`, inclusive o que estiver numa pasta dentro de `scripts/hooks/` (que o git não chama como hook), deve estar em 100644. Verificado no repositório real (os modos de hoje já seguiam a lista) e no caso "D05-23 lista de entradas nas subpastas", com um repositório temporário: entrada da distro sem o bit, `verify-sondas.sh` e auxiliar de `terms/` em 100755, uma `create.sh` numa pasta abaixo de `agent-distro/` em 100755, um arquivo chamado `create.sh setup.sh` (que juntaria duas entradas numa comparação por trecho) em 100755 e um arquivo em `scripts/hooks/lib/` em 100755 são achados; as entradas em 100755 e os auxiliares de `gate/` e `terms/` em 100644, não.

**Auxiliares do verificador.** O que mora numa subpasta de `scripts/` ligada a um verificador, ou ao próprio `gate.sh`, é dado ou biblioteca dele, nunca ponto de entrada:

| Pasta | Conteúdo | Quem usa |
|---|---|---|
| `scripts/limits/` | `measure.awk` | `check-limits.sh` (`awk -f`) |
| `scripts/nongoals/` | `rules.txt` (tabela), `rules.awk`, `scan.awk`, `gomod.awk`; `test-helpers.sh` | `check-nongoals.sh`; o `test-helpers.sh` só pelos testes, por `source` |
| `scripts/governance/` | `controls.sh`, `names.sh`, `paths.sh` (bibliotecas por `source`), os `.awk`, `disabling-lines.tsv`, `shellcheck-allowed.txt` (lista do D05-07, ADR 0017); `test-fixture.sh` | `check-governance.sh` (ADR 0017); o `test-fixture.sh` só pelos testes |
| `scripts/terms/` | `objects.sh` (biblioteca por `source`, só no modo `--objects`) | `check-terms.sh` (ADR 0016) |
| `scripts/gate/` | `packages.sh` (o passo "pacotes permitidos", ADR 0002), `gatelint.sh` (os passos "módulos Go" e "gatelint", ADR 0024) e `tests.sh` (os testes de `scripts/` ao mesmo tempo, ADR 0014), bibliotecas por `source`; `testdata/`, só dos testes | `gate.sh` (ADR 0014) |
| `scripts/shell/` | `shebang.sh` (biblioteca por `source`: o `shell_shebang`, que reconhece o shell sem `.sh` pelo shebang, ADR 0015) | `gate.sh` (shellcheck), `check-limits.sh` (limites) e `check-governance.sh` (em que arquivo o R3 procura a diretiva do shellcheck, ADR 0017), a mesma função nos três; testada sozinha em `scripts/shell-shebang_test.sh` |

Nessas pastas, os `.sh`, `.awk`, `.txt` e `.tsv` estão em 100644. Os arquivos de dados da raiz de `scripts/` (`tools.versions`, `gate-packages.txt`, `wsl-ssh-sign.versions`) também.

**Os auxiliares andam com o verificador.** O verificador acha o auxiliar pelo caminho do próprio script (`dirname "${BASH_SOURCE[0]}"`; o `check-terms.sh` usa `${BASH_SOURCE[0]%/*}`, que dá a mesma pasta), nunca pelo diretório atual. Esse caminho é o da chamada: se o verificador é chamado por um link simbólico, a pasta é a do link, não a do alvo (o `pwd -P` do `check-nongoals.sh` resolve a pasta, não o link do arquivo). Um `terms/objects.sh` (ou outro auxiliar) posto ao lado de um link é o que carrega; quem chama o verificador por link responde pela pasta do link. Na CI, o `terms-verifier` chama `../verifier/scripts/check-terms.sh`, e o caminho é o do checkout do verificador da base, nunca o do PR (ADR 0016). Sem o auxiliar, nada passa: o `check-limits.sh` e o `check-nongoals.sh` saem 2, e o `check-terms.sh --objects` também; o `gate.sh` sem `gate/packages.sh`, `gate/gatelint.sh`, `gate/tests.sh` ou `shell/shebang.sh` sai 2 antes de qualquer passo; o `check-governance.sh` também sai 2 (D05-26, abaixo). Mudar a tabela `nongoals/rules.txt` é mudar o `docs/SPEC.md` no mesmo commit (ADR 0020).

**O que o gate faz com cada tipo** (ADR 0014):
- shellcheck em todo `.sh`, inclusive nas subpastas, e em `scripts/hooks/*`;
- limites de linhas e de função nos `.sh` das subpastas também (ADR 0015); os `.awk` têm só o teto de arquivo (ADR 0015, D05-21);
- só os `scripts/*_test.sh` da raiz de `scripts/` rodam como teste; um `*_test.sh` numa subpasta é achado (D05-24, abaixo).

**Decididos pelo operador para as subpastas:**
- **Teste em subpasta** (decidido pelo operador em 2026-12-15, D05-24): o gate recusa `*_test.sh` em subpasta de `scripts/`, que hoje passa pelo shellcheck e nunca roda, sem aviso. Todo teste mora na raiz, como hoje. **Implementado:** o passo `testes fora da raiz de scripts/` do `gate.sh` lista cada `*_test.sh` rastreado em subpasta de `scripts/` (em qualquer profundidade, inclusive `scripts/hooks/`) com "teste em subpasta de scripts/ não roda; mova para a raiz de scripts/" e sai 1; o arquivo não roda como teste. Verificado no caso "teste em subpasta de scripts/ é achado" do `scripts/gate_test.sh`; hoje não há nenhum no repositório.
- **Nome das bibliotecas de teste das subpastas** (decidido pelo operador em 2026-12-15, D05-25): `nongoals/test-helpers.sh` e `governance/test-fixture.sh` ficam com os nomes de hoje, porque moram na subpasta do verificador. O padrão `*_testlib.sh` vale para a raiz de `scripts/`.
- **`check-governance.sh` sem `governance/`** (decidido pelo operador em 2026-12-15, D05-26): o verificador confere as bibliotecas antes do `source` e sai 2, "incompleto", como o `gate.sh` e o `check-terms.sh`. **Feito:** antes de qualquer verificação, o `check-governance.sh` confere que cada auxiliar de `scripts/governance/` que ele usa (as bibliotecas, os `.awk`, o `.tsv` e a lista do D05-07), e o `scripts/shell/shebang.sh` do `gate.sh`, existe, é legível e é arquivo regular, sem link; carrega as bibliotecas com `source ... || incomplete` e confere que as funções que chama existem. Qualquer falha sai 2, sem nada no stdout. Verificado em `scripts/check-governance_libs_test.sh`, sobre uma cópia do verificador: auxiliar ausente, ilegível (modo 000), que é pasta ou link (cada caso também com o `shell/shebang.sh`), biblioteca com erro de sintaxe, que sai com `return` ou que não define as funções → 2.

## Como é verificado

`scripts/modes_test.sh`, rodado pelo gate como teste de scripts. Ele confere o repositório real e, para provar que acusa, um repositório temporário com script em 100644, biblioteca em 100755 e hook em 100644 (achados) e script certo, `.sh` sem shebang em 100644 e auxiliar de subpasta em 100644 (sem achado), outro com a lista de entradas das subpastas (D05-23) e outro com os scripts da instalação (sem o bit, e auxiliar de `preflight/` com o bit, são achados). Também prova que um script apagado com `rm` não trava o `commit -a`. O verificador de governança recusa hook que perde o bit de execução sem ADR (ADR 0017).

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
- **`scripts/agent-distro/*.sh` inteira em 100755** (D05-23, a recomendação original): reprovaria o `verify-sondas.sh`, biblioteca em 100644 que o `verify.sh` só carrega depois de conferir.
- **Manter as subpastas fora da conferência** (D05-23): a regra das subpastas ficaria só neste ADR e na revisão, e um auxiliar poderia virar executável sem aviso.

## Em aberto

Nenhum item. O único que havia (D05-23, subpastas na conferência de modos) foi decidido pelo operador em 2026-12-15 e está na Decisão, já implementado. O aceite deste ADR é do operador.
