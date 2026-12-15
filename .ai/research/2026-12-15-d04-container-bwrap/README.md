# D04: container do e2e Linux e `bwrap` (rascunho)

- **Cartão:** M0-D04, leva 5. Só descoberta: mede e relata, não decide e não edita ADR.
- **Fecha:** o "Em aberto" 1 do [ADR 0003](../../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) e do [ADR 0012](../../../docs/adr/0012-estrategia-de-testes.md); alimenta D05-80 e D05-81 (`.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`).
- **Branches:** `m0/d04-experimento` (este relatório e os scripts, a partir da `main` 38534a9) e `exp/d04-ci` (a mesma árvore mais `.github/workflows/d04-experimento.yml`; descartável, nunca integrada).
- **Situação:** H3 medido. H1 e H1b medidos no run 49618547067 (sobre 1b9fbf0): o host e o `bwrap` estão fechados; o container é **provisório** até o rerun, porque o C1 e a causa da parada do Docker saíram de um defeito da medida (seção "Run do H1"). H2 **aguarda o operador** (✋ 2 e 3).

## Arquivos

| Arquivo | Onde roda | O que faz |
|---|---|---|
| `lib.sh` (100644) | carregado por `source` | formato `RESULTADO\|id\|host\|resultado\|detalhe`; máscara de HOME, usuário e máquina |
| `fixture.py` | todos | servidores de socket Unix e TCP de fixture (python3), ping e sonda de TIOCSTI |
| `fixtures-root.sh` | root: container, runner (sudo), H2 (sudo) | cria `dstest`, sockets `/run/d04-db/db.sock` (pasta do usuário da sonda) e `/run/php/d04-fpm.sock`, units `d04-allowed` e `d04-denied`, regra de polkit e linger; `--usuario <nome>` diz quem roda a sonda |
| `bwrap-probe.sh` + `bwrap-extra.sh` (100644) | sem sudo: `dstest` no container, usuário do runner, usuário do H2 | B0–B11, B2a, W3, W4a; W4 só com `--w4` (operador) |
| `host-probe.sh` | runner, H2, H3 | U1–U3 (W1 no H2); sudo só com `--sudo` |
| `u4-suites.sh` | runner | U4: `scripts/agent-distro_*_test.sh` e o código de cada uma |
| `container-probe.sh` + `container-checks.sh` (100644) | só no runner | C0–C9, escada de opções do container e o `bwrap-probe.sh` dentro como `dstest` |
| `d04-experimento.yml` | — | cópia de evidência do workflow da `exp/d04-ci` |

Cada linha `RESULTADO` do log é uma medida. Para ler um run: `gh run view <id> --log | grep RESULTADO`. O workflow só dispara no push da `exp/d04-ci` (sem `workflow_dispatch`). Cada passo tem `timeout-minutes`, a soma cabe no limite do job, e cada passo de medida tem `continue-on-error: true`, para um passo que estoura o tempo não pular os seguintes. Isso só vale nesta branch descartável, que nunca é integrada; a regra de governança (ADR 0017) proíbe `continue-on-error` nos workflows da `main`.

**Trava da distro descartável.** O `fixtures-root.sh` deixa efeitos que não desfaz: o usuário `dstest`, um servidor python de root vivo, units em `/etc/systemd/system`, a regra de polkit, o linger e as pastas `/run/d04-db` e `/run/php`. Por isso, no WSL (`microsoft` em `/proc/sys/kernel/osrelease`), o `fixtures-root.sh`, o `host-probe.sh --sudo`, o `bwrap-probe.sh`, o `container-probe.sh` e o `u4-suites.sh` saem 2 antes de mexer em qualquer coisa se `/etc/d04-descartavel` não existe. O marcador é um arquivo, não o `WSL_DISTRO_NAME`, porque o sudo apaga o ambiente; os blocos do ✋ 2 e do ✋ 3 só rodam (inclusive o `apt-get`) se a distro se chama `d04-descartavel`. Fora do WSL (container e runner), a trava não age. **No H2, só o `wsl --unregister` desfaz tudo.** Provado no H3: os cinco saem 2 com "WSL sem /etc/d04-descartavel"; o `host-probe.sh` sem `--sudo` sai 0.

## A linha do `bwrap` medida

