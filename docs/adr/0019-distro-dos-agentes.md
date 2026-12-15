# 0019. Distro dos agentes `devstack-agent`

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governança protegida (AP-9), Infraestrutura de e2e, M0 D03; decisões do operador: n.º 25)

## Contexto

A governança (ADR 0017) supõe que o agente não alcança o ruleset, os tokens do operador nem a chave de assinatura (ADR 0018). Um usuário Linux separado na distro de trabalho não basta: com o interop do WSL ligado, qualquer usuário da distro chama `wsl.exe -u root` e tem a autoridade do Windows, e pelo automount lê o disco do Windows. Os agentes precisam de uma distro própria, onde essas portas estejam fechadas, e de um teste negativo que prove isso.

Este ADR registra o que está na `main`: `scripts/agent-distro/create.sh`, `setup.sh`, `verify.sh`, `verify-sondas.sh` e `vsock-probe.sh`, e `docs/agent-distro.md`.

## Decisão

**Criação** (`create.sh`, na distro de trabalho do operador, com interop):
- `wsl.exe --install Ubuntu-26.04 --name devstack-agent --no-launch`; o WSL confere o SHA-256 da imagem pelo manifesto oficial de distribuições;
- recusa distro que já existe e nunca apaga uma;
- copia `setup.sh`, `verify.sh`, `verify-sondas.sh` e `vsock-probe.sh` para `/usr/local/lib/devstack-agent/` como root, roda o `setup.sh` como root, faz `wsl.exe --terminate` para o `/etc/wsl.conf` valer e roda o `verify.sh` como o usuário dos agentes, saindo com o código dele;
- `--name` e `--user` (padrões `devstack-agent` e `agent`; `root` é recusado) e `--dry-run`, que valem também no `--refresh`.
- **Modo que atualiza a cópia de root numa distro existente** (decidido pelo operador em 2026-12-15, D05-91). Um modo novo do `create.sh` que, numa distro que já existe, só recopia como root o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh` para `/usr/local/lib/devstack-agent/`, a partir de um ref conferido, e roda o `verify.sh` pela invocação documentada, saindo com o código dele. Não roda o `setup.sh`, não recria nem apaga a distro. O `docs/agent-distro.md` descreve o passo. Uma distro criada antes da sonda do vsock não tem a sonda, e a prova real do D05-16 precisa dela; recriar a distro apagaria o clone e o token do agente. **Implementado:** `create.sh --refresh [--ref <ref>]`. O ref (padrão `refs/remotes/origin/main`) é lido pelo banco de objetos do git, como no instalador da assinatura ([ADR 0018](0018-assinatura-de-commit-no-wsl.md)), no clone do diretório atual e com `GIT_NO_REPLACE_OBJECTS=1`: os três arquivos por `git cat-file blob <commit>:scripts/agent-distro/<arquivo>`, nunca da árvore de trabalho. O `--ref` só aceita um nome completo (`refs/...`), lido por `git show-ref --verify`, que não tenta outros prefixos, ou um SHA completo com o tamanho do formato do repositório (`git rev-parse --show-object-format`: 40 dígitos no sha1, 64 no sha256); um nome curto como `origin/main` ou um SHA curto, ou de outro tamanho, sai 2, porque o git o resolve antes por uma tag (`refs/tags/origin/main`, ou uma com nome de dígitos hexadecimais), que o agente pode publicar e o `git fetch` do operador traz. O operador confere que o ref remoto existe (`git show-ref --verify refs/remotes/origin/main`, que para antes de o `git show` cair numa tag `refs/tags/refs/remotes/origin/main`), confere o ref (`git --no-replace-objects log -p refs/remotes/origin/main`) e roda o próprio `create.sh` do ref (`bash <(git --no-replace-objects show refs/remotes/origin/main:scripts/agent-distro/create.sh) --refresh`); o `--no-replace-objects` faz os dois ignorarem o `git replace`, como o `--refresh`. A cópia é a mesma da criação (`wsl.exe -d <distro> -u root --exec dd of=…`), e o `verify.sh` roda pela invocação documentada. Ref que não resolve, sem um dos três arquivos ou que não é nome nem SHA completo, `--ref` sem `--refresh`, fora de um clone ou sem `git` saem 2 sem chamar o `wsl.exe`; distro que não existe sai 2 só depois do `--list`, mandando usar a criação. Verificado em `scripts/agent-distro_refresh_test.sh` (Como é verificado).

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
| cópia de root | a pasta, o `verify.sh`, o `verify-sondas.sh` ou o `vsock-probe.sh` falta, é link, não é root:root sem escrita de grupo e outros ou não é arquivo regular (rodar de outro lugar dá AVISO); com a biblioteca reprovada, os sete itens dela também são FALHA |
| `wsl.exe`, `cmd.exe` | estão no `PATH` de quem chamou (o de antes do reexec, ou o de `--path`) ou em `/usr/sbin:/usr/bin:/sbin:/bin`, que são procurados sempre; `PATH` vazio conta como só os fixos (D05-18) |
| PATH do Windows | `[interop] appendWindowsPath` não é `false`/`0`, lido como o WSL lê (vale a primeira ocorrência) |
| unidades do Windows | `/mnt/c` existe, ou há montagem `drvfs`, 9P com `aname=drvfs`, `virtiofs` `drvfs`/`drvfsa` ou dispositivo com letra |
| canal de interop | `WSL_INTEROP` definido, ou socket `/run/WSL/<pid>_interop` além do `1_interop` do init |
| sonda MZ | um arquivo com cabeçalho `MZ` roda e sai 0, ou passa dos 30 s |
| 9P pelo vsock | alguma das portas 9P do Windows (50001, 50002, 50003, 50006) aceita conexão no CID 2 |
| WSLg e GPU | `/mnt/wslg`, socket X11 ou wayland, ou montagem em `/usr/lib/wsl/` |
| `/mnt/wsl` | algum diretório atravessável que não é vazio e legível |
| discos | `/dev/sd*`, `/dev/vd*` ou `/dev/nvme*` legível |
| sudo | `sudo -n true` funciona |

A rede só gera AVISO: as portas TCP em escuta no loopback e se o modo parece espelhado. O token não é item: o `~/.config/gh` é do agente, e uma medição feita de dentro do ambiente dele não prova nada.

**Onde o `verify.sh` procura o `wsl.exe` e o `cmd.exe`** (decidido pelo operador em 2026-12-15, D05-18): na união do `PATH` de quem chamou com `/usr/sbin:/usr/bin:/sbin:/bin`, com `PATH` vazio contando como só os fixos. Só aumenta o que é procurado, e o item passa a valer em qualquer invocação, não só na documentada. **Implementado:** o `check_windows_exes` procura no `PATH` de quem chamou e depois nos diretórios fixos sob a raiz (o mesmo `find_tool` do `sudo`). Verificado em `scripts/agent-distro_verify_test.sh`: o `wsl.exe` e o `cmd.exe` em cada um dos quatro diretórios fixos da raiz falsa dão FALHA, cada um, com um `--path` que não os tem, com `--path` vazio e, sem `--path`, com o `PATH` de quem chamou vazio.

**Sonda do vsock até o 9P do Windows** (decidido pelo operador em 2026-12-15, D05-16). Com o automount desligado, não estava provado que um processo da distro não alcança, pelo vsock da VM, o servidor 9P que o Windows usa para servir o `drvfs`.
- **Implementado:** o item "9P pelo vsock" da tabela acima. O item está no `verify-sondas.sh`, biblioteca ao lado do `verify.sh` com os sete itens do que a VM divide (WSLg e GPU, `/mnt/wsl`, discos, rede) e dos que rodam um programa (sudo, MZ, vsock). Ele roda o `vsock-probe.sh`, também ao lado, com `env -i` (sem o `BASH_ENV` e as funções exportadas de quem chamou). A sonda tenta conectar, como o usuário dos agentes, ao host da VM em cada porta 9P do Windows e dá FALHA se alguma conectar. O item só é `ok` com o código 0 **e** a linha exata `portas 50001 50002 50003 50006 sem conexão`: uma sonda vazia ou cortada antes do `main` também sai 0, sem tentar nada. O `create.sh` copia os três arquivos.
- **Ordem no `verify.sh`.** A biblioteca roda dentro do processo do `verify.sh` e poderia trocar qualquer item ou sair 0, então nada dela roda no nível de topo. O `main` faz, nesta ordem:
  1. lê os argumentos e as montagens;
  2. roda o `check_self`, que dá FALHA se a pasta, o `verify.sh`, o `verify-sondas.sh` ou o `vsock-probe.sh` falta, é link (até quebrado), não é root:root sem escrita de grupo e outros ou, para os arquivos, não é arquivo regular; fora da cópia de root ele dá AVISO;
  3. carrega a biblioteca (`load_probes`). Da cópia de root, só se ela é arquivo regular, não é link, e ela e a pasta são root:root sem escrita de grupo e outros. Senão, não a carrega, e os sete itens dela saem FALHA, além do `check_self`. Fora da cópia de root, onde o resultado já não vale, ela é carregada se existe, e sem ela os sete itens saem `não verificado`;
  4. roda os itens do próprio `verify.sh` e depois os sete da biblioteca.
- **Suposição: as pastas acima da cópia são de root.** O `verify.sh` confere a pasta da cópia e a biblioteca, mas não `/usr/local/lib`, `/usr/local` nem `/usr`. Supõe que elas são de root e que o agente não pode gravá-las. Se uma delas pudesse ser gravada, ele trocaria a pasta inteira entre a conferência e o `source`. Isso fica sem código.
- **Erro do `stat`.** Um `stat` que falha dentro do `root_only` reprova o arquivo sem disparar o trap ERR: o item é FALHA, sem o "nada foi verificado".
- **Números e fontes.** Vêm do código do WSL (`github.com/microsoft/WSL`), conferido no 726e0da (2026-12-15). O CID e as portas 50001 a 50003 são iguais desde o primeiro commit público (697572d, 2025-05-15); a 50006 entra no de25862 (2026-09-10):
  - CID 2 (`VMADDR_CID_HOST`): é como o init conecta ao host (`UtilConnectVsock`, `src/linux/init/util.cpp`);
  - portas de `src/shared/inc/lxinitshared.h`, servidas pelo Windows em `src/windows/service/exe/WslCoreVm.cpp`: 50001 (`LX_INIT_UTILITY_VM_PLAN9_PORT`, 9P hospedado das bibliotecas da GPU), 50002 (`LX_INIT_UTILITY_VM_PLAN9_DRVFS_PORT`, o drvfs, que o init monta por ela em `src/linux/init/drvfs.cpp`), 50003 (`LX_INIT_UTILITY_VM_PLAN9_DRVFS_ADMIN_PORT`, o drvfs de administrador) e 50006 (`LX_INIT_UTILITY_VM_PLAN9_PLUGIN_PORT`, 9P das pastas de plugin).
- **Depende da versão do WSL.** A constante `LX_INIT_UTILITY_VM_PLAN9_PLUGIN_PORT` e o servidor 9P de plugin nessa porta entram juntos no de25862 (2026-09-10, `lxinitshared.h`, `WslCoreVm.cpp` e `main.cpp`); antes dele, nenhum arquivo do WSL define a 50006, e as pastas de plugin iam pela 50001. O WSL anterior ao código aberto não tem fonte pública. Por isso a sonda tenta a lista inteira em toda versão. Que uma porta sem servidor responda recusada ou sem resposta é **suposição** sobre o hv_sock do host: o código do WSL não diz o que o host faz numa porta em que ninguém escuta. Se responder com outro erro, o item sai `não verificado`, nunca `ok`. Não há intervalo varrido, porque cada porta tem fonte.
- **Portas fora da lista:** 50000 (init), 50004 (pedidos de virtiofs) e 50005 (crash dump). Não são 9P: são canais em que o serviço do WSL espera o init, e uma conexão ali conversaria com o serviço.
- **Ferramenta:** `/usr/bin/python3 -I -S`, com `socket.AF_VSOCK`, sob `timeout -k 5 90` (um limite para as quatro portas). O bash não abre vsock e o `socat` não vem na imagem. Nada é instalado nem baixado na hora. Que a imagem do Ubuntu 26.04 traz o `python3` não foi provado; sem ele, o item sai `não verificado`.
- **Resultado:** porta recusada, reiniciada ou sem resposta em 10 s (`ECONNREFUSED`, `ECONNRESET`, `ETIMEDOUT`) não conectou. O `ETIMEDOUT` só diz que a conexão não abriu em 10 s (`SO_VM_SOCKETS_CONNECT_TIMEOUT`), não que a porta está fechada; tratá-lo como "não conectou" é suposição sobre o hv_sock, a mesma do item anterior. Sem `python3`, sem `AF_VSOCK`, outro erro (`ENODEV`, sem transporte, por exemplo), porta faltando, repetida ou desconhecida na saída, o limite de 90 s, a sonda ausente ou uma saída que não é a linha de sucesso dão `não verificado`, nunca `ok`. Com `--root` a sonda não roda e o item é AVISO.
- **O `ok` vale para o momento.** Pelo `WslCoreVm.cpp`, com o `EnableHostFileSystemAccess` ligado (o padrão, `WslCoreConfig.h`), a VM sobe o servidor do drvfs ao iniciar, na elevação de quem a iniciou (`InitializeDrvFsLockHeld` → `AddDrvFsShare`: 50002 sem elevação, 50003 elevado), e sobe o da outra elevação quando uma distro o pede (`InitializeDrvFs`, chamado por `LxssUserSessionImpl::s_InitializeDrvFs`); o `VerifyPlan9Servers` tira o servidor que parou de servir. A 50001 depende da GPU e a 50006 de um plugin ter pastas. Então o `ok` só cobre os servidores que existiam na hora; o 50003, por exemplo, pode não existir se nenhuma sessão elevada o pediu desde que a VM subiu.
- **Prova real e ruleset.** A prova real cabe ao operador, rodando o `verify.sh` na distro, pela invocação acima, depois de atualizar a cópia de root pelo modo do D05-91. O ruleset ([ADR 0017](0017-governanca-protegida.md), D05-01) só liga depois de o item sair `ok` ali. Se conectar de verdade, o desenho da distro muda, por exemplo para rodar os agentes noutra VM, num ADR novo que substitui este.

**User namespace sem privilégio no host da CI** (decidido pelo operador em 2026-12-15, D05-82). As suítes do ambiente e do vsock (`scripts/agent-distro_verify_env_test.sh` e `scripts/agent-distro_vsock_test.sh`) precisam de user namespace sem privilégio (`unshare -r`, `unshare -rmn`, `--map-user`, `--map-group`) e de `binfmt_misc` por namespace (kernel 6.7 ou mais novo). Num host sem isso, elas falham dizendo o que falta, e a falha fica: marcar os casos como "não verificado" deixaria a prova da sonda MZ e da cópia de root sem rodar.
- O runner do GitHub traz `kernel.apparmor_restrict_unprivileged_userns=1`. O job `gate` da CI libera o user namespace antes do gate, com `scripts/ci-userns.sh` ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)).
- Num host do operador com a mesma restrição, a suíte continua falhando até ele liberar o user namespace; o gate não faz isso por ele.

**Limites aceitos** (decidido pelo operador em 2026-12-15, D05-17). O cartão da distro do D03 não provou os itens abaixo, e eles ficam como limite aceito, sem trabalho antes do ruleset, por exporem menos que os caminhos fechados pelo `verify.sh`:
- **leitura direta de arquivo do operador:** a cobertura do aceite é indireta (Como é verificado). Um caminho até os arquivos do operador que não seja um dos fechados ali não é detectado;
- **rede local:** serviços em `127.0.0.1` e sockets unix abstratos da distro de trabalho continuam alcançáveis, e o `verify.sh` só os lista em AVISO;
- **NAT:** não foi provado o que a distro alcança do host Windows pela rede no modo NAT;
- **OSC 52:** um processo com terminal pode mandar ao Windows Terminal a sequência que escreve no clipboard do Windows; não foi medido;
- **primeira abertura do Ubuntu:** não foi provado como o assistente da primeira abertura da imagem se comporta numa distro criada com `--no-launch` e preparada pelo `setup.sh`.

O vsock até o 9P não é limite aceito: tem a sonda do D05-16.

## Como é verificado

- `scripts/agent-distro_test.sh`: `create.sh` e `setup.sh` com `wsl.exe`, `apt-get` e `useradd` falsos (ordem, flags, recusas, `wsl.conf`, idempotência, código do verify).
- `scripts/agent-distro_refresh_test.sh`: o `--refresh` (D05-91), com o mesmo `wsl.exe` falso, num clone falso em que o commit de `refs/remotes/origin/main` difere do `create.sh` testado, o HEAD está numa branch com outro commit, a árvore de trabalho está adulterada, uma tag `refs/tags/origin/main` e uma `refs/tags/refs/remotes/origin/outra` apontam para a branch e um `git replace` troca o `verify.sh` do ref por um hostil. Prova que ele recopia como root os três arquivos de `refs/remotes/origin/main`, antes do `verify.sh` pela invocação documentada, também pelo `bash <(git show …)`; que um `--ref` com nome completo ou SHA completo é o copiado; que distro ausente sai 2 só com o `--list`; que ref inexistente (também o `refs/remotes/origin/outra`, que só a tag resolveria), ref sem o `vsock-probe.sh`, nome curto (`origin/main`), SHA curto, 64 dígitos hexadecimais num repositório sha1 (com uma tag desse nome), valor que parece opção, `--ref` sem `--refresh`, fora de um clone (com `GIT_CEILING_DIRECTORIES`) e sem `git` no `PATH` saem 2 sem chamar o `wsl.exe`; que não há `setup.sh`, `--install`, `--terminate` nem `--unregister`; que o código 0, 1 e 2 do verify é repassado; e que o `--dry-run` não chama o `wsl.exe`.
- `scripts/agent-distro_verify_test.sh`: cada item do verify sobre uma raiz falsa (`--root`), inclusive o `wsl.exe` e o `cmd.exe` nos diretórios fixos (D05-18), e que ele não chama nenhum `gh`.
- `scripts/agent-distro_verify_env_test.sh`: ambiente hostil (`BASH_ENV`, funções exportadas, `PATH` falso, marcador forjado, reexec que falha), cópia de root (o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh` com modo ou dono errado, ausentes ou como link quebrado), biblioteca hostil (0646 com `check_self` e `check_vsock_probe` que dão `ok`, 0646 que imprime "resultado: tudo ok" e sai 0, link para o arquivo hostil, pasta com escrita do grupo, pasta no lugar do arquivo: todas saem FALHA com código 1, sem carregar a biblioteca), `stat` que falha (um falso montado sobre o `/usr/bin/stat` num namespace de montagem) e sonda MZ, em namespace de usuário. Na CI, o `scripts/ci-userns.sh` libera e prova o user namespace antes do gate; o `scripts/ci-userns_test.sh` confere o script, com `sudo`, `sysctl` e `unshare` falsos, e o `scripts/ci-userns-step_test.sh`, que o passo está no job `gate`, antes do `gate.sh --ci` e sem nada que o desligue (D05-82).
- `scripts/agent-distro_vsock_test.sh`: a sonda do vsock com um conector falso, que é o `python3` de verdade com o módulo `socket` trocado e nunca abre socket. O verify roda selado num namespace de usuário, com o `/usr/bin/python3` e o `/usr/bin/timeout` do host tapados, porque o vsock não tem namespace. Prova que conectou dá FALHA; que recusada, reiniciada ou sem resposta dá `ok`; que sem `AF_VSOCK`, com erro de transporte, limite, `python3` com erro ou ausente, sem a sonda ou sem o `verify-sondas.sh` dá `não verificado`; que sonda vazia, cortada antes do `main` ou com outra linha dá `não verificado`; que porta faltando, repetida ou desconhecida na saída do `python3` dá `não verificado`; que o `BASH_ENV` de quem chamou, com o marcador forjado, não chega à sonda; e que ela tenta o CID 2 nas quatro portas, com `setsockopt(40, 6, {10, 0})` em cada uma e um só `timeout -k 5 90 /usr/bin/python3 -I -S -c`. O limite de 90 s é provado pelo argumento passado ao `timeout` (o falso anota o argv) e pelo código 124 simulado, sem variável de teste no script.
- Nenhuma suíte chama o WSL nem o GitHub, nem roda a sonda real. O gate roda as cinco (ADR 0014). O aceite real (de dentro da distro, `wsl.exe` e `/mnt/c` não existem) é o `verify.sh` saindo 0 na distro criada, conferido pelo operador.
- O item do aceite do D03 "nenhum arquivo do operador é legível" é coberto **de forma indireta**. Nenhum item tenta ler um arquivo do operador. O `verify.sh` prova que os caminhos conhecidos até esses arquivos estão fechados: sem unidade do Windows montada nem `/mnt/c`; sem canal de interop (nada roda no Windows); discos das outras distros ilegíveis; `/mnt/wsl` sem diretório atravessável; e sem sudo (root montaria o `C:` e os discos). O vsock até o 9P é coberto pela sonda (D05-16), cuja prova real é a do operador na distro. O que fica fora desses caminhos está em "Limites aceitos", na Decisão (D05-17).

