# ADRs

Registro das decisões de arquitetura e de processo da devstack. Cada ADR vale sozinho; o escopo v2 (`.ai/plans/2026-12-14-devstack-escopo.md`) é de onde elas vieram.

## Como funciona

- **Status:** `Proposto` pode ser editado; `Aceito` é imutável. Uma decisão nova sobre o mesmo assunto ganha um ADR novo, que diz qual substitui (`.claude/rules/keeping-rules-current.md`).
- **Aceite:** só o operador aceita, trocando o status na mesma mudança que resolve os itens "Em aberto" do ADR.
- **Regra por caminho:** cada ADR tem pelo menos uma regra em `.claude/rules/` que aponta para ele e carrega quando o agente mexe no código afetado.
- **Numeração:** os números 0001 a 0013 são os que o escopo cita ("ADR 3", "ADR 10"); 0014 a 0021 registram o gate e a governança que já existiam; 0022 é a tabela de decisões por padrão; 0023 e 0024 são do D06 (as assinaturas Go e o analisador próprio do gate); 0025 é o harness do e2e; 0026 a 0039 são os desenhos das entregas do M1 ao M6; de 0040 em diante, por ordem de criação.

## Índice

| ADR | Título | Status | Regra |
|---|---|---|---|
| [0001](0001-modelo-de-recursos-e-providers.md) | Modelo de recursos e o mapa tipo ↔ provider | Proposto | `architecture` |
| [0002](0002-dependencias-nucleo-e-teto-por-pacote.md) | Dependências entre pacotes, núcleo e teto por pacote | Proposto | `architecture` |
| [0003](0003-efeitos-executor-so-leitura-e-sandbox.md) | Efeitos, executor só leitura e sandbox | Proposto | `providers` |
| [0004](0004-tipo-secret.md) | Tipo `Secret` | Proposto | `providers` |
| [0005](0005-hooks-como-processo.md) | Hooks como processo | Proposto | `hooks`, `providers` |
| [0006](0006-saida-schema-1-e-codigos-de-saida.md) | Saída schema 1 e códigos de saída | Proposto | `output` |
| [0007](0007-toml-schema-precedencia-e-locks.md) | TOML, schema gerado, precedência de fontes, perfis de projeto e locks | Proposto | `config-state` |
| [0008](0008-estado-do-host.md) | Estado do host | Proposto | `config-state` |
| [0009](0009-contrato-de-plataforma.md) | Contrato de plataforma | Proposto | `architecture` |
| [0010](0010-execucao-install-remove-ensure.md) | Execução de `install`, `remove` e `ensure` | Proposto | `architecture` |
| [0011](0011-cli-publica-como-api.md) | CLI pública como API versionada | Proposto | `cli-api` |
| [0012](0012-estrategia-de-testes.md) | Estratégia de testes | Proposto | `testing` |
| [0013](0013-hooks-de-ia.md) | Hooks de IA | Proposto | `ai-hooks` |
| [0014](0014-gate-unico-e-ferramentas-fixadas.md) | Gate único e ferramentas fixadas | Proposto | `gate` |
| [0015](0015-limites-e-cobertura.md) | Limites e cobertura | Proposto | `gate` |
| [0016](0016-termos-proibidos.md) | Termos proibidos | Proposto | `gate` |
| [0017](0017-governanca-protegida.md) | Governança protegida | Proposto | `governance` |
| [0018](0018-assinatura-de-commit-no-wsl.md) | Assinatura de commit no WSL | Proposto | `governance` |
| [0019](0019-distro-dos-agentes.md) | Distro dos agentes `devstack-agent` | Proposto | `governance` |
| [0020](0020-nao-objetivos-e-sinais.md) | Não-objetivos e sinais | Proposto | `gate` |
| [0021](0021-modos-de-script-e-auxiliares-do-gate.md) | Modos de script e auxiliares do gate | Proposto | `gate` |
| [0022](0022-decisoes-por-padrao-do-produto.md) | Decisões por padrão do produto | Aceito (coluna Decisão) | — |
| [0023](0023-esqueleto-do-d06-assinaturas-go.md) | Esqueleto do D06: assinaturas Go | Proposto | `architecture`, `providers`, `output` |
| [0024](0024-analisador-proprio-do-gate.md) | Analisador próprio do gate | Proposto | `gate` |
| [0025](0025-harness-do-e2e.md) | Harness do e2e | Proposto | `testing` |
| [0026](0026-nucleo-do-m1.md) | Núcleo do M1 | Proposto | `architecture`, `config-state`, `testing` |
| [0027](0027-verificador-de-consumidor.md) | Verificador de consumidor | Proposto | `gate`, `testing` |
| [0028](0028-plataforma-linux-e-providers-do-m1.md) | Plataforma `linux` e providers do M1 | Proposto | `providers`, `architecture`, `testing` |
| [0040](0040-tetos-por-pacote-medidos.md) | Tetos por pacote medidos no M1 | Proposto | `architecture` |
| [0029](0029-plataforma-wsl.md) | Plataforma `wsl`: partes do Windows | Proposto | `architecture`, `testing` |
| [0030](0030-release-bootstrap-e-preflight.md) | Release, bootstrap, preflight e trailer | Proposto | `gate`, `config-state` |
| [0031](0031-cofre.md) | Cofre: formato, identidade, `apply` seguro e rotação | Proposto | `vault`, `providers`, `config-state` |
| [0041](0041-tetos-redistribuidos.md) | Tetos redistribuídos para a plataforma e o cofre | Proposto | `architecture` |
| [0042](0042-teto-proprio-do-vault.md) | Teto próprio para o provider do cofre | Proposto | `architecture`, `gate` |
| [0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) | Total do núcleo e tetos por pacote até o M5 | Proposto | `architecture`, `gate` |
| [0044](0044-pacote-vaultgit.md) | Pacote `vaultgit`: o clone do cofre | Proposto | `architecture` |
| [0046](0046-pacote-vaultdisk.md) | Pacote `vaultdisk`: o registro e os caminhos do cofre | Proposto | `architecture` |
| [0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) | Total do núcleo em 26.000 e tetos por pacote até o M5 | Proposto | `architecture`, `gate` |
