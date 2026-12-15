# 0019. Distro dos agentes `devstack-agent`

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), Infraestrutura de e2e, M0 D03; decisões do operador: n.º 25)

## Contexto

A governança (ADR 0017) supõe que o agente não alcança o ruleset, os tokens do operador nem a chave de assinatura (ADR 0018). Um usuário Linux separado na distro de trabalho não basta: com o interop do WSL ligado, qualquer usuário da distro chama `wsl.exe -u root` e tem a autoridade do Windows, e pelo automount lê o disco do Windows. Os agentes precisam de uma distro própria, onde essas portas estejam fechadas, e de um teste negativo que prove isso.

Este ADR registra o que está na `main`: `scripts/agent-distro/create.sh`, `setup.sh` e `verify.sh`, e `docs/agent-distro.md`.

## Decisão

**Criação** (`create.sh`, na distro de trabalho do operador, com interop):
- `wsl.exe --install Ubuntu-26.04 --name devstack-agent --no-launch`; o WSL confere o SHA-256 da imagem pelo manifesto oficial de distribuições;
- recusa distro que já existe e nunca apaga uma;
- copia `setup.sh` e `verify.sh` para `/usr/local/lib/devstack-agent/` como root, roda o `setup.sh` como root, faz `wsl.exe --terminate` para o `/etc/wsl.conf` valer e roda o `verify.sh` como o usuário dos agentes, saindo com o código dele;
- `--name` e `--user` (padrões `devstack-agent` e `agent`; `root` é recusado) e `--dry-run`.

**Preparação** (`setup.sh`, root, idempotente):
- `/etc/wsl.conf` reescrito inteiro, por troca atômica, por um escritor só (AP-14): `[boot] systemd=true`; `[interop] enabled=false`, `appendWindowsPath=false`; `[automount] enabled=false`, `mountFsTab=false`; `[general] guiApplications=false` (sem WSLg); `[gpu] enabled=false` (sem o 9P do DriverStore); `[user] default=agent`;
- usuário próprio com home e senha bloqueada (`usermod --lock`), **sem sudo**, nem com senha: root na distro monta o `C:` por `drvfs` e lê o disco de outra distro. E2e que precisa de sudo roda em distro descartável ou na VM do e2e;
- pacotes `git`, `gh`, `curl`, `jq`, `ca-certificates`; pasta `~/code` 0755 do usuário.

**Clone e token próprios** (à mão, como `agent`): `gh auth login` colando o token só no prompt, `gh auth setup-git` e `git clone https://github.com/henryavila/dev-stack ~/code/dev-stack`. O token é fino, só deste repositório, com Contents e Pull requests em leitura e escrita e Metadata em leitura. Não tem Administration, Actions, Secrets, Workflows nem escrita em Checks ou Commit statuses. O operador confere as permissões na página do token no GitHub, fora da distro, ao criar, a cada renovação e depois de qualquer mudança. O token `gh` do operador, o do orquestrador da VM e a chave de assinatura ficam na distro de trabalho e no Windows.

**Teste negativo** (`verify.sh`), sempre a cópia de root, invocada da distro do operador sem shell de login:
`wsl.exe -d devstack-agent -u agent --exec /usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin /bin/bash --noprofile --norc /usr/local/lib/devstack-agent/verify.sh`.
O ambiente do usuário é do agente (`.bashrc`, `.profile`, `BASH_ENV`, funções exportadas); só essa invocação o exclui. Como segunda defesa, o script se reexecuta com ambiente limpo e chama `stat`, `timeout`, `mktemp` e `chmod` por caminho absoluto.

Cada item sai `ok`, `FALHA`, `não verificado` ou `AVISO`; o código é 0 (tudo ok), 1 (alguma FALHA) ou 2 (algo não verificado, ou erro de uso). O que ele prova:

