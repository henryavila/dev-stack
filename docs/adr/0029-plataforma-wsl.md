# 0029. Adaptador `wsl`: partes do Windows

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Cumpre a parte `wsl` do [ADR 0009](0009-contrato-de-plataforma.md).
- **Origem:** escopo v2, D14; ADRs 0009, 0025 e 0028. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

O cadeado no Chrome e no Edge depende do Windows: a CA no repositório de raízes e o nome no arquivo hosts, que só um administrador muda. O motor antigo já teve uma falha grave aqui: a tarefa SYSTEM rodava um script de uma pasta que o usuário comum gravava. Qualquer programa do usuário virava administrador.

## Decisão

1. **Construção:** `wsl.New(linux host.Platform, p host.Ports) host.Platform`, `wsl.NewRead(linux host.ReadPlatform, p host.ReadPorts) host.ReadPlatform`, `wsl.Observations()` e `wsl.Probe(ro host.ReadFS) bool`. O `depguard` não deixa um adaptador importar outro, então o `linux` chega pela interface, montado no `cmd`. O que não é Windows vai a ele. O `Probe` lê `/proc/sys/kernel/osrelease` e procura `microsoft`, sem depender do interop. O container sobre o kernel do WSL não é WSL: ele não tem lado Windows e fica com o `linux` (`TestProbeContainer`; a regra está no [ADR 0009](0009-contrato-de-plataforma.md)).
2. **O que o `install` muda no Windows:**

   | Parte | Lugar | Quem grava |
   |---|---|---|
   | CA | `Cert:\LocalMachine\Root` | só o script elevado |
   | Script aprovado (`sync.ps1`) e cópias do hosts | `%ProgramFiles%\devstack\` | o script elevado e a tarefa |
   | Resultado (`setup`), impressões da CA (`ca`), SHA-256 do script aprovado (`sync`) | `HKLM\Software\devstack`, texto | só o script elevado |
   | Tarefa `devstack-sync` | Agendador, conta SYSTEM | só o script elevado |
   | Estado (`status`) | `HKLM\Software\devstack`, texto JSON | a tarefa |
   | Bloco do hosts | `%SystemRoot%\System32\drivers\etc\hosts`, entre `# devstack:begin` e `# devstack:end` | a tarefa |

   A pasta fica em `Program Files` porque o usuário comum não cria nada lá. Em `ProgramData` ele criaria a pasta antes e impediria a instalação para sempre. Pasta que já existe com outro dono, com gravação de outra conta ou que é link é recusada, com o texto do que o administrador apaga. Na pasta, só SYSTEM e Administradores entram: Usuários não leem nada. A chave de `HKLM` tem o mesmo dono, e Usuários só leem.

   **O que vem da pessoa fica só no registro dela**, em `HKEY_USERS\<SID>\Software\devstack`, valores binários de até 64 KiB: `setup`, `sync` e `ca` (os bytes entregues à elevação) e `request` (o pedido de nomes). Nenhum script abre arquivo dela. Ler um arquivo desses com segurança, como SYSTEM, pedia chamadas nativas montadas em memória, que é o que um antivírus procura, e um oplock ainda parava a tarefa. Um valor do registro é lido e gravado de uma vez e não leva à rede nem a um pipe.
3. **A tarefa fica rodando e lê o pedido a cada 5 s.** Um usuário sem elevação não inicia uma tarefa da conta SYSTEM, então o devstack só grava um valor no registro da pessoa. Dois gatilhos, na inicialização e a cada minuto, sem fim; `-AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable`, sem limite de tempo, `IgnoreNew`. Registrar de novo desliga a tarefa antes de parar, para o gatilho de cada minuto não a trazer de volta, espera ela sair de `Running` (30 s) e só então a apaga, registra e inicia. A cada volta ela renova o `heartbeat` do `status`: com mais de 60 s, a tarefa conta como parada.
   - **Por que o gatilho de cada minuto:** com o PowerShell da tarefa morto, o Agendador não a reiniciou em 151 s, mesmo com o reinício de 255 vezes a cada minuto registrado (job `e2e-wsl` de 2026-12-29, caso `tarefa`). O reinício saiu. Com a tarefa viva, o `IgnoreNew` faz do gatilho nada. O texto é provado por `TestTextoExigido`; que ela volta, só a próxima rodada do caso prova.
   - **Limite aceito:** um programa hostil da pessoa pode atrasar ou parar a atualização dos nomes enquanto roda (hosts preso, oplock no hosts, valor enorme no registro). Ele nunca ganha privilégio. O gatilho de cada minuto é para a tarefa voltar sozinha depois.
