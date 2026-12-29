---
paths:
  - "**/*_test.go"
  - "internal/testkit/**"
  - "e2e/**"
---

# Testes

Vale ao escrever teste, fake, harness de contrato ou e2e.

| Decisão | ADR |
|---|---|
| Teste o comportamento; nunca leia arquivo-fonte `.go` ou `.sh` para procurar texto (AP-11) | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Não confira argv exato, salvo quando o argv é o contrato | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Fake só em `internal/testkit`, um por ferramenta; `testkit` só em `_test.go` | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| A suíte de contrato roda contra o fake e contra o real; fake que diverge quebra a CI | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Provider com `Apply` de criação tem remoção testada no contrato ou declara que não remove | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Ação `read` deixa o fake igual; ação que muda o fake declara outro efeito | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| `config`, `resolve` e `plan`: tabela + golden, propriedades de união e de plano vazio | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Caso de borda conhecido vira um teste por caso | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| E2E de PR usa o binário do próprio job, nunca a release | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| A suíte do e2e é uma só (`e2e/suite`, tag `e2e`) e roda dentro do ambiente; o shell de `e2e/linux` (`run.sh` e `Containerfile`, job `e2e-linux`) e o de `e2e/windows` (`run.sh`, job `e2e-wsl`; o modo `--windows`, do `hosted.sh`, e o `start.ps1`, que prepara o Windows, só no runner hospedado) o cria e destrói; nada de literal `podman` em `.go` | [0025](../../docs/adr/0025-harness-do-e2e.md) |
| Caso que muda o Windows (CA, hosts, firewall, tarefa, `wsl --shutdown`) só no runner hospedado `windows-2025`, nunca na máquina de alguém | [0025](../../docs/adr/0025-harness-do-e2e.md) |
| Distro WSL do e2e tem nome próprio e marcador; nunca `wsl --shutdown` nem mudança no Windows fora de máquina descartável | [0025](../../docs/adr/0025-harness-do-e2e.md) |
| O caminho da pessoa nova começa pelo `bootstrap.sh` e, depois dele, chama `devstack` pelo `PATH` de um shell novo, nunca pelo caminho do binário | [0025](../../docs/adr/0025-harness-do-e2e.md) |
| Check obrigatório condicional decide dentro do job; nunca por `paths:` | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Cartão fecha com o check da área `success` no SHA final; fake sozinho não fecha (AP-10) | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Sem `t.Skip` sem issue (HARD GATE) | [CLAUDE.md](../../CLAUDE.md) |
| Provider novo entra em `providers()` do `cmd`, ganha exemplo em `samples()` e sai da `pending()` no mesmo commit | [0012](../../docs/adr/0012-estrategia-de-testes.md), [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| `Exec`, `Lock`, `FS` e `Clock`: a mesma tabela de casos contra o `testkit` e o `host/real` | [0026](../../docs/adr/0026-nucleo-do-m1.md) |
| Caso do e2e que prova funcionalidade cita o id de `docs/consumers.md` em `consumers` | [0027](../../docs/adr/0027-verificador-de-consumidor.md) |
| Caso que instala pacote ou usa sudo roda com o usuário `dono` (`container-dono`); o `devstack` continua sem sudo | [0028](../../docs/adr/0028-plataforma-linux-e-providers-do-m1.md) |
| Teste que abre o devstack usa o `newSandbox`: o `PATH` tem só o que o teste liga por nome, e programa do sistema é falso. O `TestMain` de `cmd/devstack` põe armadilhas na frente do `PATH`, e armadilha tocada derruba a suíte; programa novo do adaptador entra em `hostPrograms()` | [0028](../../docs/adr/0028-plataforma-linux-e-providers-do-m1.md) |
| PowerShell, shell e unit do adaptador `wsl` moram em `internal/platform/wsl/scripts/` e entram como constante gerada por teste com `-update`; os de shell rodam de verdade no `TestHostsRestore` e no `TestHostsKeep`, chamados pelo `scripts/e2e-bootstrap_test.sh` | [0029](../../docs/adr/0029-plataforma-wsl.md) |

## Antes de mudar

Camada nova, mudança no container ou no Windows do e2e, ou afrouxar uma proibição pede ADR novo que substitua o 0012, e esta regra muda no mesmo commit (`keeping-rules-current`, item 5).
