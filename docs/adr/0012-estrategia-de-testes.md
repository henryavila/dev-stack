# 0012. Estratégia de testes

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Qualidade e governança, Testes; Infraestrutura de e2e; Processo com o delegate; Remoção, regra 6; decisões do operador: n.º 16, 18, 25 e 26)

## Contexto

O mesh chegou a mostrar "225/225 verde" com 793 asserts que só conferiam se um texto existia num arquivo (AP-11). Os bugs de ACL do uutils, do `ss -p`, do `certutil` e do polkit só apareceram na máquina real, porque a suíte rodava contra fakes (AP-10). Um teste que confere o argv exato quebra a cada refatoração e não prova que o comando funciona.

O devstack mexe no host: apt, systemd, polkit, CA, hosts e firewall do Windows. Só um ambiente real prova isso, e o real precisa ser descartável e reproduzível.

## Decisão

**Camadas:**

| Camada | O que prova | Como e quando |
|---|---|---|
| Unidade pura | `config`, `resolve`, `plan`: união, conflito, efeitos, precedência de fontes e de perfis de projeto | Tabela + golden. Propriedades: a união é comutativa e um plano aplicado vira plano vazio. Cobertura ≥ 90% (ADR 0015). |
| Contrato de provider | O fake se comporta como o real | A mesma suíte roda contra o fake (sempre) e contra o real: Linux no container, toda noite e em todo PR que mexe no provider; partes Windows do `wsl` (certutil, tarefa SYSTEM, Root store, hosts, firewall) no runner Windows, toda noite e em todo PR que mexe nelas ou nos fakes delas. Fake que diverge quebra a CI. |
| E2E Linux | Critérios de aceite sem a parte Windows | `devstack` de verdade sobre projetos-fixture, no container, em todo PR. |
| E2E WSL | Critérios com Windows: CA, hosts, firewall, `wsl --shutdown` | No runner Windows, com distro WSL descartável, em todo PR cujo conjunto afetado (pacotes mudados + quem os importa) toca o caminho WSL, e antes de cada release. O seletor tem teste próprio. |
| Lints | As classes de bug já conhecidas | Regras do mesh portadas (sem `eval`, sem `grep -q` em pipe, sem caminho de outro repositório), mais tamanho, `dupl`, dependências, plataforma, caminho absoluto, segredo, AP-2, AP-5, AP-14 e assert de texto. O gate que os roda é o do ADR 0014. |

**Fakes.** Vivem só em `internal/testkit`, um por ferramenta, compartilhados. `testkit` é importado só por `_test.go`.

**Harness de contrato.** O `testkit` lista os providers registrados e recusa o que não tiver remoção testada nem a declaração de que não remove, desde o primeiro provider. Um teste de contrato garante que toda ação `read` deixa o fake igual e que toda ação que muda o fake declara outro efeito.
- **De onde vem a lista de providers** (decidido pelo operador em 2026-12-15, D05-106, lista do harness): o `testkit` não importa `provider/*` ([ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md)). O pacote que compõe o registro dos providers (`app` ou `cmd`) passa a lista ao `testkit` no teste de contrato. A mesma lista é comparada com os tipos de `domain` ([ADR 0001](0001-modelo-de-recursos-e-providers.md), D05-35). **Implementado no D06:** `cmd/devstack/contract_test.go` converte `providers()` em `testkit.Case` e chama `testkit.Contract`; provider sem exemplo em `samples()` falha antes do harness (`TestContractSemExemplo`). O contrato fake × real do FS é o `TestFSContrato` (`internal/host/real`); a prova real do provider de teste é o hello do D07.
- **O que o harness faz hoje** (`internal/testkit/contract.go`): cada provider roda num host de mentira, com FS, `Platform`, relógio e coisas de outro projeto, que nenhuma fase pode mudar. O `Case` pode preparar o host (`Prepare`), dar o roteiro dos comandos (`Script`) e os consertos (`Repairs`). O harness repete cada `Observe`, `create`, reparo e remoção com uma falha posta em cada chamada à `Platform` e em cada comando, e o erro tem de voltar; a ação `read`, o `Prepare` e o `Break` ficam de fora (`TestContratoPrepare`, `TestContratoVizinhos`, `TestContratoReparos`, `TestContratoErroEngolido`, `TestContratoRoteiro`).