4. **Um UAC, na primeira vez.** O `install` eleva quando a tarefa está ausente ou parada, o hash do script aprovado (valor `sync` de `HKLM`, porque a pasta não é legível) difere do embutido no binário, ou a CA não está confiada. O que falta vai junto, numa elevação. Mudar um domínio depois não pede UAC.
   - **Nada que o usuário comum grava roda elevado.** O comando elevado (`scripts/elevate.ps1`) vai na linha de comando, por `-Command`, com até 2.000 caracteres contando os argumentos, conferido por teste. Ele só lê o texto do `setup.ps1` uma vez para a memória, confere o SHA-256 que veio na linha, calculado pelo devstack a partir do texto embutido no binário, e roda esses mesmos bytes. O `setup.ps1` então lê `sync` e `ca` do mesmo lugar, uma vez cada, confere cada hash e só então grava o que conferiu.
   - **Por que não um arquivo:** abrir um arquivo na pasta da pessoa seguiria um link dela até um servidor do atacante, e o Windows entregaria a ele a credencial NTLM do administrador que aceitou o UAC, antes de o hash ser conferido.
   - Quem grava a chave a apaga (o adaptador, M1-33): o `undo` não mexe nela. Se o `setup` está ausente (sessão fechada, outro perfil), é de outro tipo ou não confere, o motivo aparece na janela elevada por 20 s, sem resultado em `HKLM`, com código 1.
   - A pessoa pode fazer a chave dela apontar para outra. Por isso nenhum texto além do id do pedido, já validado, vai para erro, `status` ou janela.
   - Variáveis de ambiente que o .NET lê antes do script (`COR_PROFILER`) ficam fora do alcance dele: quem já controla o ambiente da pessoa que aceita o UAC contorna qualquer instalador.
   - O SID é resolvido **antes** de elevar, na conta da pessoa: o UAC pode ser aceito com a senha de outro administrador, e aí o registro do usuário atual seria o dele. O SID vai como argumento da tarefa.
   - `-ExecutionPolicy Bypass` no comando elevado e na ação da tarefa: o Windows de uso pessoal vem com `Restricted`. Vale só para aquele processo.
   - O resultado vem do valor `setup` de `HKLM`, cuja última linha é `EXIT=<código> <id do pedido>`, nunca do código de saída do `Start-Process`. Resultado de outro pedido não conta.
   - **Sem terminal, nunca eleva.** O item sai `action`, com o comando a rodar. Com terminal, a espera pela pessoa é de até 5 min; estourou ou recusou, `action`.
   - CA renovada: o script tira a anterior pela impressão guardada no valor `ca` de `HKLM`, e só ela. Tirar só a CA e desfazer tudo são modos do mesmo comando elevado.
   - **Implementado (M1-32); o que o Windows provou está em "Como é verificado":** `scripts/elevate.ps1` e `scripts/setup.ps1`. Depois do texto do `elevate.ps1` vêm, por posição e entre aspas simples: SID, SHA-256 do `setup.ps1`, modo (`install`, `untrust` ou `undo`), id, SHA-256 do `sync.ps1` e SHA-256 da CA. Os três modos usam o mesmo caminho. SHA-256 da CA vazio não mexe na CA. O tamanho, com os maiores valores, é provado por `TestComandoElevadoCabe`; a ordem "confere, depois roda", por `TestElevateConfereAntesDeRodar`; as recusas dos outros dois scripts, por `TestRecusas`, no texto.
   - O valor `ca` tem uma impressão SHA-1 em maiúsculas por linha. Durante a troca, ele lista a nova e a anterior, gravadas antes de mexer no repositório: queda no meio não deixa CA sem registro.
   - A pasta e a chave de `HKLM` nascem com permissão própria, sem herança. O que já existe passa pela mesma conferência de dono e permissão, também nos arquivos da pasta; o que a tarefa apagou entre a lista e a conferência é pulado. Se a chave é recusada, não há onde gravar o resultado: o motivo aparece na janela elevada por 20 s.
   - A tarefa anterior é apagada antes do registro, que não usa `-Force`: ele poderia manter a permissão de uma tarefa de mesmo nome criada por um usuário comum. Só o erro "não encontrada" conta como tarefa ausente; qualquer outro para o comando, também ao desfazer.
   - Desfazer tudo deixa o valor `setup`, que traz o resultado, e a pasta com o `hosts.anterior`, se houver.
   - **Implementado (M1-33); o que o Windows provou está em "Como é verificado":** `scripts/write.ps1`, que roda sem elevação na conta da pessoa. Os dados vão pela entrada padrão, em base64; ele grava `setup`, `sync` e `ca` no registro dela, abre a janela do UAC e apaga os três no fim, também quando falha. Depois dele roda o `read.ps1`, na mesma chamada.
   - **Quem espera a pessoa** (recusou, passou dos 5 min, sem terminal, ou já houve um pedido no mesmo comando) devolve `domain.ErrNeedsUser`, e nunca `host.ErrNoRoot`: o Linux já mudou, e a origem do recurso é a de quem mudou algo ([ADR 0010](0010-execucao-install-remove-ensure.md)). A dica do `app` é geral; o que fazer no Windows vai no detalhe do item (`TestSemAceite`).
   - **Heartbeat velho:** a máquina que acabou de acordar ainda mostra o de antes de dormir. Se só ele falta, o adaptador espera 7 s, mais que uma volta da tarefa, e lê de novo antes de elevar. Os limites do Go cobrem as esperas dos scripts (`TestTempos`).
   - **Outro erro do Windows** chega à mensagem só como número: o `NativeErrorCode`, ou o `HResult`. Ele vai pela saída, porque o código de saída passa pelo interop com 8 bits. O texto da exceção não sai (`TestNumeroDoErro`).
