---
name: feedback-push-end-of-batch
description: "Ao fechar uma leva do delegate, fazer push da main sem perguntar."
metadata:
  node_type: memory
  type: feedback
  originSessionId: 3dfa8126-0362-498e-b1b3-a36bcf2638d8
  modified: 2026-12-27
---

**Suspenso até o fim do plano do M0 ao M6** (operador, 2026-12-27): "Não rode CI a cada etapa. Rode só o teste local. CI vai só no final de todo o plano". **Why:** reduzir tempo e custo de computador. Até lá, nada de push nem PR por leva; guardar o rastro de cada entrega para tratar o que a CI apontar no fim. Depois, volta a regra abaixo.

Ao terminar uma leva (cartões juntados na `main` e gates verdes no resultado), fazer push da `main` para a `origin` sem pedir confirmação.

**Why:** regra dada pelo operador em 2026-12-14, ao fechar a leva 1 do M0. Perguntar no fim de cada leva só atrasava.

**How to apply:** o push vale para o fim de leva, depois do merge e do gate no resultado. Não vale no meio de uma leva nem para branches de cartão. Merge na `main` continua pedindo o sim do operador. Ver [[devstack-status]].

**Depois do push, conferir a CI** (`gh run list --branch main`). O gate local verde não prova a CI. O runner bloqueia user namespace sem privilégio, e a CI da `main` ficou vermelha por 4 pushes seguidos (do f5508fa ao 6070455) sem ninguém ver; descoberto em 2026-12-15.

**Quando o ruleset ligar** (D05-03, decidido em 2026-12-15: PR obrigatório, sem bypass), a leva deixa de fechar por push direto da `main`. Ela passa a fechar por PR, com a aprovação assinada do operador. Até lá, esta regra continua valendo.
