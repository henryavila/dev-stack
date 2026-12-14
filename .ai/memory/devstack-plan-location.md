---
name: devstack-plan-location
description: Onde ficam os planos, as pesquisas e os docs da devstack, e qual plano vale
metadata:
  type: reference
---

O repositório henryavila/dev-stack é público. O trabalho de IA fica em `.ai/` e a leitura humana em `docs/`.

- `.ai/plans/2026-12-14-devstack-escopo.md`: escopo v2. É a **fonte única** de decisões, arquitetura, qualidade e marcos M0–M6.
- `.ai/plans/2026-12-14-devstack.md`: plano v1. Vale só no que o v2 não substituiu: objetivo, fluxo e interações humanas.
- `.ai/plans/2026-12-14-devstack-postmortem-mesh.md`: por que o mesh decaiu e o risco de repetir.
- `.ai/research/2026-12-14-devstack/`: os sete relatórios que sustentam os planos.
- `.ai/plans/README.md`: legenda dos nomes neutros (org, app-a, app-b, app-c, maquina-trabalho, kit-ia).
- `docs/` (a partir do M0): SPEC.md, ADRs, contratos, notas do Mac. Não vai prompt, plano nem handoff para lá.

Ver [[devstack-work-in-dev-stack-repo]] e [[devstack-status]].
