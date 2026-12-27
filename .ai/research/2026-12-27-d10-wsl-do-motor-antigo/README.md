# D10: linha de base do comportamento no WSL

- **Pergunta:** o que o motor antigo (bash) faz para o WSL funcionar, e o que o adaptador `wsl` da devstack precisa portar?
- **Como:** só leitura do código, dos testes, dos comentários e do histórico do motor antigo da app-a. Nenhum script rodou.
- **Para quem:** quem escreve o M1-31 a M1-34 sem abrir o motor antigo.

## Como ler

- Caminhos `machine/...` são do motor antigo. Abreviações: `plat` = `machine/modules/platform/wsl/platform.sh`; `ps1` = `machine/modules/platform/wsl/windows-sync.ps1`; `sync` = `machine/site/sync.sh`.
- `antigo-nginx:N` e `antigo-sup:N` são a última versão de dois scripts anteriores ao motor, já removidos (instalador do nginx e supervisor de desenvolvimento).
- Testes: `T-plat` = `machine/tests/platform.test.sh` (PowerShell e tarefa falsos); `T-ps1` = `machine/tests/windows-sync.test.sh` (PowerShell 5.1 real, sem elevação; sai "skip" onde não há `powershell.exe`, como na CI Linux); os demais pelo nome em `machine/tests/`.
- "Conhecimento geral" marca o que **não** vem do motor antigo e não foi medido. Precisa de prova antes de virar regra.
- Códigos do motor: 0 ok, 1 falhou, 2 a pessoa precisa agir.

## Visão geral

O usuário do WSL nunca muda o Windows direto. O motor tem duas pastas:

1. **Stage**, em `%LOCALAPPDATA%` (o usuário comum grava): CA, bloco do hosts, lista de portas LAN, cópia do script e um `request.stamp` gravado por último.
2. **Estado**, em `%ProgramFiles%` (só SYSTEM e Administradores gravam): cópia aprovada do script, da CA e das portas, `pin.txt`, `status.txt`, logs.

Um único passo elevado (UAC) copia do stage para o estado, conferindo SHA-256, e registra uma tarefa SYSTEM que fica **sempre rodando**, lê o stage a cada 5 s e aplica cada pedido novo.

## Comportamentos

