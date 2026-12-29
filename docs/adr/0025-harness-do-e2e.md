# ADR 0025: Harness do e2e

- **Status:** Proposto
- **Data:** 2026-12-22
- **Origem:** D05-74 e D05-80, decididos pelo operador em 2026-12-22; relatório do D04; ADR [0012](0012-estrategia-de-testes.md); escopo v2, D07.

## Contexto

O e2e roda o `devstack` de verdade em dois ambientes: um container Linux e uma distro WSL. O D05-74 fixou testes Go em `e2e/`, com build tag. Faltava dizer como os dois ambientes usam os mesmos testes, e como o gate vê um arquivo que só compila com a tag.

Duas restrições pesam no desenho:
- o [ADR 0020](0020-nao-objetivos-e-sinais.md) recusa o literal `podman` em qualquer `.go`, inclusive em teste;
- o passo "arquivos Go fora do build" do gate recusa o `.go` que nenhum alvo compila, e um arquivo só com a tag `e2e` cairia nele.

## Decisão

1. **Uma suíte só, dentro do ambiente.** O pacote `e2e/suite` só tem `_test.go`, todos com `//go:build e2e`. O teste compilado roda dentro do container ou da distro e não sabe quem os criou. Ele roda cada caso num processo filho de si mesmo, para o que o caso imprime não se passar pela linha do [ADR 0027](0027-verificador-de-consumidor.md), item 4.
2. **O shell cria e destrói o ambiente.** `e2e/linux/run.sh` cuida do container e `e2e/windows/run.sh` cuida da distro WSL descartável. Os dois fazem o mesmo:
   1. constroem o `devstack` e o teste (`go test -c -tags e2e`) com o Go de `.tools`;
   2. criam o ambiente do zero;
   3. copiam os dois binários e, ao lado deles, o `bootstrap.sh` do repositório, e rodam a suíte com um usuário comum;
   4. destroem o ambiente, também quando algo falha.
3. **Contrato de entrada da suíte**, por variáveis de ambiente:

   | Variável | Valor |
   |---|---|
   | `DEVSTACK_BINARY` | caminho absoluto do binário sob teste |
   | `DEVSTACK_SHA256` | SHA-256 esperado desse binário |
   | `DEVSTACK_E2E_ENV` | `container`, `container-dono` (ADR [0028](0028-plataforma-linux-e-providers-do-m1.md), item 4), `wsl` ou `windows` (item 9) |
   | `DEVSTACK_E2E_DISK_FULL` | caminho absoluto de um `tmpfs` de 64 KiB; obrigatória no `container`, no `container-dono` e no `wsl`, onde o `run.sh` de cada ambiente o monta e passa |
   | `DEVSTACK_E2E_HALF` | `antes` ou `depois` do `wsl --shutdown`; só no `windows`, onde é obrigatória |
   | `DEVSTACK_E2E_ROUND` | `casos` ou `bootstrap` (item 10); só no `container-dono`, onde é obrigatória |

   Faltou uma, ou o hash não bate: a suíte falha. Nenhum caso é pulado em silêncio. O caso que só existe num ambiente é escolhido pela lista de casos daquele ambiente, e a suíte imprime quantos casos rodou.
