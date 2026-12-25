---
paths:
  - ".github/**"
  - "scripts/check-governance*"
  - "scripts/governance/**"
  - "scripts/wsl-ssh-sign*"
  - "scripts/agent-distro*"
  - "scripts/agent-distro/**"
  - "docs/signing.md"
  - "docs/agent-distro.md"
  - ".ai/memory/**"
---

# Governança, assinatura e distro dos agentes

Vale ao mexer nos workflows, no verificador de governança, no programa de assinatura do WSL, na distro `devstack-agent` ou na memória (`.ai/memory/`, caminho de governança).

| Decisão | ADR |
|---|---|
| Rode os verificadores em `pull_request_target`, com o código da `main`; nunca execute o conteúdo do PR | [0017](../../docs/adr/0017-governanca-protegida.md) |
| Não crie job com `id` ou `name:` `governance-verifier` ou `terms-verifier` fora do `governance.yml` | [0017](../../docs/adr/0017-governanca-protegida.md) |
| Não use `gate` como `id` nem como palavra no `name:` de job, salvo no job `gate` do `ci.yml`; não calcule o `name:` de job com `${{ }}` | [0017](../../docs/adr/0017-governanca-protegida.md) |
| Caminho de governança só entra com o head assinado por chave do `allowed_signers` da base | [0017](../../docs/adr/0017-governanca-protegida.md) |
| `gatelint/` inteira é caminho de governança (`GOV_PATHS`): mudar um lint é mudar o gate | [0024](../../docs/adr/0024-analisador-proprio-do-gate.md) |
| Não desligue controle (job, `if:`, `shell:`, `defaults:` ou `BASH_ENV` de workflow, `continue-on-error`, hook, passo do gate, `//nolint`, `shellcheck disable`, exclusão de lint) sem ADR novo | [0017](../../docs/adr/0017-governanca-protegida.md) |
| `# shellcheck disable=` sem ADR só na forma `# shellcheck disable=<código> # <motivo>`, com um código da lista `scripts/governance/shellcheck-allowed.txt` (hoje só o `SC2329`) | [0017](../../docs/adr/0017-governanca-protegida.md) |
| Mantenha o `gate.sh` na forma que o `gate-steps.awk` lê: passo é `run_step <nome>` no começo da linha; um nome que some é passo perdido; o resto do `gate.sh` fica com a revisão do operador | [0017](../../docs/adr/0017-governanca-protegida.md) |
| O `check-governance.sh` sai 2 se um auxiliar de `scripts/governance/` ou o `scripts/shell/shebang.sh` falta, é ilegível, é link ou não carrega, e se uma regex da tabela do R3 não compila; auxiliar novo entra no `GOV_LIBS` ou `GOV_DATA` dele; o shell sem `.sh` do R3 é o do `shell_shebang` do gate, lido do blob do PR | [0021](../../docs/adr/0021-modos-de-script-e-auxiliares-do-gate.md) |
| Não afrouxe o `link-de-shell`: o R3 não segue link, e todo link com caminho de shell na árvore do merge falha fechado, mudado ou não pelo PR | [0017](../../docs/adr/0017-governanca-protegida.md) |
| YAML que o verificador não lê falha fechado (inclusive TAB e chave com escape, tag, âncora, alias, `?` ou `<<`); não afrouxe essa recusa | [0017](../../docs/adr/0017-governanca-protegida.md) |
| PR de fork é recusado | [0017](../../docs/adr/0017-governanca-protegida.md) |
| Assine só pelo `ssh-keygen.exe` do OpenSSH fixado no `.versions`, conferido pelo banner e pelo SHA-256 antes de cada assinatura, com chave `ed25519-sk` e toque | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) |
| O programa de assinatura roda da cópia instalada fora do clone, nunca do clone; instale e aprove por `refs/remotes/origin/...` ou SHA completo, nunca por nome curto, que uma tag pode sombrear | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) |
| Troque a versão do OpenSSH só pelo `.versions`, sem ADR novo; a troca é caminho de governança e pede aprovação assinada | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) |
| O principal do `allowed_signers` (e o `-C` da chave) é um identificador que pode ser público, nunca e-mail da organização | [0018](../../docs/adr/0018-assinatura-de-commit-no-wsl.md) |
| A distro dos agentes fica sem interop, automount, WSLg, GPU e sudo | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| O token do agente não tem permissão de administração; o operador o confere fora da distro | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| Rode o `verify.sh` pela cópia de root, com `env -i` e sem shell de login | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| A sonda do vsock dá FALHA se o 9P do Windows conectar e só dá `ok` com código 0 e a linha de sucesso, depois de tentar cada porta uma vez; o ruleset só liga depois de ela sair `ok` na distro | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| O `create.sh` copia o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh`, e o `check_self` dá FALHA se algum falta, é link, não é de root ou não é arquivo regular | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| Atualize a cópia de root de uma distro existente pelo `create.sh --refresh`, que lê os três arquivos de um ref pelo git (nome completo `refs/...` ou SHA completo, nunca nome curto), nunca da árvore de trabalho, e não roda o `setup.sh` nem recria a distro | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| O `verify.sh` procura o `wsl.exe` e o `cmd.exe` no `PATH` de quem chamou e sempre nos diretórios fixos | [0019](../../docs/adr/0019-distro-dos-agentes.md) |
| Nada do `verify-sondas.sh` roda no nível de topo: o `main` roda o `check_self` e só então o carrega, e da cópia de root só se ele e a pasta são de root, sem link; senão os itens dele são FALHA | [0019](../../docs/adr/0019-distro-dos-agentes.md) |

## Antes de mudar

Regra nova do verificador, caminho de governança novo, outro meio de assinar ou outra chave do `wsl.conf` pedem ADR novo que substitui o anterior, e esta regra muda no mesmo commit (`keeping-rules-current`).