O script começa no mínimo e só acrescenta uma opção quando a medida falha, registrando o motivo:

```
bwrap --ro-bind / / --dev /dev --tmpfs /run --ro-bind /run/<banco> /run/<banco> \
      --tmpfs /tmp --tmpfs <projeto>/<scratch> <comando>
```

| Propriedade (ADR 0003, item 8) | Opção que a garante | Teste negativo no script |
|---|---|---|
| B0 roda sem sudo | nenhuma; depende do host (userns, AppArmor) | `bwrap <opções> true` sai 0 |
| B1 sistema só leitura | `--ro-bind / /` (recursivo; submontagens também) | escrever em `/etc`, `/usr`, HOME e projeto falha com `Read-only file system` em cada um; nada aparece fora |
| B2 `/run` vazio, sem D-Bus nem systemd | `--tmpfs /run` | controles fora (`busctl`, `systemctl start d04-allowed` pela regra de polkit, `systemd-run --user`) saem 0; os mesmos falham de dentro; as units seguem paradas. Controle diferente de 0: `nao-medido` |
| B3 socket do banco só leitura | `--ro-bind /run/<banco> /run/<banco>` | ping pelo socket responde; a pasta é do usuário da sonda e o `touch` fora funciona (controle); dentro falha com `Read-only file system`. Controle diferente de 0: `nao-medido` |
| B4 socket do FPM nunca entra | `--tmpfs /run` sem bind de `/run/php` | o socket existe fora e não existe dentro |
| B5 `/tmp` e scratch descartáveis | `--tmpfs /tmp`, `--tmpfs <scratch>` | a semente é conferida antes; escrita dentro funciona; hash da lista de `/tmp` e do scratch igual fora; a semente não muda |
| B6 rede do host fica | nenhuma `--unshare-net` | conecta num ouvinte TCP de 127.0.0.1 do host |
| B7 sem privilégio novo | o `bwrap` sem setuid liga `no_new_privs` | `NoNewPrivs: 1` dentro; `sudo -n true` falha dentro e o controle fora diz se passaria |

**Opção acrescentada até aqui:**

| Opção | Motivo | Onde se viu |
|---|---|---|
| `--dev /dev` | o `--ro-bind / /` monta com `nodev`: sem ela, nem o `/dev/null` abre de dentro (`sh: cannot open /dev/null: Permission denied`). Qualquer `doctor` real usa `/dev/null`. | validação no H3, B0.1 |

No runner da CI, a mesma linha passou de B0 a B7 sem opção nova (H1 e H1b, depois do `ci-userns`; no 26.04 também antes). Dentro do Podman sem root, também, exceto o B2, que ficou `nao-medido` (seção "Run do H1"). Opções do container: **provisório**, aguarda o rerun.

## Escada de opções do container

O `container-probe.sh` sobe um degrau por vez, mede C1 (systemd) e B0 (`bwrap` como `dstest`) e para no primeiro que passa os dois. Toda opção além do S1/P1 é um achado para o operador.

| Degrau | Docker | Podman sem root |
|---|---|---|
| 1 | `--cgroupns=private --tmpfs /run --tmpfs /run/lock --tmpfs /tmp` | `--cgroupns=private` (o modo systemd do Podman já monta os tmpfs e o cgroup gravável) |
| 2 | + `--security-opt seccomp=unconfined` | idem |
| 3 | + `--security-opt apparmor=unconfined` | idem |
| 4 | + as duas | idem |
| 5–8 | 1–4 + `-v /sys/fs/cgroup:/sys/fs/cgroup:rw` (achado grave: com root do Docker, dá a árvore de cgroup do host) | — |

O workflow roda a escada duas vezes por imagem: com o sysctl de fábrica e depois do `scripts/ci-userns.sh` (`kernel.apparmor_restrict_unprivileged_userns=0`). Imagem: `ubuntu:26.04`, fixada pelo digest lido na hora (C0); pacotes `systemd dbus polkitd bubblewrap python3 sudo`. `python3` serve os sockets de fixture; `sudo` entra só para o C5 ter o que negar.

