---
paths:
  - "scripts/**"
  - ".github/**"
  - ".golangci*"
  - "docs/SPEC.md"
  - "gatelint/**"
  - "go.mod"
  - "go.sum"
---

# Gate, verificadores e CI

Vale ao mexer no gate, num verificador `check-*`, num hook, na CI, na configuração do golangci-lint, no `gatelint` ou no `go.mod`.

| Decisão | ADR |
|---|---|
| Use `scripts/gate.sh` como o único comando; hook e CI chamam o mesmo, a CI só acrescenta `--ci` | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Saia 0 sem achado, 1 com achado e 2 quando não conseguiu verificar; nunca troque 2 por 0 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Fixe toda ferramenta em `scripts/tools.versions`, com SHA-256; nada do `PATH` do sistema | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| No `tools.sh`, valide a declaração inteira antes de criar pasta ou baixar: linha de atribuição simples antes do `source`, formato de cada chave depois | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Fixe a mesma imagem Ubuntu do runner (`runs-on`) no `ci.yml`, `governance.yml`, `release.yml`, `e2e.yml` e `sinais.yml`, nunca `-latest`; troque nos cinco juntos. O `gate_test.sh` confere o `ci.yml` e o `governance.yml`; o `release-workflow_test.sh`, os jobs `publicar`, `release-prova` e `release-prova-arm64`; a do job `build` do release, nenhum teste confere | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Mantenha `go vet` e `golangci-lint` nos três GOOS e o `nolintlint` exigindo linter e motivo | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Pacote Go novo só entra com o ADR e a linha em `scripts/gate-packages.txt` no mesmo commit | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Os passos estáticos ("arquivos Go fora do build", `go vet`, `golangci-lint`, `gatelint` e "pacotes permitidos") rodam com `-tags=e2e` fixado pelo gate, ignorando o `GOFLAGS` do chamador; o `go test` roda sem a tag | [0025](../../docs/adr/0025-harness-do-e2e.md) |
| `e2e/suite` está em `scripts/gate-packages.txt` e no `depguard` só importa `internal/domain`, `internal/host`, `internal/host/real`, `internal/provider` e `internal/testkit` (exceção ao `host/real` só por `cmd`) | [0025](../../docs/adr/0025-harness-do-e2e.md) |
| Não dê segredo ao job `gate`: o `check-terms` da CI fica no `terms-verifier` | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md) |
| Prepare o runner só no passo `bash scripts/ci-userns.sh`, no job `gate`, antes do `gate.sh --ci`; não troque a falha da suíte de `unshare -r` por 2 | [0014](../../docs/adr/0014-gate-unico-e-ferramentas-fixadas.md), [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| Não mude 400, 60, 150, 26.000 nem 90,0%, nem a lista de pacotes da cobertura, nem a tabela de tetos por pacote (`scripts/limits/ceilings.tsv`), sem ADR | [0015](../../docs/adr/0015-limites-e-cobertura.md), [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0042](../../docs/adr/0042-teto-proprio-do-vault.md), [0043](../../docs/adr/0043-total-do-nucleo-e-tetos-ate-o-m5.md), [0048](../../docs/adr/0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) |
| Conte a função pelo corpo, sem a linha da definição e a da `}`, com comentários | [0015](../../docs/adr/0015-limites-e-cobertura.md) |
| Meça o `.awk` só pelo teto de arquivo e o shell sem `.sh` com os tetos do `.sh`; reconheça o shebang só pelo `shell_shebang` de `scripts/shell/shebang.sh`, comum ao gate, ao `check-limits` e ao R3 do `check-governance`: lista fechada dos shells do shellcheck, PowerShell pela extensão e `env` desconhecido sai 2 | [0015](../../docs/adr/0015-limites-e-cobertura.md) |
| Não crie exclusão de medida além do cabeçalho canônico de gerado em `.go`; o cabeçalho antes do `package` fora da primeira linha útil é achado | [0015](../../docs/adr/0015-limites-e-cobertura.md) |
| Nunca imprima um termo proibido nem o ponha no argv; sem lista, saia 2 | [0016](../../docs/adr/0016-termos-proibidos.md) |
| Não versione a lista de termos nem um termo de teste literal | [0016](../../docs/adr/0016-termos-proibidos.md) |
| Confira, no `pre-push` e em cada commit de `base..head` do PR, a árvore, os cabeçalhos e a mensagem do commit, os da tag anotada, o nome da ref e, no PR, o título e a descrição, pelo `check-terms --objects` | [0016](../../docs/adr/0016-termos-proibidos.md) |
| Leia commit e tag com `GIT_NO_REPLACE_OBJECTS=1`, e ponha `set +xv` antes de qualquer uso de nome de ref | [0016](../../docs/adr/0016-termos-proibidos.md) |
| Mude `scripts/nongoals/rules.txt` e `docs/SPEC.md` no mesmo commit; exceção a sinal pede ADR | [0020](../../docs/adr/0020-nao-objetivos-e-sinais.md) |
| Não tire nem estreite um sinal sem ADR, com o motivo no SPEC | [0020](../../docs/adr/0020-nao-objetivos-e-sinais.md) |
| Ponha lint que depende de tipo no `gatelint`, um arquivo por lint, com a configuração em código e sem flag | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Não deixe o gate gravar no `go.mod` nem no `go.sum`: baixe os módulos com `-modfile` numa cópia fora do repositório (falha sai 2) e confira com `go mod tidy -diff` na árvore, com `GOPROXY=off` (diferença no stdout sai 1, outro erro sai 2); só o teste do passo desliga a rede, com proxy de fixture e `GOSUMDB=off` | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Rode o passo "módulos Go" antes dos verificadores, e o `gatelint` compilado numa pasta de `mktemp -d`, apagada no fim, com um passo por GOOS; repasse 0 e 1 do `gatelint` e troque o resto por 2 | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Deixe o `gatelint` sair 2 sem o tipo `Secret` com o método `Reveal` ou sem o pacote do vocabulário; nunca 0 | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Importe `golang.org/x/tools` só no `gatelint`, e o `gatelint` sem o módulo do produto; negue o IO do host a `domain`, `plan` e `resolve` e, com teste, a `provider/**` e `platform/**`, casando o caminho exato (`pkg$`) | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Ponha lint de shell no `scripts/check-shell-lints.sh`, com o programa awk em `scripts/shell-lints/`, sobre os mesmos arquivos do shellcheck do gate: sem `eval`, sem `grep -q` em pipe, sem `\| tee` e sem `grep` em script num `*_test.sh` | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Ponha hook e script de entrada em 100755 e `*_testlib.sh` em 100644 | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) |
| Nas subpastas de `scripts/`, e fora dele em `bootstrap.sh` e `preflight/fetch.sh`, só as entradas das listas do `modes_test.sh` ficam em 100755; entrada nova muda a lista no mesmo commit | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) |
| Ponha auxiliar de verificador na subpasta dele, como dado ou biblioteca, e teste na raiz de `scripts/`; `*_test.sh` em subpasta é achado do gate | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) |
| PR de provider, plataforma, `catalog/` ou `packs/` traz `Consumidor:` e `Prova:` no corpo; `scripts/check-consumer.sh` confere | [0027](../../docs/adr/0027-verificador-de-consumidor.md) |
| Commit que não é merge traz o trailer `Entrega: <id>` ou `Entrega: avulso`; o hook `commit-msg` e a CI conferem | [0030](../../docs/adr/0030-release-bootstrap-e-preflight.md) |
| `scripts/sinais.sh` e `sinais.yml` não são gate: calculam os sinais de alerta toda semana e abrem issue; o workflow só fica vermelho com o código 2: sinal não medido ou issue que não abriu | [0030](../../docs/adr/0030-release-bootstrap-e-preflight.md) |

## Antes de mudar

Mudar um número, um passo do gate, uma ferramenta, um sinal ou um modo pede ADR novo que substitua o afetado, e esta regra no mesmo commit (`keeping-rules-current`).