**Lints do D01 que faltam** (decidido pelo operador em 2026-12-15, D05-27): os lints da camada acima que o gate ainda não tem (plataforma, caminho absoluto, segredo, AP-2, AP-5, AP-14, assert de texto e as regras portadas do mesh) entram num cartão de gate próprio, com fixtures negativas, na mesma leva do D06 ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). **Implementado** no cartão de lints do D06: os lints de Go no `gatelint` ([ADR 0024](0024-analisador-proprio-do-gate.md)), e os de shell (L-EVAL, L-GREPQ, L-TXT de shell e L-AP13 de shell) no verificador `scripts/check-shell-lints.sh`. O assert de texto é o L-TXT: no Go, a leitura num teste (`os.ReadFile`, `os.Open`, `os.OpenFile`, `fs.ReadFile`) de um caminho literal, ou do último literal de um `filepath.Join` ou `path.Join`, que termina em `.go` ou `.sh`; no shell, um `grep` num `*_test.sh` cujo arquivo termina em `.sh` ou passa por `scripts/hooks/` (o padrão e o redirecionamento não contam). **O que deixa passar:** o caminho guardado numa variável ou montado em tempo de execução, o script lido pelo stdin (`cat x.sh | grep`) e o comando passado a `bash -c`, `sh -c` ou `xargs`, que para o verificador é texto entre aspas.
- **Todo `eval`** (decidido pelo operador em 2026-12-15, D05-101, alcance do "sem `eval`"): o lint recusa todo `eval` em shell, não só o de substituição de comando, que era o alcance da regra do mesh. **Implementado** no L-EVAL do `scripts/check-shell-lints.sh`: `eval`, `builtin eval` e `command eval` fora de aspas, comentário e corpo de heredoc, nos arquivos de shell que o gate passa ao shellcheck. O L-GREPQ, também do mesh, recusa o `grep -q` (e `-qs`, `-Eq`, `--quiet`, `--silent`) depois de `|` ou `|&`, que com o `pipefail` derruba o pipe pelo SIGPIPE de quem escreve.
- **Caminho de outro repositório fica de fora** (decidido pelo operador em 2026-12-15, D05-101): a regra não tem definição no repositório, e o lint não entra no cartão de lints até ter uma. Até lá, a revisão a carrega. O L-REPO não entrou no cartão de lints do D06.

**Proibido:**
- assert de texto estático ("o texto existe no arquivo"): teste que lê arquivo-fonte `.go` ou `.sh` falha;
- conferir argv exato, salvo quando o argv é o contrato;
- fechar cartão só com fakes.

**Casos de borda viram testes, um por caso.** Vêm dos commits de correção do `machine/` e das memórias do mesh: `test` do uutils ignora ACL; `certutil -store` sai 0 sem o certificado; `ss -p` sem root não vê o pid; `ssh.socket` dono da porta no 26.04; duas chaves de assinatura da Microsoft; serviço parado vira `start`, não reinstalação; TTY sob `tee`; `pipefail` com `grep -q`; binfmt do WSLInterop; `sudo -n -v` em pts; instaladores que editam o rc (zinit, atuin, bloco do mise); script e hash da tarefa SYSTEM graváveis por usuário comum; processo que trava e cria filhos (o timeout encerra a árvore); porta 443 com outro dono (o `install` recusa e diz quem é).

**Container Linux.** Ubuntu 26.04 fixado por digest, sem `--privileged`, com namespace de cgroup próprio, cgroups v2 delegado em `/sys/fs/cgroup`, `tmpfs` em `/run` e `/tmp`, systemd como PID 1 e TTY.

**Windows do e2e WSL.** Runner hospedado `windows-2025`, limpo a cada job, sem VM nem orquestrador próprios ([ADR 0025](0025-harness-do-e2e.md), item 9). Roda push e PR de branches do próprio repositório; PR de fork é recusado antes (decisão 26).

**Elevação.**
- No container, o usuário de teste não tem sudo irrestrito: só as regras de sudoers e polkit que o devstack instala. O gestor de usuário sobe por `loginctl enable-linger`.
- No runner Windows, a conta é administradora e sem UAC, sem credenciais do operador. O caminho real do UAC é provado na A7, assistida.

**Prova automática e aceite assistido.** Prova automática roda na CI sem pessoa. Aceite assistido precisa do operador num ponto ✋ e registra a evidência no PR do marco.