**Limite do C9:** as duas construções rodam no mesmo job, minutos uma depois da outra, contra o mesmo estado do arquivo do apt. Iguais ali provam só que o digest fixa a base e que a construção é determinística no curto prazo; não provam que a mesma imagem sai semanas depois, quando o apt do 26.04 publica versões novas. Para isso, o D07 precisa fixar as versões dos pacotes ou um snapshot do arquivo.

**Não tentado:** perfil seccomp próprio, mais estreito que `unconfined` (só `clone`/`unshare`/`mount` a mais que o padrão do Docker). Se o degrau 2 for o primeiro a passar, é a próxima medida.

## Resultados até aqui

| Id | Host | Resultado | Opção decisiva | Evidência |
|---|---|---|---|---|
| U1–U4 | H1 (26.04), H1b (24.04) | medido | `ci-userns` | seção "Run do H1" |
| B0–B11 direto | H1, H1b | medido | `ci-userns` no 24.04 | seção "Run do H1" |
| B0–B11 no container | H1, H1b | Podman medido; Docker **provisório** | — | seção "Run do H1" |
| C0–C9 | H1, H1b | **provisório** (defeito da medida no C1) | — | seção "Run do H1"; aguarda o rerun |
| W1–W3 | H2 | aguarda o operador | — | ✋ 2 |
| W4 | H2 | aguarda o operador | — | ✋ 3 |
| U1 | H3 | info | — | kernel 6.18.58.1-microsoft-standard-WSL2; Ubuntu 26.04.1 LTS; `apparmor_restrict_unprivileged_userns`, `..._unconfined`, `..._io_uring` e `unprivileged_userns_clone` ausentes; `user.max_user_namespaces=63931`; `dev.tty.legacy_tiocsti=0`; AppArmor `N` |
| U2 | H3 | info | — | `aa-enabled`: "No - disabled at boot." (sem sudo, `aa-status` não lido) |
| U3.1 | H3 | passou | — | `unshare -r true` sai 0 |
| U3.2 | H3 | passou | — | `unshare -rmn true` sai 0 |
| U3.3 | H3 | passou | — | `unshare --map-user=4242 --map-group=0 true` sai 0 |
| U3.4 | H3 | passou | — | `binfmt_misc` montado num namespace sai 0 |
| U3.5 | H3 | passou | — | `bwrap --ro-bind / / true` (bubblewrap 0.11.1) sai 0 |

### Validação dos scripts no H3 (não é medida do cartão)

Para não gastar o push do operador com script quebrado, o `bwrap-probe.sh` rodou no H3 sem sudo, com o HOME numa pasta temporária da worktree (`--pula B2,B7`: B2 mexeria no gestor de usuário da distro e B7 chama sudo). Depois da trava, a validação roda dentro de um `bwrap` externo do próprio executor (`--dev-bind / /` com um `osrelease` falso por cima), sem root; o B3 e o B4 usaram ali um `/run` próprio do `bwrap` externo, com o servidor de fixture do executor. O resultado:

| Id | Resultado | Trecho |
|---|---|---|
| B0 | passou | `bwrap <opções> true` sai 0 |
| B0.1 | info | sem `--dev /dev`, `: > /dev/null` sai 2; com ela, 0 |
| B3 | passou | controle fora `touch` 0; ping pelo socket na montagem só leitura: `pong`; `touch` dentro: `Read-only file system` |
| B4 | passou | o socket existe fora; `test -e` dentro sai 1 |
| W3 | passou | controle fora escreve e apaga; de dentro a escrita falha e a pasta fica igual (pasta da worktree, não `/mnt/c`) |
| B1 | passou | `/etc`, `/usr`, HOME e projeto: `Read-only file system` em cada um |
| B5 | passou | escrita dentro funciona; hash do scratch igual; o `/tmp` do H3 mudou por outro processo (aviso) |
| B6 | passou | `ping: pong` pelo TCP de 127.0.0.1 |
| B8 | info | mediana de 20 execuções de `bwrap <linha> true`: 5,9 ms (outras rodadas: 8,0 ms sem `--dev /dev`; 11,4 ms dentro do `bwrap` externo) |
| B9 | info | bubblewrap 0.11.1; `--ro-bind`, `--dev`, `--tmpfs`, `--die-with-parent`, `--unshare-pid`, `--new-session` existem |
| B10 | info | ver "Itens novos" |
| B11 | info | `legacy_tiocsti=0`: TIOCSTI negado (`EIO`) fora, dentro e com `--new-session` |
| W4a | info | de dentro: `/run/WSL` some; `WSL_INTEROP` presente (o `bwrap` passa o ambiente); binfmt `WSLInterop` registrado (é global do kernel) |

