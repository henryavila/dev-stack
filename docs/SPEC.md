# devstack — objetivos e não-objetivos

Leitura humana. As decisões completas, a arquitetura e os marcos estão no escopo vigente, indicado no `CLAUDE.md`. Este documento diz o que o produto é, o que ele não é e como a CI recusa o que ele não é.

**Estado:** marco M0, a fundação. Nada do produto está implementado ainda; os objetivos abaixo descrevem o alvo. O que já roda são os verificadores do gate, inclusive o dos não-objetivos.

## Objetivos

- **Uma CLI de plataforma de desenvolvimento**, pública, para um time pequeno e o seu operador.
- **Cada repositório declara o que precisa** em `.devstack/devstack.toml`. O `devstack` instala no host a união do que os projetos registrados pedem mais o que o perfil pessoal de cada dev seleciona.
- **Configura sites com TLS, serviços e workers** a partir dessa declaração, com uma CA local por máquina.
- **Replica segredos** do time e pessoais por um cofre age, com uma chave por pessoa.
- **Nativo no host.** A plataforma de desenvolvimento a provar primeiro é o WSL (Ubuntu). O adaptador `linux` vai existir porque o `wsl` é feito sobre ele, e o preflight de produção vai usá-lo só para observar um servidor.
- **Previsível:** desejado, observado, plano e aplicar. O plano é puro e testável sem máquina, e cada ação declara o seu efeito.
- **Uma funcionalidade só entra quando um consumidor real precisa dela**, e chega com o teste de ponta a ponta que prova essa necessidade.

## Não-objetivos

Cada não-objetivo tem um sinal que a CI recusa, conferido por `scripts/check-nongoals.sh` com a tabela `scripts/nongoals/rules.txt`. A regra citada é o identificador que o verificador imprime em cada achado (`caminho:linha: [regra] ...`). Onde não há sinal mecânico honesto, isto está dito, e o não-objetivo fica com a revisão.

### O que o verificador lê

- **Só o que está no índice do git.** Arquivo não rastreado não conta.
- **Todo `.go` rastreado é lido**, compilado ou não: pasta começada por `_` ou `.`, arquivo com build tag própria, `testdata/` que nada importa, `.go` sem `go.mod`. Um `.go` rastreado como symlink é lido pelo alvo.
- **O que o Go compila diz os imports.** Cada `go.mod` rastreado fora de `testdata/` é um módulo. O `go list` do Go fixado em `.tools/` diz, para GOOS `linux`, `darwin` e `windows` com GOARCH `amd64` e `arm64`, e com cgo ligado, os imports e os arquivos de cada pacote do repositório: segue symlink e inclui pacote de `testdata/` que algum código importa. Um `replace` local para um módulo rastreado leva esse módulo para a análise. Sem `go.mod` rastreado, nada compila e o Go não é exigido.
- **Imports** contam em todo arquivo que compila, inclusive `_test.go`. Num `.go` que nenhum alvo compila, a string que casa uma regra de import vira achado `import "..." fora do build`. No `go.mod`, contam o `require`, o `tool` e os dois lados do `replace`.
- **Literais** contam em toda string Go fora de comentário, inclusive em `_test.go`; num arquivo cgo, também no comentário (o preâmbulo C mora nele), e a linha `//go:generate` inteira conta como string. O escape é decodificado antes (`"\x64ocker"` é `docker`). A string casa quando uma palavra dela, separada por espaço ou pontuação de shell, tem o nome da tabela como basename, com ou sem `.exe` (`"docker compose up"`, `"sh -c 'docker ps'"`, `"./bin/docker"`, `"docker.exe"`), ou quando contém `docker.sock` ou `containerd.sock`. Um vizinho como `dockerd` ou `mydocker` não casa. A string igual a um import do próprio pacote com barra (`".../ssh"`) não conta como literal. A diretiva `#cgo pkg-config:` também conta. Num pacote compilado, o pacote vem do `go list` (`CgoPkgConfig`, nos seis alvos), e o achado vai para a linha da diretiva quando o texto a mostra, senão para a pasta. Num `.go` que nenhum alvo compila, vale o texto, nas formas que o Go aceita (`//` ou `/*` antes, inclusive `/*#cgo`, build constraint, espaço antes do `:`, aspas simples ou duplas, `*/` na mesma linha), e o achado é `pkg-config "..." fora do build`.
- **Nome de framework** conta em todo `.go` fora de `testdata/` e de `_test.go`, no caminho do arquivo (`cmd/x/laravel.go`) e no texto, inclusive em comentário. Casa como palavra, ciente de camelCase e de sigla (`isLaravel`, `runHTTPLaravel`); `partisan` e `horizontal` não casam.
- **Estrutura que o verificador não analisa vira achado**, sem regra, e pede um ADR antes de entrar: pasta `vendor/` rastreada, `go.work` ou `go.work.sum` rastreado, submódulo, symlink que sai do repositório, `replace` local que não aponta para um módulo rastreado e a diretiva `ignore` do `go.mod`. Sem eles, o Go roda com `GOWORK=off` e `-mod=readonly`. Symlink rastreado cujo alvo não existe no repositório também é achado, `symlink quebrado`; esse se corrige no repositório, sem ADR. Vale também para o symlink que aponta para um arquivo ignorado pelo git: o alvo não está no índice.
- **Falha fechada:** erro do Go num pacote do repositório (um import mal escrito, por exemplo), `.go` que não se lê e `.go` com caractere de controle no caminho saem 2 (nada foi verificado).

### Limites de todos os sinais