**Como um PR prova o e2e.**
- No e2e de PR, o `bootstrap.sh` recebe o binário construído no próprio job (`DEVSTACK_BINARY=<arquivo>` com o SHA-256 dele), nunca a release publicada.
- Check obrigatório que só vale para alguns caminhos decide por condição dentro do job e reporta sucesso quando não se aplica; nunca por `paths:` no workflow.
- O cartão fecha consultando os check runs no SHA final (`gh api repos/<repo>/commits/<sha>/check-runs`): o check da área precisa estar `success` naquele SHA. Pulado, cancelado ou sem casos não conta.

**Decisões de 2026-12-22**

- **Container do e2e** (decidido pelo operador em 2026-12-22, D05-80), pelo [relatório do D04](../../.ai/research/2026-12-15-d04-container-bwrap/README.md): Podman sem root, `podman run --cgroupns=private`, sem `seccomp` nem `apparmor` `unconfined`. O modo systemd do Podman dá os `tmpfs` e o cgroup gravável. O Docker com root foi descartado: só sobe o systemd com `--privileged` ou com a árvore de cgroup do host. No host da CI, o `bwrap` direto só passa no Ubuntu 24.04 com o namespace de usuário liberado; no 26.04, que a CI fixa, passa sem ajuste. **Implementado no D07:** `e2e/linux/run.sh` e `e2e/linux/Containerfile`; o job `e2e-linux` da CI o roda no PR.
- **Polkit fora do container** (decidido pelo operador em 2026-12-22, a partir do C6 do D04): o `polkitd` não sobe no container. As regras de polkit são testadas no e2e do WSL e num job direto no runner, com os dois lados: a unit permitida sobe e a negada é recusada. O lado negado ainda não foi medido. O container prova só o sudoers. **Ainda não implementado (primeiro cartão que instala regra de polkit).**
- **Lugar do harness** (decidido pelo operador em 2026-12-22, D05-74): testes Go em `e2e/`, com build tag, e uma linha por pacote no `gate-packages.txt`, pelo [ADR 0025](0025-harness-do-e2e.md). **Implementado no D07:** `e2e/suite`, com a build tag `e2e`.
- **Seletor do conjunto afetado do e2e WSL** (decidido pelo operador em 2026-12-22, D05-75): cartão D11.

## Como é verificado

- **`testkit` só em testes:** o `depguard` (regra `testkit-importers` do `.golangci.yml`) já recusa.
- **Cobertura:** o `scripts/check-coverage.sh` já mede `config`, `resolve` e `plan`.
- **Harness de contrato:** existe desde o D06 (`internal/testkit`, meta-testes em `contract_test.go`); o hello do D07 o exercita no container.
- **Container, distro WSL e hello:** D07 ([ADR 0025](0025-harness-do-e2e.md)).
- **Lint de assert de texto:** L-TXT do `gatelint` (passos "gatelint" do gate) e L-TXT de shell do `scripts/check-shell-lints.sh`. Existe (cartão de lints do D06); os testes do `gatelint` e o `scripts/check-shell-lints_test.sh` têm fixture que viola, que cumpre e que quebra, e desligar a regra derruba o teste. O `adversarial-review` (ADR 0013, D08) acusa a impressão digital numa edição.
- **`t.Skip` sem issue:** HARD GATE do `CLAUDE.md`; o `adversarial-review` o acusa.
- **Fechamento pelo check run:** o orquestrador confere no fim de cada cartão do delegate.

## Consequências

- Um verde significa o comportamento no real, não no fake.
- A CI fica cara: container com systemd em todo PR, runner Windows, suíte noturna.
- O PR que toca o caminho WSL depende do runner do GitHub; sem ele, não entra na `main`.
- Todo provider paga a suíte de contrato dupla e a remoção testada.

## Alternativas descartadas

- **Só fakes e mocks:** é o AP-10.
- **Container `--privileged`:** esconde exatamente as falhas de polkit, namespace e sandbox que o real tem.
- **Runner no Windows de uso do operador:** o WSL alcança o Windows real e o `wsl --shutdown` derruba a distro de trabalho.
- **Filtro do e2e por `paths:` no workflow:** deixa o check obrigatório pendente para sempre.
- **Fechar o cartão pelo relato do executor:** um relato não é um check no SHA.
- **Recusar só o `eval` de substituição de comando, como no mesh** (D05-101): as outras formas de `eval` também reinterpretam texto como código.
- **O `testkit` importar os providers para montar a lista** (D05-106): fere a tabela do ADR 0002, que só deixa o `testkit` importar a raiz `provider`.

## Em aberto

Nenhum item.
