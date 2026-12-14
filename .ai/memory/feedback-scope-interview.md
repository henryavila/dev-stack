---
name: feedback-scope-interview
description: Como o operador decide escopo e arquitetura. Agentes investigam em paralelo, depois vem a entrevista com opções e recomendação.
metadata:
  type: feedback
---

Para escopo ou arquitetura, o operador pede análise profunda e entrevista, nesta ordem:
1. Agentes de investigação em paralelo, um por ponto, só de leitura.
2. Perguntas com 2–4 opções, a recomendada primeiro e marcada.

Quando ele devolve a pergunta ("analise prudentemente e faça uma recomendação"), a resposta tem prós e contras de cada opção e **uma** recomendação justificada. Não vale repetir o menu.

**Why:** foi assim que o escopo v2 saiu em 2026-12-14. Ele também contestou com dados uma recomendação que duplicaria código, e o desenho mudou por isso. Valida a recomendação contra os objetivos dele; não a aceita no automático.

**How to apply:**
- Toda recomendação diz o que custa e o que arrisca.
- Quando o operador aponta um problema, confirmar ou refutar com evidência antes de ajustar.
- Medir o próprio desenho contra o post-mortem ([[antipatterns]]): o v2 inicial repetia três causas do mesh e só foi corrigido depois que ele perguntou.
