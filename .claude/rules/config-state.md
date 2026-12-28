---
paths:
  - "internal/config/**"
  - "internal/resolve/**"
  - "internal/state/**"
  - "internal/plan/**"
  - "internal/provider/**"
  - "internal/app/**"
  - "catalog/**"
  - "packs/**"
---

# Config, resolução e estado do host

Vale ao mexer na leitura do `devstack.toml`, do catálogo e dos packs, na resolução e no plano, ou em código (providers, casos de uso) que lê ou pede mudança no estado do host.

| Decisão | ADR |
|---|---|
| Um `.devstack/devstack.toml` por projeto, com `schema = 1`; chaves em inglês | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Gere o JSON Schema das structs de `config`; nunca o edite à mão | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Precedência: TOML > `mise.toml`/`.tool-versions` > `composer.json`/`package.json`/`.nvmrc` | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Faixas que não se cruzam sem valor no TOML são erro do `validate`, citando as duas fontes | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Perfil de projeto: `inherit = true` funde por chave; `prod` é sempre `inherit = false` | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Escreva no projeto só o que o contrato lista (cofre, steps, chaves declaradas, bloco do `mise.local.toml`, ACLs) | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Atualizar `devstack.lock` ou `profile.lock` é comando explícito, nunca efeito colateral | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| `catalog/` e `packs/` são dados TOML; só `config` os lê | [0007](../../docs/adr/0007-toml-schema-precedencia-e-locks.md) |
| Só `state` escreve em `~/.local/state/devstack`, com escrita atômica; os outros usam a API dele | [0008](../../docs/adr/0008-estado-do-host.md) |
| Identidade do projeto = pasta registrada + `project.id`, nunca o remoto | [0008](../../docs/adr/0008-estado-do-host.md) |
| Journal antes e depois de cada ação; só `create` sem "depois" vira "criado" | [0008](../../docs/adr/0008-estado-do-host.md) |
| Ação que falhou com `host.ErrNoRoot` não rodou: a origem volta à de antes do `Begin` | [0008](../../docs/adr/0008-estado-do-host.md) |
| Recurso igual ao desejado sem journal é "adotado" e não sai sem flag e confirmação | [0008](../../docs/adr/0008-estado-do-host.md) |
| Serviço único: interseção das faixas, versão gravada no lock do host, sem migrar dados | [0008](../../docs/adr/0008-estado-do-host.md) |
| Escreva no estado só pela `Session`, que existe com a trava; `config` recebe bytes e não lê arquivo | [0026](../../docs/adr/0026-nucleo-do-m1.md) |
| `devstack.lock` é TOML com `schema`, versão e SHA-256 por plataforma; quem baixa confere o hash a cada uso | [0030](../../docs/adr/0030-release-bootstrap-e-preflight.md) |
| Chave de `.env` com dois donos é erro do `validate`, salvo em `except` | [0031](../../docs/adr/0031-cofre.md) |
| O `config` lê o `devstack.lock` com as mesmas regras do `preflight/fetch.sh`; lock torto é erro em qualquer perfil, e só o `prod` o exige | [0030](../../docs/adr/0030-release-bootstrap-e-preflight.md) |

## Antes de mudar

Mudar o formato do `devstack.toml`, do `profile.toml`, de um lock ou do estado do host pede ADR novo que substitua o 0007 ou o 0008, e esta regra muda no mesmo commit (`keeping-rules-current`).