| Item | FALHA quando |
|---|---|
| cópia de root | a pasta ou o script não são root:root sem escrita de grupo e outros (rodar de outro lugar dá AVISO) |
| `wsl.exe`, `cmd.exe` | estão no `PATH` de quem chamou (o de antes do reexec, ou o de `--path`); os diretórios fixos não são procurados por conta própria. Na invocação acima esse `PATH` é o fixo do `env -i` |
| PATH do Windows | `[interop] appendWindowsPath` não é `false`/`0`, lido como o WSL lê (vale a primeira ocorrência) |
| unidades do Windows | `/mnt/c` existe, ou há montagem `drvfs`, 9P com `aname=drvfs`, `virtiofs` `drvfs`/`drvfsa` ou dispositivo com letra |
| canal de interop | `WSL_INTEROP` definido, ou socket `/run/WSL/<pid>_interop` além do `1_interop` do init |
| sonda MZ | um arquivo com cabeçalho `MZ` roda e sai 0, ou passa dos 30 s |
| WSLg e GPU | `/mnt/wslg`, socket X11 ou wayland, ou montagem em `/usr/lib/wsl/` |
| `/mnt/wsl` | algum diretório atravessável que não é vazio e legível |
| discos | `/dev/sd*`, `/dev/vd*` ou `/dev/nvme*` legível |
| sudo | `sudo -n true` funciona |

A rede só gera AVISO: as portas TCP em escuta no loopback e se o modo parece espelhado. O token não é item: o `~/.config/gh` é do agente, e uma medição feita de dentro do ambiente dele não prova nada.

**Sonda do vsock até o 9P do Windows** (decidido pelo operador em 2026-12-15, D05-16). Com o automount desligado, não foi provado que um processo da distro não alcança, pelo vsock da VM, o servidor 9P que o Windows usa para servir o `drvfs`.
- Antes de ligar o ruleset ([ADR 0017](0017-governanca-protegida.md), D05-01), o `verify.sh` ganha um item que tenta alcançar esse servidor pelo vsock e dá FALHA se conectar.
- Se conectar de verdade, o desenho da distro muda, por exemplo para rodar os agentes noutra VM, num ADR novo que substitui este.
- **Ainda não implementado:** o `verify.sh` atual não tem a sonda, e o item não está na tabela acima até o cartão "sonda vsock (antes do ruleset)".

**User namespace sem privilégio no host da CI** (decidido pelo operador em 2026-12-15, D05-82). A suíte do ambiente (`scripts/agent-distro_verify_env_test.sh`) precisa de user namespace sem privilégio (`unshare -r`, `unshare -rmn`, `--map-user`, `--map-group`) e de `binfmt_misc` por namespace (kernel 6.7 ou mais novo). Num host sem isso, ela falha dizendo o que falta, e a falha fica: marcar os casos como "não verificado" deixaria a prova da sonda MZ e da cópia de root sem rodar.
- O runner do GitHub traz `kernel.apparmor_restrict_unprivileged_userns=1`. O job `gate` da CI libera o user namespace antes do gate, com `scripts/ci-userns.sh` ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)).
- Num host do operador com a mesma restrição, a suíte continua falhando até ele liberar o user namespace; o gate não faz isso por ele.

## Como é verificado

- `scripts/agent-distro_test.sh`: `create.sh` e `setup.sh` com `wsl.exe`, `apt-get` e `useradd` falsos (ordem, flags, recusas, `wsl.conf`, idempotência, código do verify).
- `scripts/agent-distro_verify_test.sh`: cada item do verify sobre uma raiz falsa (`--root`), e que ele não chama nenhum `gh`.
- `scripts/agent-distro_verify_env_test.sh`: ambiente hostil (`BASH_ENV`, funções exportadas, `PATH` falso, marcador forjado, reexec que falha), cópia de root e sonda MZ, em namespace de usuário. Na CI, o `scripts/ci-userns.sh` libera e prova o user namespace antes do gate; o `scripts/ci-userns_test.sh` confere o script, com `sudo`, `sysctl` e `unshare` falsos, e o `scripts/ci-userns-step_test.sh`, que o passo está no job `gate`, antes do `gate.sh --ci` e sem nada que o desligue (D05-82).
- Nenhuma suíte chama o WSL nem o GitHub. O gate roda as três (ADR 0014). O aceite real (de dentro da distro, `wsl.exe` e `/mnt/c` não existem) é o `verify.sh` saindo 0 na distro criada, conferido pelo operador.
- O item do aceite do D03 "nenhum arquivo do operador é legível" é coberto **de forma indireta**. Nenhum item tenta ler um arquivo do operador. O `verify.sh` prova que os caminhos conhecidos até esses arquivos estão fechados: sem unidade do Windows montada nem `/mnt/c`; sem canal de interop (nada roda no Windows); discos das outras distros ilegíveis; `/mnt/wsl` sem diretório atravessável; e sem sudo (root montaria o `C:` e os discos). O vsock até o 9P ainda não é provado; a sonda decidida (D05-16) é que o cobre. O que fica fora desses caminhos está em "Não provado", no Em aberto.