| id | O que o motor faz | Quando e por quê | Onde | Teste | Destino na devstack |
|---|---|---|---|---|---|
| W01 | WSL = `/proc/version` contém `microsoft`, sem diferenciar maiúsculas; variável de teste sobrepõe. Não usa interop. | Escolher o adaptador e filtrar módulos por plataforma. | `machine/lib/module.sh:214-228` | `T-plat` (só pela variável; a leitura real: sem teste) | Já no desenho (0029, item 1: `osrelease`) |
| W02 | Linux sem WSL: cada verbo só explica e sai 0; avisa que o Firefox precisa de `security.enterprise_roots.enabled`. | Linux nativo não tem segundo repositório de confiança. | `machine/modules/platform/none/platform.sh:1-27` | `T-plat` | Outro marco (Linux nativo é não-objetivo por ora) |
| W03 | `powershell.exe` por caminho absoluto em `/mnt/c/Windows/System32/WindowsPowerShell/v1.0/`; sobreposição por variável. "Tem interop" = o arquivo é executável. | Toda chamada ao Windows. Motivo do caminho absoluto: não registrado no motor; o script antigo anota que `cmd.exe` costuma faltar no PATH de shell sem login, embora exista no System32. | `plat:28-34`; `antigo-nginx:415` | `T-plat` (falso) | Já no desenho (0029, item 6) |
| W04 | Sem `powershell.exe`, o verbo sai 2 com "o interop do WSL está desligado", antes de escrever. | Todos os verbos que tocam o Windows. | `plat:308-311`, `plat:360-363`, `plat:488-491` | sem teste | Já no desenho (0029, item 6) |
| W05 | Comando PowerShell como usuário comum: `-NoProfile -NonInteractive`, força `[Console]::OutputEncoding` UTF-8, descarta stderr, tira `\r`. | Para nome de usuário Windows com acento sobreviver (comentário). | `plat:36-41` | sem teste (o stub não exercita acento) | Portar no M1-31 (o cartão cita CR, não a codificação) |
| W06 | Valor dentro de PowerShell vira literal de aspas simples, com `'` dobrado. | Nome de pasta ou de distro com apóstrofo. | `plat:43-46` | sem teste direto | Já no desenho (M1-31: argumento validado); ver C5 |
| W07 | Descobre pastas do Windows perguntando ao PowerShell (`$env:LOCALAPPDATA`, `ProgramFiles`), converte com `wslpath -u` e exige que a pasta exista. Nunca monta `/mnt/c/Users/<nome>`. | Stage e estado. O usuário do Linux não é o do Windows. | `plat:48-57`, `plat:59-83` | `T-plat` (por sobreposição) | Portar no M1-31/33 |
| W08 | Caminho de volta (Linux → Windows) com `wslpath -w`. | Passar o stage ao comando elevado. | `plat:85-93` | `T-plat` (sobreposição) | Portar no M1-33 |
| W09 | Em teste contra o PowerShell real, faz `cd /mnt/c` antes de chamar; o script antigo copia tudo para o `%TEMP%` do Windows antes de executar, porque o PowerShell lendo `\\wsl.localhost` trava (deadlock). | Qualquer arquivo que o Windows leia; pasta atual do processo. | `T-ps1:14`; `antigo-nginx:545` | sem teste | Portar no M1-31/33 (C4) |
| W10 | `cmd.exe` puro trava em algumas sessões WSL: a chamada tem `timeout --kill-after=2 5`. A importação da CA tem `timeout --kill-after=5 20`. | Script antigo. | `antigo-nginx:514-516`, `:546` | sem teste | Já no desenho (toda chamada tem limite) |
| W11 | Do hosts do Linux, só o bloco com os dois marcadores vai ao Windows; sem bloco completo vai vazio, e o Windows apaga o dele. Uma linha `\r\n` é aceita. | Cada pedido. | `plat:95-117` | `T-plat` | Já no desenho (0029, itens 2 e 4) |
| W12 | O bloco do Linux tem `127.0.0.1 <nome>` por nome; fora ficam `*` e `*.localhost`. Sem nome, não há bloco. | Cada `install` de sites. | `sync:838-849` | `sites.test.sh` | Já no desenho (0028; devstack só `.test`) |
| W13 | Marcadores pareados com rigor: BEGIN duplo, END sem BEGIN ou BEGIN sem END recusam a escrita e dizem a linha. Ignora `\r` na comparação; linhas de fora ficam byte a byte; o bloco é substituído no lugar. | Correção de um caso em que um bloco sem fim era tocado (commits "harden site hosts" e "leave an unterminated hosts block untouched"). | `sync:854-887`, `sync:908-936` | `sites.test.sh` | Já no desenho no Linux (M1-22). No Windows: ver C9 |
| W14 | A tarefa valida o bloco linha a linha: marcadores no começo e no fim; no meio só vazio, comentário sem o marcador ou `<loopback> nome.test...`. Qualquer outra coisa recusa o pedido inteiro, inclusive `\r` solto e linha depois do END. | O stage é gravável por qualquer programa do usuário; sem isso, a tarefa SYSTEM redirecionaria domínio real. | `ps1:103-129` | `T-ps1` | Já no desenho (0029, item 4; M1-32) |
| W15 | Hosts do Windows: lê como ANSI com detecção de BOM e grava na mesma codificação, com `\r\n`; acrescenta quebra de linha antes do bloco se faltar; só grava se mudou. | Para comentário acentuado do usuário sobreviver (comentário). | `ps1:131-169` | `T-ps1` | Portar no M1-32 (cartão diz "mesma codificação") |
| W16 | Depois de mudar o hosts do Windows: `ipconfig /flushdns`. | Motivo não registrado. | `ps1:169-171` | sem teste (o teste usa arquivo temporário) | Portar no M1-32 (C8) |
| W17 | Depois de `site sync` mudar algo, envia ao Windows **sem nunca abrir UAC**; falha vira `warn` com a dica do registro, nunca derruba o comando. | Publicar domínio novo sem interromper. | `sync:1440-1461` | sem teste do ramo WSL | Portar no M1-33 (C7) |
| W18 | Uma CA por desenvolvedor (nunca do root), pasta 0700, chave 0600; nunca regenera par existente; par quebrado falha sem apagar. | Passo `local-ca`. | `machine/lib/local-ca.sh:74-119`, `:362-430` | `local-ca.test.sh` | Já no desenho (0028) |
| W19 | No Linux, confia a CA no repositório do sistema **e** instala `libnss3-tools`, para o `mkcert -install` também pôr nos repositórios NSS (Chromium e Firefox dentro da distro). | Passo `local-ca`. Motivo do NSS: não registrado. | `machine/modules/step/local-ca/step.sh:50-58` | `local-ca.test.sh` | Outro marco, sem dono hoje (C13) |
| W20 | A CA vai para `LocalMachine\Root` pelo `X509Store`, dentro da tarefa SYSTEM; presença conferida pela impressão digital no repositório, antes e depois. | `certutil -store` sai 0 sem o certificado (correção registrada). | `ps1:175-201` | `T-ps1` (só a consulta) | Já no desenho (0029, item 9), mas lá só o script elevado instala |
| W21 | O script antigo importava a CA em `CurrentUser\Root`; isso abre uma caixa de confirmação do Windows, que alguém precisa clicar. | Abandonado pelo motor. | `antigo-nginx:498`, `:546-550` | sem teste | Não portar (0029 descarta) |
| W22 | O passo elevado cria a pasta de estado sob `%ProgramFiles%`, **porque o usuário comum não consegue criá-la antes**; recusa se for link (reparse point). | UAC. A primeira versão rodava o script da pasta do usuário: qualquer programa do usuário virava SYSTEM. | `plat:71-73`, `plat:272-278` | `T-plat` (texto do comando) | Portar no M1-32 com a mesma garantia (C10) |
| W23 | O comando elevado vai **inteiro na linha de comando** (`-EncodedCommand`, UTF-16LE em base64). Nada do stage roda elevado. | UAC. Mesmo caso do W22. | `plat:254-303`, `plat:327-330` | `T-plat` | Portar no M1-33 (C3) |
| W24 | O SHA-256 do script, da CA e das portas é calculado no WSL a partir da origem (nunca do stage) e posto no comando elevado; cada arquivo é copiado por nome temporário só se os bytes lidos batem. | Fecha a troca do arquivo entre preparar e elevar. | `plat:174-191`, `plat:280-288` | `T-plat` | Portar no M1-33 (C3) |
| W25 | `-ExecutionPolicy Bypass` no comando elevado, no `-Register` e na ação da tarefa. | Motivo não registrado. | `plat:293`, `plat:329`, `ps1:285` | `T-plat` indireto | Portar no M1-32/33 (C2) |
| W26 | Script só ASCII. | PowerShell 5.1 lê script sem BOM como ANSI. | `ps1:24` | `T-ps1` | Portar no M1-32 (C11) |
| W27 | Um UAC só: registra quando a tarefa não está viva ou quando o `pin` (hash de script, CA e portas) difere. | Cada `sync`. | `plat:346-396` | `T-plat` | Já no desenho (0029, item 3) |
| W28 | Modo sem UAC: onde pediria, grava o pedido e sai 2 com o comando a rodar. | Chamadas automáticas (W17). | `plat:376-393` | `T-plat` | Portar no M1-33 (C7) |
| W29 | UAC recusado ou fechado: sai 2, "rode de novo e aceite". | `Start-Process` devolve erro. | `plat:328-333` | `T-plat` | Já no desenho (M1-33, item 3) |
| W30 | O sucesso do passo elevado **não** vem do código de saída: o script grava um log que termina em `EXIT=0 <nonce do pedido>`; o log antigo é apagado antes; erro grava a mensagem e `EXIT=1`. | Para log de registro anterior nunca contar (commit de correção). | `plat:289-301`, `plat:334-339` | `T-plat` | Portar no M1-33 (C6) |
| W31 | Tarefa: conta SYSTEM, `RunLevel Highest`, gatilho na **inicialização**, `AllowStartIfOnBatteries`, `DontStopIfGoingOnBatteries`, `StartWhenAvailable`, sem limite de tempo, reinício 3× a cada 1 min, `IgnoreNew`, oculta. | Registro. Motivo dos ajustes de bateria: não registrado. | `ps1:280-303` | sem teste | Portar no M1-32 (C1) |
| W32 | Antes de registrar de novo, para a tarefa, espera até 30 s sair de "Running", registra, inicia e espera até 30 s entrar. | Com `IgnoreNew`, um início durante a execução seria descartado e o script velho continuaria. | `ps1:293-310` | sem teste | Portar no M1-32 |
| W33 | A tarefa recusa registrar um script que não seja o da pasta de estado; e exige administrador. | Mesmo caso do W22. | `ps1:280-283`, `ps1:317-319` | `T-ps1` (caminho) | Já no desenho (0029, item 5) |
| W34 | A tarefa **fica rodando** (`-Watch`) e faz polling do pedido a cada 5 s. Quem não é administrador só grava um arquivo; nunca precisa iniciar a tarefa. | Motivo do polling: não registrado. | `ps1:338-359`, `ps1:41` | `T-plat` (imitação) | **Contradiz** 0029, item 3 (C1) |
| W35 | Cada pedido leva um `stamp` novo (relógio, PID e hash), gravado por último e validado (`[A-Za-z0-9-]`, até 128). O mesmo conteúdo é reaplicado. | Correção: "todo pedido reaplica", inclusive depois de falha. | `plat:222-226`, `ps1:271-278` | `T-plat`, `T-ps1` | **Contradiz** 0029/M1-33 (C1) |
| W36 | Arquivos do pedido gravados por temporário e renomeação. | A tarefa não ler pela metade. | `plat:158-165`, `plat:201-202` | `T-plat` | Já no desenho (M1-33, item 2) |
| W37 | `status.txt` em UTF-8 **sem BOM**, por temporário e troca, com `heartbeat`, `pin`, `stamp`, `hosts`, `ca`, `firewall`, `ports`, `error`; o leitor tira `\r`. | A cada volta do laço. | `ps1:81-101`, `plat:229-242` | `T-plat` (status falso) | Já no desenho em parte (`status.json`); ver C12 |
| W38 | Tarefa viva = heartbeat com no máximo 60 s. Detecta tarefa apagada, parada ou quebrada lendo só um arquivo. | Antes de cada pedido e no check do firewall. | `plat:244-252` | `T-plat` | Portar no M1-33 (C1) |
| W39 | Espera o `stamp` aplicado por até 30 s; estourou, sai 2 apontando o log; erro aplicado, sai 1 com o texto do Windows. Cada parte (CA, hosts, firewall) é tentada mesmo se a outra falha. | Cada pedido. | `plat:397-416`, `ps1:260-269` | `T-plat` | Já no desenho (M1-33); ver C12 |
| W40 | Log com data, rotação a 1 MiB para `.1`. | Diagnóstico do que a tarefa fez. | `ps1:67-74`, `ps1:42` | sem teste | Portar no M1-32 (C12) |
| W41 | O pedido roda uma vez por processo; o resultado é reaproveitado pelos verbos seguintes. | `sync` = confiança + hosts + firewall num só pedido. | `plat:343-355` | sem teste direto | Portar no M1-33 (um UAC e um pedido por execução) |
| W42 | **Checa os sites a partir do Windows** (`Invoke-WebRequest`, 10 s, sem desligar a verificação do certificado); 2xx e 3xx passam; nome fora de `[A-Za-z0-9.-]` é recusado; resposta vazia é falha. | No doctor e no verbo próprio. "Uma CA confiada só no Linux nunca passa" (comentário). | `plat:483-533`, `machine/doctor.sh:604-738` | `T-plat`, `doctor.test.sh` | Outro marco ou M1: sem dono (C14) |
| W43 | `doctor --fix` reaplica confiança e hosts e checa de novo; relata antes e depois; em perfil de produção não toca. | Diagnóstico. | `machine/doctor.sh:680-737` | `doctor.test.sh` | Já no desenho em parte (`install` e `check`) |
| W44 | Firewall: só as portas dos serviços marcados "LAN" (hoje o sshd, 2222). Regra de entrada no Defender e no firewall Hyper-V da VM do WSL (se o cmdlet existe), só perfis Domínio e Privado; mantém a regra existente e apaga as sobras com o prefixo próprio. 443 e 80 **não** são abertas. | Cada pedido. Manter evita fechar a porta durante o pedido (comentário). Perfil Público fica de fora; motivo não registrado. | `ps1:35-38`, `ps1:203-258`, `plat:134-149` | `T-ps1` (só a lista de portas), `T-plat` | Outro marco (M3, sshd): sem dono (C15) |
| W45 | `firewall-check` compara as portas aplicadas com as pedidas, lendo só o `status.txt`; tarefa morta sai 2. Nunca pede UAC. | Doctor. | `plat:450-481`, `machine/doctor.sh:750-790` | `T-plat`, `doctor.test.sh` | Outro marco (M3) |
| W46 | Remoção: `-Unregister` para e apaga só a tarefa. CA, hosts, regras e pasta ficam. | Verbo interno; nenhum verbo do WSL o chama. | `ps1:325-330` | sem teste | Já no desenho (M1-32: `remove.ps1` desfaz os quatro) |
| W47 | Nunca `sudo -v` sem `-n`: trava no WSL sem terminal. Tenta `sudo -n`; só com terminal usa `sudo` interativo; senão sai 2. | Toda ação de root. | `machine/lib/sudo.sh:3-5`, `:28-48` | `lib.test.sh` | Já no desenho (0026: `sudo -n`, sem interativo) |
| W48 | Units de sistema em modo `boot` ficam `enable --now`; **linger** ligado quando há serviço de usuário; `check` mostra falta de linger. | Passo `services`. Workers de usuário precisam viver sem sessão. | `machine/modules/step/services/step.sh:281-296`, `:433-438`, `:455-466`, `:606-617` | `stack.test.sh` | `enable`: no desenho (0028). Linger: outro marco (M3, 0035) |
| W49 | `degraded` é o estado normal do systemd no WSL quando alguma unit falhou, e ainda aceita `start`. | Supervisor antigo. O motor, no reload do nginx, usa `is-system-running` e cai para `nginx -s reload` se não for "running". | `antigo-sup:556-565`; `sync:1189-1195` | sem teste | Portar (linux): nunca exigir `running` |
| W50 | Porta que escuta sem processo visível é reportada como "fora deste sistema (outra distro WSL ou o Windows)" e o serviço não é iniciado, em vez de entrar em laço de reinício. | Antes de subir unit. | `machine/lib/service.sh:352-377` | `service.test.sh:369-385` | Portar no card do adaptador `linux` (M1-21/22) |
| W51 | Home 0750 barra o `www-data`: ACL `--x` nos pais do dev; `r-X` recursivo (com default) só em raiz que é do dev e está dentro da home; fora disso, recusa e mostra o comando. Testa acesso com o `test` interno do bash. | O `/usr/bin/test` do uutils ignora ACL (commit de correção). Projeto em `/mnt/c` cai na recusa. | `sync:22-33`, `sync:325-413` | `sites.test.sh` | Já no desenho (0028: `getfacl`) |
| W52 | Vhost escuta 80 e 443; certificado com todos os nomes; `nginx -t` antes do reload e volta atrás em erro ou Ctrl-C. | Cada `install` de site. | `machine/site/templates/*.conf`, `sync:997-1072` | `sites.test.sh` | Já no desenho (0028) |
| W53 | Health local usa `curl --resolve nome:443:127.0.0.1`, sem depender do hosts; tira `\r` do stderr. | "Uma ferramenta do Windows/WSL pode acrescentar CR" (comentário). | `machine/site/health.sh:12`, `:62-68`, `:192` | `site-health.test.sh` | Outro marco (doctor) |
| W54 | sshd próprio em 2222 (IPv4 e IPv6, só chave), sem tocar o sshd da distro; dono da porta provado por `sudo -n ss`. | `ss -p` sem root não vê o pid do root. | `machine/modules/service/sshd/install.sh:17-35`, `:56-95` | `sshd.test.sh` | Outro marco (M3) |
| W55 | Mostra o comando ssh com o nome da máquina **do Windows** (`/mnt/c/Windows/System32/hostname.exe`, tira `\r`); sem interop usa o do Linux. | Quem conecta de fora precisa do nome do Windows. | `machine/ssh/info.sh:9-16` | `sshd.test.sh:296-301` | Outro marco (M3) |
| W56 | Trava de `authorized_keys` em `/run/user/<uid>`, não dentro de `.ssh`. | Nada criado em pasta que o usuário controla sob root. | `machine/ssh/keys.sh:25-45` | `ssh-keys.test.sh` | Outro marco (M3) |
| W57 | Atalho no Menu Iniciar (sem UAC) que abre `wsl.exe -d <distro>` no menu do motor; exige `WSL_DISTRO_NAME`. | Verbo `shortcut`. | `plat:535-563` | `T-plat` | Não portar (a devstack não tem TUI) |
| W58 | Override de plataforma do Playwright em Ubuntu 26+. | Não há build do navegador para a versão. Não é do WSL. | `machine/modules/step/shell-env/shell.sh:22-46` | `shell-env.test.sh` | Outro marco (ferramentas, se a app pedir) |
| W59 | Túneis (`expose`): Tailscale serve/funnel e ngrok rodam dentro da distro, com `serve` só em loopback e limite de tempo em cada CLI. Nenhuma chamada ao Windows. | Comando à parte. | `machine/expose/*.sh`, `machine/lib/expose.sh:8-20` | `expose.test.sh` | Não portar no M1 (sem marco no que foi lido) |

