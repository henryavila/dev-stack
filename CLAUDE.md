# devstack — instruções para IA

CLI pública de plataforma de desenvolvimento. Cada repositório declara em `.devstack/devstack.toml` o que precisa, e a devstack instala e configura no host (WSL agora; Linux e Mac depois). Núcleo em Go.

**Contrato:** este arquivo + `.claude/rules/*`. Outras ferramentas entram por `AGENTS.md`, que só roteia. Nunca duplicar regra em outro lugar.

## Estado

M0 fechado na parte local em 2026-12-27: o gate, os hooks, o hook do Claude Code, a assinatura de commit no WSL, a distro do agente, o esqueleto em Go e o e2e do hello. O M1 está na `main` desde 2026-12-29 (PR nº 2), provado na CI num container Linux e num Windows real: os comandos `validate`, `project add`, `project list`, `check`, `install` e `version` existem, com os providers de pacote, serviço, CA, site e ferramenta. A `v0.1.0` só tem a tag, porque o job que publica falhou; a primeira release é a `v0.1.1`. O M2 traz o cofre do time: `identity new/import/show` e `vault capture/edit/apply/status/list/recipients/rotated`, com os tipos `env-file`, `file`, `glob` e `json`, provados no container (A4, A10 parte 1 e A12) e no Windows real (`a1_m2`). O filtro por máquina, `env-token`, `login` e o cofre pessoal ficam para o M5. Faltam provar na CI o `governance.yml` (espera a política de Actions do operador) e o `sinais.yml`. O operador autorizou em 2026-12-29 push, PR, merge e tag dos marcos M1 a M6, com a CI verde. Os ADRs (`docs/adr/`) seguem propostos até o aceite dele. O plano vigente é `.ai/plans/2026-12-14-devstack-escopo.md`, fonte única de decisões, arquitetura, qualidade e marcos; a ordem de execução do que falta, do M0 ao M6, está em `.ai/plans/2026-12-23-execucao-restante.md`.

## Onde fica cada coisa

| Caminho | O que é |
|---|---|
| `.ai/plans/` | planos de agente, `AAAA-MM-DD-feature.md` |
| `.ai/research/` | relatórios de investigação que sustentam os planos |
| `.ai/memory/` | memória do projeto (índice `MEMORY.md` + tópicos) |
| `.claude/rules/` | regras por caminho (`paths:`); poucas carregam sempre |
| `docs/` | só leitura humana: `SPEC.md`, `adr/`, contratos, notas do Mac |
| `bootstrap.sh`, `preflight/`, `windows/` | instalação: binário fixado, preflight de produção e WSL (ADR 0030) |

## HARD GATES

- **Repositório público.** Nada da org entra em código, docs, `.ai/` ou `.claude/`: nome, repositórios privados, hostnames, máquinas, domínios internos, segredos. Usar os nomes neutros de `.ai/plans/README.md`.
- **Gate que falha se corrige pela causa, nunca removendo o gate.** Proibido usar `--no-verify`, `//nolint` sem ADR, `t.Skip` sem issue ou baixar limite e cobertura. Limites só mudam por ADR.
- **Regra e ADR andam com o código.** Mudou contrato, interface ou padrão: a regra e o ADR afetados mudam no mesmo commit (`.claude/rules/keeping-rules-current.md`).
- **Estrutura não nasce em cartão de funcionalidade.** Pacote de topo novo, dependência nova ou interface nova pedem ADR e cartão próprio, revisado pelo operador.
- **Cartão só fecha com o e2e real da área verde.** Fake sozinho não prova nada.
- **Antipadrões** AP-1..AP-14 em `.ai/memory/antipatterns.md`: consultar antes de desenhar hook, executor, teste ou config.

## Regras por contexto

| Regra | Quando |
|---|---|
| `.claude/rules/keeping-rules-current.md` | Sempre (always-on). Depois de mudar contrato ou padrão. |
| `.claude/rules/placement.md` | Ao criar plano, pesquisa, memória, ADR ou doc. |
| `.claude/rules/architecture.md` | `internal/**`, `cmd/**`: modelo, dependências, plataforma, execução (ADRs 0001, 0002, 0009, 0010, 0023). |
| `.claude/rules/providers.md` | `internal/{domain,provider,platform,host,app}/**`: efeitos, sandbox, `Secret`, motor de hooks (ADRs 0003–0005, 0023). |
| `.claude/rules/vault.md` | `internal/seal/**`, `internal/provider/vault/**`, `internal/vaultdisk/**`, `internal/vaultgit/**`: cofre (ADRs 0031, 0044, 0046). |
| `.claude/rules/hooks.md` | `catalog/**`, `packs/**`: hooks como processo (ADR 0005). |
| `.claude/rules/output.md` | `internal/{ui,app}/**`, `cmd/**`: schema 1 e códigos 0/1/2 (ADRs 0006, 0023). |
| `.claude/rules/config-state.md` | `internal/{config,resolve,state,plan,provider,app}/**`, `catalog/**`, `packs/**`: TOML, locks e estado (ADRs 0007, 0008). |
| `.claude/rules/cli-api.md` | `internal/{app,ui}/**`: CLI pública como API (ADR 0011). |
| `.claude/rules/testing.md` | `**/*_test.go`, `internal/testkit/**`, `e2e/**`: estratégia de testes e harness do e2e (ADRs 0012, 0025). |
| `.claude/rules/gate.md` | `scripts/**`, `.github/**`, `.golangci*`, `docs/SPEC.md`, `gatelint/**`, `go.mod`, `go.sum`: gate, limites, termos, não-objetivos, modos, analisador próprio (ADRs 0014–0016, 0020, 0021, 0024). |
| `.claude/rules/ai-hooks.md` | `scripts/ai-*`, `scripts/adversarial*`, `.claude/**`: `ai-context-lint`, `adversarial-review` e o hook do Claude Code (ADR 0013). |
| `.claude/rules/governance.md` | `.github/**`, verificador de governança, assinatura, distro, `.ai/memory/**`: ADRs 0017–0019. |

