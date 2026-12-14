# Manter regras, ADRs e docs atuais (HARD GATE, always-on)

Uma regra desatualizada ensina o padrão antigo ao próximo agente, e ele regride o sistema. No motor antigo, 31 commits de correção mexeram só no README, que vivia fora de sincronia com o código.

## A regra

Mudou contrato, interface, padrão ou gate? A entrega só está completa quando as regras, os ADRs e os docs afetados refletem a mudança, **no mesmo commit**.

## Conta como mudança que exige atualizar

1. Interface ou tipo de `internal/domain`, ou o contrato de um provider.
2. Formato do `devstack.toml`, do `profile.toml`, da saída `--json` ou dos códigos de saída.
3. O contrato de hook do catálogo ou o contrato de plataforma.
4. Comando ou flag da CLI, novo, renomeado ou removido.
5. Gate de qualidade: limite, lint, regra de dependência, e2e.
6. Antipadrão novo descoberto (vai para `.ai/memory/antipatterns.md`).

Lógica interna que não muda o contrato não pede atualização.

## Como fazer

1. Procure as regras e os ADRs afetados: `grep -rn '<símbolo>' .claude/rules docs/adr CLAUDE.md`.
2. Atualize **no lugar**. Não crie `x-v2.md` ao lado.
3. A regra aponta para o ADR; não copia o texto dele.
4. ADR aceito não é reescrito. Uma decisão nova ganha um ADR novo, que substitui o anterior e diz qual.
5. Docs gerados do código (schema, help, tabelas do README) são regenerados no mesmo commit. A CI recusa a divergência.
6. Regra nova ganha linha na tabela "Regras por contexto" do `CLAUDE.md`.

## Antipadrões

- "Atualizo a regra no próximo commit." O próximo commit não vem.
- "O código é a fonte, a regra é só doc." A regra guarda o **porquê** e o **quando**, e o código não guarda isso.
- Uma regra que carrega sempre sem estar na lista: custa tokens em toda sessão. Hoje a lista tem só este arquivo.

## Histórico

- **2026-12-14:** criada, adaptada da regra de mesmo nome da app-a. Estendida a ADRs e docs gerados.