### O que o motor antigo não faz

Não há no motor nada sobre: `/etc/wsl.conf` (nem para ligar o systemd), `.wslconfig`, `portproxy`, modo de rede (NAT ou espelhado), `wsl --shutdown`, keepalive, ordem de início entre Windows e distro, memória, vhdx e abertura de navegador. Os limites do WSL e o `.wslconfig` vêm de outra ferramenta pessoal (`henryavila/mesh-workstation` e antecessores). Portanto **não existe comportamento de origem** para essas partes: o que a devstack fizer é desenho novo.

## Casos de borda e falhas já sofridas

| Caso | Sintoma | O que se faz hoje |
|---|---|---|
| Script da tarefa SYSTEM na pasta do usuário | Qualquer programa do usuário virava administrador | W22 a W24 |
| `certutil -store` | Sai 0 sem o certificado; a CA parecia instalada | Lê o repositório pela impressão digital (W20) |
| Log de um registro anterior | `EXIT=0` velho contava como sucesso | Nonce por pedido (W30) |
| Pedido igual ao anterior | Não era reaplicado depois de uma falha | Nonce no `stamp` (W35) |
| Hosts com BEGIN sem END | Reescrita mexia no que não era do motor | Recusa com número da linha (W13). **A tarefa Windows não tem essa conferência no arquivo de destino** (C9) |
| Comentário ANSI no hosts do Windows | Acento corrompido | Mantém a codificação (W15) |
| `uutils test` | ACL concedida e mesmo assim "bloqueado" | `test` interno do bash (W51) |
| `install` apagava vhost de site com falha | Site que funcionava sumia | Só apaga vhost de módulo desligado (`sync:5-10`) |
| `sudo -v` sem terminal no WSL | Trava | `sudo -n` (W47) |
| Rede espelhada (`networkingMode=mirrored`): porta fechada em `127.0.0.1` | Não recusa: perde o pacote e espera cerca de 2 min (suíte de 25 min passou de 1h30). Em `127.0.0.2` e `::1` recusa na hora | Memória e regra de testes da app-a; o motor usa limite curto nas conexões (`machine/lib/expose.sh:50-60`, `machine/lib/service.sh`, `HEALTH=tcp` com `timeout 2`) |
| PowerShell lendo `\\wsl.localhost` | Deadlock | Copiar para o `%TEMP%` do Windows (W09) |
| `cmd.exe` puro | Trava em algumas sessões WSL | Limite de tempo (W10) |
| `cmd.exe` fora do PATH de shell sem login | "Comando não encontrado" | Caminho absoluto como reserva (W03) |
| `CurrentUser\Root` | Caixa de confirmação; sem clique, nada é confiado | Usar `LocalMachine\Root` (W21) |
| Porta 8080 ocupada no WSL por outra ferramenta (editor no navegador) | Reverb não sobe | O supervisor escolhe outra porta (`antigo-sup:1767`) |
| Hosts da distro | O script antigo criou uma unit `oneshot` de boot que regrava os nomes em `/etc/hosts` antes do nginx (`antigo-nginx:366-398`) | Motivo não registrado; o motor atual não tem a unit (C16) |