As regras por caminho do código nascem junto com o ADR de cada uma. As transversais nasceram no D05 (índice em `docs/adr/README.md`); a dos hooks de IA, no D08. A do cofre (`internal/provider/vault/**`) está em `providers.md` e `architecture.md` (ADRs 0031, 0044 e 0046). A de worker nasce na abertura do M3, e a de `files`, na do M5. Cada regra nova ganha linha na tabela acima. A regra aponta para o ADR; não repete o texto dele.

## Comandos

- `bash scripts/tools.sh`: instala em `.tools/` as ferramentas do gate, nas versões de `scripts/tools.versions`.
- `bash scripts/gate.sh`: o gate inteiro (módulos Go completos no `go.mod` e no `go.sum`, verificadores `check-*` (entre eles o `check-shell-lints`, com os lints de shell), o `ai-context-lint` (camada de instruções) e o `adversarial-review` (linhas novas desde a base; ADR 0013), shellcheck nos `.sh` e no shell sem extensão reconhecido pelo shebang (`scripts/shell/shebang.sh`), testes de `scripts/`, ao mesmo tempo e com teto (`scripts/gate/tests.sh`), e recusa de `*_test.sh` em subpasta, pacotes permitidos de `scripts/gate-packages.txt` (inclui `e2e/suite`), arquivos `.go` fora de todo build, `go vet` e `golangci-lint` para linux, darwin e windows, `go test` nativo, e o `gatelint`, o analisador próprio do gate (ADR 0024), compilado numa pasta temporária e rodado para linux, darwin e windows; os passos estáticos (pacotes permitidos, arquivos Go fora do build, `go vet`, `golangci-lint` e `gatelint`) usam a tag `e2e` (ADR 0025) e o `go test` roda sem ela); sai 0, 1 (achado) ou 2 (incompleto). O passo "módulos Go" precisa de rede na primeira execução, para baixar o `golang.org/x/tools`; sem o tipo `Secret` com o método `Reveal` em `internal/domain`, o `gatelint` sai 2 (falha fechada). O `check-coverage` mede o alvo linux com cgo ligado e só roda num host linux com compilador C; fora disso sai 2. O `adversarial-review` compara com o merge-base da `origin/main`; sem ela sai 2. `--ci` pula só o `check-terms` e só é aceito com `GITHUB_ACTIONS=true`.
- `bash scripts/install-hooks.sh`: aponta o `core.hooksPath` do clone para `scripts/hooks`.
- `bash scripts/check-trailer.sh --range <base>..<head>` (ou `--message <arquivo>`, o que o hook `commit-msg` chama): confere o trailer `Entrega: <id>` (`D16`, `M1-45` ou `avulso`), obrigatório em todo commit que não é merge, a partir da data gravada no script; sai 0, 1 ou 2.
- `bash scripts/sinais.sh [--json] [--abrir]`: os sinais de alerta do escopo; sai 0, 1 (algum alerta) ou 2 (algum não medido). `--abrir` cria as issues no GitHub.

Script de `scripts/` que roda direto (`scripts/*.sh` com shebang e `scripts/hooks/*`) fica em 100755 no índice; a biblioteca carregada por `source` (`scripts/*_testlib.sh`) fica em 100644. O `scripts/modes_test.sh` confere.

Os hooks pre-commit e pre-push e a CI (`.github/workflows/ci.yml`) chamam o mesmo `scripts/gate.sh`; o commit-msg chama o `scripts/check-trailer.sh`. No pre-commit, o `check-terms` do gate lê o índice que vira o commit (inclusive em `commit -a`, `commit -- <caminho>` e `commit -i`). O pre-push, antes do gate, roda o `check-terms --objects` na árvore, nos cabeçalhos e na mensagem de cada commit novo do push (um commit de correção por cima não tira o termo do histórico), nos de cada tag anotada e no nome de cada ref remota. Novo é o que o destino não tem: o intervalo a partir do sha remoto ou, sem ele, o que não está em `refs/remotes/<destino>/*` (as refs de outro remoto não contam; num push por URL, todo commit alcançável). Essas refs de rastreio são locais e podem estar velhas (depois de um `remote set-url`, ou quando o destino apagou a branch e não houve `fetch --prune`); aí um commit que o destino já não tem não é conferido. Blob ou árvore numa ref não tem commit para conferir e é recusado. A CI passa `--ci`: roda código do PR, então não recebe segredo, e os termos proibidos ficam com o job terms-verifier (pull_request_target, verificador da base), que confere a árvore, os cabeçalhos e a mensagem de cada commit de `base..head` do PR, o nome da branch do head e o título e a descrição do PR. Os hooks nunca passam `--ci`.
