# D04: container do e2e Linux e `bwrap` (rascunho)

- **Cartão:** M0-D04, leva 5. Só descoberta: mede e relata, não decide e não edita ADR.
- **Fecha:** o "Em aberto" 1 do [ADR 0003](../../../docs/adr/0003-efeitos-executor-so-leitura-e-sandbox.md) e do [ADR 0012](../../../docs/adr/0012-estrategia-de-testes.md); alimenta D05-80 e D05-81 (`.ai/plans/2026-12-15-d05-decisoes-em-aberto.md`).
- **Branches:** `m0/d04-experimento` (este relatório e os scripts, a partir da `main` 38534a9) e `exp/d04-ci` (a mesma árvore mais `.github/workflows/d04-experimento.yml`; descartável, nunca integrada).
- **Situação:** H3 medido. H1 e H1b medidos em três runs (seção "Runs do H1"). O host, o `bwrap` direto, o Podman sem root e o Docker estão fechados. O C6 (polkit) não é medível em container: o `polkitd` não sobe em nenhum dos dois runtimes, e o relatório o registra como limite. N16, D05-80 e D05-81 foram decididos em 2026-12-22. H2 medido em 2026-12-22 numa distro WSL descartável, com zero falhas (`h2-saidas.txt`).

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

No runner da CI, a mesma linha passou de B0 a B7 sem opção nova (H1 e H1b, depois do `ci-userns`; no 26.04 também antes). Dentro do Podman sem root também; o B2 de lá não é medível pelo mesmo motivo do C6. O container do e2e só sobe o systemd sem `--privileged` e com cgroup próprio no Podman sem root, com `--cgroupns=private` e nada mais (seção "Runs do H1").

## Escada de opções do container

O `container-probe.sh` sobe um degrau por vez, mede C1 (systemd) e B0 (`bwrap` como `dstest`) e para no primeiro que passa os dois. Toda opção além do S1/P1 é um achado para o operador.

| Degrau | Docker | Podman sem root |
|---|---|---|
| 1 | `--cgroupns=private --tmpfs /run --tmpfs /run/lock --tmpfs /tmp` | `--cgroupns=private` (o modo systemd do Podman já monta os tmpfs e o cgroup gravável) |
| 2 | + `--security-opt seccomp=unconfined` | idem |
| 3 | + `--security-opt apparmor=unconfined` | idem |
| 4 | + as duas | idem |
| 5–8 | 1–4 + `-v /sys/fs/cgroup:/sys/fs/cgroup:rw` (achado grave: com root do Docker, dá a árvore de cgroup do host) | — |
| 9 (só diagnóstico) | `--cgroupns=host` + tmpfs + bind gravável de `/sys/fs/cgroup` + `seccomp` e `apparmor` `unconfined`: tudo menos `--privileged`; fere o C3 por construção | — |
| 10 (só diagnóstico) | `--cgroupns=private` + tmpfs + `--privileged`; fere o C2 por construção | — |

O workflow roda a escada duas vezes por imagem: com o sysctl de fábrica e depois do `scripts/ci-userns.sh` (`kernel.apparmor_restrict_unprivileged_userns=0`). Imagem: `ubuntu:26.04`, fixada pelo digest lido na hora (C0); pacotes `systemd dbus polkitd bubblewrap python3 sudo`. `python3` serve os sockets de fixture; `sudo` entra só para o C5 ter o que negar.

**Limite do C9:** as duas construções rodam no mesmo job, minutos uma depois da outra, contra o mesmo estado do arquivo do apt. Iguais ali provam só que o digest fixa a base e que a construção é determinística no curto prazo; não provam que a mesma imagem sai semanas depois, quando o apt do 26.04 publica versões novas. Para isso, o D07 precisa fixar as versões dos pacotes ou um snapshot do arquivo.

**Não tentado:** perfil seccomp próprio, mais estreito que `unconfined` (só `clone`/`unshare`/`mount` a mais que o padrão do Docker). Se o degrau 2 for o primeiro a passar, é a próxima medida.

