# 0028. Porta `Platform`, adaptador `linux` e os providers do M1

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Cumpre o que o [ADR 0009](0009-contrato-de-plataforma.md) deixou para o primeiro adaptador.
- **Origem:** escopo v2, D13, D14 e "Na abertura do marco, o ADR de site"; ADRs 0003, 0008, 0010 e 0026. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

O M1 leva um projeto-fixture com site estático e redis do zero ao cadeado. Os providers precisam instalar pacote, subir serviço, gravar em pastas do sistema e confiar numa CA, sem conhecer apt, systemd nem caminho absoluto. O processo comum não escreve em `/etc`.

## Decisão

### 1. A porta

`domain` ganha `PlatformID` (`PlatformLinux = "linux"`, `PlatformWSL = "wsl"`, `PlatformMacOS = "macos"`, com `Valid()`) e `ErrUnsupportedPlatform`. `internal/host` ganha:

```go
// ReadPlatform observa. É o que check e prod recebem.
type ReadPlatform interface {
	ID() domain.PlatformID
	Package(ctx context.Context, name string) (PackageState, error)
	Service(ctx context.Context, id string) (ServiceState, error)
	Site(ctx context.Context, id string) (SiteState, error)
	SitePaths(id string) (cert, key string) // o provider cita os caminhos no .conf sem conhecê-los (L-ABS)
	CATrusted(ctx context.Context, certPEM []byte) (bool, error)
	Hosts(ctx context.Context) ([]string, error) // só os nomes do bloco do devstack
	CanTraverse(ctx context.Context, dir string) (bool, error)
}
type Platform interface {
	ReadPlatform
	RefreshPackages(ctx context.Context) error // atualiza as listas de pacotes, no máximo uma vez por execução
	InstallPackage(ctx context.Context, name string) error
	InstallService(ctx context.Context, id string) error
	StartService(ctx context.Context, id string) error
	RemoveService(ctx context.Context, id string) error // para e desabilita; não desinstala
	WriteSite(ctx context.Context, id string, f SiteFiles) error
	RemoveSite(ctx context.Context, id string) error
	TrustCA(ctx context.Context, certPEM []byte) error
	UntrustCA(ctx context.Context, certPEM []byte) error
	EditHosts(ctx context.Context, add, remove []string) error // a união com o que já está no bloco é do adaptador
	AllowTraverse(ctx context.Context, dir string) error
}
type PackageState struct{ Installed bool; Version string }
type ServiceState struct{ Installed, Enabled, Active bool; Version, Candidate string } // Candidate: a versão que seria instalada
type SiteState struct{ Exists bool; Conf, CertPEM []byte }
type SiteFiles struct{ Conf, CertPEM, KeyPEM []byte }
```

`ReadPorts` e `Ports` ganham `Platform` (de leitura e completa), `Clock`, `Data string`, a pasta de dados do usuário (`$XDG_DATA_HOME/devstack`), e `Home string`, a pasta pessoal. O `cmd` resolve as duas.

`internal/testkit` ganha `NewPlatform(id domain.PlatformID) *Platform`, que implementa `host.Platform` em memória, `(*Platform).ReadOnly() host.ReadPlatform` e `(*Platform).Fail(method string, err error)`, que faz o próximo uso daquele método falhar. O harness de contrato preenche as portas com ele.

**`RefreshPackages`** existe porque a `Candidate` sai das listas de pacotes, que num sistema novo estão vazias, e observar não as atualiza: seria mudar o host. Quem aplica a chama antes de comparar a candidata com a faixa pedida. A vez é a mesma do `InstallPackage`: quem chama os dois atualiza uma vez só. A que falhou é erro e não conta como feita. No fake, `(*Platform).StaleLists()` deixa as listas vazias, e a candidata só aparece depois do `RefreshPackages` ou de uma instalação; `(*Platform).Refreshes() int` conta as chamadas.

### 2. Adaptador `linux`