5. **O pedido não é confiável.** É o valor `request` do registro da pessoa, que ela grava. A primeira linha é `devstack-1 <id do pedido>`, com o id novo a cada gravação (`[a-z0-9-]{1,64}`); as outras são nomes. A tarefa roda como SYSTEM e por isso:
   - aceita só linhas que casam `\A[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test\z`, com `-cmatch`, no máximo 200 nomes e 64 KiB; qualquer outra linha recusa o pedido inteiro. Sem nome nenhum, o bloco sai;
   - o endereço é sempre `127.0.0.1`, escrito pelo script; o pedido não traz endereço;
   - lê o valor uma vez para a memória. Outro tipo ou mais de 64 KiB é pedido recusado; chave ou valor ausente, ou sessão fechada, é "sem pedido novo": o bloco fica, e o `heartbeat` segue;
   - **não instala CA.** O pedido não tem campo para isso. Se tivesse, um programa do usuário instalaria uma raiz confiável na máquina;
   - no arquivo hosts, os marcadores são pareados com rigor: dois blocos, começo sem fim ou fim sem começo recusam, sem escrever. O que está fora do bloco fica byte a byte, na mesma codificação. Mudou: `ipconfig /flushdns`.
   - O `status` é gravado de uma vez, com `heartbeat`, `id`, `code` e `error`. O mesmo conteúdo com id novo é aplicado de novo.
   - **Implementado (M1-32), e provado no Windows por `pedido_hostil`, `pedido_repetido`, `hosts_codificacoes` e `hosts_preso_e_cortado`:** `scripts/sync.ps1`. Todo o pedido é ASCII com `\n`, também na última linha; `\r`, linha vazia e nome com mais de 253 caracteres recusam (sem esse limite, uma linha de 64 KiB prenderia a expressão por minutos). A expressão do nome é provada por `TestNomeDoPedido`.
   - `code`: 0, aplicado, ou nenhum pedido ainda (`id` vazio); 1, pedido recusado, e não é tentado de novo; 2, o Windows não deixou aplicar, e cada volta tenta de novo. O `id` sai vazio quando o erro veio antes de ele ser lido. `heartbeat` é UTC, `AAAA-MM-DDTHH:MM:SSZ`.
   - O hosts é lido e gravado no mesmo lugar, com um só arquivo aberto, que não deixa outro gravar no meio. Se outro programa o segura, a volta falha e a próxima tenta de novo. Cada byte vira um caractere, então ANSI e UTF-8, com ou sem BOM, voltam idênticos; com byte zero (UTF-16, que o Windows não lê ali) é recusado. O atributo "só leitura" sai e volta. A cópia `hosts.bak`, na pasta aprovada, existe só durante a gravação; se ela sobra, a volta seguinte devolve o texto antigo quando o arquivo está cortado, ou a guarda como `hosts.anterior` se alguém o editou depois.
   - **Implementado (M1-33), e provado no Windows por `a1_m1` e `a2_antes`:** o `write.ps1` grava o `request` e espera até 30 s pelo `status` com o id do pedido. O código 2 ainda pode mudar, e a espera segue. Resposta de outro id não conta (`TestRespostaDoPedido`). Só os nomes do bloco do Linux vão no pedido, nunca o `localhost` nem o nome da máquina (`TestSoOsNomesDoBloco`).
