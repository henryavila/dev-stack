# devstack — instruções para IA

CLI pública de plataforma de desenvolvimento. Cada repositório declara em `.devstack/devstack.toml` o que precisa, e a devstack instala e configura no host (WSL agora; Linux e Mac depois). Núcleo em Go.

**Contrato:** este arquivo + `.claude/rules/*`. Outras ferramentas entram por `AGENTS.md`, que só roteia. Nunca duplicar regra em outro lugar.

## Estado

M0 em andamento: o gate (`scripts/gate.sh`, verificadores `check-*`, hooks e CI), a assinatura de commit no WSL e a distro do agente estão na main; ainda não há código Go de produto nem ADR (os ADRs nascem no D05). O plano vigente é `.ai/plans/2026-12-14-devstack-escopo.md`, fonte única de decisões, arquitetura, qualidade e marcos. Não começar um marco sem o sim do operador.

## Onde fica cada coisa

| Caminho | O que é |
|---|---|
| `.ai/plans/` | planos de agente, `AAAA-MM-DD-feature.md` |
| `.ai/research/` | relatórios de investigação que sustentam os planos |
| `.ai/memory/` | memória do projeto (índice `MEMORY.md` + tópicos) |
| `.claude/rules/` | regras por caminho (`paths:`); poucas carregam sempre |
| `docs/` | só leitura humana: `SPEC.md`, `adr/`, contratos, notas do Mac |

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

As regras por caminho do código nascem junto com o ADR de cada uma: as transversais no M0 (D05); a de site na abertura do M1, a de cofre (`internal/provider/vault/**`) na do M2, a de worker na do M3 e a de `files` na do M5. Cada regra nova ganha linha na tabela acima. A regra aponta para o ADR; não repete o texto dele.

## Comandos

- `bash scripts/tools.sh`: instala em `.tools/` as ferramentas do gate, nas versões de `scripts/tools.versions`.
- `bash scripts/gate.sh`: o gate inteiro (verificadores `check-*`, shellcheck, testes de `scripts/`, pacotes permitidos de `scripts/gate-packages.txt`, arquivos `.go` fora de todo build, `go vet` e `golangci-lint` para linux, darwin e windows, `go test` nativo); sai 0, 1 (achado) ou 2 (incompleto). O `check-coverage` mede o alvo linux com cgo ligado e só roda num host linux com compilador C; fora disso sai 2. `--ci` pula só o `check-terms` e só é aceito com `GITHUB_ACTIONS=true`.
- `bash scripts/install-hooks.sh`: aponta o `core.hooksPath` do clone para `scripts/hooks`.

Script de `scripts/` que roda direto (`scripts/*.sh` com shebang e `scripts/hooks/*`) fica em 100755 no índice; a biblioteca carregada por `source` (`scripts/*_testlib.sh`) fica em 100644. O `scripts/modes_test.sh` confere.

Os hooks (pre-commit e pre-push) e a CI (`.github/workflows/ci.yml`) chamam o mesmo `scripts/gate.sh`. No pre-commit, o `check-terms` do gate lê o índice que vira o commit (inclusive em `commit -a`, `commit -- <caminho>` e `commit -i`). O pre-push, antes do gate, roda o `check-terms` na árvore de cada commit novo do push, porque um commit de correção por cima não tira o termo do histórico. Novo é o que o destino não tem: o intervalo a partir do sha remoto ou, sem ele, o que não está em `refs/remotes/<destino>/*` (as refs de outro remoto não contam; num push por URL, todo commit alcançável). Essas refs de rastreio são locais e podem estar velhas (depois de um `remote set-url`, ou quando o destino apagou a branch e não houve `fetch --prune`); aí um commit que o destino já não tem não é conferido. Blob ou árvore numa ref não tem commit para conferir e é recusado. A CI passa `--ci`: roda código do PR, então não recebe segredo, e os termos proibidos ficam com o job terms-verifier (pull_request_target, verificador da base). Os hooks nunca passam `--ci`.