`linux.New(p host.Ports) host.Platform`, `linux.NewRead(p host.ReadPorts) host.ReadPlatform`, `linux.Observations() []domain.Observation` e `linux.Probe(ro host.ReadFS, goos string) bool`. O `cmd` monta o `ReadExec` do adaptador com a declaração dele, separado do de cada provider: quem observa por meio da plataforma não ganha os comandos dela.

**Implementado (M1-LIGA):** o `cmd` escolhe o adaptador pelo `linux.Probe`, com `runtime.GOOS` (`TestPlatformAdapter`), e `check` e `install` rodam sobre ele (`TestBinarioPlataforma`, com programas de mentira). No WSL, o `cmd` monta o `wsl` sobre o `linux` ([ADR 0029](0029-plataforma-wsl.md)). O devstack que os testes abrem tem um `PATH` de uma pasta só, e dos programas da máquina alcança só o que o teste liga ali por nome: `git` sempre, `mv` e `sleep` onde o teste precisa (`TestBinarioIsoladoDaMaquina`). O teste que esquece o sandbox para em armadilhas, que vêm na frente do `PATH` do processo de teste, e a suíte falha (`TestSuiteAtrasDasArmadilhas`, `TestSuiteComArmadilhaTocada`).

| Área | Como observa | Como aplica |
|---|---|---|
| Pacote | `dpkg-query -W -f=${db:Status-Status} ${Version}\n -- <nome>`, com o `\n` que separa as arquiteturas do mesmo pacote; código 1 é "não instalado", e o que ficou pela metade também não conta | `apt-get update --error-on=any` uma vez por execução, em que a falha de rede passageira também é erro e não gasta a vez; `apt-cache policy -- <nome>`, que tem de mostrar uma candidata no nome exato, porque o `install` lê `nginx+` como o nginx e `libc6.dev` como expressão regular; e `apt-get install -y --no-install-recommends -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold -- <nome>`, como root, com `DEBIAN_FRONTEND=noninteractive` por `env` no argv de root; limite de 10 min |
| Serviço | `systemctl show <unit> --property=LoadState,UnitFileState,ActiveState` a versão do pacote e, se não está instalado, a candidata de `apt-cache policy` | instala o pacote; `systemctl enable --now` |
| Site | lê os três arquivos por `ReadFS`, menos a chave | grava e recarrega o nginx |
| CA do sistema | compara `/usr/local/share/ca-certificates/devstack-local.crt` e procura o certificado em `/etc/ssl/certs/ca-certificates.crt` | grava e `update-ca-certificates` |
| Hosts | bloco `# devstack:begin` … `# devstack:end` do `/etc/hosts` | `EditHosts` lê o bloco, soma `add`, tira `remove` e reescreve só o bloco, com `127.0.0.1`; bloco vazio some |
| Travessia | `getfacl -cp <pasta>`; nunca `test`, que o uutils responde sem olhar ACL | `setfacl -m u:www-data:x <pasta>` |