## O que o ADR 0029 e os cartões M1-31 a M1-34 não cobrem ou contradizem

Por gravidade. "Conhecimento geral" = não vem do motor e não foi medido; medir no runner antes de fechar o desenho.

**C1. Tarefa sob demanda no lugar do vigia (0029, itens 3 e 5; M1-32; M1-33).** Três problemas, todos resolvidos no motor por uma tarefa que nunca para e faz polling:
- *Quem dispara?* O ADR manda o processo comum "disparar a tarefa". Conhecimento geral: por padrão, usuário sem elevação não inicia uma tarefa da conta SYSTEM (inclusive um administrador com o token filtrado pelo UAC). O ADR e o M1-32 não definem a permissão da tarefa. O runner é administrador sem UAC (0029, "Consequências"), então **o e2e passaria e a máquina real falharia**.
- *Pedido igual.* O M1-33 espera o `status.json` com o hash "deste pedido". O pedido é só a lista de nomes, e qualquer linha a mais é recusada: não há nonce. Um pedido igual ao último é satisfeito pelo status velho sem a tarefa ter rodado (bloco apagado à mão, por exemplo, não volta). É a regressão de uma correção registrada (W35). Falta um identificador por pedido, fora das linhas validadas, ou outro campo no status (hora ou sequência da aplicação).
- *Ajustes da tarefa.* Sem `AllowStartIfOnBatteries` e `DontStopIfGoingOnBatteries`, o padrão do Agendador não roda em notebook na bateria (conhecimento geral; o motor liga os dois, W31). Com `IgnoreNew`, um segundo disparo durante a execução é perdido: o segundo pedido espera 30 s e falha (W32). O M1-32 não lista ajuste nenhum.
- O escopo (D14) e o ADR 0009 falam em tarefa com **heartbeat**; o 0029 não tem. Sem heartbeat, falta dizer como o processo comum sabe que "falta a tarefa" sem elevar (W38).

