# Desenho do M1: ADRs prontos para entrar com o código

Textos dos ADRs do M1, escritos em 2026-12-23 pelo orquestrador, por delegação do operador para fechar os pontos difíceis do plano. Quem implementa **não redesenha**: copia o ADR e segue as assinaturas.

**Por que não estão em `docs/adr/`.** O verificador de governança (regra R5) exige que o PR que muda `internal/domain/**`, a raiz de `internal/host` ou de `internal/provider`, ou o `go.mod` **acrescente** um ADR. Se estes textos entrassem antes na `main`, o PR do código não acrescentaria nenhum e seria recusado. Por isso cada ADR entra no primeiro commit da branch de integração da sua entrega.

| Rascunho | Entra com | Branch de integração |
|---|---|---|
| [0026-nucleo-do-m1.md](0026-nucleo-do-m1.md) | D12 | `m1/d12` |
| [0027-verificador-de-consumidor.md](0027-verificador-de-consumidor.md) | D11 | `m1/d11` |
| [0028-plataforma-linux-e-providers-do-m1.md](0028-plataforma-linux-e-providers-do-m1.md) | D14 (`linux`) e D13 | `m1/d13` |
| [0029-plataforma-wsl.md](0029-plataforma-wsl.md) | D14 (`wsl`) | `m1/d14` |
| [0030-release-bootstrap-e-preflight.md](0030-release-bootstrap-e-preflight.md) | D15 e D16 | `m1/d15` |

**Como copiar:** `cp` para `docs/adr/`, sem mudar o texto, mais a linha no índice `docs/adr/README.md` e as linhas de regra que o próprio ADR manda. Os links relativos dos rascunhos valem em `docs/adr/`, não aqui.

**Se o número já estiver ocupado:** pare e chame o operador. Não renumere.

## O que foi medido para estes desenhos

No Ubuntu 26.04 (imagem do e2e, em 2026-12-23): `nginx` 1.28.3, `redis-server` 5:8.0.5, `acl` 2.3.2; o `nginx.conf` inclui `/etc/nginx/sites-enabled/*`; o `install` do uutils 0.10.0 aceita `-D -m -o -g`; o `dpkg-query -W` de pacote ausente sai 1; a pasta pessoal nasce 750, e `setfacl -m u:www-data:x` nela deixa o `www-data` atravessar.

No Go: `github.com/pelletier/go-toml/v2` 2.4.3 não traz dependência e, com `DisallowUnknownFields`, dá o caminho, a linha e a coluna de cada chave desconhecida. Só para chave desconhecida ele junta todos os erros; sintaxe, tipo errado e chave repetida param no primeiro.
