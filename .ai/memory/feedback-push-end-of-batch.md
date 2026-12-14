---
name: feedback-push-end-of-batch
description: "Ao fechar uma leva do delegate, fazer push da main sem perguntar."
metadata:
  node_type: memory
  type: feedback
  originSessionId: 3dfa8126-0362-498e-b1b3-a36bcf2638d8
  modified: 2026-12-14T21:39:31.209Z
---

Ao terminar uma leva (cartões juntados na `main` e gates verdes no resultado), fazer push da `main` para a `origin` sem pedir confirmação.

**Why:** regra dada pelo operador em 2026-12-14, ao fechar a leva 1 do M0. Perguntar no fim de cada leva só atrasava.

**How to apply:** o push vale para o fim de leva, depois do merge e do gate no resultado. Não vale no meio de uma leva nem para branches de cartão. Merge na `main` continua pedindo o sim do operador. Ver [[devstack-status]].