- **Serviços conhecidos**, numa função com tabela fechada: `redis` → pacote `redis-server`, unit `redis-server.service`; `nginx` → `nginx`, `nginx.service`. Outro id é erro. O `catalog/` em TOML nasce no M3, com o terceiro consumidor.
- **Versão:** tira a época (`5:`) e o que vem depois do primeiro `-` ou `+`; o resto vai ao `ParseVersion`.
- **Configuração editada:** o pacote removido pode ter deixado em `/etc` um arquivo que a pessoa mudou. Sem as duas opções `--force-conf*`, o dpkg pararia para perguntar, sem terminal; com elas, fica o arquivo da pessoa.
- **dpkg cortado no meio** (M1-REPARO): quando o dpkg morre desempacotando, ele deixa anotações em `/var/lib/dpkg/updates`, e o apt recusa todo `install` até alguém rodar `dpkg --configure -a`. O adaptador roda esse comando sozinho, como root, uma vez, e repete o mesmo `apt-get install`, uma vez (`TestAptConsertaDpkg`; no container, `install_cortado_no_apt/unpacking`).
  - **Só com a recusa exata:** o `apt-get install` saiu 100, e a última linha não vazia do stderr começa com `E: dpkg was interrupted`. O script de um pacote pode escrever a mesma frase, mas aí o apt fecha com `E: Sub-process …`, e nada dispara. O `LC_ALL=C` da chamada fixa o idioma. Trava ocupada, limite e falta de sudo também não disparam. Só o `install` chega a ele: o `Observe`, e com ele o `check`, não roda `apt-get install`. Cancelado, o passo seguinte não roda.
  - **O que ele muda:** `dpkg --configure -a` configura todo pacote desempacotado que esperava, também o que não é do devstack, e roda os gatilhos pendentes. Leva o mesmo ambiente e as mesmas opções do `install`, `--force-confdef` e `--force-confold`: não pergunta, e fica o arquivo de configuração que a pessoa mudou.
  - **O que ele não cobre:** ele não termina o desempacotamento. O pacote que morreu ali continua pela metade, e quem o desempacota de novo é o `apt-get install` repetido, se for o pedido ou uma dependência dele. Pacote de outra instalação que ficou assim, script de pacote que falha e dependência quebrada continuam com a pessoa: o erro diz o passo que falhou e manda rodar `sudo dpkg --configure -a`. Não há terceira tentativa.
  - **Conserto em erro:** se o `dpkg --configure -a` roda e sai com código diferente de zero, o `install` se repete mesmo assim. O erro pode ser de um pacote que depende do que ficou pela metade, e o apt já está destravado. Se a repetição passa, passou; se falha, o erro traz os dois passos. Limite, cancelamento e comando que não rodou param antes da repetição.
  - **Tempo:** cada passo tem o limite de 10 minutos dele. Com o conserto são até três, e o pacote pode levar 30 minutos, fora o `apt-get update`.
  - **O que o usuário ainda não vê:** quando o conserto dá certo, nada na saída o conta. A porta `InstallPackage` só devolve erro; dizê-lo pede mudar a porta, e fica para o M3.
- **Gravar como root:** o conteúdo passa por um temporário na pasta da pessoa. Outro processo dela pode trocá-lo, também por um link para um arquivo que só root lê; por isso ele não vai direto ao destino. Na ordem, tudo como root menos o passo 4:
  1. `/etc/devstack` (0755) e `/etc/devstack/.novo` (0700) nascem, se faltam, por `install -d -m <modo> -o root -g root`, uma por vez, para a umask não mudar o modo; a que existe não muda de modo nem de dono;
  2. `stat -c %F:%a:%u -- /etc/devstack /etc/devstack/.novo`, a cada gravação: as duas têm de ser pasta de verdade e de root, a primeira sem escrita para grupo ou outros, a segunda com os nove bits em 0700 (o setgid herdado vale). Se não, erro que diz o que consertar, antes de qualquer cópia;
  3. cada pasta que falta até o destino nasce 0755, como no passo 1;
  4. o conteúdo vai para `<Data>/tmp/<nome>`, 0600, sem root. O `<nome>` é `root-` e os primeiros 32 dígitos do SHA-256 do caminho do destino: único por destino e de tamanho fixo;
  5. `install -m <modo> -o root -g root -- <Data>/tmp/<nome> /etc/devstack/.novo/<nome>`. Ali só root vê a cópia antes da conferência: o `install -D` do uutils, por exemplo, cria o arquivo 0644 e só depois aplica o modo;
  6. `sha256sum` dessa cópia, comparado com o conteúdo pedido: diferente é erro, e o destino fica como estava;
  7. `mv -fT` da cópia para o destino, por rename.

  O temporário e a cópia saem sempre, também no erro e no cancelamento. A chave do site é 0600 de root: só o mestre do nginx a lê.