4. **Códigos dos `run.sh`:** 0 passou, 1 um caso falhou, 2 o ambiente não subiu ou nada rodou. No `e2e/windows/run.sh`, a falha do `--install`, do preparo ou do `--unregister` mostra no stderr o código e as últimas 30 linhas do stdout e do stderr do comando: o `wsl.exe` escreve o erro no stdout (`scripts/e2e-wsl_test.sh`).
5. **Trava da distro.** O `e2e/windows/run.sh` só destrói uma distro que ele mesmo criou naquela execução, com nome `devstack-e2e-<aleatório>` e um marcador com o mesmo valor em `/etc/devstack-e2e`. Ele nunca roda `wsl --shutdown`, que derruba as outras distros. O caso que precisar disso, ou que mudar o Windows (CA, hosts, firewall), só roda numa máquina Windows descartável.
6. **O gate enxerga a suíte.** Os passos estáticos (arquivos fora do build, `go vet`, `golangci-lint`, `gatelint` e pacotes permitidos) rodam com a tag `e2e`. O `go test` do gate roda sem ela: o gate não cria ambiente. O `e2e/suite` ganha uma linha no `scripts/gate-packages.txt`. **Implementado (M0-D07-GATE):** os passos estáticos usam `-tags=e2e` fixado pelo gate (o `GOFLAGS` do chamador continua ignorado) e o `go test` roda sem a tag; `e2e/suite` está em `scripts/gate-packages.txt`; `scripts/gate-go_test.sh` prova um erro de `go vet` com a tag derrubando o gate, o `t.Fatal` da suíte sem rodar e outra tag ainda fora de todo build, e `scripts/depguard_test.sh` prova os imports do `e2e/suite`.
7. **Dependências da suíte:** a biblioteca padrão, `internal/domain`, `internal/host`, `internal/host/real`, `internal/provider` e `internal/testkit`. A regra "`host/real` só por `cmd`" do [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) ganha esta exceção no `depguard`, só para `e2e/suite`.
8. **CI:** o workflow `e2e.yml` tem o job `e2e-linux`, que roda em todo PR e em push na `main`, sem segredo e com `contents: read`. Ele e o `e2e-wsl` guardam o stdout do `run.sh` com `tee`, sob `pipefail`, para o código continuar sendo o do `run.sh`, e o publicam como artefato para o job `consumidor` ([ADR 0027](0027-verificador-de-consumidor.md), item 5).
9. **Casos que mudam o Windows rodam no runner hospedado `windows-2025`** (decidido pelo orquestrador em 2026-12-23, por delegação do operador para fechar os pontos difíceis do plano). Vale para CA, hosts, firewall, tarefa agendada e `wsl --shutdown`.
   - **Motivo:** o [relatório do D07](../../.ai/research/2026-12-22-d07-wsl-no-runner/README.md) mediu os quatro primeiros gestos e o `wsl --shutdown` nesse runner, e a máquina nasce limpa e morre com o job. A VM própria pediria virtualização aninhada, um token de administração e um orquestrador.
   - **O caso só roda com `DEVSTACK_E2E_ENV=windows`**, que o `e2e/windows/run.sh` só aceita com `GITHUB_ACTIONS=true` e `RUNNER_ENVIRONMENT=github-hosted`. Fora disso ele sai 2 sem tocar no Windows. **Implementado (M1-34); a prova dos casos é o job `e2e-wsl`, que ainda não rodou com eles.** A trava está em três lugares, e cada um confere tudo de novo, antes de qualquer outra coisa:
     1. `e2e/windows/hosted.sh`, para o `run.sh --windows`: as duas variáveis e as pastas `C:\Users\runneradmin` e `C:\hostedtoolcache\windows`. As variáveis se exportam sem querer, ao repetir um log da CI; as pastas só existem na máquina do runner;
     2. `windowsLock`, em `e2e/suite/windows_test.go`, para quem chama a suíte direto: o mesmo, mais o marcador `/etc/devstack-e2e` da distro descartável e a `DEVSTACK_E2E_HALF`;
     3. `e2e/windows/start.ps1`: as duas variáveis, a conta e a pasta. Este não roda fora do runner: `scripts/e2e-wsl-windows_test.sh` confere, como texto, que ele começa por ela.
   - **Duas metades em volta do `wsl --shutdown`.** Só o `e2e.yml` o chama, entre o `run.sh --windows`, que deixa a distro de pé e o nome dela em `.tools/e2e-windows.state`, e o `run.sh --windows --depois`, que confere o marcador, roda o resto e a destrói. O código final é o pior dos dois. O que a segunda metade compara vai em `/var/tmp/devstack-e2e-windows.json`, na distro.
   - **Prazo:** o job tem 75 min. As três suítes somam 45 (15 da suíte do `wsl`, 23 e 7 das duas metades), e os outros 30 são o preparo e a folga; o custo é uma rodada longa quando algo trava. A saída da suíte e a de cada caso vão para o log enquanto rodam, e o job cortado deixa o que já saiu.
   - **Partida limpa:** antes da primeira metade, o `start.ps1` recusa um runner com CA, bloco, tarefa, chave ou pasta do devstack, e põe a política de execução em `Restricted`.
   - **O que o runner não mostra** sai no log do caso como `não verificado`, com o motivo. A saída desta parte fica só no log do job: o job `consumidor` não lê os casos do `windows`.
   - **Quando volta à mesa:** três falhas do runner em 30 dias sem causa no nosso código, ou a imagem perder o WSL 2. A saída é a VM própria, por ADR novo.
   - O job do hello no WSL (`e2e-wsl`) roda no mesmo runner: uma distro construtora (`devstack-builder`) recebe o checkout, instala as ferramentas e chama o `e2e/windows/run.sh`, cujo código é o do job. **Implementado (M0-D07-CI); a prova é o job no PR.** `scripts/e2e-wsl-job_test.sh` lê o `e2e.yml` como texto e falha fechado: o job `e2e-wsl` roda o `run.sh`, cada comando `wsl` é seguido da conferência do código, que sai com `[Environment]::Exit` (no shell do runner, `pwsh -command ". 'script'"`, o `exit` do PowerShell troca todo código diferente de 0 por 1, e o 2 do `run.sh` virava 1), e não há `if:`, `continue-on-error:` nem `core.autocrlf` diferente de `false`; no topo do workflow só cabem `name`, `on`, `permissions` e `jobs`, e o `with` do checkout só leva `persist-credentials: false`; depois do comando do `run.sh`, um passo de `actions/upload-artifact`, por SHA completo, publica a saída dele, e só então vem a parte que muda o Windows, com os comandos e a ordem fixos (M1-34). O teste também roda esse comando com um `run.sh` falso e confere o código.
