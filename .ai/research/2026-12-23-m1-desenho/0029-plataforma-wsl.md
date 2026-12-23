# 0029. Adaptador `wsl`: partes do Windows

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Cumpre a parte `wsl` do [ADR 0009](0009-contrato-de-plataforma.md).
- **Origem:** escopo v2, D14; ADRs 0009, 0025 e 0028. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

O cadeado no Chrome e no Edge depende do Windows: a CA no repositório de raízes e o nome no arquivo hosts, que só um administrador muda. O motor antigo já teve uma falha grave aqui: a tarefa SYSTEM rodava um script de uma pasta que o usuário comum gravava. Qualquer programa do usuário virava administrador.

## Decisão

1. **Construção:** `wsl.New(linux host.Platform, p host.Ports) host.Platform`, `wsl.NewRead(linux host.ReadPlatform, p host.ReadPorts) host.ReadPlatform`, `wsl.Observations()` e `wsl.Probe(ro host.ReadFS) bool`. O `depguard` não deixa um adaptador importar outro, então o `linux` chega pela interface, montado no `cmd`. O que não é Windows vai a ele. O `Probe` lê `/proc/sys/kernel/osrelease` e procura `microsoft`, sem depender do interop.
2. **O que o `install` muda no Windows:**

   | Parte | Lugar | Quem grava |
   |---|---|---|
   | CA | `Cert:\LocalMachine\Root` | só o script elevado, na instalação |
   | Script e hash | `C:\ProgramData\devstack\sync.ps1` e `sync.sha256` | só o script elevado; a pasta perde a herança, e só `SYSTEM` e `Administrators` gravam |
   | Tarefa `devstack-sync` | Agendador, conta SYSTEM, gatilho no logon e sob demanda | só o script elevado |
   | Bloco do hosts | `%SystemRoot%\System32\drivers\etc\hosts`, entre `# devstack:begin` e `# devstack:end` | a tarefa |

3. **Um UAC, na primeira vez.** O `install` pede elevação (`Start-Process -Verb RunAs`) quando falta a tarefa, o hash do script difere do embutido no binário ou a CA não está confiada. Mudar um domínio depois não pede UAC: o devstack grava o pedido e dispara a tarefa.
4. **O pedido não é confiável.** Fica em `%LOCALAPPDATA%\devstack\hosts.txt`, que o usuário comum grava. A tarefa roda como SYSTEM e por isso:
   - aceita só linhas que casam `^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test$`, no máximo 200; qualquer outra linha recusa o pedido inteiro;
   - o endereço é sempre `127.0.0.1`, escrito pelo script; o pedido não traz endereço;
   - não segue link: pedido que é reparse point é recusado;
   - **não instala CA.** O pedido não tem campo para isso. Se tivesse, um programa do usuário instalaria uma raiz confiável na máquina.
5. **A tarefa confere o próprio script** contra o `sync.sha256` antes de agir, e grava em `C:\ProgramData\devstack\status.json` a hora, o código e o hash do pedido aplicado. O `check` lê esse arquivo: pedido diferente do aplicado é `fail`; hora anterior ao último logon é `warn`.
6. **Interop:** `powershell.exe` por caminho absoluto, `/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe`, com `-NoProfile -NonInteractive -EncodedCommand`. O disco do Windows vem da montagem `drvfs` em `/proc/mounts`; se não é `C:` em `/mnt/c`, usa a que houver.
   - **Sem interop** (binfmt `WSLInterop` ausente ou `powershell.exe` não roda): no `check`, os itens do Windows saem `unverified`; o `install` para antes de aplicar qualquer parte do Windows, com o motivo.
7. **Rede:** o modo NAT padrão do WSL 2 já entrega `127.0.0.1:443` do Windows à distro. **Firewall e `.wslconfig` não são tocados** até um caso do e2e falhar sem eles. Estão no escopo (D14); se o A1-M1 passar no runner, o condutor leva a pergunta ao operador em vez de escrever código sem consumidor.
8. **`Hosts` e `CATrusted`** no `wsl` só respondem sim se o Linux **e** o Windows estão certos. O `/etc/hosts` da distro serve a quem chama de dentro dela.
9. **CA no Windows é observada pela impressão digital** em `Cert:\LocalMachine\Root`. Nunca por `certutil -store`, que sai 0 sem o certificado.
10. **`macos`:** `macos.New() host.Platform`, em que todo método devolve `domain.ErrUnsupportedPlatform`.

O PowerShell mora em `internal/platform/wsl/scripts/*.ps1` e entra no binário como constante gerada (`scripts_gen.go`, por um teste com `-update`): `//go:embed` pede variável de pacote, que o L-AP2a recusa.

## Como entra

Primeiro commit da `m1/d14`: este ADR, que também autoriza o cabeçalho de código gerado (R3), a linha no índice e linhas nas regras `architecture` e `testing`. As fixtures de Windows só rodam no runner (ADR 0025, item 9).

## Como é verificado

No runner `windows-2025`: `a1_m1` (cadeado visto do Windows, com `curl.exe` sem `-k` usando o repositório de raízes), `a2_shutdown` (depois de `wsl --shutdown`, abrir a distro basta para o site responder em 60 s), `pedido_hostil` (linha com `exemplo.com`, com endereço e com link: o hosts não muda), `script_trocado` (usuário comum não grava em `C:\ProgramData\devstack`; hash trocado por administrador faz a tarefa recusar), `sem_interop`.

## Consequências

- O UAC aparece uma vez por máquina e a cada versão que muda o script.
- O runner não tem prompt de UAC; o caminho real fica com a A7.
- Um programa do usuário ainda pode apontar qualquer nome `.test` para a própria máquina. É o alcance aceito.

## Alternativas descartadas

- **CA em `CurrentUser\Root`:** abre uma caixa de confirmação a cada mudança e não vale para serviços.
- **Tarefa que instala a CA pedida:** é a falha do motor antigo com outro nome.
- **UAC a cada mudança de domínio:** as pessoas passam a aceitar sem ler.

## Em aberto

Nenhum item.