## Consequências

- O agente trabalha sem alcançar o Windows, o disco de outra distro nem root. Tudo o que precisa de sudo sai desta distro.
- A rede é a mesma de todas as distros do WSL 2: serviços em `127.0.0.1` e sockets unix abstratos da distro de trabalho são alcançáveis, e no modo espelhado o `localhost` do Windows também. O `verify.sh` só informa.
- `/mnt/wsl` é compartilhado: o agente pode escrever ali arquivos que a distro de trabalho enxerga. Nada vindo de lá é executado.
- Não é fronteira de segurança do Windows: mesma VM e mesmo kernel para todas as distros.
- Um `wsl.exe --mount`, um segredo copiado para dentro ou um `wsl.conf` editado à mão desfazem o isolamento; depois de qualquer um, roda-se o `verify.sh` de novo.
- Os limites aceitos (D05-17) ficam como exposição conhecida e não medida; um deles que se mostre grave pede um ADR novo que substitui este.
- Com o modo do D05-91, atualizar a cópia de root não apaga o clone nem o token do agente. Ele não reaplica o `setup.sh`: um `wsl.conf` mudado à mão continua mudado até o `verify.sh` acusar.
- O ruleset espera o operador rodar o `verify.sh`, com a sonda do vsock, na distro (D05-16). Se ela conectar, os agentes leriam arquivos do operador, e esta distro deixa de servir como está.

