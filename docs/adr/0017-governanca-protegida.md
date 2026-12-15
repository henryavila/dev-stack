# 0017. Governança protegida

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), Governo do escopo, M0 D03; decisões do operador: n.º 25 e 26)

## Contexto

O repositório tem um colaborador só, e o GitHub não deixa o autor aprovar o próprio PR. Revisão obrigatória não protege nada. Quem escreve o código são agentes, e o antipadrão AP-9, um HARD GATE herdado da app-a, é justamente afrouxar o gate (`--no-verify`, `//nolint`, exclusão de lint, job desligado) para passar. A proteção tem de vir de checks que o agente não consegue mudar nem imitar, e de uma aprovação que só o operador produz: uma assinatura com chave de hardware.

Este ADR registra, depois do fato, o verificador que já está na `main`: `scripts/check-governance.sh`, as bibliotecas de `scripts/governance/` e o workflow `.github/workflows/governance.yml`.

## Decisão

**Workflow.** `governance.yml` roda em `pull_request_target` para a `main` (`opened`, `synchronize`, `reopened`, `edited`), com `permissions: contents: read`. O workflow e o código dos verificadores vêm da `main` (`ref: github.sha`, pasta `verifier/`). O PR é baixado pelo SHA do head em `pr/`, com `persist-credentials: false`, e só o git dele é lido: nada do PR é executado. Dois jobs, com `id` igual ao `name`: `governance-verifier` e `terms-verifier` (o segundo é do ADR 0016).

**Verificador.** `check-governance.sh --repo <dir> --base <sha> --head <sha> [--event <json>]` sai 0 (aceito), 1 (recusado, um `motivo: detalhe` por linha no stdout) ou 2 (incompleto: uso, ambiente, entrada ausente, falha inesperada). Exige git 2.43 ou mais novo.
- **O que entra na `main`:** o diff avaliado é base → árvore de `git merge-tree --write-tree base head`, sem detecção de renomeação. Mais de uma merge-base (`merge-base-multipla`) ou conflito (`conflito`) recusam o PR, e as regras R2 a R5 não rodam.
- **Nada do PR roda:** todo git passa por `git_ro`, com hooks e fsmonitor desligados, `gpg.ssh.program=ssh-keygen`, `gpg.program`, `gpg.openpgp.program` e `gpg.x509.program` em `false`, atributos lidos da árvore vazia (o `.gitattributes` do PR não vale), diff como texto sem driver externo nem textconv, blob lido por `cat-file`.

**Regras.**

| Regra | Recusa (motivo) |
|---|---|
| R1 fork | `pull_request.head.repo.full_name` diferente do da base (`fork`). Sem `--event`, só avisa no stderr; o workflow sempre passa o evento. |
| R2 caminho de governança | diff que toca caminho de governança sem o head assinado (`assinatura`), ou com a base sem `.github/allowed_signers` (`allowed-signers-ausente`). |
| R3 controle desligado | linha ou arquivo que desliga controle sem ADR novo no mesmo PR (`controle-desligado`). Com ADR novo o R3 não roda, e o ADR, que é caminho de governança, cai no R2. |
| R4 nome reservado | workflow fora do `governance.yml` com job cujo `id` é `governance-verifier` ou `terms-verifier`, ou cujo `name:` contém um deles, sem caixa (`job-homonimo`); workflow novo ou alterado com YAML que o leitor não acompanha (`yaml-nao-suportado`). |
| R5 estrutura nova | `internal/domain/**`; `.go` da raiz de `internal/host/` ou `internal/provider/`; qualquer mudança em `go.mod` ou `go.work`, em qualquer pasta (não só arquivo novo); pacote de topo novo em `internal/` ou `cmd/`; `.go` novo fora de `internal/` e `cmd/`, ou com uma pasta ou o próprio arquivo começando por `_` ou `.` (`_x/`, `.x/`, `_x.go`, `.x.go`), fora de `testdata/`. Recusa sem ADR novo (`estrutura-sem-adr`) ou sem mudar um `.claude/rules/*.md` (`estrutura-sem-regra`). |