10. **O caminho de uma pessoa nova (A1-M1, M1-47)**, do `bootstrap.sh` ao cadeado, roda nos dois ambientes: `a1_m1`, no `windows`, e `bootstrap_ate_o_cadeado`, no `container-dono`.
    - Parte de uma distro sem nada do devstack, como usuário comum com sudo. O `bootstrap.sh` entra pela entrada padrão, com `DEVSTACK_BINARY` e `DEVSTACK_SHA256` do binário do PR. Depois dele, `project add`, `install` e `check` chamam `devstack` pelo `PATH` de um `bash -lic`, sem as variáveis da suíte e da CI. O `bootstrap_sha_trocado` exige código 1, nenhum binário novo e o instalado intacto.
    - O que o perfil escreve ao abrir o shell vai para o stderr: no WSL, o primeiro shell do dia mostra a mensagem do Ubuntu no stdout, e ela quebraria o JSON.
    - **No container, uma terceira rodada**, `DEVSTACK_E2E_ROUND=bootstrap`, num container novo só dela. O `bootstrap.sh` instala o `gh`, que falta na imagem, e com isso enche as listas do apt; o `site_com_cadeado` parte delas vazias, e os dois não cabem na mesma máquina.
    - **Prazos:** o da rodada do bootstrap (20 min) é maior que a soma dos casos dela (14 e 5), e cada caso cabe o que espera (`TestRoundLimits`). A dos casos do `dono` tem 20 min, e a do `devstack`, 12. O job `e2e-linux` tem 65: os 52 das três e 13 de preparo e folga.
    - **Prova:** `scripts/e2e-bootstrap_test.sh` vai do `run.sh --windows` ao shell novo com o `prepare.sh` e o `bootstrap.sh` de verdade, num namespace sem o Windows e com um devstack de mentira (`TestNewcomer`, `TestNewcomerTerminal`, `TestNewcomerSHA`); `scripts/e2e-linux_test.sh` confere as três rodadas, a rede antes de cada uma do `dono` e o modo do que foi copiado. O cadeado só o e2e prova: o do container, no job `e2e-linux`, e o do Windows, no `e2e-wsl`, que ainda não rodou com este caso.