## Resultados até aqui

| Id | Host | Resultado | Opção decisiva | Evidência |
|---|---|---|---|---|
| U1–U4 | H1 (26.04), H1b (24.04) | medido | `ci-userns` | seção "Runs do H1" |
| B0–B11 direto | H1, H1b | medido | `ci-userns` no 24.04 | seção "Runs do H1" |
| B0–B11 no container | H1, H1b | Podman: B0, B1, B3–B7 passaram; B2 não medível (polkit). Docker só no S9 de diagnóstico | Podman `--cgroupns=private` | seção "Runs do H1" |
| C0–C9 | H1, H1b | Podman: C1–C5, C7, C8 passaram; C6 não medível em container. Docker: C1 falhou em S1–S8 | Podman sem root | seção "Runs do H1" |
| W1–W3 | H2 | passou | `h2-saidas.txt` | U3.1–U3.5, B0–B7 e W3 passaram; AppArmor desligado no kernel do WSL; o polkit funciona (controle do B2) |
| W4 | H2 | passou | `h2-saidas.txt` | fora o `cmd.exe` saiu 0; de dentro saiu 1, sem rodar: o socket do interop fica em `/run`, que a sandbox esconde |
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

## Runs do H1

| Run | Sobre | O que mudou |
|---|---|---|
| 49618547067 | 1b9fbf0 | primeiro run: host, `bwrap` direto e Podman medidos; o C1 e a parada do Docker saíram de defeitos da medida |
| 49621805816 | 4a486d7 | C1 espera o systemd; o C1 registra código de saída e o fim do `logs` do container parado; F4 registra o `polkit.service` |
| 49625461993 | 8d8b624 | degraus S9 e S10 do Docker, só diagnóstico; uid do `polkitd` antes e depois do `systemd-sysusers` (C0.3) |

Os jobs ficam verdes pelo `continue-on-error`; o resultado está nas linhas `RESULTADO`. H1 é o runner `ubuntu-26.04` (o rótulo existe) e H1b o `ubuntu-24.04`. "Antes" e "depois" são relativos ao `scripts/ci-userns.sh`. O U1–U4 e o B0–B11 direto deram o mesmo resultado nos três runs; as tabelas abaixo trazem as medianas do B8 do run 1 (no run 2: 6,47 e 7,35 ms no 26.04, 3,16 ms no 24.04).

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

### Container: Podman sem root (P1, `--cgroupns=private`), runs 2 e 3

Os quatro passos do Podman (26.04 e 24.04, antes e depois do `ci-userns`) deram o mesmo resultado nos runs 2 e 3, e a escada parou no primeiro degrau: "primeiro degrau com C1 e B0: P1". Versões: Podman 5.7.0 no 26.04, 4.9.3 no 24.04. A imagem é `ubuntu:26.04`, nos dois runners.

| Id | Resultado | Leitura |
|---|---|---|
| C0 | info | digest fixado; para a mesma tag, o Podman registra um digest diferente do Docker (o D07 escolhe qual fixar) |
| C1 | passou | `running` em 2 a 3 s (no run 1, o "falhou" era o defeito da medida: o `--wait` não espera o socket do systemd existir) |
| C2 | passou | `Privileged=false`, `CapAdd=[]`, `SecurityOpt=[]`, sem montagens |
| C3 | passou | namespace de cgroup próprio (`0::/init.scope`, nenhum escopo do host), cgroup2 gravável, unit de usuário com `MemoryMax=64M` tem `memory.max=67108864` |
| C4 | passou | `/run` e `/tmp` são tmpfs |
| C5 | passou | `sudo -n true` nega o `dstest` |
| C6 | falhou: **não medível em container** | o `polkit.service` não sobe: `ExecStart=/usr/lib/polkit-1/polkitd … (code=exited, status=217/USER)`, cinco tentativas e `Start request repeated too quickly`. Daí o `Connection timed out` do `systemctl start`, até no da unit permitida. Leitura abaixo |
| C7 | passou | linger sobe o `user@<uid>`; unit de usuário ativa com `XDG_RUNTIME_DIR` e `DBUS_SESSION_BUS_ADDRESS` passados no `exec` |
| C8 | passou | `exec -t`: stdin é TTY e `/dev/tty` abre |
| C9 | — | só roda no passo do Docker; passou nos dois runners e nos dois runs (com o limite descrito acima) |
| B0, B1, B3–B7 | passou | a linha do `bwrap` roda como `dstest` dentro do container sem root, sem `seccomp` nem `apparmor` `unconfined`, e já antes do `ci-userns`, nos dois runners |
| B2 | `nao-medido`, não medível em container | o controle fora (`systemctl start d04-allowed`) falha pela mesma causa do C6. De dentro, o `busctl`, o `systemctl` e o `systemd-run --user` falharam (`Failed to connect to system scope bus`): a propriedade em si está de pé, falta só o controle |
| B2a | info | 3 sockets abstratos, os 3 com `dbus`/`systemd` |
| B8 | info | mediana de 6,2 a 9,0 ms |
| B10, B11 | info | iguais ao H3 e ao runner |