## Run do H1 (run 49618547067, sobre 1b9fbf0)

Os 4 jobs ficaram verdes, como o `continue-on-error` manda; o resultado está nas linhas `RESULTADO`. H1 é o runner `ubuntu-26.04` (o rótulo existe) e H1b o `ubuntu-24.04`. "Antes" e "depois" são relativos ao `scripts/ci-userns.sh`. O que depende do rerun está marcado **provisório**.

### Host da CI (U1–U4)

| Medida | H1 26.04 antes | H1 26.04 depois | H1b 24.04 antes | H1b 24.04 depois |
|---|---|---|---|---|
| U1 kernel | 7.0.0-1020-azure | igual | 7.0.0-1018-aws (job `d04-host`); 7.0.0-1020-azure (job `d04-container`) | igual |
| U1 `apparmor_restrict_unprivileged_userns` | 1 | 0 | 1 | 0 |
| U1 `apparmor_restrict_unprivileged_unconfined` | 1 | 1 | 0 | 0 |
| U1 outros | `legacy_tiocsti=0`, `unprivileged_userns_clone=1`, AppArmor `Y` | igual | igual | igual |
| U2 perfis | `unprivileged_userns`, `unpriv_bwrap` e `docker-default` carregados; `bwrap-userns-restrict` ausente | igual | `unprivileged_userns` e `docker-default` carregados; `unpriv_bwrap` e `bwrap-userns-restrict` ausentes | igual |
| U3.1–U3.4 `unshare -r` e afins | falhou (`write failed /proc/self/uid_map`) | passou | falhou (idem) | passou |
| U3.5 `bwrap --ro-bind / / true` | passou (0.11.1) | passou | não medido (bwrap ainda não instalado) | passou (0.9.0) |
| U4 suítes | `verify_env` e `vsock` saem 1; `verify` 0 | as três 0 | igual ao 26.04 antes | as três 0 |

Leitura: nos dois runners, o namespace de usuário sem privilégio só existe depois do `ci-userns`. No 26.04, o `bwrap` passa mesmo antes, pelo perfil `unpriv_bwrap` que a imagem já carrega; o `unshare` puro não passa. No 24.04, o `bwrap` 0.9.0 precisa do `ci-userns`.

### `bwrap` direto no runner (B0–B11), como o usuário do runner

| Id | H1 26.04 antes | H1 26.04 depois | H1b 24.04 antes | H1b 24.04 depois |
|---|---|---|---|---|
| B0 | passou | passou | **falhou**: `setting up uid map: Permission denied`; o script para aí | passou |
| B0.1 | `--dev /dev` acrescentada | idem | — | idem |
| B1, B3, B4, B5, B6, B7 | passou | passou | — | passou |
| B2 | passou (controles fora 0; de dentro tudo falha; units paradas) | passou | — | passou |
| B2a | 8 sockets abstratos, 5 com `dbus`/`systemd` | idem | — | 7, 5 |
| B8 mediana | 5,05 ms | 4,91 ms | — | 3,19 ms |
| B9 | 0.11.1, opções todas | idem | 0.9.0, opções todas | idem |
| B10 | igual ao H3 | igual | — | igual |
| B11 | `legacy_tiocsti=0`; `EIO` fora, dentro e com `--new-session` | idem | — | idem |
| W4a | `nao-medido` (não é WSL) | idem | — | idem |

Leitura: a linha do `bwrap` cabe no runner sem opção nova além do `--dev /dev`. A única condição é o host: no 24.04, o `ci-userns` (ou outro meio de liberar o userns) é pré-requisito do B0.

### Container: Podman sem root (P1, `--cgroupns=private`)

Os quatro passos do Podman (26.04 e 24.04, antes e depois) deram o mesmo resultado. Versões: Podman 5.7.0 no 26.04, 4.9.3 no 24.04. A imagem é `ubuntu:26.04`, nos dois runners.