- **Caminhos do site:** `/etc/nginx/sites-enabled/zz-devstack-<id>.conf`, `/etc/devstack/sites/<id>.crt` e `.key`. O `zz-` faz o nginx ler o arquivo por último: sem nenhum `default_server`, o primeiro servidor lido vira o padrão da porta, e o site da pessoa deixaria de responder por IP e por `localhost` (M1-PROD, `TestSiteLidoPorUltimo`).
- **Ordem da troca do site** (`TestWriteSite`, `TestWriteSiteReprovado`, `TestSiteMorre`, `TestSiteMorreEMudaDePlano`): primeiro saem as sobras de uma operação que morreu. O nginx tem de estar de pé e, com certificado, a 443 não pode ser de outro. Nasce a marca `/etc/devstack/sites/<id>.pendente`; os três arquivos anteriores vão, como cópias `.antes`, para `/etc/devstack/.novo`, o `.conf` primeiro; entram o certificado, a chave e, por último, o `.conf`; `nginx -t` e reload; saem as cópias e a marca. Com a marca no disco, `Site` devolve o site sem o `.conf`, e a gravação seguinte apaga o conjunto pela metade em vez de guardá-lo. Na remoção, o `.conf` sai primeiro, e o par só depois do reload (`TestRemoveSite`).
- **Sobras:** no começo de cada operação de site e no fim de cada gravação como root, os arquivos ocultos e os `root-*` de `<Data>/tmp` são apagados; a pasta é só do devstack, e o `install` tem a trava (`TestSiteTemporarioDoFS`).
- **Hosts no lugar** (`TestEditHosts`, `TestEditHostsLink`, `TestEditHostsMorre`): quando o `/etc/hosts` é ponto de montagem, como num container, ou link, o rename não serve. O texto novo vai para `/etc/devstack/hosts.novo`, o antigo para `/etc/devstack/hosts.antes`, o `cp` escreve por cima e o arquivo é relido; as cópias saem, `hosts.antes` primeiro. Cópia que sobrou é acertada no começo da execução seguinte, e só vale se é arquivo comum de root, sem escrita de outros (`TestEditHostsCopiaEstranha`). Com `hosts.antes` presente, `Hosts` devolve vazio, sem erro, para o provider pedir os nomes de novo.
- **CA do sistema:** a comparação é pelo certificado, não pelo texto (`TestCAOutroTexto`), e `TrustCA` recusa certificado que não é de CA (`TestTrustCANaoCA`).
- **Travessia:** `AllowTraverse` recusa link, que o `setfacl` de root seguiria (`TestAllowTraverse`).
- **Travessia sem o `getfacl`** (M1-ACL): ele e o `setfacl` são do pacote `acl`, que não vem no Ubuntu. Quando o `getfacl` não chega a rodar e o `dpkg-query` diz que o `acl` não está instalado, `CanTraverse` responde "ainda não atravessa", sem erro: um erro pararia o `install`, que é quem põe o pacote. O resto continua erro: o limite estourado, o cancelamento, o código diferente de zero, a saída ilegível, o `getfacl` que não roda com o pacote instalado e o `dpkg-query` que falha (`TestCanTraverseSemOPrograma`, `TestSiteGetfaclQueFalha`). A decisão é pelo pacote, e não pelo texto do erro, porque o `Exec` não tem um erro próprio para "o programa não existe".
- **Nginx:** depois de gravar, `nginx -t` como root. Se reprova, o adaptador repõe o `.conf`, o certificado e a chave anteriores (ou apaga os novos), e devolve o erro com o texto do `nginx -t`. Só depois, `systemctl reload nginx`. O reload volta antes de o nginx trocar os processos (medido, de 17 a 53 ms), e o pedido seguinte receberia o certificado anterior. Por isso o adaptador anota os filhos do processo principal antes do reload (`/run/nginx.pid` e `/proc/<pid>/task/<pid>/children`) e espera depois dele, por até 15 segundos, até cada um ter sumido ou dizer "is shutting down" no `cmdline`, quando já não aceita conexão. Uma conexão longa não segura a espera. Se no fim do prazo um processo antigo, lido com certeza, ainda aceita conexão, o nginx recusou a configuração nova, o que o `nginx -t` e o `systemctl reload` não contam: é erro, com o caminho do log e o `systemctl restart nginx` a rodar, e o site continua pendente para o `install` seguinte. O que não dá para ler e o cancelamento encerram a espera sem erro (M1-PROD, `TestReloadEspera`, `TestSiteReloadRecusado`).
- **Unit parada por fora:** `systemctl is-system-running` pode dizer `degraded` com tudo o que é nosso de pé; nunca exigir `running`.
- **Porta 443 com outro dono:** `ss -Hltnp sport = :443` como root, em todo caminho que sobe o nginx: antes de instalar o pacote, por `InstallPackage` ou `InstallService`, porque instalar já o sobe, e antes de cada `systemctl enable --now` do que já está instalado. Ocupada por processo que não é o nginx: erro com o nome dele. Sem processo visível, o erro diz que é de fora deste sistema. O `WriteSite` com certificado confere a 443 outra vez: com ela de outro, o `nginx -t` passa e o site não sobe (`TestWriteSiteRecusa`).
- **Privilégio:** toda aplicação usa `Call.Root`. O produto não instala regra de sudoers no M1; no M3, o `ensure` sem terminal vai precisar de uma, com ADR.

