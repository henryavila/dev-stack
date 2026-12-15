# Distro dos agentes (`devstack-agent`)

## Para que serve

Todo agente que trabalha neste repositório roda numa distro WSL própria, a `devstack-agent`, com usuário, clone e token próprios (decisão 25 do escopo, governança AP-9). Um usuário Linux separado não bastaria: com o interop do WSL ligado, qualquer usuário chama `wsl.exe -u root` e tem a autoridade do Windows. Por isso a distro dos agentes desliga o interop, o automount, o WSLg e a GPU do Windows, e o token dela não tem permissão de administração no repositório. Assim os agentes não alcançam o ruleset, os tokens do operador nem a chave de assinatura pelo Windows nem pelo disco.

## Passo a passo do operador

1. Na sua distro de trabalho, com o interop ligado, rode:

   ```bash
   bash scripts/agent-distro/create.sh            # --dry-run mostra os comandos antes
   ```

   O script:
   - instala o Ubuntu 26.04 com `wsl.exe --install Ubuntu-26.04 --name devstack-agent --no-launch`. O WSL confere o SHA-256 da imagem pelo manifesto oficial;
   - copia o `setup.sh` e o `verify.sh` para `/usr/local/lib/devstack-agent/`, como root;
   - roda o `setup.sh` como root;
   - termina a distro, para o `/etc/wsl.conf` valer;
   - roda o `verify.sh` como o usuário `agent`.

   Ele recusa uma distro que já existe e nunca a apaga. Nessa primeira vez o `verify.sh` sai 2, porque o `gh` ainda não tem login.

2. Entre na distro (`wsl.exe -d devstack-agent`) e, como `agent`:

   ```bash
   gh auth login --hostname github.com --git-protocol https
   gh auth setup-git
   git clone https://github.com/henryavila/dev-stack ~/code/dev-stack
   ```

   No `gh auth login`, escolha colar um token. Use um token fino, só deste repositório, com escrita de conteúdo e de pull requests e **sem** administração. Cole-o só no prompt do `gh`, nunca num argumento nem num arquivo.

3. Confira o teste negativo, que precisa sair 0. Rode a cópia de root, não a do clone, que o agente pode reescrever:

   ```bash
   bash /usr/local/lib/devstack-agent/verify.sh
   ```

## O que o `verify.sh` confere

Cada item sai `ok`, `FALHA`, `não verificado` ou `AVISO`. O código é 1 se algum item falhou e 2 se algum não pôde ser verificado (sem `gh`, sem rede, sem login, arquivo ilegível). `AVISO` só informa e não muda o código.

| Item | FALHA quando |
|---|---|
| cópia de root | o próprio `verify.sh` roda de `/usr/local/lib/devstack-agent` e ele ou a pasta não são root:root sem escrita de grupo e outros. Rodar de outro lugar dá `AVISO`. |
| `wsl.exe`, `cmd.exe` | estão no `PATH` |
| unidades do Windows | `/mnt/c` existe, ou há montagem `drvfs`, 9p com `aname=drvfs`, `virtiofs` das etiquetas `drvfs`/`drvfsa` ou com dispositivo que é letra de unidade |
| canal de interop | `WSL_INTEROP` está definido, ou existe socket de sessão `/run/WSL/<pid>_interop` além do `1_interop` do init (com systemd, o `1_interop` é um link para o socket do init) |
| sonda MZ | um arquivo com cabeçalho `MZ`, criado numa pasta temporária, roda e sai 0, ou fica rodando até o limite de 30 s |
| WSLg e GPU | `/mnt/wslg` existe, há socket X11 ou wayland do WSLg, ou há montagem em `/usr/lib/wsl/` (o DriverStore do Windows) |
| `/mnt/wsl` | algum diretório ali é atravessável pelo usuário e não é um diretório vazio e legível |
| discos | algum `/dev/sd*`, `/dev/vd*` ou `/dev/nvme*` é legível pelo usuário (o grupo `disk` lê o ext4 das outras distros) |
| sudo | `sudo -n true` funciona |
| token do `gh` | `GET repos/henryavila/dev-stack/actions/permissions` responde 200 |

Notas sobre os itens:
- **O binfmt `WSLInterop` não é conferido.** O registro é global no kernel da VM: o init o grava para todas as distros, e o `[interop] enabled=false` não o tira. O que o interop desligado muda é a falta do canal: sem `WSL_INTEROP`, sem socket de sessão. Sem canal, o `/init` desiste do arquivo MZ em até 10 s. A sonda MZ só prova que nada rodou com sucesso: um MZ inválido também falha com o interop ligado. Quem prova o desligamento são o ambiente e os sockets.
- **O item do token mede o token, não o papel do usuário.** O `permissions.admin` de `repos/<repo>` mostra o papel, e o dono do repositório tem `admin=true` com qualquer token. O GET de permissões do Actions exige a permissão Administration do token fino: 403 é ok. Um 404 também passa, porque significa que o token nem enxerga o repositório, então também não o administra. Mas o 404 é ambíguo: um token de outro repositório passa igual, e o clone vai falhar depois.

## Sudo

O usuário `agent` não tem sudo, nem com senha, e a senha dele fica bloqueada. Root dentro da distro desfaria o isolamento: ele monta o `C:` por `drvfs` à mão e lê os discos das outras distros que estão rodando. O e2e que precisa de sudo (o `devstack install`) roda numa distro descartável ou na VM do e2e, nunca aqui.

## Fora do alcance

- **A rede é a mesma de todas as distros.** As distros do WSL 2 dividem o namespace de rede da VM. Os serviços em `127.0.0.1` da sua distro de trabalho e os sockets unix abstratos dela (os de nome com `@`) são alcançáveis daqui. No modo de rede espelhado, o `localhost` do Windows também é. O `verify.sh` lista em `AVISO` as portas TCP em escuta no loopback e diz se o modo parece espelhado. Fechar isso é decisão do operador: este script não muda a rede.
- **Não é uma fronteira de segurança do Windows.** Todas as distros do WSL 2 rodam na mesma VM e no mesmo kernel. A distro limita o que um agente comum alcança, mas não resiste a uma falha do kernel ou do WSL.
- **O `/mnt/wsl` é compartilhado** por todas as distros. O `verify.sh` acusa diretório atravessável ali, mas o agente ainda pode escrever arquivos que a sua distro de trabalho enxerga. Não execute nada vindo de `/mnt/wsl`.
- **O que o operador põe lá dentro.** Um `wsl.exe --mount`, um segredo copiado para a distro ou um `/etc/wsl.conf` editado à mão desfazem o isolamento. Depois de qualquer mudança dessas, rode o `verify.sh` de novo.
- **O ruleset, a aprovação assinada e o verificador de governança** são outras peças do D03 e não dependem desta distro.
