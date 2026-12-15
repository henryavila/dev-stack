# Distro dos agentes (`devstack-agent`)

## Para que serve

Todo agente que trabalha neste repositório roda numa distro WSL própria, a `devstack-agent`, com usuário, clone e token próprios (decisão 25 do escopo, governança AP-9). Um usuário Linux separado não bastaria: com o interop do WSL ligado, qualquer usuário chama `wsl.exe -u root` e tem a autoridade do Windows. Por isso a distro dos agentes desliga o interop, o automount, o WSLg e a GPU do Windows, e o token dela não tem permissão de administração no repositório (o operador confere o token por fora, veja "Token do agente"). Assim os agentes não alcançam o ruleset, os tokens do operador nem a chave de assinatura pelo Windows nem pelo disco.

## Passo a passo do operador

1. Na sua distro de trabalho, com o interop ligado, rode:

   ```bash
   bash scripts/agent-distro/create.sh            # --dry-run mostra os comandos antes
   ```

   O script:
   - instala o Ubuntu 26.04 com `wsl.exe --install Ubuntu-26.04 --name devstack-agent --no-launch`. O WSL confere o SHA-256 da imagem pelo manifesto oficial;
   - copia o `setup.sh`, o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh` para `/usr/local/lib/devstack-agent/`, como root;
   - roda o `setup.sh` como root;
   - termina a distro, para o `/etc/wsl.conf` valer;
   - roda o `verify.sh` como o usuário `agent`, do jeito do passo 3.

   Ele recusa uma distro que já existe e nunca a apaga (para atualizar a cópia de root de uma distro que já existe, veja "Atualizar a cópia de root"). O `verify.sh` não precisa do login do `gh`: ele já deve sair 0 nessa primeira vez.

2. Entre na distro (`wsl.exe -d devstack-agent`) e, como `agent`:

   ```bash
   gh auth login --hostname github.com --git-protocol https
   gh auth setup-git
   git clone https://github.com/henryavila/dev-stack ~/code/dev-stack
   ```

   No `gh auth login`, escolha colar um token. Use o token descrito em "Token do agente" e confira as permissões dele como lá se diz. Cole-o só no prompt do `gh`, nunca num argumento nem num arquivo.

3. Saia da distro dos agentes. Da **sua** distro de trabalho, confira o teste negativo, que precisa sair 0:

   ```bash
   wsl.exe -d devstack-agent -u agent --exec /usr/bin/env -i \
     PATH=/usr/sbin:/usr/bin:/sbin:/bin /bin/bash --noprofile --norc \
     /usr/local/lib/devstack-agent/verify.sh
   ```

   Rode sempre assim, nesta e em todas as vezes seguintes. Rode a cópia de root, não a do clone, que o agente pode reescrever.

   **Por que não pelo shell da distro.** O ambiente do usuário `agent` é do agente: ele escreve o `.bashrc` e o `.profile`. Um shell de login ali pode definir um `BASH_ENV` que roda antes da primeira linha do `verify.sh`, uma função `bash` que nem chama o script, funções exportadas com o nome do `timeout` ou do `stat`, ou um `PATH` com ferramentas falsas. Com isso, o `verify.sh` sairia 0 com o `/mnt/c` e o `wsl.exe` presentes. O `--exec` não abre shell, e o `env -i` com o `bash --noprofile --norc` não deixa nada do agente entrar.

   Dentro do script há uma segunda defesa. Ele se reexecuta com o ambiente limpo e roda o `stat`, o `timeout`, o `mktemp` e o `chmod` por caminho absoluto. O `sudo` só é procurado em `/usr/sbin:/usr/bin:/sbin:/bin`. Essa defesa não cobre o `BASH_ENV` nem uma função exportada com nome de builtin (`exec`, `[`), que agem antes do reexec. O marcador do reexec também pode ser forjado. Só a invocação acima fecha esses casos.

## Atualizar a cópia de root numa distro que já existe

Quando o `verify.sh`, o `verify-sondas.sh` ou o `vsock-probe.sh` mudam na `main` (uma distro criada antes da sonda do vsock não tem a sonda, por exemplo), atualize a cópia de root sem recriar a distro: recriar apagaria o clone e o token do agente (ADR 0019, D05-91). Na sua distro de trabalho, com o interop ligado, no clone da devstack:

```bash
git fetch origin
git show-ref --verify refs/remotes/origin/main      # pare aqui se ele falhar
git --no-replace-objects log -p refs/remotes/origin/main -- scripts/agent-distro/      # confira o que vai ser copiado
bash <(git --no-replace-objects show refs/remotes/origin/main:scripts/agent-distro/create.sh) --refresh
```

O `git show-ref --verify` para se o ref remoto não existe: sem ele, o `git log` e o `git show` achariam o nome por uma tag `refs/tags/refs/remotes/origin/main`, que o agente pode publicar. O `--no-replace-objects` faz o `git log` e o `git show` ignorarem os objetos de troca do `git replace`, como o próprio `--refresh` ignora: sem ele, os dois mostrariam o objeto trocado.

O `--refresh`:
- lê o `verify.sh`, o `verify-sondas.sh` e o `vsock-probe.sh` do commit de `--ref` (padrão `refs/remotes/origin/main`) pelo banco de objetos do git, nunca da árvore de trabalho, sem os objetos de troca do `git replace`, e imprime o ref e o commit; o `git --no-replace-objects show` acima faz o mesmo com o próprio `create.sh`. Assim, estar na branch de um PR não muda o que é copiado. Um ref que não existe ou sem um dos três arquivos sai 2 sem chamar o `wsl.exe`;
- só aceita no `--ref` um nome completo (`refs/...`, lido sem outros prefixos) ou um SHA completo, com o tamanho do formato do repositório (40 dígitos no sha1, 64 no sha256). Um nome curto como `origin/main` ou um SHA curto sai 2: o git os resolveria antes por uma tag (`refs/tags/origin/main`, ou uma com nome de dígitos hexadecimais), que o agente pode publicar e que o `git fetch` traz. Pelo mesmo motivo, os comandos acima usam `refs/remotes/origin/main`;
- sai 2, sem mexer em nada, se a distro não existe (para criá-la, rode o `create.sh` sem `--refresh`);
- copia os três arquivos como root para `/usr/local/lib/devstack-agent/`, pelo mesmo `wsl.exe -u root --exec dd` da criação;
- roda o `verify.sh` pela invocação do passo 3 e sai com o código dele.

Ele não roda o `setup.sh`, não termina, não recria e não apaga a distro: um `/etc/wsl.conf` mudado à mão continua mudado até o `verify.sh` acusar. `--name`, `--user` e `--dry-run` valem como na criação.

**Antes de ligar o ruleset** (D05-16), rode o `--refresh` acima na distro e confira que ele sai 0 e que a saída tem `ok: 9P do Windows fora do alcance pelo vsock`.

## O que o `verify.sh` confere

Cada item sai `ok`, `FALHA`, `não verificado` ou `AVISO`. O código é 1 se algum item falhou e 2 se algum não pôde ser verificado (arquivo ou diretório ilegível, sonda que não roda). `AVISO` só informa e não muda o código.

| Item | FALHA quando |
|---|---|
| cópia de root | o próprio `verify.sh` roda de `/usr/local/lib/devstack-agent` e ele, a pasta, o `verify-sondas.sh` ou o `vsock-probe.sh` ao lado falta, é link (até quebrado), não é root:root sem escrita de grupo e outros ou não é arquivo regular. Rodar de outro lugar dá `AVISO`. Da cópia de root, o `verify.sh` só carrega o `verify-sondas.sh` (onde ficam os itens de WSLg e GPU, `/mnt/wsl`, discos, sudo, MZ, vsock e rede) se ele passa nessa conferência; senão, esses sete itens saem `FALHA`. |
| `wsl.exe`, `cmd.exe` | estão num diretório do `PATH` de quem chamou (o de antes do reexec, ou o de `--path`) ou num dos diretórios fixos (`/usr/sbin:/usr/bin:/sbin:/bin`), que entram sempre; com `PATH` vazio, só os fixos são procurados (D05-18). Na invocação do passo 3, o `PATH` de quem chamou já é o fixo do `env -i`, não o do shell de login do agente. |
| PATH do Windows | o `[interop] appendWindowsPath` do `/etc/wsl.conf` não é `false` (ou `0`). Sem a chave, o WSL usa `true` e põe o `PATH` do Windows no `PATH` de login do agente. `/etc/wsl.conf` ilegível dá `não verificado`. |
| unidades do Windows | `/mnt/c` existe, ou há montagem `drvfs`, 9p com `aname=drvfs`, `virtiofs` das etiquetas `drvfs`/`drvfsa` ou com dispositivo que é letra de unidade |
| canal de interop | `WSL_INTEROP` está definido, ou existe socket de sessão `/run/WSL/<pid>_interop` além do `1_interop` do init (com systemd, o `1_interop` é um link para o socket do init) |
| sonda MZ | um arquivo com cabeçalho `MZ`, criado numa pasta temporária, roda e sai 0, ou fica rodando até o limite de 30 s |
| 9P pelo vsock | o `vsock-probe.sh` conecta, como o usuário dos agentes, ao host da VM (CID 2) numa das portas em que o Windows serve 9P: 50001 (bibliotecas da GPU), 50002 (drvfs), 50003 (drvfs de administrador) ou 50006 (plugin) |
| WSLg e GPU | `/mnt/wslg` existe, há socket X11 ou wayland do WSLg, ou há montagem em `/usr/lib/wsl/` (o DriverStore do Windows) |
| `/mnt/wsl` | algum diretório ali é atravessável pelo usuário e não é um diretório vazio e legível |
| discos | algum `/dev/sd*`, `/dev/vd*` ou `/dev/nvme*` é legível pelo usuário (o grupo `disk` lê o ext4 das outras distros) |
| sudo | `sudo -n true` funciona |

O token do `gh` não é um item: veja "Token do agente".

Um diretório que existe e não pode ser listado nem atravessado por inteiro (sem `r` ou sem `x`: `/run/WSL`, `/mnt/wsl`, `/dev`, `/tmp/.X11-unix`) deixa o item em `não verificado`, a menos que outro achado já dê `FALHA`. Lá dentro pode haver o que o item procura.

Notas sobre os itens:
- **O `WSL_INTEROP` some na invocação do passo 3,** porque o `env -i` limpa o ambiente. Ali, as provas do canal são os sockets de sessão e a sonda MZ. O `/init` acha o socket subindo pela árvore de processos, mesmo sem a variável.
- **O binfmt `WSLInterop` não é conferido.** O registro é global no kernel da VM: o init o grava para todas as distros, e o `[interop] enabled=false` não o tira. O que o interop desligado muda é a falta do canal: sem `WSL_INTEROP`, sem socket de sessão. Sem canal, o `/init` desiste do arquivo MZ em até 10 s. A sonda MZ só prova que nada rodou com sucesso: um MZ inválido também falha com o interop ligado. Quem prova o desligamento são o ambiente e os sockets.
- **A sonda do vsock** responde se o agente alcança o servidor 9P do Windows, o mesmo que serve o `C:` à sua distro de trabalho, mesmo com o automount desligado nesta. As portas e o CID vêm do código do WSL; as fontes estão no `vsock-probe.sh` e no ADR 0019. Ela usa o `/usr/bin/python3` da distro, sem instalar nada, e roda com o ambiente limpo. Porta recusada, reiniciada ou sem resposta em 10 s não conectou. "Sem resposta em 10 s" só quer dizer que a conexão não abriu nesse tempo, não que a porta está fechada; tratar isso, e a recusa numa porta sem servidor, como "não conectou" é suposição sobre o vsock do Windows, que o código do WSL não documenta. Sem `python3`, sem suporte a vsock, com outro erro ou com uma saída que não é a linha de sucesso, o item sai `não verificado`, nunca `ok`. O `ok` vale para o momento da execução: pelo código do WSL, a VM sobe o servidor do drvfs ao iniciar, na elevação de quem a iniciou (50002 sem elevação, 50003 elevado), e o da outra elevação só quando uma distro o pede; a 50001 depende da GPU e a 50006 de um plugin. O `ok` não cobre um servidor que ainda não existia. **O ruleset só liga depois de este item sair `ok` na distro, pela invocação do passo 3.** Se ele der `FALHA`, a distro não isola os arquivos do operador e o desenho muda (ADR 0019).
- **O `appendWindowsPath` é lido como o WSL o lê:** seção e chave sem diferença de caixa, `#` comenta o resto da linha e, com a chave repetida, vale a primeira linha, mesmo com valor inválido, que deixa o padrão `true`. Um valor com espaço no meio conta como inválido.

## Token do agente (conferência do operador, fora da distro)

O token que o agente usa no `gh` e no `git` é fino (fine-grained), só deste repositório, com estas permissões e nenhuma outra:

- Contents: read and write;
- Pull requests: read and write;
- Metadata: read (o GitHub a põe sozinho).

Ele **não** tem Administration, Actions, Secrets, Workflows nem escrita em Checks ou Commit statuses.

O operador confere isso na página do token no GitHub (Settings → Developer settings → Personal access tokens → Fine-grained tokens), a partir do Windows ou da distro de trabalho dele, **nunca de dentro da `devstack-agent`**. Confira ao criar o token, a cada renovação e depois de qualquer mudança nele.

**O `verify.sh` não mede o token.** Tudo o que o `gh` usa para falar com o GitHub vem do agente: o `~/.config/gh` é dele, e ali ele aponta o `http_unix_socket` para um servidor próprio, que responde o que ele quiser (um 403 para um token com Administration, por exemplo). O `env -i` não ajuda, porque a configuração é um arquivo, não uma variável. Uma medição feita de dentro do ambiente que o agente controla não prova nada; por isso a conferência fica com o operador, fora da distro.

## Sudo

O usuário `agent` não tem sudo, nem com senha, e a senha dele fica bloqueada. Root dentro da distro desfaria o isolamento: ele monta o `C:` por `drvfs` à mão e lê os discos das outras distros que estão rodando. O e2e que precisa de sudo (o `devstack install`) roda numa distro descartável ou na VM do e2e, nunca aqui.

## Fora do alcance

- **A rede é a mesma de todas as distros.** As distros do WSL 2 dividem o namespace de rede da VM. Os serviços em `127.0.0.1` da sua distro de trabalho e os sockets unix abstratos dela (os de nome com `@`) são alcançáveis daqui. No modo de rede espelhado, o `localhost` do Windows também é. O `verify.sh` lista em `AVISO` as portas TCP em escuta no loopback e diz se o modo parece espelhado. Fechar isso é decisão do operador: este script não muda a rede.
- **Não é uma fronteira de segurança do Windows.** Todas as distros do WSL 2 rodam na mesma VM e no mesmo kernel. A distro limita o que um agente comum alcança, mas não resiste a uma falha do kernel ou do WSL.
- **O `/mnt/wsl` é compartilhado** por todas as distros. O `verify.sh` acusa diretório atravessável ali, mas o agente ainda pode escrever arquivos que a sua distro de trabalho enxerga. Não execute nada vindo de `/mnt/wsl`.
- **O que o operador põe lá dentro.** Um `wsl.exe --mount`, um segredo copiado para a distro ou um `/etc/wsl.conf` editado à mão desfazem o isolamento. Depois de qualquer mudança dessas, rode o `verify.sh` de novo.
- **O ruleset, a aprovação assinada e o verificador de governança** são outras peças do D03 e não dependem desta distro.

## Testes

As suítes ficam em `scripts/agent-distro_test.sh` (create e setup), `scripts/agent-distro_refresh_test.sh` (o `--refresh`, com um clone falso), `scripts/agent-distro_verify_test.sh` (itens do verify, com raiz falsa), `scripts/agent-distro_verify_env_test.sh` (ambiente hostil, cópia de root completa e sonda MZ) e `scripts/agent-distro_vsock_test.sh` (sonda do vsock). Nenhuma chama o WSL nem o GitHub, nem roda a sonda do vsock de verdade: o `wsl.exe`, o `gh`, o `sudo` e o conector do vsock são falsos, e a suíte do verify confere que ele não chama nenhum `gh`.

A suíte do vsock roda o verify na raiz real, num namespace sem rede, com o `/usr/bin/python3` e o `/usr/bin/timeout` do host tapados: o vsock não tem namespace, e a sonda de verdade chegaria ao Windows. No lugar do `python3` fica o de verdade com o módulo `socket` trocado por um conector falso, que nunca abre socket, responde o que cada caso pede e anota o `connect` e o `setsockopt`; o `timeout` falso anota os argumentos. As suítes isolam o `python3` pelo `run_sealed`; um filtro extra, que recuse `socket(AF_VSOCK, …)`, é recomendado ao mutar o isolamento. Ela precisa do mesmo user namespace da suíte do ambiente e de um `python3` no host.

A suíte do ambiente precisa de user namespace sem privilégio (`unshare -r`, `unshare -rmn`, `--map-user` e `--map-group`) e de `binfmt_misc` por namespace, que existe a partir do kernel 6.7. A sonda MZ roda num namespace sem rede, com um `binfmt_misc` próprio, e o `timeout` e o `sudo` do host ficam tapados por falsos. A suíte também prova que o reexec que falha sai 2: um arquivo sem `x` é montado sobre o `/usr/bin/env` num namespace próprio. Ela nunca chega ao interop do Windows. Num host com `apparmor_restrict_unprivileged_userns=1`, como o Ubuntu 24.04 padrão, ou com kernel anterior ao 6.7, a suíte falha e diz o que falta: sem isso, não há como provar a sonda nem a cópia de root. Na CI, o job `gate` libera o user namespace antes do gate com `scripts/ci-userns.sh`, que sai 1 se as sondas não passarem (ADR 0014 e ADR 0019, D05-82). Num host local, quem libera é o operador.
