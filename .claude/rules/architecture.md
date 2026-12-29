---
paths:
  - "internal/**"
  - "cmd/**"
---

# Arquitetura do núcleo

Vale ao criar ou mudar qualquer código Go de `internal/` ou `cmd/`.

| Decisão | ADR |
|---|---|
| Siga desejado → observado → plano → aplicar; mantenha `plan` e `resolve` puros, sem IO (ainda sem verificador) | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) |
| Use um provider por tipo de recurso; tipo novo pede ADR | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) |
| Deixe units do systemd, launchd e caminhos do sistema fora do modelo | [0001](../../docs/adr/0001-modelo-de-recursos-e-providers.md) |
| Importe só o que a tabela permite; pacote novo, de topo ou subpacote de `internal/`, pede ADR e uma linha em `scripts/gate-packages.txt`; cada linha é um pacote exato; o gate recusa todo outro pacote com pasta no repositório que o `go list` alcança (inclusive `testdata/` e módulo aninhado por `replace`) e o symlink sob `internal/` ou `cmd/`; `GOROOT` ou `GOMODCACHE` sobre arquivo rastreado e `realpath` que falha dão 2 | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) |
| Não importe `host/real` fora de `cmd/devstack` nem `testkit` fora de `_test.go` | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) |
| Respeite o teto de 26.000 linhas do núcleo e o de cada pacote (`scripts/limits/ceilings.tsv`); o subpacote com linha própria na tabela sai da soma do grupo `/*` e do limite de cada um | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md), [0040](../../docs/adr/0040-tetos-por-pacote-medidos.md), [0041](../../docs/adr/0041-tetos-redistribuidos.md), [0042](../../docs/adr/0042-teto-proprio-do-vault.md), [0043](../../docs/adr/0043-total-do-nucleo-e-tetos-ate-o-m5.md), [0044](../../docs/adr/0044-pacote-vaultgit.md), [0046](../../docs/adr/0046-pacote-vaultdisk.md), [0048](../../docs/adr/0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) |
| Ponha no `vaultgit` o que só fala com o git do cofre; ele importa só `domain` e `host`, só o `provider/vault` o importa, e nada dele recebe `Secret` nem conteúdo aberto | [0044](../../docs/adr/0044-pacote-vaultgit.md) |
| Ponha no `vaultdisk` o registro do cofre (impressões, a escolha em três vias, a lista de pessoas aceita) e a guarda dos caminhos; ele importa só `host`, só o `provider/vault` o importa, e nada dele recebe `Secret` nem conteúdo aberto | [0046](../../docs/adr/0046-pacote-vaultdisk.md) |
| Não crie variável de pacote mutável; leia ambiente só em `cmd` e `config` (AP-2) | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) |
| Defina vocabulários como tipos em `domain`; não compare literal (AP-5) | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) |
| Gere schema, help e tabelas do código; nunca edite à mão | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) |
| Ponha regra em `app`, não na UI; nunca rode o motor atrás de `tee` | [0002](../../docs/adr/0002-dependencias-nucleo-e-teto-por-pacote.md) |
| Use só os nomes exportados que o ADR 0023 lista em `domain`, `host`, `provider`, `ui/cli`, `app`, `testkit` e `cmd`; nome exportado novo nesses pacotes pede ADR | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Não use cgo: nada de `import "C"`, arquivo de fonte que não é Go nem `//go:linkname` em `internal/` e `cmd/` (L-CGO) | [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |
| Não importe adaptador; use a porta `Platform` | [0009](../../docs/adr/0009-contrato-de-plataforma.md) |
| Não teste o nome da plataforma nem escreva caminho absoluto do sistema fora de `platform/` | [0009](../../docs/adr/0009-contrato-de-plataforma.md) |
| Serialize toda operação que muda o host pela trava global; `check` não trava | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) |
| Grave cada ação no journal antes e depois; retome pelo observado | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) |
| Dê limite a toda chamada de `Exec` e encerre a árvore de filhos | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) |
| Remova só o que a devstack criou, com plano, `--apply` e contagem de referências | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) |
| Teste a remoção de todo provider que cria, ou declare que ele não remove | [0010](../../docs/adr/0010-execucao-install-remove-ensure.md) |
| No núcleo do M1, exporte só os nomes que os ADRs 0023 e 0026 listam; nome novo pede ADR | [0026](../../docs/adr/0026-nucleo-do-m1.md) |
| Método novo em `Platform` pede ADR | [0028](../../docs/adr/0028-plataforma-linux-e-providers-do-m1.md) |
| A tarefa SYSTEM só lê pedido validado e nunca instala CA; nada que o usuário comum grava roda elevado sem conferir o hash | [0029](../../docs/adr/0029-plataforma-wsl.md) |

## Antes de mudar

Pacote de topo, interface de `domain`, `host` ou `provider`, tabela de importação, teto ou contrato de plataforma pedem ADR novo que substitua o atual, e esta regra muda no mesmo commit (`keeping-rules-current`).