**C2. `-ExecutionPolicy` (0029, item 6; M1-32; M1-33).** Ninguém menciona. O motor usa `Bypass` no comando elevado, no registro e na ação da tarefa (W25). Conhecimento geral: o Windows cliente vem com `Restricted`, que não roda `-File sync.ps1`; o Windows Server do runner vem com `RemoteSigned`. O e2e não pegaria.

**C3. O passo elevado (0029, item 3; M1-32, item 2; M1-33).** O ADR diz que o `install` pede `RunAs`, mas não diz **de onde o `setup.ps1` é lido**. Se for um arquivo em pasta do usuário, é a mesma falha do motor antigo (W22). Precisa: comando inteiro na linha de comando; todo arquivo que o usuário possa gravar conferido por SHA-256 posto nesse comando (W23, W24). Limite a considerar (conhecimento geral): a linha de comando do Windows aceita cerca de 32 mil caracteres, e UTF-16 em base64 ocupa quase 2,7 por caractere, ainda mais dentro de um `-Command` externo. Um `setup.ps1` de até 400 linhas com o `sync.ps1` embutido **não cabe**. O motor resolve deixando os arquivos no stage e mandando só um comando curto com os hashes.

**C4. Pasta atual e caminhos UNC (M1-31, M1-33).** Nenhum cartão fixa o `Dir` da chamada. Lançado de uma pasta da distro, o processo do Windows nasce em `\\wsl.localhost\...`. O motor antigo registra deadlock do PowerShell lendo esse caminho e testa a partir de `/mnt/c` (W09). Fixar `Dir` no disco do Windows e nunca entregar ao Windows um arquivo que só existe na distro.