### 3. Providers

| Provider | ID | `Spec` observado | Aplica | Remoção |
|---|---|---|---|---|
| `package` | nome apt | vazio | `create` instala | não remove (`RemovalNever`): pacote pode ser de outro (ADR 0008) |
| `service` | `redis`, `nginx` | `min`, `below` ou `version`; `run` | `create` atualiza as listas, recusa a candidata que falta ou está fora da faixa, sem instalar, e senão instala e sobe; `start` habilita e sobe; `rewrite` é erro "a versão instalada (X) está fora da faixa; o devstack não migra versão" | testada: para e desabilita |
| `ca` | `local` | vazio | `create` gera e confia | testada: tira a confiança e apaga |
| `site` | domínio | os atributos do pedido | `create` e `rewrite` gravam | testada: tira o `.conf`, o certificado e o nome do hosts |
| `tool` | `node` | `min`, `below` ou `version` | mise | não remove |

- **Candidata do `service`:** sem o serviço instalado, o `create` sempre chama `RefreshPackages` e lê a candidata de novo: a vazia pode ser só lista por baixar, e a velha não é a que o apt instalaria. Vazia outra vez é erro, "o repositório do sistema não tem o pacote deste serviço". O `Observe` não atualiza nada, e candidata vazia nele não é erro (`TestServicoListasNovas`, `TestServicoListasVazias`).
- **CA:** ECDSA P-256, 10 anos, `CN=devstack local CA`, `MaxPathLen` 0, só `keyCertSign` e `cRLSign`, e **restrição de nome a `.test`** (`PermittedDNSDomains`, crítica): se a chave vazar, ela não assina um domínio real. Fica em `Data/ca/`: `ca.crt` 0644 e `ca.key` 0600, a pasta 0700. Existe só se os dois arquivos existem, são um par e o host confia; vencimento em menos de 90 dias é "não existe". A restrição foi medida: o OpenSSL aceita `a.test` e recusa `exemplo.com` assinado pela mesma CA. A restrição também exclui todo endereço IP, IPv4 e IPv6 (`TestCARestrita`). Com o relógio antes do começo da CA, o `Observe` e o `create` devolvem erro (`TestCARelogioAtrasado`). Com a pasta `Data/ca` aberta a outros usuários, o `Observe` diz "não existe", e o `create` devolve erro sem gravar chave (`TestCAPastaAberta`).
- **Troca da CA (M1-LIMPEZA-GO2):** `ca.previous` 0644, também em `Data/ca/`, guarda as CAs em que o host ainda pode confiar.
  - **Nasce** antes da chave nova, só quando a CA criada substitui outra, e **some** quando a troca termina ou na remoção. Enquanto ele está lá, a troca está aberta e a CA "não existe": o `create` seguinte a termina.
  - **Ordem:** `TrustCA` da nova, só se o host não confia nela; `UntrustCA` de cada anterior; `TrustCA` da nova outra vez. O que já está feito não pede administrador: a troca comum é um pedido só no Windows, e a elevação que morreu entre pôr a nova e tirar a velha custa dois `install`, com um pedido em cada (`TestRetomadaDaCA`).
  - **"Desconhecida"** é a anterior sem certificado legível: há chave sem certificado, certificado que não se lê, `ca.previous` sem o certificado da nova, ou um `ca.previous` que já o dizia. O `create` tira e repõe a nova, para o `TrustCA` trocar o que houver; até ele terminar, a remoção é recusada e manda rodar `devstack install`.
  - **Limite:** sem `ca.crt`, `ca.key` e `ca.previous`, com a pasta ou sem ela, a criação é a primeira, e a remoção não sabe de CA nenhuma. Se o host ainda confiava numa, o `TrustCA` da criação costuma trocá-la, mas uma criação ou remoção que pare antes disso não avisa que ela ficou.
  - **Limite:** a CA nova que a pessoa importou à mão no Windows não sai na remoção: o adaptador só tira a que o devstack pôs.
