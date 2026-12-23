# D07: WSL 2 no runner Windows do GitHub

- **Pergunta:** o runner hospedado sobe uma distro WSL 2 e deixa mudar o Windows? Se sim, ele serve para o e2e que o escopo punha numa VM própria.
- **Medido em:** 2026-12-22, run 51218868854, branch descartável `exp/d07-wsl-hospedado` (já apagada). O workflow está em `d07-experimento.yml`, e a saída em `windows-2025.txt`.

## Resultado

| Medida | `windows-2025` | `windows-2022` |
|---|---|---|
| WSL já instalado | 3.0.5, kernel 6.18.58.1, versão padrão 2 | não lido |
| Instalar a Ubuntu 26.04 com `--name` e `--no-launch` | 33 s, WSL 2 | passo terminou; saída não lida |
| systemd | `running` | não terminou |
| Rodar um `.exe` de dentro da distro | sim | não terminou |
| `bwrap` com as opções do ADR 0003 | saiu 0 | não terminou |
| CA no Root, arquivo hosts e regra de firewall | os três passaram | não rodou |
| `wsl --shutdown`, a distro volta, `--unregister` | os três passaram | não rodou |

O job do `windows-2022` estourou os 25 minutos no passo que roda comandos na distro, e o log dele não ficou disponível. A causa não foi investigada: o `windows-2025` basta.

## Limites

- Um run só. A estabilidade ao longo do tempo não foi medida.
- A CA, o hosts e o firewall foram só escritos; nenhum navegador ou conexão conferiu o efeito.
- O prompt do UAC não existe no runner; o caminho real dele continua na A7, assistida.

## Recomendação

Usar o `windows-2025` hospedado no e2e WSL, inclusive nos casos que mudam o Windows. A máquina nasce limpa a cada job e é destruída no fim, então a VM própria e o orquestrador do D11 deixam de ser necessários. Custo: depende da imagem do GitHub, que muda sem aviso. Decide o operador (ADR 0025, "Em aberto").