**Caminhos de governança (R2), sem diferença de caixa** (`scripts/governance/paths.sh`):
- pastas e arquivos na raiz: `.github/`, `scripts/`, `docs/adr/`, `docs/consumers.md`, `.mcp.json`, `.golangci.*`. Uma pasta da raiz conta também pela entrada com o nome exato, sem a barra (`scripts`, `.github`, `docs/adr`, `.ai/memory`): um symlink, gitlink ou arquivo no lugar da pasta cai no R2;
- em qualquer pasta: `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`, `GEMINI.md`, `opencode.json`, `opencode.jsonc`, `.cursorrules`, `.windsurfrules`, `.shellcheckrc`, `.gitattributes`, e as pastas `.claude/`, `.opencode/`, `.codex/`, `.gemini/`, `.cursor/`.
- **`.ai/memory/` inteira**, na raiz (decidido pelo operador em 2026-12-15, D05-06): o harness carrega a memória em toda sessão, e o `antipatterns.md` é consultado pelas regras. Entra no `GOV_PATHS` do `scripts/governance/paths.sh` como os outros prefixos da raiz, sem diferença de caixa. Como o diff não detecta renomeação, criar, alterar, apagar, renomear para dentro ou para fora, mudar o modo e criar symlink dentro da pasta caem todos no R2, e a própria `.ai/memory` criada como symlink, gitlink ou arquivo também, pela entrada com o nome exato. `.ai/memoryx/`, `.ai/memory.md` e `.ai/plans/memory.md` não são a pasta e não contam.

**Aprovação assinada (R2).** Todo cabeçalho `gpgsig` do head tem de ser assinatura SSH (PGP e X.509 não valem), e o head passa em `git verify-commit` contra o `.github/allowed_signers` lido do commit **base**, nunca do PR. Um commit empurrado depois da aprovação muda o head e a invalida. O operador aprova com um commit vazio assinado no topo da branch (fluxo em `docs/signing.md` e no ADR 0018); o merge é merge commit e leva esse commit à `main` como está. O verificador confere a assinatura do head, não que ele seja vazio.

**Configuração fora do repositório** (decidido pelo operador em 2026-12-15, D05-01). Sem ela o verificador roda, mas não bloqueia nada. O orquestrador prepara um passo a passo para o operador com:
- o commit do `.github/allowed_signers` com a chave principal e a de reserva;
- o ruleset da `main` com os checks obrigatórios `governance-verifier`, `terms-verifier` e `gate`, só merge commit e a origem dos checks fixada no app do GitHub Actions, para um status publicado por outro token não satisfazer o check.

Quem liga é o operador, e só depois que a sonda do vsock passar ([ADR 0019](0019-distro-dos-agentes.md), D05-16). **Ainda não feito:** hoje o `.github/allowed_signers` não existe, o ruleset não está ligado e todo PR que toca governança sai `allowed-signers-ausente`.

**O que o R3 detecta** (`scripts/governance/controls.sh` e `disabling-lines.tsv`):
- job de um workflow da base que some do merge (arquivo apagado ou renomeado conta);
- linha nova ou alterada com `if:` em qualquer workflow, e `continue-on-error: true` novo, em bloco ou em fluxo;
- hook de `scripts/hooks/` apagado ou que perde o modo 100755;
- linha de comando que sai do `scripts/gate.sh` e não volta idêntica no mesmo diff;
- `.golangci.*` apagado; linha nova sob `exclusions`, `exclude*`, `disable*` ou `skip*` do `.golangci.yml`/`.yaml`;
- em `.go` fora de `testdata/`: `//nolint`, cabeçalho de código gerado, `//go:build ignore`, `.Skip`/`.Skipf`/`.SkipNow` sem `#<n>` ou URL de issue na linha, `#nosec`, `//lint:ignore`;
- em shell (extensão `.sh`, `.bash` ou `.ksh` sem diferença de caixa, `scripts/hooks/` ou shebang de `sh`, `bash`, `dash` ou `ksh`, direto ou por `env`; um superconjunto do que o gate trata como shell): linha de comentário `# shellcheck ... disable=`; no `.shellcheckrc`, `disable=`.

