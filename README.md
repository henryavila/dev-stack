# devstack

CLI de plataforma de desenvolvimento: cada repositório declara em `.devstack/devstack.toml` o que precisa, e o `devstack` instala e configura isso no host, sem containers.

## Estado

Marco M0, a fundação. Ainda não há funcionalidade nem binário para baixar: o repositório tem só o plano, as regras e o gate de qualidade.

## Fluxo-alvo

Ainda não implementado. Numa máquina Windows nova, quando estiver pronto:

1. Um script de PowerShell liga o WSL e instala o Ubuntu.
2. No Ubuntu, um bootstrap só com bash e curl baixa o binário fixado do `devstack` e confere o SHA-256.
3. Opcional: `devstack profile add` traz o perfil pessoal (ferramentas, dotfiles e cofre pessoal).
4. `devstack project add` em cada repositório clonado; a identidade age abre o cofre do time.
5. `devstack install` mostra o plano e sobe serviços, sites com TLS e workers.

## Onde ler mais

- [`docs/SPEC.md`](docs/SPEC.md): objetivos, não-objetivos e como a CI recusa cada não-objetivo.
- [`CLAUDE.md`](CLAUDE.md) e [`AGENTS.md`](AGENTS.md): o contrato para agentes de IA que trabalham aqui.

## Gate

```bash
bash scripts/tools.sh   # baixa as ferramentas fixadas (Linux x86_64) para .tools/
bash scripts/gate.sh    # roda todos os verificadores (ainda não existe)
```

O `scripts/gate.sh` chega no próximo passo do M0. Até lá, cada verificador roda sozinho: `bash scripts/check-terms.sh` e `bash scripts/check-nongoals.sh`.

O verificador de termos proibidos lê a lista de `FORBIDDEN_TERMS` ou do arquivo de `DEVSTACK_FORBIDDEN_TERMS`. Sem lista, ele falha fechado e o gate não passa.

## Licença

[MIT](LICENSE).
