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
| Check obrigatório condicional decide dentro do job; nunca por `paths:` | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Cartão fecha com o check da área `success` no SHA final; fake sozinho não fecha (AP-10) | [0012](../../docs/adr/0012-estrategia-de-testes.md) |
| Sem `t.Skip` sem issue (HARD GATE) | [CLAUDE.md](../../CLAUDE.md) |
| Provider novo entra em `providers()` do `cmd`, ganha exemplo em `samples()` e sai da `pending()` no mesmo commit | [0012](../../docs/adr/0012-estrategia-de-testes.md), [0023](../../docs/adr/0023-esqueleto-do-d06-assinaturas-go.md) |

## Antes de mudar

Camada nova, mudança no container ou na VM do e2e, ou afrouxar uma proibição pede ADR novo que substitua o 0012, e esta regra muda no mesmo commit (`keeping-rules-current`, item 5).