| Id | Resultado | Leitura |
|---|---|---|
| C0 | info | digest fixado; para a mesma tag, o Podman registra um digest diferente do Docker (o rerun não muda isso; o D07 escolhe qual fixar) |
| C1 | falhou, **defeito da medida** | o `systemctl is-system-running --wait` rodou em 0 s, antes de o systemd criar o socket privado, e saiu com `Failed to connect to system scope bus`. O `--wait` não espera o socket existir. O systemd subiu logo depois: o C3, o C7 e o F5 mostram `/proc/1/cgroup=0::/init.scope` e o `user@<uid>.service` ativo. **Provisório.** |
| C2 | passou | `Privileged=false`, `CapAdd=[]`, sem montagens |
| C3 | passou | namespace de cgroup próprio (`0::/init.scope`, nenhum escopo do host), cgroup2 gravável, unit de usuário com `MemoryMax=64M` tem `memory.max=67108864` |
| C4 | passou | `/run` e `/tmp` são tmpfs |
| C5 | passou | `sudo -n true` nega o `dstest` |
| C6 | falhou, causa **não medida** | `systemctl start` como `dstest` deu `Connection timed out` nas duas units. O tempo esgotado é o do pedido de autorização: o polkitd não respondeu. O run não registrou o estado do `polkit.service`. **Provisório.** |
| C7 | passou | linger sobe o `user@<uid>`; unit de usuário ativa com `XDG_RUNTIME_DIR` e `DBUS_SESSION_BUS_ADDRESS` passados no `exec` |
| C8 | passou | `exec -t`: stdin é TTY e `/dev/tty` abre |
| C9 | — | só roda no passo do Docker |
| B0, B1, B3–B7 | passou | a linha do `bwrap` roda como `dstest` dentro do container sem root, sem `seccomp` nem `apparmor` `unconfined`, e já antes do `ci-userns`, nos dois runners |
| B2 | `nao-medido` | o controle fora (`systemctl start d04-allowed` pela regra de polkit) saiu 1, a mesma causa do C6 |
| B2a | info | 3 sockets abstratos, os 3 com `dbus`/`systemd` |
| B8 | info | mediana de 6,8 a 8,9 ms |
| B10, B11 | info | iguais ao H3 e ao runner |

### Container: Docker (S1–S8)

Versões: Docker 29.4.2 no 26.04 e 28.0.4 no 24.04. A escada inteira deu `Failed to connect to system scope bus` em 0 s, pelo mesmo defeito do C1 do Podman. Para S2–S8, o run não diz mais nada: o degrau só media o C1 e o B0, e o B0 nem rodou.

Nas medidas completas, feitas com S1, o container **parou** logo depois do `run`. Do C3 ao C8, tudo deu `container … is not running`, e o B0–B11 não rodou. No 24.04 o `fixtures-root.sh` ainda criou o `dstest` (F1) antes de o container parar. **A causa da parada não está no log:** o `docker logs` foi lido em 0 s e veio vazio, e o código de saída não foi lido. Hipótese, a conferir no rerun: o Docker monta `/sys/fs/cgroup` só leitura fora do modo privilegiado; sem poder criar o `init.scope`, o systemd como PID 1 num container sai em vez de travar. A imagem não falta init: o `CMD` é `/usr/lib/systemd/systemd`, o mesmo que sobe no Podman. O C2 passou (`Privileged=false`, `CapAdd=null`; vem do `inspect`, vale mesmo com o container parado). O "passou" do C5 é falso: o `exec` falhou porque o container tinha parado, e o script leu isso como o `sudo` negado; com a correção abaixo, o C5 não roda com o container parado. O C9 passou nos dois runners (duas construções iguais, com o limite descrito acima). **Docker: provisório.**

### Correções da medida para o rerun (nesta branch)

- O `start` do `container-probe.sh` espera o systemd por até 90 s, de 2 em 2 s. O `Failed to connect` enquanto o socket não existe deixa de ser estado final. Se o container parar, o C1 registra o código de saída, o `OOMKilled` e o erro do runtime, e mostra o fim do `logs`.
- Nas medidas completas, se o container parou, o C3–C8 e o B0–B11 viram um `C0.2 nao-medido`, em vez de dezenas de `is not running` e de um C5 que passava por engano.
- O F4 do `fixtures-root.sh` reinicia o `polkit.service` (antes era `try-restart`, que não sobe o que não roda) e registra se ficou `active`. Se não ficou, mostra o fim do `systemctl status`. O C6 e o controle do B2 mostram o estado do `polkit.service` quando o `start` falha.
- O C2 não imprime mais o erro de template do Podman, que não tem o campo `CgroupnsMode`.