**Por que o polkit fica `activating` (C6).** `activating` é o `polkit.service` no meio do ciclo de reinício: o `polkitd` sai na hora com `217/USER`, e o systemd tenta de novo cinco vezes e desiste (`failed` no C6). O `217/USER` quer dizer que o systemd falhou ao preparar o processo do `User=` da unit, antes de executar o `polkitd`. O que os runs separam:

| Hipótese | Resultado | Fonte |
|---|---|---|
| Usuário `polkitd` ausente na imagem | **caiu**: uid 996 logo depois do `apt` e depois do `systemd-sysusers`, nas 8 combinações | C0.3, run 3 |
| Falta de `dbus` ou tempo esgotado | **caiu**: o barramento de sessão funciona (C7), outro serviço com troca de usuário (`user@<uid>`) sobe no mesmo container, e o `polkitd` sai na hora | C7, F5, `status` |
| Propriedade do Podman sem root | **caiu**: o Docker com root no S9 (`seccomp` e `apparmor` `unconfined`, árvore de cgroup do host) dá o mesmo `217/USER` | F4 e C6 do S9, run 3 |
| Propriedade de container com essa imagem | **fica**: falha nos dois runtimes, nos dois runners, antes e depois do `ci-userns`; no runner direto, o mesmo pacote deixa o `polkit.service` `active` | F4 |

O log não traz a linha que diz qual passo do `User=` falhou. Ela fica no journal (`journalctl -u polkit.service -o cat`, linha `Failed at step USER spawning …`), acima das 6 linhas do `systemctl status` que o script mostra. Sem essa linha, nenhum drop-in é uma mudança entendida, e o experimento não propõe um. Também não se sabe se o `--privileged` resolveria: o S10 não chegou às medidas completas.

O que fica medido do polkit:
- **Fora do container:** o controle do B2 no runner direto, como o usuário do runner, sem sudo e com `--no-ask-password`, subiu a `d04-allowed` pela regra do F4, nos dois runners (run 3: B2 `passou`, controles fora saíram 0). O lado negado (a `d04-denied` recusada) não foi medido no runner.
- **No container:** nenhum dos dois lados.

### Container: Docker, runs 2 e 3

Versões: Docker 29.4.2 no 26.04 e 28.0.4 no 24.04. Nos dois runners, antes e depois do `ci-userns`, em todos os degraus S1–S8, o container para em cerca de 2 s com código 255, `OOMKilled=false` e erro vazio. O C9 passa (com o limite descrito acima).

O fim do `docker logs` diz por quê:

| Degraus | Última mensagem do systemd (PID 1) | Leitura |
|---|---|---|
| S1–S4 (`--cgroupns=private`, com ou sem `seccomp`/`apparmor` `unconfined`) | `Failed to allocate manager object: Read-only file system`, depois `Exiting PID 1...` | o Docker monta `/sys/fs/cgroup` só leitura fora do `--privileged`; o systemd não cria o `init.scope` e sai. Seccomp e AppArmor não mudam nada |
| S5–S8 (os mesmos + `-v /sys/fs/cgroup:/sys/fs/cgroup:rw`) | `Failed to allocate manager object: No such file or directory`, depois `Exiting PID 1...` | o bind põe a árvore do host por cima do namespace de cgroup próprio. O systemd se procura nessa árvore pelo caminho do namespace (`/`), não acha o próprio cgroup e sai |

Nas hipóteses do coordenador:
- O `/sys/fs/cgroup` só leitura é a causa nos S1–S4.
- A falta de `--privileged` é a raiz: é ele que deixa o Docker montar o cgroup gravável.
- "cgroup v2 sem delegação" não se aplica: o Podman, no mesmo host e no mesmo kernel, delega o cgroup2 (o C3 passou).
- A imagem também não é a causa: é a mesma que sobe no Podman.

**Degraus de diagnóstico (run 3).** Nenhum deles é candidato:

| Degrau | 26.04 antes | 26.04 depois | 24.04 antes | 24.04 depois |
|---|---|---|---|---|
| S9: `--cgroupns=host`, árvore do host gravável, `seccomp` e `apparmor` `unconfined` | C1 `running`; B0 passou | idem | C1 `running`; B0 **falhou**: `setting up uid map: Permission denied` | C1 `running`; B0 passou |
| S10: `--privileged` | não rodou (o S9 passou antes) | idem | C1 `degraded`; B0 **falhou** (idem) | não rodou |

- O S9 sobe o systemd, mas o `/proc/1/cgroup` é `0::/system.slice/docker-<id>.scope/init.scope`: o container vive na árvore do runner e escreve nela. O C3 falha, como esperado.
- O B0 no Docker segue a política de namespace de usuário do host, como o `bwrap` direto no runner. No 24.04 antes do `ci-userns`, ele falha até com `--privileged`, porque o `dstest` do Docker com root é um uid real do host. No Podman sem root, o B0 passou em todas as combinações.
- No S9, o `bwrap` passou B1 e B3–B7, e o B2 não foi medível, como no Podman.

**C1 do Docker no run 3.** O "passou" vem das medidas completas no S9, que a escada escolheu como "primeiro degrau com C1 e B0: S9 (só diagnóstico…)" em três combinações (26.04 antes e depois, 24.04 depois). Na quarta (24.04 antes), nem o S9 nem o S10 passaram o B0. A escada caiu no S1, e ali o C1 falhou, com o container parado, como no run 2. Nenhum C1 do Docker passou sem a árvore de cgroup do host.

### O que o resultado sugere (decisão do operador)

**Runtime do container do e2e (N16, ADR 0012): Podman sem root.** É o único que sobe o systemd sem `--privileged` e com cgroup próprio, com uma opção só (`--cgroupns=private`), sem `seccomp` nem `apparmor` `unconfined`. Também é o único em que o `bwrap` do `dstest` não depende da política de namespace de usuário do host.

| Opção | O que custa | O que arrisca |
|---|---|---|
| **Podman sem root** (recomendado) | Podman instalado no runner. Nas imagens medidas ele já vem: 4.9.3 no 24.04 e 5.7.0 no 26.04, duas versões principais a manter. Quem reproduz o e2e fora da CI precisa de Podman; no WSL do operador, ainda não medido | O C6 não é medível no container (abaixo). O mesmo vale para o Docker |
| Docker com root | Para subir o systemd: árvore de cgroup do host (S9) ou `--privileged` (S10) | O S9 deixa o e2e escrever nos cgroups do runner e fere o C3. O `--privileged` dá todas as capacidades e os dispositivos a um container que é root do host, e fere o C2. O B0 ainda depende do `ci-userns` no 24.04 |