- **Certificado do site:** ECDSA P-256, 397 dias, `serverAuth`, com o domínio e os aliases em SAN. Renova (o `Observe` devolve `cert = "vencendo"`, que leva a `rewrite`) com menos de 30 dias, SAN diferente ou assinado por outra CA.
- **`site` compara o `.conf` inteiro** com o que ele geraria. Igual: devolve os atributos do pedido. Diferente: devolve `conf = "diferente"` e não os atributos, o que leva a `rewrite`.
- **Template `static`:** `listen 80` e `listen 443 ssl`, sem IPv6 (o hosts só aponta para 127.0.0.1), `http2 on`, `server_name`, `root`, `index index.html`, `try_files $uri $uri/ =404`, `location ~ /\.` negado, log na pasta padrão. `redirect` acrescenta o servidor da 80 com 301; `both` serve nas duas; `off` só na 80 e sem certificado. O texto põe `root` entre aspas, e o caminho só leva letras, marcas, números, espaço e `/._-+@,=~()` (`TestSiteTodoCaractere`). O `config` recusa `root` do TOML com parte que começa por ponto (`TestLoadRootHidden`).
- **O que o provider `site` recusa e confere:** a raiz que é a pasta pessoal ou está acima dela, o link no caminho até a raiz (os de dentro dela o nginx segue, de propósito) e a raiz fora da pasta pessoal que o `www-data` não atravessa: ali o devstack não muda permissão (`TestSiteRaiz`, `TestSiteRaizDeFora`). O `Observe` confere o `.conf`, o certificado, os nomes no hosts, a raiz e a travessia. **Limite:** o provider só soma nomes ao bloco do hosts, e a remoção do site tira só os nomes do pedido atual: o alias que saiu do TOML fica no bloco também depois dela. Ele não usa `domain.Secret`: a chave só vira bytes para a gravação.
- **Escuta e acesso do site** (M1-PROD): a escuta é em todos os endereços. Com `listen 127.0.0.1:80`, o nginx só procuraria naquele endereço os sites que o escrevem igual, e o da pessoa e o padrão do Ubuntu, que escutam em `80`, parariam de responder. O servidor que entrega arquivo tem `allow 127.0.0.1` e `deny all`, que valem no `location /`; o dos arquivos com ponto nega a todos. A rede local recebe 403 e, na 80 do `redirect`, o 301, porque o `return` responde antes da regra de acesso; o conteúdo, nunca (`TestSiteAcesso`). O `default_server` da pessoa continua a responder pelos nomes que não são de ninguém; sem nenhum, o nginx dá esse papel ao primeiro servidor que lê, e o do devstack é lido por último. O nginx não troca uma escuta em `127.0.0.1:443` por uma em `443` no reload, porque a antiga ainda segura a porta: quando a 443 só estava aberta no 127.0.0.1, por um site da pessoa ou pelo `.conf` antigo do devstack, o `install` falha e pede um `systemctl restart nginx`. **Limite:** um site da pessoa com `listen 127.0.0.1:443` ou `127.0.0.1:80` recebe todo pedido a esse endereço, também o do nome do devstack, e o `install` sai 0 depois do restart (`caseReloadRefused`, em `e2e/suite/repair_test.go`). O conserto fica para um cartão próprio.
- **O site pede o pacote `acl`** (M1-ACL): todo `[sites.*]` pede `package/acl`, junto do nginx e da CA, porque a travessia usa o `getfacl` e o `setfacl` dele. Sem isso, o `validate` aprovava o projeto, e o `install` instalava o nginx, confiava na CA e só então parava no site. O plano aplica pacote antes de site. Declarar o `acl` também na chave `apt` vale, e é um recurso só. O pacote que sai depois é reposto pelo `install` seguinte (`TestSitePedeOACL`).
- **ACL da raiz:** travessia (`x`) do `www-data` em cada pasta de `Ports.Home` até a raiz do site, uma a uma, só onde falta. O conteúdo já é legível no umask padrão; o que não for aparece no e2e como 403 e é do projeto.
- **`tool` e o mise:** versão v2026.12.14, `mise-v2026.12.14-linux-x64.tar.gz`, SHA-256 `96d3df4db1da424866732d9b0c1b7341b9ecc7b8e683268b301369e7bd8321a3`; o binário é `mise/bin/mise` no pacote. Baixa com `curl -fsSL --retry 2 --proto =https` para a memória, confere o hash em Go antes de extrair e põe em `Data/bin/mise`. O download tem um prazo só, de 10 minutos, e repete em dois níveis (M1-REPARO, `TestDownloadQueCai`). O `--retry 2` do `curl` repete a resposta 429 ou 5xx, com a espera dele; com o `-f`, essa resposta não deixa corpo no stdout. O resto que falha, como a conexão que cai no meio, o `curl` não repete (medido no 8.18): quem repete é o Go, até três chamadas ao todo, com 2 segundos entre uma e outra. Cada uma começa do zero, e o pedaço é descartado. O código 22, erro HTTP, não volta ao laço; nenhuma tentativa começa depois do prazo ou do cancelamento, e o erro é o da última que rodou. O `--retry-all-errors` ficou de fora: ele junta no stdout o pedaço cortado e o pacote inteiro. O runtime entra com `mise install node@<min>`. Observar é `mise ls --installed --json node` (lista as versões) e, na maior que cabe na faixa, `mise exec node@<versão> -- node --version`: observar confere que roda. As chamadas que só olham desligam as duas gravações que o mise faz no cache dele, porque o `check` mudaria o host: a limpeza, por sorteio, em cerca de 1% das chamadas (`MISE_CACHE_PRUNE_AGE=0s`), e o `latest-version.releases-v1`, que o `mise --version` regrava, também sem rede, quando falta ou tem mais de um dia (`MISE_DISABLE_UPDATE_WARNING=1`). O `mise install` continua a limpar (M1-PROD, `TestAmbienteDoMise`). Toda chamada ao mise leva as pastas dele dentro de `Data/mise`, `MISE_NODE_DEFAULT_PACKAGES_FILE` num arquivo que não existe, `MISE_NO_CONFIG=1` e `MISE_YES=1`; as que só olham levam também `MISE_OFFLINE=1` e `MISE_AUTO_INSTALL=0`. No arm64, erro "arquitetura não suportada". Os quatro comandos foram medidos em 2026-12-23, com a versão e o hash acima.
- **Ativação do mise:** bloco gerenciado, de `# devstack:begin mise` a `# devstack:end mise`, no `~/.bashrc` e, se existir, no `~/.zshrc`. É um texto só para o bash e o zsh: se o mise está lá, acrescenta `<Data>/mise/installs` ao `MISE_SHARED_INSTALL_DIRS` e roda o `activate` do shell; sem o mise, ou noutro shell, não faz nada (`TestBloco`, `TestAtivacao`, `TestBlocoNoShell`). Com `<Data>` dentro da pasta pessoal, o texto usa `$HOME`. `<Data>` com `:` ou caractere de controle é recusado (`TestPastaDeDadosComDoisPontos`). Só o bloco é do devstack; sem quebra de linha no fim do arquivo, acrescenta uma antes. Dois blocos ou bloco sem fim: erro, sem tocar no arquivo (`TestArquivosDoShell`, `TestArquivoDoShellRecusado`). O texto é dado em Go, não shell do repositório: o L-EVAL não o vê.
- **Limite:** `MISE_SHARED_INSTALL_DIRS` vence o `shared_install_dirs` do `config.toml` da pessoa. Quem usa essa chave no arquivo precisa pôr o valor na variável antes do bloco.