**C5. Saída do PowerShell (M1-31).** O cartão trata só o CR. Faltam: forçar UTF-8 (`[Console]::OutputEncoding`), senão nome de usuário com acento vem corrompido e a pasta não é achada (W05); e, com `-EncodedCommand`, calar o progresso e marcar a linha de resposta, porque o PowerShell pode misturar CLIXML e BOM na saída (o app antigo usa `$ProgressPreference='SilentlyContinue'` e um marcador próprio por resposta).

**C6. Resultado do passo elevado (M1-33).** O cartão só trata "UAC recusado" e o `status.json`. Se o `setup.ps1` rodar elevado e falhar, não há código de saída confiável nem status: o motor usa um log com nonce (W30). Falta o canal de resultado e o teste "aceitou o UAC e o script falhou".

**C7. Modo que nunca eleva (M1-33).** O motor publica mudanças automáticas sem abrir UAC e sai 2 com o comando (W17, W28). O cartão não tem esse modo. Sem ele, um comando sem terminal ou via SSH pode abrir um UAC na tela e esperar. Falta também o limite de tempo da chamada `RunAs`, que espera uma pessoa (não pode ser o curto) e o que acontece se estourar.

**C8. `ipconfig /flushdns` (M1-32).** O motor roda depois de mudar o hosts (W16). O cartão e o ADR não citam.