**D05-80 (opções do `bwrap`, do container e do host da CI):**
- **`bwrap`:** `--ro-bind / / --dev /dev --tmpfs /run --ro-bind /run/<banco> /run/<banco> --tmpfs /tmp --tmpfs <scratch>`. O `--dev /dev` é o único acréscimo e é obrigatório. Pelo B10 (igual em todas as medidas: H3, runner, Podman, Docker S9), recomendo também `--die-with-parent --unshare-pid`. Custam um processo init por sandbox, mas sem eles um processo em segundo plano sobrevive ao `check` ou trava quem lê a saída.
- **Container:** `podman run --cgroupns=private`. O modo systemd do Podman dá os tmpfs e o cgroup gravável.
- **Host da CI:** o `ci-userns` é pré-requisito só do `bwrap` direto no 24.04 (B0 `setting up uid map: Permission denied` sem ele). No 26.04, o perfil `unpriv_bwrap` libera o `bwrap` mesmo com a restrição ligada, e dentro do Podman nenhum dos dois runners precisou dele.
- Nenhum degrau do Podman precisou de `seccomp` ou `apparmor` `unconfined`.

**D05-81 (como saber que o `bwrap` está usável):** rodar `bwrap <as mesmas opções> true` antes do código do projeto. O run mostra três vezes o caso que só procurar o binário não pega: o `bwrap` instalado e o `setting up uid map: Permission denied` (runner 24.04, Docker S9 e S10 no 24.04, antes do `ci-userns`). Custo medido no run 3 (B8, mediana de 20): 3,2 a 7,7 ms no runner, 6,7 a 9,6 ms no Podman, 6,4 a 8,4 ms no Docker S9, 5,9 ms no H3, mais um processo por `check`.

**C6 e o ADR 0012.** O ADR 0012 pede, no container, só as regras de sudoers e polkit que o devstack instala. A parte do sudoers está medida (C5). A do polkit não é medível em container com esta imagem: o `polkitd` não sobe no Podman sem root nem no Docker com root sem `--privileged`. Isso entra no ADR como limite, com duas saídas para o operador:

| Saída | Custo | O que perde |
|---|---|---|
| Testar a regra de polkit no runner direto (job do host, como o `d04-host`), com os dois lados: a unit permitida sobe e a negada é recusada | um job a mais no e2e, sem container; o runner precisa do `polkitd` instalado (já medido: fica `active`); o lado negado ainda não foi medido | a regra não é testada no mesmo ambiente dos outros critérios do e2e |
| Achar a causa do `217/USER` no D07, lendo a linha `Failed at step USER spawning …` do journal, e testar um drop-in da `polkit.service` na imagem | um passo de investigação no D07; a imagem do e2e ganha um drop-in que o host real não tem | o drop-in pode mudar o comportamento do `polkitd` em relação ao do host |

Recomendo a primeira, porque já está meio medida: o lado permitido passou no runner no run 3.

### Correções da medida

**Para o run 2, já rodadas:**
- O `start` do `container-probe.sh` espera o systemd por até 90 s, de 2 em 2 s. Se o container parar, registra o código de saída, o `OOMKilled`, o erro do runtime e o fim do `logs`.
- Com o container parado, as medidas completas viram um `C0.2 nao-medido`. No run 1, o C5 do Docker passava por engano, com o `exec` falhando.
- O F4 do `fixtures-root.sh` reinicia o `polkit.service` e registra o estado; o C6 e o controle do B2 também.
- O C2 não imprime mais o erro de template do Podman (sem `CgroupnsMode`).

**Para o run 3, já rodadas:**
- Degraus S9 e S10 do Docker, só diagnóstico. A escada marca "(só diagnóstico)" se um deles for o primeiro a passar, e as medidas completas rodam com ele.
- A imagem grava o uid do `polkitd` depois do `apt` e roda o `systemd-sysusers` (que não falha a construção); o C0.3 registra o uid antes e depois.
- O fim do `docker logs` sai sem as cores e sem a linha OSC 3008 do systemd, que trazia ids de boot e de máquina.

**Run 4: não proposto.** O único ponto aberto é o C6, e a causa do `217/USER` não está entendida. Um run só de diagnóstico do journal não fecharia o C6, só o localizaria; isso cabe no D07, se o operador escolher a segunda saída acima. O experimento está pronto para a decisão do operador.