### 4. e2e no container

O container ganha um segundo usuário, `dono`, com `NOPASSWD: ALL`, no papel de quem configura a própria máquina. O usuário `devstack` continua sem sudo, e o caso `sudo_negado` continua com ele. É uma diferença do [ADR 0012](0012-estrategia-de-testes.md), que só previa regras instaladas pelo produto: elas chegam no M3, e serão provadas com o `devstack`. O `run.sh` roda a suíte em três rodadas: a do `devstack`, com `DEVSTACK_E2E_ENV=container`, e duas do `dono`, com `container-dono`, a dos casos e a do bootstrap, esta num container novo só dela (ADR [0025](0025-harness-do-e2e.md), item 10). **Implementado (M1-26)** em `e2e/linux/run.sh`; as três rodadas são conferidas por `scripts/e2e-linux_test.sh`.

A fixture declara no `apt` o `zip`, que a imagem não traz, para provar a chave. O `acl` ela não declara: se o site deixar de pedi-lo, o `site_com_cadeado` falha (M1-ACL). Ele confere, na partida, que a máquina não tem nenhum dos dois.

## Como entra

Primeiro commit da `m1/d13`: este ADR, a linha no índice, e as regras `providers` (porta, privilégio, "o Observe responde nos termos do pedido"), `architecture` e `testing`. O L-PLAT passa a ver as constantes de `PlatformID` no cartão M1-28, como o ADR 0009 manda. O `gatelint` está no teto de 1.500 linhas: o cartão ganha as linhas simplificando, sem subir o teto.