**Implementado (M0-D07-LINUX):** os itens 1 a 4 e 8 no container Linux: o contrato de entrada e os casos do container estão em `e2e/suite/harness_test.go`, `e2e/suite/container_test.go` e `e2e/suite/bwrap_test.go` (tag `e2e`), criados e rodados por `e2e/linux/run.sh` com a imagem de `e2e/linux/Containerfile` (Podman sem root, `--cgroupns=private`) e pelo job `e2e-linux` em `.github/workflows/e2e.yml`; o caso de disco cheio usa `DEVSTACK_E2E_DISK_FULL`. O item 6 e a exceção do `depguard` no item 7 estão no M0-D07-GATE.

**Implementado (M0-D07-WSL):** o item 5 e o `e2e/windows`: `e2e/windows/run.sh` cria a distro `devstack-e2e-<8 hex>` com `wsl.exe --install Ubuntu-26.04 --name ... --no-launch`, prepara-a como root por `bash -s` (`e2e/windows/prepare.sh`: instala `libpam-systemd bubblewrap polkitd sudo`, cria `devstack` sem sudo, liga o linger, espera o systemd e o `user@<uid>`, monta o `tmpfs` de 64 KiB em `/mnt/e2e-disk-full` e cria as fixtures de polkit), passa os binários pela pasta compartilhada e roda a suíte como `devstack` com `DEVSTACK_E2E_ENV=wsl`; só destrói com o prefixo, a criação por esta execução e o marcador `/etc/devstack-e2e` com o mesmo nome. A suíte ganha `exe_bwrap` e `polkit_fixture` em `e2e/suite/wsl_test.go`; o código comum dos `run.sh` está em `e2e/lib.sh`; `DEVSTACK_E2E_DISK_FULL` é obrigatória também no `wsl`. A lógica do `run.sh` é provada com `wsl.exe` falso em `scripts/e2e-wsl_test.sh`.

## Como é verificado

- A suíte do hello passa no container, na CI, e numa distro WSL descartável.
- Um teste de `scripts/` prova que o gate recusa um erro de `go vet` num arquivo com a tag `e2e`.
- Um binário com SHA trocado faz a suíte falhar.
- `scripts/e2e-wsl-windows_test.sh` prova a trava do `run.sh --windows` e a da suíte compilada, sem cada uma das provas, e as duas metades com `wsl.exe` falso.
- Depois do `run.sh`, também depois de uma falha, não sobra container nem distro `devstack-e2e-*`.

## Consequências

- O mesmo caso vale nos dois ambientes sem cópia.
- O e2e do WSL roda no computador de quem desenvolve enquanto o caso não mudar o Windows; o que muda só roda no runner hospedado.
- A imagem do runner é do GitHub e muda sem aviso. A estabilidade tem um run medido.
- A preparação do ambiente fica em shell, com shellcheck; a lógica do `e2e/windows/run.sh` tem teste com `wsl.exe` falso em `scripts/e2e-wsl_test.sh`, além do e2e real.

## Alternativas descartadas

- **VM Windows própria com orquestrador** (o desenho anterior do escopo): controla a imagem, mas pede máquina ligada, token de administração e um serviço a manter. Volta se o runner hospedado falhar (item 9).
- **Teste Go que chama o Podman de fora:** pediria uma exceção ao sinal de container do ADR 0020 e uma segunda implementação para o WSL.
- **Scripts em bash para tudo:** leriam o JSON da saída em bash.
- **Sem build tag, pulando sem o ambiente:** um caso pulado parece verde.

## Em aberto

Nenhum item.