**C9. Marcadores quebrados no hosts do Windows (0029, item 2; M1-32, item 1).** O M1-22 recusa dois blocos ou bloco sem fim no Linux; o M1-32 não diz nada para o Windows. O `ps1` do motor usa uma expressão "BEGIN até o primeiro END": com um BEGIN solto, ele acrescenta um bloco no fim e, na vez seguinte, **apaga tudo entre o BEGIN solto e o END novo**, inclusive linhas do usuário (lido em `ps1:150-163`, não executado). O `sync.ps1` deve parear com rigor e recusar. Outro ponto: pedido **vazio** deve remover o bloco (último site removido); arquivo ausente é erro (W11, `ps1:108-113`).
- Detalhe de PowerShell (conhecimento geral): `-match` ignora maiúsculas e `$` aceita uma quebra de linha final; para a regex do ADR, usar `-cmatch` e `\z`.
- O M1-32 pede gravação por temporário e troca; o motor grava no lugar. A troca muda a ACL e o dono do arquivo e pode ser barrada por antivírus (conhecimento geral). Provar no runner ou gravar no lugar.

**C10. `C:\ProgramData` em vez de `%ProgramFiles%` (0029, item 2; M1-32).** O motor escolheu `Program Files` porque o usuário comum não cria nada lá (W22). Em `ProgramData` ele cria: o M1-32 recusa a pasta plantada, o que é seguro, mas deixa qualquer programa do usuário **impedir a instalação para sempre**, sem caminho de conserto. Ou usar `Program Files`, ou dizer como o administrador remove a pasta plantada. Também falta a conferência de reparse point na pasta (o ADR só a pede no arquivo de pedido; o M1-32 fala em ACL e dono).

**C11. Codificação do script gerado (M1-32).** Falta a regra "só ASCII" (W26). Mensagem em português com acento num `.ps1` sem BOM vira lixo no PowerShell 5.1 e, no pior caso, erro de sintaxe. Falta um teste como o do motor.

**C12. `status.json` e diagnóstico (0029, item 5; M1-31; M1-32).** O PowerShell 5.1 grava BOM com `-Encoding utf8`, e o `encoding/json` do Go recusa BOM: gravar sem BOM (como o motor, W37) e testar o leitor com BOM e CRLF. O ADR guarda só "hora, código e hash"; o motor guarda o resultado por parte e a **mensagem de erro**, além de um log com rotação (W39, W40). Com só um código, o usuário não sabe por que o Windows recusou. A regra "hora anterior ao último logon é `warn`" exige perguntar o logon ao Windows, e nenhum cartão cobre essa leitura; o gatilho do motor é a inicialização, não o logon.

**C13. CA dentro da distro (0028; M1-22).** O motor também alimenta os repositórios NSS (W19). Só o repositório do sistema deixa o Chromium dos testes de navegador dentro da distro sem confiar na CA (conhecimento geral).

**C14. Prova vista do Windows fora do e2e (0029, item 8; M1-31; M1-33).** O motor tem `check` que abre cada site pelo Windows (W42). O devstack só confere CA e `status.json`. Se alguém editar o hosts do Windows, o status continua "aplicado": o `Hosts` diria sim sem ler o arquivo real. O M1-31 pede "Hosts", mas não diz se lê o `drivers\etc\hosts` real (legível sem elevação). Deveria ler.

**C15. Firewall para o sshd (0029, item 7; 0033).** Para o M1 (443 por loopback) não tocar o firewall está de acordo com o motor. Mas o motor abre 2222 no Defender e no Hyper-V (W44), e nenhum desenho de M3 a M6 lido trata isso; o 0033 só cita a porta. Também: acesso da rede à distro em modo NAT exigiria `portproxy` ou rede espelhada, e o motor não configura nenhum dos dois (a máquina de origem usa rede espelhada).