Os limites do workflow não mudaram. A espera do C1 custa no máximo 90 s por degrau, 8 degraus no Docker, e cabe nos 40 min do passo.

## Itens novos para o operador (o ADR 0003 não prevê)

1. **B10, processo em segundo plano.** Medido no H3, com a saída do `bwrap` num pipe, como um chamador que lê a saída:

   | Extras | `bwrap` voltou | pipe fechou | filho vivo depois |
   |---|---|---|---|
   | nenhum | sim | sim | **sim** |
   | `--die-with-parent` | sim | sim | **sim** |
   | `--unshare-pid` | sim | **não** | **sim** |
   | `--die-with-parent --unshare-pid` | sim | sim | não |

   Sem `--unshare-pid`, o código do projeto deixa um processo vivo depois do `check`. Só com `--unshare-pid`, o init do namespace segura o pipe da saída enquanto o filho vive, e o chamador que lê a saída trava (um primeiro teste com `$(...)` travou até o filho ser morto). Só a combinação das duas encerrou o filho e fechou o pipe. **Confirmado no H1 e no H1b:** as 7 medidas do run (runner e Podman, antes e depois) deram a mesma tabela. Falta o H2.
2. **B11, TIOCSTI.** No H3 o kernel já nega (`dev.tty.legacy_tiocsti=0`), com ou sem `--new-session`. Num kernel com `legacy_tiocsti=1`, sem `--new-session`, o código da sandbox pode escrever no terminal de quem chamou. No H1 e no H1b, `legacy_tiocsti=0` também (runner e container). Falta o H2.
3. **B2a, sockets Unix abstratos.** Como a rede fica (B6), os sockets abstratos do host (`@...`) continuam alcançáveis de dentro; o `--tmpfs /run` não os esconde. O script conta quantos são e quantos têm `dbus` ou `systemd` no nome. H1: 8 no runner 26.04 (5 de `dbus`/`systemd`), 7 no 24.04 (5), 3 no Podman (3). Falta o H2.
4. **W3, `/mnt/c` só leitura**, e **W4, `.exe` de dentro**. No H3, o binfmt `WSLInterop` aparece de dentro e o `WSL_INTEROP` passa para dentro; só o `/run/WSL` some. Se o W4 mostrar que o `.exe` roda, a sandbox tem saída para o Windows e pode pedir `--unsetenv WSL_INTEROP` ou outra medida. Aguarda ✋ 2 e 3.
5. **Ambiente do H3 diferente do ADR 0019.** A distro onde este executor rodou tem `WSL_INTEROP` definido, `/run/WSL`, binfmt `WSLInterop` ligado e `/mnt/c` montado. O ADR 0019 diz que a distro dos agentes fica sem interop e sem automount. Ou o executor não rodou na distro dos agentes, ou ela não está como o ADR diz. O executor não investigou além dessa leitura; o operador confere.

## O que "não cabe" até aqui

Nada medido não coube até aqui; o Docker e o C6 estão provisórios. Os pontos de risco:

- **B0 no container.** O seccomp padrão do Docker barra `unshare`/`clone` de namespace e o perfil `docker-default` do AppArmor pode barrar o namespace de usuário. Se só passar com `seccomp=unconfined` ou `apparmor=unconfined`, é achado para o operador.
- **C1 e C3 sem `--privileged`.** O Docker monta o cgroup só leitura fora do modo privilegiado. Se o systemd só subir com o bind de `/sys/fs/cgroup` do host (degraus 5–8), o container vê e pode escrever na árvore de cgroup do host: o relatório dirá "não cabe" para o Docker com cgroup próprio, e o Podman sem root vira a comparação.
- **B3.** Se o `connect` falhar na montagem só leitura, a propriedade não cabe como está (o cartão manda parar e relatar). Na validação do H3 o `connect` passou; falta o real.
- **H1b sem `ci-userns`.** No 24.04, o B0 falha sem o `ci-userns`. Cabe, com o `ci-userns` como pré-requisito do e2e.
- **Docker sem `--privileged`.** No run, o container do S1 parou. Se o rerun mostrar que nenhum degrau sobe o systemd com cgroup próprio, o Docker não cabe, e o Podman sem root, que passou C2–C5, C7, C8 e o `bwrap`, vira a opção. **Provisório.**
- **C6, polkit no container.** **Provisório**, aguarda o estado do `polkit.service` no rerun.