6. **Interop:** `powershell.exe` por caminho absoluto, `/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe`, com `-NoProfile -NonInteractive -EncodedCommand`. O disco do Windows vem da montagem `drvfs` em `/proc/mounts`; se não é `C:` em `/mnt/c`, usa a que houver. No WSL 2 a montagem é do tipo `9p` com `aname=drvfs` nas opções; no WSL 1, do tipo `drvfs`: as duas valem.
   - A pasta atual de toda chamada é o disco do Windows, e nenhum arquivo é entregue por `\\wsl.localhost`: o PowerShell trava lendo de lá. A saída é forçada para UTF-8, com o progresso calado, e a resposta vem depois de um marcador próprio.
   - Texto de `.ps1` é só ASCII: o PowerShell 5.1 lê arquivo sem BOM como ANSI.
   - **Sem interop** (binfmt `WSLInterop` ausente ou `powershell.exe` não roda): no `check`, os itens do Windows saem `unverified`; o `install` para antes de aplicar qualquer parte do Windows, com o motivo.
   - **Implementado (M1-31 e M1-33), e provado no Windows por `a1_m1` e `sem_interop`:** o texto de cada chamada é um de três: `read.ps1`, a pausa de 7 s mais o `read.ps1`, e `write.ps1` mais `read.ps1`. O que muda nunca entra na linha (`TestDadosForaDaLinha`). A leitura traz também o valor `ca` de `HKLM`, para o `UntrustCA` só tirar a CA que o devstack pôs.