**C16. `/etc/hosts` da distro depois de `wsl --shutdown` (0029, item 8; 0028; A2).** Conhecimento geral: o WSL regenera `/etc/hosts` a cada início, salvo `generateHosts=false` no `/etc/wsl.conf`. O bloco do devstack sumiria; o `Hosts` passaria a responder não e, de dentro da distro, o nome poderia não resolver. A A2 vista do Windows passaria assim mesmo. O script antigo tinha uma unit de boot que regravava os nomes (motivo não registrado). Nada no ADR, nos cartões ou no motor atual trata. Acrescentar ao `a2_shutdown` um pedido **de dentro da distro** e um `check`.

**C17. União de nomes (M1-28 com o item 8).** O `site` faz `SetHosts` com "os nomes que já estavam no bloco" mais os dele, lidos por `Hosts`. Pelo item 8, se o `Hosts` do `wsl` devolver só o que está certo **nos dois lados**, e o Windows estiver atrasado (pedido que falhou), nomes de outros projetos somem da união e são apagados também no Linux. A união precisa partir do bloco do Linux.

**C18. Remover só a CA (M1-32, M1-33).** `UntrustCA` existe no contrato (a remoção do provider `ca` no M1), mas os scripts são `setup` (põe) e `remove` (desfaz os quatro). Falta o caminho que tira só a CA. E na renovação (menos de 90 dias, 0028) a CA antiga fica no `Root` do Windows: o `setup` deve remover a anterior pela impressão digital. O motor também não remove (nada a portar).

**C19. Quem é o usuário elevado (M1-32).** Se quem digita a senha no UAC é **outra** conta de administrador, `%LOCALAPPDATA%` dentro do comando elevado e da tarefa SYSTEM é o de outro perfil. O motor resolve o stage como usuário comum **antes** e passa o caminho por parâmetro ao registro e à tarefa (`plat:312-327`, `ps1:285-286`). O 0029 escreve `%LOCALAPPDATA%\devstack\hosts.txt` como se fosse fixo. O `setup.ps1` tem de receber o caminho absoluto, e o M1-31/33 tem de obtê-lo do Windows (W07).

**C20. Mais de uma distro ou de um usuário.** Há uma tarefa, um pedido por usuário e um bloco no hosts. Duas distros com devstack (a de trabalho e a descartável do e2e local) apagam os nomes uma da outra, e versões ou CAs diferentes pedem UAC alternadamente. O motor tem o mesmo limite e não o trata. Registrar como limite ou incluir a distro no nome do bloco e do pedido.

**C21. Detalhes do M1-31.**
- "Montagem `drvfs` em `/proc/mounts`": nesta máquina o tipo é `9p`, com `aname=drvfs;path=C:\` nas opções e o dispositivo escrito `C:\134`. Procurar por tipo `drvfs` não acha nada. (Medido lendo `/proc/mounts`.)
- O `Probe` por `osrelease` dá WSL também dentro de um container Linux que roda numa máquina WSL (kernel compartilhado): o e2e de container local cairia no adaptador `wsl`.
- O ambiente do `Exec` (0026) leva só `PATH`, `HOME`, XDG, `USER`, `LANG`, `LC_ALL`. Ficam de fora `WSL_INTEROP` e `WSL_DISTRO_NAME`. O motor roda com o ambiente inteiro. Conhecimento geral: o interop pode falhar sob `sudo`, serviço ou timer sem `WSL_INTEROP`. Provar `sem terminal` antes de fechar.

**C22. Testes do M1-34.**
- "usuário comum não grava" (`script_trocado`) pede **criar** um usuário Windows sem administrador; o runner não traz um, e o cartão não diz.
- O mesmo usuário deveria provar que **consegue disparar** o pedido sem elevação (C1).
- Faltam casos para bateria e `ExecutionPolicy Restricted` (definir a política no runner antes da suíte cobre C2).
- Falta um caso de pedido igual repetido depois de apagar o bloco à mão.
- Conhecimento geral: a saída do próprio `wsl.exe` é UTF-16LE; usar `WSL_UTF8=1` ao lê-la no script.

## O que não deu para saber só lendo

1. Se o `T-ps1` passa hoje e em que versão do Windows (nada foi rodado; na CI Linux ele se pula).
2. Se o registro, o vigia, o firewall e o UAC reais funcionaram fora do teste falso: não há teste que os rode, nem registro de execução no que foi lido.
3. Por que polling em vez de disparo sob demanda, por que gatilho na inicialização, por que os ajustes de bateria, por que `flushdns`, por que o perfil Público fica fora do firewall.
4. Se o bloco do `/etc/hosts` sobrevive a um reinício da distro na máquina de origem (a configuração do `/etc/wsl.conf` vem de fora do motor).
5. Se `127.0.0.1:443` do Windows chega à distro em NAT e em modo espelhado: o motor não configura nada e nenhum teste prova; o D07 também não mediu o efeito.
6. Comportamento do WSL sem systemd: o motor supõe que há e não confere nem liga.
7. Tudo marcado "conhecimento geral" acima.