**O que fica para o M3, sem consumidor no M1:** o lock do host com a versão de cada serviço (só há uma versão por serviço no repositório da distro) e a espera e o token da trava (`ensure`).

**Plataforma não suportada:** `ErrUnsupportedPlatform` vira item `unverified`, "plataforma não suportada", e o comando sai 2 antes de qualquer efeito (D05-87). Vale para `check` e `install`, com um item só, que leva o nome do comando, antes da trava, do `HOME`, da pasta dos dados e de ler o projeto, também quando nenhum tipo pedido usa a plataforma; só o erro de uso da linha de comando vem antes. `validate` e `project` não precisam do adaptador (`TestSemPlataforma`, `TestSemPlataformaVemAntes`).

## Como é verificado

- **No `go test`, sem mudar o host:** o contrato de provider (`testkit`) e os testes de cada um rodam contra o fake da `Platform`, e os do adaptador `linux`, contra um disco e um `Exec` falsos. Não há contrato fake × real por provider: quem encontra a divergência do fake é o e2e.
- **No container, com o binário e o sistema reais:** o que o usuário vê, caso a caso. A lista é a do código: `containerCases` (`e2e/suite/container_test.go`), sem sudo, e `containerDonoCases` (`e2e/suite/dono_test.go`), com sudo. Entre eles estão os que o plano pede: `check_nao_muda_o_host` (A11, parte 1) e `install_interrompido` (A18).

## Consequências

- Cada área nova da plataforma cresce a porta por ADR.
- O `install` instala o nginx da distro inteiro; o site `default` dele fica, e só responde a nome que não é nosso.
- A CA entra só no repositório do sistema. Um navegador que roda dentro da distro e usa o repositório NSS (Chromium, Firefox) não confia nela; o do Windows confia. Entra com o primeiro projeto que rodar teste de navegador na distro.
- A CA com restrição de nome não serve para domínio fora de `.test`. É o que se quer.

## Alternativas descartadas

- **`SetHosts` com a lista inteira:** quem chama teria de ler antes o bloco. No WSL, um lado atrasado faria sumir o nome de outro projeto.
- **mkcert:** decidido contra na tabela de decisões por padrão.
- **`tee` com sudo para gravar:** arquivo truncado se morre no meio, e conteúdo no stdin de root.
- **Provider falando com apt e systemd:** é o que o ADR 0009 proíbe.
- **Regra de sudoers já no M1:** sem consumidor; o `install` tem uma pessoa no terminal.

## Em aberto

Nenhum item.