7. **Rede:** o modo NAT padrão do WSL 2 já entrega `127.0.0.1:443` do Windows à distro. **Firewall e `.wslconfig` não são tocados** até um caso do e2e falhar sem eles. Estão no escopo (D14); se o A1-M1 passar no runner, o condutor leva a pergunta ao operador em vez de escrever código sem consumidor. O nginx só entrega conteúdo a quem chega de `127.0.0.1` ([ADR 0028](0028-plataforma-linux-e-providers-do-m1.md)). O caso `a1_m1` provou no runner, em modo NAT, que o pedido do Windows chega assim, sem firewall nem `.wslconfig`. Outro modo de rede não foi provado.
8. **`Hosts` e `CATrusted`** no `wsl` só respondem sim se o Linux **e** o Windows estão certos. O lado Windows é lido do arquivo hosts de verdade, não do `status`.
   - O WSL recria o `/etc/hosts` da distro a cada início, e o bloco some. Ele também **não** traz os nomes do Windows: no job de 2026-12-29 o hosts do Windows tinha o bloco, e o arquivo refeito não tinha nome nenhum dele. O código público do WSL explica: com o túnel de DNS ligado, ele não copia o hosts do Windows. Dentro da distro, o `check` saía 1.
   - **A unit `devstack-hosts.service` repõe o bloco** a cada início, `oneshot`, antes do nginx, só neste adaptador. Ela roda `/etc/devstack/hosts.sh` (o `scripts/restore.sh`), com caminhos fixos e nenhum domínio na linha, sobre o bloco guardado em `/etc/devstack/hosts.bloco` (root, 0644). Com o bloco já no lugar, ou sem o guardado, não faz nada e sai 0; bloco pela metade ou com o fim antes do começo, no arquivo, ou pela metade no guardado, é erro, sem escrever. Se o `/etc/hosts` é um **link** e o bloco falta, a unit recusa: o link pode levar a uma pasta de outra conta, e o root escreveria onde ela mandasse. A cópia nasce ao lado do arquivo, em `/etc`, com nome novo (`mktemp`), e o modo do arquivo fica. O resto do `/etc/hosts` não muda. Num arquivo que é ponto de montagem, a troca falha com o arquivo como estava, e a unit sai com erro; o container, onde isso é comum, usa o `linux` (item 1). No WSL só acontece se a pessoa montar um arquivo ali.
   - O `EditHosts` guarda o bloco, o script e a unit antes de o `/etc/hosts` mudar, numa chamada de root só (`scripts/keep.sh`), e só quando algo falta. É um script próprio porque a gravação de root do `linux` não se alcança daqui: um adaptador não importa outro ([ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md)), e abrir uma interface só para isso custaria mais. Se ele para no meio, o que está na distro não é igual ao pedido, `Hosts` responde não, e o `install` seguinte guarda tudo de novo (`TestGuardaOBloco`). Bloco vazio tira os três, sem depender do `systemctl`. A pasta `/etc/devstack` tem de ser de root, sem escrita para grupo ou outros, porque o que está nela roda como root. Se o root falta depois de algo mudar (o bloco guardado, os nomes no Linux ou a espera pelo Windows), o erro não é `host.ErrNoRoot` (`TestGuardarFalhou`, `TestSemRootDepoisDeMudar`).
   - **Sem systemd** (`/run/systemd/system` ausente) a unit nunca rodaria: ela não é exigida nem instalada, e a que sobrou de antes sai no próximo `EditHosts` (`TestSemSystemd`). **Nessa distro os nomes locais somem a cada `wsl --shutdown`**, e o `install` os devolve. O `check` ainda não avisa isso: `Hosts` só devolve nomes, e uma nota pediria mudar o contrato.
   - No lado Linux, um nome está certo quando **qualquer** linha o aponta para `127.0.0.1` **e** a unit o repõe: instalada, igual, ligada, com o nome no bloco guardado (`TestHostsPedeAUnit`). A ordem antes do nginx e o alvo que a liga são do `TestTextoDaUnit`. Isso se vê nos arquivos, sem rodar o `systemctl`.
   - Os dois scripts rodam de verdade, em pasta temporária, no `TestHostsRestore` e no `TestHostsKeep` (`e2e/suite/windows_unit_test.go`), que o gate roda pelo `scripts/e2e-bootstrap_test.sh`. A unit num início de verdade só a próxima rodada do `a2_shutdown` prova.
   - `EditHosts` parte da união do bloco do Linux com o do Windows, então nenhum lado atrasado apaga o nome de outro projeto. **Implementado (M1-33):** a união é refeita com a leitura que vem depois da espera pela pessoa ou pela tarefa, em que outra distro pode ter posto um nome; o que está sendo removido não volta, e nome fora da regra não entra (`TestNomeDuranteAEspera`). O devstack não mexe no `/etc/wsl.conf`.
9. **CA no Windows é observada pela impressão digital** em `Cert:\LocalMachine\Root`. Nunca por `certutil -store`, que sai 0 sem o certificado.
10. **`macos`:** `macos.New() host.Platform`, em que todo método devolve `domain.ErrUnsupportedPlatform`.

O PowerShell, os scripts de shell e a unit moram em `internal/platform/wsl/scripts/` e entram no binário como constantes geradas (`scripts_gen.go`, por `TestScriptsGerados`: com `-update` ele escreve o arquivo na saída, porque teste de adaptador não grava no disco, e sem a opção compara os dois; o comando está no `doc.go`): `//go:embed` pede variável de pacote, que o L-AP2a recusa.

## Como entra

Primeiro commit da `m1/d14`: este ADR, que também autoriza o cabeçalho de código gerado (R3), a linha no índice e linhas nas regras `architecture` e `testing`. As fixtures de Windows só rodam no runner (ADR 0025, item 9).

## Como é verificado

No runner `windows-2025`: `a1_m1` (do `bootstrap.sh`, numa distro sem nada do devstack, ao cadeado visto do Windows, com o `devstack` do `PATH` de um shell novo e `curl.exe` sem `-k` usando o repositório de raízes), `a2_shutdown` (depois de `wsl --shutdown`, abrir a distro basta para o site responder em 60 s, o nome resolver dentro dela pelo `/etc/hosts` e o `check` sair 0), `pedido_hostil` (linha com `exemplo.com`, com endereço, valor de outro tipo e grande demais: o hosts não muda), `script_trocado` (usuário sem administrador, criado pelo caso, não grava em `%ProgramFiles%\devstack` nem põe ou tira certificado de `LocalMachine\Root`; valor do registro do usuário trocado entre o preparo e a elevação é recusado), `usuario_comum_pede` (esse mesmo usuário muda um nome só gravando o pedido), `pedido_repetido` (bloco apagado à mão volta com o mesmo pedido e id novo), `sem_interop`. O `e2e/windows/start.ps1` põe a política de execução em `Restricted` antes de começar. O `a2_shutdown` também pede o site de dentro da distro. O `bootstrap_sha_trocado` exige que o `bootstrap.sh` recuse o binário com outro SHA-256, sem instalar nada (ADR [0025](0025-harness-do-e2e.md), item 10).