## Passos do operador (✋)

O executor não chama `.exe` nem `wsl.exe`, não usa sudo no computador do operador, não instala pacote e não dá push. Os comandos abaixo são para copiar.

**✋ 1. Push da `exp/d04-ci` e leitura do run.** Num clone com a branch (as worktrees dividem as refs com o clone principal):

```bash
git push origin exp/d04-ci
gh run list --branch exp/d04-ci --workflow d04-experimento.yml
gh run view <id> --log > d04-ci.log
grep RESULTADO d04-ci.log
```

Entregue o `d04-ci.log` (ou só as linhas `RESULTADO` e os blocos `==`) ao agente. O push pede a permissão de workflows, que o token dos agentes não tem (decisão 25).

**✋ 2. H2: distro descartável, W1–W3.** No PowerShell do Windows:

```powershell
wsl --list --online
wsl --install Ubuntu-26.04 --name d04-descartavel
New-Item -ItemType Directory C:\d04-rascunho
```

Dentro da distro descartável (`wsl -d d04-descartavel`), com o usuário criado na instalação. O bloco inteiro só roda nessa distro; em outra, nada roda, nem o `apt-get`. Sem o marcador, os scripts saem 2.

```bash
if [ "$WSL_DISTRO_NAME" = d04-descartavel ]; then
  sudo touch /etc/d04-descartavel
  sudo apt-get update && sudo apt-get install -y bubblewrap polkitd python3 git
  git clone --branch exp/d04-ci <url-do-repositório> ~/d04
  cd ~/d04/.ai/research/2026-12-15-d04-container-bwrap
  sudo -v
  D04_HOST=H2 bash host-probe.sh --sudo > ~/h2-w1.txt 2>&1
  sudo env D04_HOST=H2 bash fixtures-root.sh --usuario "$(id -un)" > ~/h2-fixtures.txt 2>&1
  D04_HOST=H2 bash bwrap-probe.sh --w3 /mnt/c/d04-rascunho > ~/h2-bwrap.txt 2>&1
  cat ~/h2-w1.txt ~/h2-fixtures.txt ~/h2-bwrap.txt
else
  echo "distro errada: pare"
fi
```

Entregue a saída do último `cat`. Os scripts trocam o HOME, o usuário e o nome da máquina por rótulos.

**✋ 3. W4: `.exe` de dentro da sandbox.** Na mesma distro descartável, ainda com o interop ligado (padrão):

```bash
if [ "$WSL_DISTRO_NAME" = d04-descartavel ]; then
  cd ~/d04/.ai/research/2026-12-15-d04-container-bwrap
  D04_HOST=H2 bash bwrap-probe.sh --so W4a --w4 > ~/h2-w4.txt 2>&1
  cat ~/h2-w4.txt
else
  echo "distro errada: pare"
fi
```

O passo roda `cmd.exe /c echo` fora (controle) e de dentro do `bwrap`. O controle precisa sair 0 com a marca na saída; senão o W4 sai `nao-medido`. "Passou" quer dizer que, com o controle bom, de dentro o `.exe` não rodou.

**✋ 4. Limpeza.** Os efeitos do `fixtures-root.sh` não têm desfazer: só o `wsl --unregister` limpa a distro. No PowerShell:

```powershell
wsl --unregister d04-descartavel
Remove-Item C:\d04-rascunho
```

E no clone, depois de o agente ler o log:

```bash
git push origin --delete exp/d04-ci
git branch -D exp/d04-ci
```

## Próximo passo

Com o log do ✋ 1 e as saídas do ✋ 2 e 3, o executor preenche a tabela de resultados, a escada e o "não cabe", e o orquestrador leva D05-80 e D05-81 ao operador.