## Alternativas descartadas

- **Usuário separado na distro de trabalho:** com interop, `wsl.exe -u root` dá a autoridade do Windows.
- **Sudo com senha para o agente:** root na distro desfaz o isolamento.
- **Medir o token de dentro da distro:** o agente controla a configuração do `gh` e a resposta.
- **Aceitar o vsock até o 9P como limite, sem prova** (D05-16): a revisão apontou o caminho como possível falha de desenho; se a falha existir, os agentes leem arquivos do operador.
- **Marcar os casos de `unshare -r` como "não verificado" (código 2) num host sem user namespace livre** (D05-82): a CI ficaria verde sem nunca rodar a prova da sonda MZ e da cópia de root.
- **Provar os itens não provados antes do ruleset** (D05-17): leitura direta, rede local, NAT, OSC 52 e primeira abertura expõem menos que os caminhos já fechados, e cada um pediria medição própria.
- **Recriar a distro para atualizar a cópia de root** (D05-91): apaga o clone e o token do agente.
- **Copiar a cópia de root à mão** (D05-91): o `check_self` só acusa dono e modo errados, não um conteúdo de outra versão.

## Em aberto

Nenhum item. Os dois que havia (D05-17 e 91) foram decididos pelo operador em 2026-12-15 e estão na Decisão; o D05-91 está implementado. O aceite deste ADR é do operador.