**Implementado (M1-34; o bootstrap, M1-47)** em `e2e/suite/windows_*_test.go`. Outros casos medem o que os itens afirmam do Windows: `textos_no_51`, `sem_terminal`, `direitos`, `tarefa` (heartbeat e volta pelo gatilho de cada minuto), `hosts_codificacoes`, `hosts_preso_e_cortado`, `ca_no_windows`, `elevacao`, `chamada_morta`, `defender` e `desfazer`.

**O que o job provou em 2026-12-29** (Windows Server 2025 em inglês, PowerShell 5.1, WSL em modo NAT):

| Casos | Resultado |
|---|---|
| `a1_m1`, `a2_antes`, `sem_terminal`, `sem_interop`, `bootstrap_sha_trocado` | passaram: cadeado visto do Windows, domínio novo sem administrador, nada elevado sem terminal |
| `textos_no_51`, `direitos`, `pedido_hostil`, `pedido_repetido`, `hosts_codificacoes`, `hosts_preso_e_cortado`, `ca_no_windows`, `usuario_comum_pede`, `chamada_morta`, `defender`, `desfazer` | passaram; o Defender, com a proteção em tempo real ligada, não acusou nada |
| `tarefa` | caiu: a tarefa morta não voltou (item 3) |
| `a2_shutdown` | caiu: os sites responderam ao Windows, e o `check` saiu 1 dentro da distro (item 8) |
| `elevacao` | caiu por um número velho do caso: a linha mais longa, sem o SHA-256 da CA, teve 1.224 caracteres, e ele queria 1.900. Agora ele leva os seis campos e compara com o tamanho calculado do `elevate.ps1` |
| `script_trocado` | caiu porque a conta comum **abriu** `LocalMachine\Root` para gravar, e abrir não grava. Agora ele tenta pôr uma raiz e tirar a do devstack, e confere que as impressões não mudaram |

Os quatro que caíram foram corrigidos e **passaram** na rodada do merge do M1 (PR nº 2), no mesmo dia. Ficam com a pessoa, na A7: a janela do UAC (aceitar, recusar, deixar expirar), o Windows em português, a suspensão da máquina e a sessão interativa que sai e volta.

## Consequências

- O UAC aparece uma vez por máquina e a cada versão que muda o script.
- Uma tarefa do PowerShell fica viva o tempo todo, lendo o registro a cada 5 s. É o preço de nunca pedir UAC para mudar um domínio.
- Uma distro por conta do Windows: duas distros com devstack têm CAs diferentes e pedem UAC uma depois da outra. Os nomes não se perdem, pela união do item 8.
- O runner não tem prompt de UAC; o caminho real fica com a A7.
- Um programa do usuário ainda pode apontar qualquer nome `.test` para a própria máquina. É o alcance aceito.

## Alternativas descartadas

- **CA em `CurrentUser\Root`:** abre uma caixa de confirmação a cada mudança e não vale para serviços.
- **Tarefa que instala a CA pedida:** é a falha do motor antigo com outro nome.
- **Tarefa sob demanda:** sem permissão própria, só um administrador a inicia. No runner, que é administrador, o e2e passaria e a máquina de uma pessoa falharia.
- **Hash do script guardado ao lado dele, conferido pela tarefa:** quem troca um troca o outro; a proteção é a permissão da pasta.
- **`generateHosts=false` no `/etc/wsl.conf`:** muda como a distro inteira resolve nome, por causa de um bloco.
- **Contar com a cópia dos nomes do Windows no `/etc/hosts`:** era o desenho anterior; com o túnel de DNS, o WSL não os copia.
- **Reinício do Agendador (`-RestartCount`):** não trouxe de volta a tarefa morta.
- **UAC a cada mudança de domínio:** as pessoas passam a aceitar sem ler.

## Em aberto

Nenhum item.