Os limites do workflow não mudaram. No run 2, cada passo do Docker levou cerca de 1 min e cada passo do Podman cerca de 3 min, contra 40 min de limite.

## Itens novos para o operador (o ADR 0003 não prevê)

1. **B10, processo em segundo plano.** Medido no H3, com a saída do `bwrap` num pipe, como um chamador que lê a saída:

   | Extras | `bwrap` voltou | pipe fechou | filho vivo depois |
   |---|---|---|---|
   | nenhum | sim | sim | **sim** |
   | `--die-with-parent` | sim | sim | **sim** |
   | `--unshare-pid` | sim | **não** | **sim** |
   | `--die-with-parent --unshare-pid` | sim | sim | não |

   Sem `--unshare-pid`, o código do projeto deixa um processo vivo depois do `check`. Só com `--unshare-pid`, o init do namespace segura o pipe da saída enquanto o filho vive, e o chamador que lê a saída trava (um primeiro teste com `$(...)` travou até o filho ser morto). Só a combinação das duas encerrou o filho e fechou o pipe. **Confirmado no H1 e no H1b:** as 7 medidas do run (runner e Podman, antes e depois) deram a mesma tabela. No H2, a mesma tabela.
2. **B11, TIOCSTI.** No H3 o kernel já nega (`dev.tty.legacy_tiocsti=0`), com ou sem `--new-session`. Num kernel com `legacy_tiocsti=1`, sem `--new-session`, o código da sandbox pode escrever no terminal de quem chamou. No H1 e no H1b, `legacy_tiocsti=0` também (runner e container). No H2 também: `legacy_tiocsti=0`, negado com e sem `--new-session`.
3. **B2a, sockets Unix abstratos.** Como a rede fica (B6), os sockets abstratos do host (`@...`) continuam alcançáveis de dentro; o `--tmpfs /run` não os esconde. O script conta quantos são e quantos têm `dbus` ou `systemd` no nome. H1: 8 no runner 26.04 (5 de `dbus`/`systemd`), 7 no 24.04 (5), 3 no Podman (3). H2: 14 (12).
4. **W3, `/mnt/c` só leitura**, e **W4, `.exe` de dentro**. No H3, o binfmt `WSLInterop` aparece de dentro e o `WSL_INTEROP` passa para dentro; só o `/run/WSL` some. Se o W4 mostrar que o `.exe` roda, a sandbox tem saída para o Windows e pode pedir `--unsetenv WSL_INTEROP` ou outra medida. Medido no H2: o W4 saiu 1, o `.exe` não roda de dentro.
5. **Ambiente do H3 diferente do ADR 0019.** A distro onde este executor rodou tem `WSL_INTEROP` definido, `/run/WSL`, binfmt `WSLInterop` ligado e `/mnt/c` montado. O ADR 0019 diz que a distro dos agentes fica sem interop e sem automount. Ou o executor não rodou na distro dos agentes, ou ela não está como o ADR diz. O executor não investigou além dessa leitura; o operador confere.

## O que "não cabe" até aqui

- **Docker com root sem `--privileged`: não cabe.** O systemd sai em todos os degraus S1–S8, nos dois runners. Só sobe com a árvore de cgroup do host (S9), que fere o C3, ou com `--privileged` (S10), que fere o C2.
- **C6, polkit no container: não cabe nesta imagem, em nenhum runtime.** O `polkitd` sai com `217/USER` no Podman sem root e no Docker com root (S9). Fica como limite no ADR 0012; as saídas estão em "O que o resultado sugere".
- **H1b sem `ci-userns`:** o B0 direto no 24.04 falha. Cabe, com o `ci-userns` como pré-requisito do `bwrap` direto no runner.
- **B3:** o `connect` na montagem só leitura passou no runner e no Podman. Cabe.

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

Medição completa (H1, H1b, H2 e H3). O operador decidiu N16, D05-80, D05-81 e a saída do C6 em 2026-12-22, pelas recomendações; os ADRs 0003 e 0012 têm o texto.