**Falha fechada no YAML (R4).** O leitor por linha (`name-values.awk`) recusa, num workflow novo ou alterado, o que não sabe ler: CR no meio da linha, NEL, U+2028, U+2029, linha que começa com TAB, `jobs:` ou job em fluxo, âncora ou alias, linha do nível dos jobs ou do corpo que não é chave em bloco, `name:` vazio, em bloco (`|`, `>`), por alias, com aspas que não fecham ou com `\` em aspas duplas, e workflow sem `jobs:` na coluna 0. Um workflow em fluxo que já estava na base e que o PR não toca não trava o PR.
- **Falsos positivos aceitos** (decidido pelo operador em 2026-12-15, D05-08): `needs: [` de várias linhas com o `]` no nível das chaves do corpo do job, e `name:` de job com `\` em aspas duplas, saem `yaml-nao-suportado`. O autor reescreve a linha (lista numa linha só ou em bloco, aspas simples). Ensinar o leitor ampliaria a superfície de desvio.

**Escopo contra código.** Nos três casos, vale o código, e o escopo (`.ai/plans/2026-12-14-devstack-escopo.md`) foi corrigido para dizer o mesmo:
- **Dois nomes reservados** (decidido pelo operador em 2026-12-15, D05-10): o R4 reserva `governance-verifier` e `terms-verifier`. O `terms-verifier` também é check obrigatório da `main` e precisa da mesma proteção; o escopo diz "os nomes".
- **Caminhos de governança amplos** (decidido pelo operador em 2026-12-15, D05-11): `scripts/` inteira, e arquivos e pastas de agente em qualquer pasta, mais a `.ai/memory/` da D05-06. Uma lista de scripts do gate deixaria passar o script novo que o `gate.sh` passe a chamar, e os agentes leem instrução em pasta aninhada. Custo: toda mudança em `scripts/` pede assinatura.
- **R5 amplo** (decidido pelo operador em 2026-12-15, D05-12): `go.mod` e `go.work` em qualquer pasta e `.go` novo fora de `internal/` e `cmd/` (ou em pasta ou arquivo com `_` ou `.` no começo). Cada um muda o que o `go` vê e escaparia das regras de dependência sem ADR.

## Como é verificado

- Cinco suítes rodam o verificador de verdade sobre repositórios de fixture em `mktemp -d`: `scripts/check-governance_test.sh` (R1, R2, conteúdo hostil, saídas 2), `_paths_test.sh` (lista do R2: a `.ai/memory/` da D05-06 e a entrada com o nome exato de uma pasta da raiz), `_controls_test.sh` (R3), `_names_test.sh` (R4, R5) e `_merge_test.sh` (criss-cross, renomeação na base, conflito, base antiga). São o teste negativo do AP-9 que o D03 pede. O `scripts/gate.sh` roda todo `scripts/*_test.sh` (ADR 0014).
- A regra do e2e WSL (um job por rótulo `wsl-e2e-<run_id>-<attempt>`, sem matriz) ainda não existe no verificador; entra com o orquestrador da VM no D11.

## Consequências

- Um agente sem admin não consegue pôr na `main` mudança de governança nem afrouxar controle: falta a assinatura, que só o token de hardware do operador produz. Isso só vale depois que o operador gravar o `.github/allowed_signers` e ligar o ruleset (D05-01); até lá, o verificador roda e não bloqueia.
- Toda mudança em `scripts/` pede aprovação assinada, inclusive as que não mexem no gate. É o preço de uma lista simples.
- Com `.ai/memory/` na lista (D05-06), toda mudança na memória pede uma aprovação assinada: o custo é uma assinatura por atualização de status. O status muda uma vez por fase, e as levas já pedem assinatura por tocarem `scripts/`.
- O R3 lê o diff, não interpreta YAML nem shell. Não pega: continuação de `if: >-` de várias linhas, `.SkipNow` passado como valor, passo apagado de dentro de um job, `on:` ou `paths-ignore` que impedem o workflow de rodar, `exit 0` novo no `gate.sh`, mudança nos scripts que o `gate.sh` chama, limite afrouxado no `.golangci`, config de lint em `.toml`/`.json`, build tag nunca ligada além de `ignore`, `.go` em `testdata/`, e job criado por matriz ou workflow reutilizável com nome calculado. Quase tudo isso fica em `scripts/` ou `.github/` e cai no R2.
- O resultado vale para a base do momento do check. Sem branch atualizada no ruleset, um PR verde contra uma base velha entra numa `main` que já mudou.
- O primeiro `.github/allowed_signers` não tem como ser conferido: a confiança vem de ser o operador quem o grava, antes do ruleset.

## Alternativas descartadas

- **Revisão obrigatória no ruleset:** o GitHub não deixa o autor aprovar o próprio PR, e há um colaborador só.
- **Verificador em `pull_request`:** rodaria o código do PR, que poderia reescrever o próprio verificador.
- **`allowed_signers` lido do PR:** o PR poderia trazer a própria chave.
- **Só `MEMORY.md` e `antipatterns.md` como governança** (D05-06): um tópico novo, apontado pelo índice, passaria sem assinatura até o índice mudar.
- **Deixar `.ai/memory/` fora da governança** (D05-06): o agente poderia reescrever sem assinatura a instrução que carrega em toda sessão.
- **Parser de YAML completo:** dependência nova no verificador; o leitor por linha recusa o que não entende, o que basta.
- **Ensinar o leitor de YAML os dois falsos positivos** (D05-08): mais código no verificador e mais superfície de desvio.
- **Reservar um nome só** (D05-10): o `terms-verifier` ficaria sem proteção.
- **Estreitar os caminhos de governança ao que o escopo listava** (D05-11): um script novo chamado pelo gate passaria sem assinatura.
- **R5 só com o `go.mod` da raiz e o pacote de topo** (D05-12): um módulo aninhado escaparia das regras de dependência.

## Em aberto

1. **"Disable justificado".** Hoje toda linha nova `# shellcheck disable=` em shell de qualquer pasta pede ADR novo (R3), inclusive o `SC2329` de função chamada por trap, que o código usa em vários scripts.
   - (a) manter: nenhum furo; um ADR por diretiva é desproporcional.
   - (b) lista de códigos permitidos, na `main` em `scripts/governance/`, aceitos só com comentário de motivo na mesma linha; o resto pede ADR.
   - (c) aceitar qualquer código com comentário: o R3 deixa de valer para shell.
   - **Recomendação:** (b), começando só com o `SC2329`. Custo: manter a lista; risco: um código da lista usado para esconder outra coisa.
2. **Branch atualizada ou fila de merge.** Exigir branch atualizada no ruleset ou usar fila de merge. **Recomendação:** branch atualizada. O `governance.yml` e o `ci.yml` não escutam `merge_group`, então na fila os checks obrigatórios ficariam pendentes; usar a fila pede mudar os dois workflows antes. O passo a passo do D05-01 inclui esta opção quando o D05-02 for decidido.
3. **Head vazio.** O escopo fala em commit vazio assinado, e o verificador aceita qualquer head assinado. (a) manter: só o operador assina, e um commit dele com conteúdo também é dele; (b) exigir que a árvore do head seja a do pai: fecha o caso de o operador assinar sem querer um commit com conteúdo, ao custo de uma regra a mais. **Recomendação:** (a), com o fluxo do `docs/signing.md` (`git commit-tree -S` com a árvore do topo revisado), que já produz o commit vazio.
4. **`gate` não é nome reservado no R4** (D05-90). O ruleset do D05-01 exige três checks, mas o R4 só reserva `governance-verifier` e `terms-verifier`. Um job `gate` num workflow novo só é barrado pelo R2, porque `.github/` é caminho de governança: a única barreira é o operador notar o homônimo antes de assinar. **Recomendação:** reservar também `gate` no R4, aceito só no job `gate` do `ci.yml`. Custo: uma entrada no R4 e um caso de teste; o leitor de nomes passa a olhar o `ci.yml` também.
5. **Toda edição do `gate.sh` conta como controle removido** (D05-94). O R3 trata a linha de comando que sai do `scripts/gate.sh` e não volta idêntica como passo perdido; editar uma linha conta como remover. Hoje, uma edição legítima (outro argumento, um passo refatorado, como as da L3D) só passa com um ADR novo no mesmo PR. A pergunta é como uma edição legítima do gate passa:
   - (a) manter: todo ajuste numa linha de comando do gate pede ADR novo;
   - (b) comparar por passo: o R3 recusa o passo cujo nome some do `gate.sh`, e a edição dentro de um passo fica com o R2 (o `gate.sh` está em `scripts/`) e a revisão;
   - (c) aceitar também um ADR alterado no mesmo PR, não só um novo.
   - **Recomendação:** (b). Custo: reescrever a parte do `gate.sh` no `controls.sh` e os testes. Risco: uma edição que neutraliza um passo sem tirá-lo (um `|| true`) só é pega pela revisão do operador antes de assinar.
6. **`defaults: run: shell:` no `ci.yml`** (D05-95). Um `defaults: run: shell: true {0}`, no topo ou no job, faz o passo `bash scripts/gate.sh --ci` não rodar nada, e a CI sai verde sem o gate. O R3 (`scripts/governance/disabling-lines.tsv`) não pega o caso, e ele também não está na lista "Não pega" do `scripts/governance/controls.sh` nem nas Consequências acima; o buraco vem da primeira versão deste ADR. Só o R2 o barra, pela assinatura. A pergunta é se o R3 recusa `defaults:` e `shell:` novos no `ci.yml` ou se o caso fica como limite documentado. **Recomendação:** recusar no R3 linha nova ou alterada com `shell:` ou `defaults:` em workflow, sem ADR novo. Custo: uma ou duas linhas no `disabling-lines.tsv` e casos de teste; o `shell: bash` do `governance.yml` já está na base e não é linha nova.
