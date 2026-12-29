# Desenho do M2 ao M6: ADRs prontos para entrar com o código

Continuação de `../2026-12-23-m1-desenho/`, com as mesmas regras: quem implementa **não redesenha**, e cada ADR entra no primeiro commit da branch da sua entrega (regra R5). Escritos em 2026-12-23 pelo orquestrador, por delegação do operador.

| Rascunho | Entrega | Branch |
|---|---|---|
| [0031-cofre.md](0031-cofre.md) | D20 | `m2/d20` |
| [0032-php-e-catalogo.md](0032-php-e-catalogo.md) | D30 | `m3/d30` |
| [0033-servicos-e-ensure.md](0033-servicos-e-ensure.md) | D31 e o `ensure` do D33 | `m3/d31` |
| [0034-steps-e-doctor.md](0034-steps-e-doctor.md) | o resto do D33 | `m3/d33` |
| [0035-sites-e-workers.md](0035-sites-e-workers.md) | D32 | `m3/d32` |
| [0036-remocao.md](0036-remocao.md) | D43 | `m4/d43` |
| [0037-producao-e-update.md](0037-producao-e-update.md) | D41 | `m4/d41` |
| [0038-arquivos-e-perfil.md](0038-arquivos-e-perfil.md) | D50 | `m5/d50` |
| [0039-workstation.md](0039-workstation.md) | D51 e a parte pública do D52 | `m5/d51` |

O M6 não tem ADR: é documento e limpeza.

## O risco destes textos

Foram escritos **antes** de existir o código do M1. As assinaturas citadas são as dos rascunhos 0026 a 0030, não de código lido. Por isso, na abertura de cada branch, o `conduzir.sh base` confere uma lista de premissas (nomes que o texto supõe) contra a `main` e para se uma não existe. Premissa que mudou é ajuste de desenho: ADR e cartões mudam antes do código, com o operador.

## O que foi medido

Cada ADR traz a sua seção de medidas. As que mudaram o escopo:

- a Sury já tem `sqlsrv` para o PHP 8.5 no Ubuntu 26.04; da Microsoft só vem o driver ODBC;
- uma regra de sudoers com o comando inteiro basta para o `ensure` e tem prova no container, onde o polkit não sobe (o D04 já tinha visto). Troca o polkit do escopo, e o operador confirma ao abrir o M3;
- o MongoDB 8.0 não tem servidor para o 26.04; o 9.0 tem;
- a imagem `ubuntu:26.04` traz um `policy-rc.d` que impede os pacotes de subir os serviços. O e2e o remove (cartão M1-26), para o container se parecer com uma máquina.

**Não medido:** `.wslconfig` e a parada da distro por ociosidade (o M3-35 mede), o tempo da aplicação Laravel mínima no e2e e os caminhos da fonte no Windows (a `a1_m5` prova).

## Revisão de 2026-12-25

O orquestrador releu os nove textos contra o laço do `install` (ADR 0026) e as portas que já existem. Cada ADR ganhou a seção "Nomes exportados", porque a lista é fechada e um executor não pode inventar nome. Seis defeitos corrigidos, todos nos textos:

| Defeito | Correção |
|---|---|
| Banco com o serviço parado era erro de observação, e o primeiro `install` nunca passaria do plano | registro da última aplicação (0033, item 3) |
| Step observado antes de existir `bwrap`, PHP e `.env`, com o mesmo efeito | o plano não observa step (0034, item 5) |
| Ninguém atualizava o clone do cofre: o `Observe` só lê | `Vault.Refresh`, chamado pelo `install` (0031, itens 5 e 7) |
| O `ensure` subiria o serviço por `enable --now`, que a regra de sudoers não libera | `WakeService`, com o argv exato (0033, item 10) |
| Projeto só com PHP ficava sem o mise | recurso `tool/mise` (0032, item 8) |
| O PHP de produção tem caminho absoluto, que a declaração de observação recusa | `ReadExec` próprio (0037, item 2) |

Continuam sem revisão de outra família de modelo e sem código que os prove.