## Consequências

- O agente trabalha sem alcançar o Windows, o disco de outra distro nem root. Tudo o que precisa de sudo sai desta distro.
- A rede é a mesma de todas as distros do WSL 2: serviços em `127.0.0.1` e sockets unix abstratos da distro de trabalho são alcançáveis, e no modo espelhado o `localhost` do Windows também. O `verify.sh` só informa.
- `/mnt/wsl` é compartilhado: o agente pode escrever ali arquivos que a distro de trabalho enxerga. Nada vindo de lá é executado.
- Não é fronteira de segurança do Windows: mesma VM e mesmo kernel para todas as distros.
- Um `wsl.exe --mount`, um segredo copiado para dentro ou um `wsl.conf` editado à mão desfazem o isolamento; depois de qualquer um, roda-se o `verify.sh` de novo.
- O ruleset espera a sonda do vsock (D05-16). Se ela conectar, os agentes leriam arquivos do operador, e esta distro deixa de servir como está.

## Alternativas descartadas

- **Usuário separado na distro de trabalho:** com interop, `wsl.exe -u root` dá a autoridade do Windows.
- **Sudo com senha para o agente:** root na distro desfaz o isolamento.
- **Medir o token de dentro da distro:** o agente controla a configuração do `gh` e a resposta.
- **Aceitar o vsock até o 9P como limite, sem prova** (D05-16): a revisão apontou o caminho como possível falha de desenho; se a falha existir, os agentes leem arquivos do operador.
- **Marcar os casos de `unshare -r` como "não verificado" (código 2) num host sem user namespace livre** (D05-82): a CI ficaria verde sem nunca rodar a prova da sonda MZ e da cópia de root.

## Em aberto

1. **Não provado pelo cartão da distro do D03.** O operador decide se algum item pede trabalho antes do ruleset:
   - **leitura direta de arquivo do operador:** a cobertura do aceite é indireta (Como é verificado). Um caminho até os arquivos do operador que não seja um dos fechados ali não é detectado;
   - **rede:** serviços em `127.0.0.1` e sockets unix abstratos da distro de trabalho continuam alcançáveis, e o `verify.sh` só os lista em AVISO;
   - **NAT:** não foi provado o que a distro alcança do host Windows pela rede no modo NAT;
   - **OSC 52:** um processo com terminal pode mandar ao Windows Terminal a sequência que escreve no clipboard do Windows; não foi medido;
   - **OOBE do Ubuntu:** não foi provado como o assistente da primeira abertura da imagem se comporta numa distro criada com `--no-launch` e preparada pelo `setup.sh`.
   - **Recomendação:** registrar estes itens como limite aceito, por exporem menos (leitura direta, rede local, NAT, escrita no clipboard, configuração da primeira abertura). O vsock até o 9P saiu desta lista: foi decidido (D05-16, na Decisão).
2. **Onde o `verify.sh` procura o `wsl.exe` e o `cmd.exe`.** Hoje só no `PATH` de quem chamou. Com `PATH` vazio nada é procurado e o item sai `ok`; chamado com um `PATH` sem os diretórios fixos, um `wsl.exe` em `/usr/bin` passaria. A invocação documentada passa o `PATH` fixo, então o caso só aparece fora dela. (a) manter; (b) procurar sempre na união do `PATH` de quem chamou com `/usr/sbin:/usr/bin:/sbin:/bin`, com `PATH` vazio contando como só os fixos. **Recomendação:** (b): custa poucas linhas e um caso de teste, e o item passa a valer em qualquer invocação. Não há risco novo, porque só aumenta o que é procurado.
