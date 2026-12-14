---
name: antipatterns
description: Registro AP-1..AP-14 de antipadrões que derrubaram o mesh e o motor antigo. O hook adversarial-review (M0) e as regras consultam este arquivo.
metadata:
  type: project
---

Cada AP traz:
- **o que é**;
- **como reconhecer**, que é a impressão digital que o hook procura numa edição;
- **a correção**;
- **a origem**.

A evidência completa está em `.ai/plans/2026-12-14-devstack-postmortem-mesh.md` e em `.ai/research/2026-12-14-devstack/` (relatórios 06 e 07).

## Estrutura

**AP-1 — Hook carregado por `source`**
- **O que é:** o hook herda funções, globais e `set -x` de quem o chamou.
- **Como reconhecer:** `source`/`.` de um script de catálogo; função de hook definida no processo do motor.
- **Correção:** o hook roda como processo separado, com entrada em env/JSON e saída em schema 1.
- **Origem:** vazamento de senha em trace; T18 com 9 rodadas de revisão.

**AP-2 — Estado global mutável ou devolvido por global**
- **O que é:** resultado em variável global, ou variável de ambiente usada como costura de teste no código de produção.
- **Como reconhecer:** `var` de pacote mutável; `os.Getenv("*_TEST*")` ou um override em código que não é teste.
- **Correção:** a dependência entra pelo construtor (`Exec`, `FS`, `Clock`, `Platform`).
- **Origem:** 93 globais `M_*` e 145 `APP_*` no motor antigo.

**AP-3 — Arquivo-deus**
- **O que é:** um arquivo que faz parse, IO, UI e rollback.
- **Como reconhecer:** arquivo com mais de 400 linhas ou função com mais de 60.
- **Correção:** separar por responsabilidade, seguindo as regras de dependência.
- **Origem:** o `site/sync.sh` tinha 1.600 linhas e o `doctor.sh` 1.496.

**AP-4 — Implementação duplicada em vez de extraída**
- **O que é:** o mesmo helper reescrito por módulo.
- **Como reconhecer:** o `dupl` acusa; função de mesmo nome em pacotes diferentes.
- **Correção:** um cartão de "lib compartilhada" entra na fila antes.
- **Origem:** `os_release_value` existia 5 vezes, e os helpers de SQL 3.

**AP-5 — Vocabulário em string solta**
- **O que é:** estado de unidade ou efeito comparado como texto em vários arquivos.
- **Como reconhecer:** um literal como `"stopped"` ou `"failed"` fora do pacote que define o tipo.
- **Correção:** tipo enumerado definido uma vez em `domain`.
- **Origem:** o claim do schedule ficava preso para sempre porque o gate só aceitava `stopped`.

**AP-6 — Ação sem efeito declarado**
- **O que é:** o `fix`/`doctor` roda o "install" de um módulo sem saber o que ele faz.
- **Como reconhecer:** um `Apply` chamado fora do executor, ou uma `Action` sem `Effect`.
- **Correção:** o efeito é declarado na ação e o escopo filtra os efeitos permitidos; prod usa `ReadOnlyExecutor`.
- **Origem:** o `--fix` recriaria bancos para consertar um serviço que estava só parado.

## Escopo e processo

**AP-7 — Funcionalidade sem consumidor**
- **O que é:** construir o que nenhum projeto ou perfil pede agora.
- **Como reconhecer:** um pacote ou comando novo sem o e2e de um consumidor real.
- **Correção:** aplicar a regra do consumidor (decisão 16 do escopo).
- **Origem:** no mesh, PHP, web, bancos e TUIOS foram construídos e apagados (37% do código).

**AP-8 — Arquitetura depois das funcionalidades**
- **O que é:** o cartão inventa estrutura (pacote novo, interface nova) dentro de uma tarefa de funcionalidade.
- **Como reconhecer:** um pacote de topo novo ou uma dependência nova no `go.mod` sem ADR.
- **Correção:** a mudança estrutural vira um cartão próprio com ADR e revisão do operador.
- **Origem:** o mesh remendou a arquitetura três vezes, nos commits 201, 354 e 11-11.

**AP-9 — Remover ou afrouxar o gate em vez de corrigir a causa**
- **O que é:** desligar o teste ou o lint para passar.
- **Como reconhecer:** `--no-verify`, `//nolint`, `t.Skip` sem issue, cobertura ou limite reduzido em `.golangci*`, ou exclusão nova em config de lint.
- **Correção:** diagnosticar a causa raiz. Um limite só muda por ADR.
- **Origem:** HARD GATE herdado da app-a.

**AP-10 — Fechar trabalho só com fake**
- **O que é:** a suíte fica verde contra um fake e o real falha.
- **Como reconhecer:** um cartão fechado sem o e2e da área; fake fora de `internal/testkit`; teste que confere argv exato.
- **Correção:** contrato de provider rodado contra fake e contra real; o cartão fecha com o e2e verde.
- **Origem:** os bugs de ACL do uutils, `ss -p`, `certutil` e polkit só apareceram no real.

**AP-11 — Teste de grep estático**
- **O que é:** um assert de que um texto existe num arquivo.
- **Como reconhecer:** um teste que lê o fonte e procura uma string.
- **Correção:** testar o comportamento.
- **Origem:** 793 asserts desse tipo no mesh e o "225/225 verde" que mentia.

## Shell e sistema

**AP-12 — `cmd | grep -q` com `pipefail`**
- **O que é:** o `grep` fecha o pipe cedo e o comando morre por SIGPIPE.
- **Como reconhecer:** um `| grep -q` num hook com `set -o pipefail`.
- **Correção:** capturar a saída numa variável e depois comparar.
- **Origem:** ~50% de falso negativo no mesh (fnm, launchctl).

**AP-13 — Motor atrás de `| tee`**
- **O que é:** o TTY se perde, `[ -t 1 ]` dá falso e os prompts somem.
- **Como reconhecer:** `| tee` no caminho do executor; `isatty` testado no stdout em vez do `/dev/tty`.
- **Correção:** log em arquivo próprio, com o TTY preservado.
- **Origem:** o chsh e o login do atuin nunca rodaram numa máquina real.

**AP-14 — Dois escritores no mesmo arquivo de config**
- **O que é:** dois componentes gravam o mesmo arquivo que um terceiro lê com `set -u`.
- **Como reconhecer:** mais de um pacote escrevendo o mesmo caminho de estado.
- **Correção:** um dono por arquivo de estado, que os outros leem pela API dele.
- **Origem:** o menu e o auto-update escreviam no mesmo `config.env`, e todo login do zsh quebrava.