O sinal pega a forma direta. Escapam, e ficam com a revisão: nome montado em tempo de execução (`"dock" + "er"`) ou lido de configuração; dependência transitiva de um módulo de terceiros (por exemplo, uma biblioteca de git que importa `golang.org/x/crypto/ssh`); código que não é `.go` (script de shell, arquivo `.c` de cgo, arquivo embutido com `//go:embed`). O cluster local `kind` fica fora da tabela de literais de `NG-container`: `kind` é nome comum de campo em TOML, JSON e YAML (a própria devstack lê `kind = ...`, e a tag `json:"kind"` casaria), e o sinal travaria o gate num caso legítimo. Num `.go` que nenhum alvo compila, o import é visto como string, não pelo Go: um import com caminho permitido que chama, por dentro, outro proibido não aparece.

| Regra | Não-objetivo | Por quê | Sinal que a CI recusa |
|---|---|---|---|
| `NG-container` | Containers | Tudo roda no host; serviço que não coexiste é um por máquina, com faixa de versão. | Import de cliente de container (docker, moby, containers/podman, containerd, opencontainers, testcontainers, compose, Kubernetes); literal `docker`, `docker-compose`, `podman`, `nerdctl`, `kubectl`, `lxc`, `lxd`, `incus`, `limactl`, `colima`, `runc`, `buildah`, `ctr`, `minikube`, `k3s` ou `k3d` (`ctrl` e `k3sup` não casam); string com `docker.sock` ou `containerd.sock`. |
| `NG-fleet` | Frota e comandos em várias máquinas | O `devstack` cuida da máquina onde roda; o preflight de produção roda no próprio servidor. | **Parcial:** import de cliente SSH, SFTP, SCP ou WinRM (`golang.org/x/crypto/ssh` e subpacotes, entre outros); literal `ssh`, `scp`, `sftp`, `rsync` ou `mosh`. Falar com outra máquina por HTTP não se separa, por sinal mecânico, do uso legítimo (baixar um binário fixado, por exemplo); fica com a revisão. |
| `NG-sync` | Sincronização entre máquinas fora do cofre | O cofre é o único caminho de um dado entre máquinas; o resto vem do git de cada repositório. | **Parcial:** import de Syncthing. Sincronizar por git ou HTTP não se separa, por sinal mecânico, do uso legítimo dos dois; fica com a revisão. |
| `NG-gui` | GUI | CLI primeiro; uma TUI só depois do M4. | **Parcial:** import de toolkit de GUI ou de bandeja (fyne, gio, webview, walk, wails, Qt, GTK, andlabs/ui, lorca, systray, GLFW); pacote `gtk*`, `qt*` ou `webkit*`, sem caixa, na diretiva `#cgo pkg-config:` de um pacote compilado (pelo `go list`) ou de um `.go` fora do build (`gtk+-3.0`, `Qt5Widgets`, `webkit2gtk-4.1`). Não pega UI web servida pelo próprio binário (`net/http` e abrir o navegador), que não se separa, por sinal mecânico, de um servidor HTTP legítimo, nem toolkit ligado sem `pkg-config` (`#cgo LDFLAGS`, `#include`, arquivo `.c`); fica com a revisão. |
| `NG-autoupdate` | Auto-update no login | O binário é fixado por versão e SHA-256; trocar de versão é um comando explícito. | **Parcial:** import de biblioteca que troca o próprio binário (go-update, selfupdate e afins). Pôr um gatilho no login (bloco no rc do shell, unit de usuário) não se separa, por sinal mecânico, dos blocos legítimos que o `devstack` grava; fica com a revisão. |
| `NG-framework` | Lógica de framework no núcleo | O núcleo não conhece framework; os modelos de Laravel e WordPress são dados em `packs/` e no catálogo. | Nome `laravel`, `artisan`, `horizon` ou `wordpress` em `.go` fora de `testdata/` e de `_test.go`, inclusive em comentário. Casa como palavra e em camelCase (`isLaravel`); `partisan` e `horizontal` não casam. Literal `wp` (WP-CLI), como os literais de container: casa `exec.Command("wp", ...)` e `"sh -c 'wp plugin list'"`; identificador, comentário, o caminho do próprio arquivo `.go` (`internal/wp/cli.go`) e vizinhos como `wpa` e `wp-cli.phar` não casam; uma string de caminho com basename `wp` (`"public/wp"`) casa. Como todo literal, conta também em `_test.go` e em `testdata/`. |
| — | Linux nativo como plataforma de desenvolvimento, e Mac antes do adaptador completo | O WSL é a primeira e única plataforma a provar; as outras esperam o contrato de plataforma e um consumidor. | **Sem sinal mecânico honesto neste verificador.** O escopo prevê que código de plataforma viva atrás de um contrato de plataforma, com um adaptador `macos` que responde "não suportado", e que testar o nome da plataforma fora de `platform/` seja recusado pelos lints de plataforma do gate. Nada disso existe ainda; até lá, fica com a revisão. |

## Exceções

Uma exceção a um sinal, ou tirar ou estreitar um sinal, exige um ADR que a justifique ([ADR 0020](adr/0020-nao-objetivos-e-sinais.md)) e muda `scripts/nongoals/rules.txt` (ou o verificador) e esta tabela no mesmo commit. Hoje não há exceção. Duas já são previstas:
- a integração de chaves SSH, depois do M4, deve precisar de `golang.org/x/crypto/ssh`;
- o serviço sshd (M3): no Ubuntu a unit se chama `ssh`, e o literal `"ssh"` é hoje sinal de frota.
