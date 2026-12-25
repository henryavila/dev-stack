# 0020. Não-objetivos e sinais

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Governo do escopo, Riscos, Marcos M0 D01; decisões do operador: n.º 3, 10, 14, 16 e 17)

## Contexto

No mesh, 37% do código foi construído e depois apagado: PHP, web, bancos e TUIOS sem consumidor (AP-7). O escopo voltou a crescer porque nada recusava o que tinha sido decidido como fora. O operador listou os não-objetivos do produto e pediu que cada um tenha um sinal verificável que a CI recusa. Um não-objetivo só na prosa é esquecido no terceiro cartão.

Este ADR registra, depois do fato, o que `scripts/check-nongoals.sh`, `scripts/nongoals/*` e `docs/SPEC.md` já fazem.

## Decisão

**Os não-objetivos e os sinais.** A tabela `scripts/nongoals/rules.txt` é a fonte; o `docs/SPEC.md` a explica, e os dois mudam no mesmo commit. Cada achado sai como `caminho:linha: [regra] mensagem`.

| Regra | Não-objetivo | Sinal que a CI recusa | Cobertura |
|---|---|---|---|
| `NG-container` | containers | import de cliente de container (docker, moby, containers, containerd, opencontainers, go-dockerclient, testcontainers, compose-spec, `k8s.io`, `sigs.k8s.io`); literal `docker`, `docker-compose`, `podman`, `nerdctl`, `kubectl`, `lxc`, `lxd`, `incus`, `limactl`, `colima`, `runc`, `buildah`, `ctr`, `minikube`, `k3s`, `k3d`; string com `docker.sock` ou `containerd.sock` | total na forma direta |
| `NG-fleet` | frota e comandos em várias máquinas | import de SSH, SFTP, SCP ou WinRM (`golang.org/x/crypto/ssh` e outros); literal `ssh`, `scp`, `sftp`, `rsync`, `mosh` | parcial: HTTP para outra máquina fica com a revisão |
| `NG-sync` | sincronização entre máquinas fora do cofre | import de Syncthing | parcial: git e HTTP ficam com a revisão |
| `NG-gui` | GUI | import de toolkit de GUI ou de bandeja (fyne, gio, webview, walk, wails, Qt, GTK, andlabs/ui, lorca, systray, GLFW); pacote `gtk*`, `qt*` ou `webkit*` (sem caixa) no `#cgo pkg-config:` | parcial: UI web servida pelo binário e toolkit ligado sem `pkg-config` ficam com a revisão |
| `NG-autoupdate` | auto-update no login | import de biblioteca que troca o próprio binário (go-update, selfupdate e afins) | parcial: o gatilho no login fica com a revisão |
| `NG-framework` | lógica de framework no núcleo | palavra `laravel`, `artisan`, `horizon` ou `wordpress` em `.go` fora de `testdata/` e de `_test.go`, no caminho e no texto, inclusive em comentário, ciente de camelCase e sigla; literal `wp` | total na forma direta |
| — | Linux nativo como plataforma de desenvolvimento, e Mac antes do adaptador completo | nenhum nesta tabela; vem dos lints L-PLAT e L-ABS do `gatelint`, nos passos "gatelint" do gate (ADR 0009, D05-34) | existe (cartão de lints do D06) |

**Sinal do "Linux nativo e Mac"** (decidido pelo operador em 2026-12-15, D05-34): o sinal são os lints de plataforma e de caminho absoluto do [ADR 0009](0009-contrato-de-plataforma.md) (nome de plataforma e caminho absoluto do sistema fora de `internal/platform/`), sem verificador novo. O `docs/SPEC.md` passa a citá-los quando existirem. **Implementado** no cartão de lints do D06 (D05-27): os lints L-PLAT e L-ABS do `gatelint` ([ADR 0024](0024-analisador-proprio-do-gate.md)), nos passos "gatelint" do gate, e o `docs/SPEC.md` os cita na linha deste não-objetivo. O que eles deixam passar (nome montado em tempo de execução, caminho montado aos pedaços, o valor do vocabulário de plataforma até ele nascer) está no ADR 0009.

**Tipos de sinal.**
- **`import`:** o caminho igual ao prefixo ou abaixo dele, nos imports que o `go list -e -deps -test` dá para cada módulo, em GOOS `linux`, `darwin` e `windows` com GOARCH `amd64` e `arm64`, com cgo ligado. Contam também `require`, `tool` e os dois lados do `replace` do `go.mod`. Num `.go` que nenhum alvo compila, a string que casa a regra vira achado "fora do build".
- **`literal`:** uma palavra de uma string Go (separada por espaço ou pontuação de shell) cujo basename, sem `.exe`, é o nome da tabela. Casa `"docker compose up"`, `"sh -c 'docker ps'"`, `"./bin/docker"`; não casa `dockerd` nem `mydocker`. O escape é decodificado antes. Vale em `_test.go` e em `testdata/`; num arquivo cgo, também no comentário; a linha `//go:generate` conta como string. A string igual a um import do próprio pacote com barra não conta.
- **`contains`:** string Go que contém o texto.
- **`word`:** nome de framework como palavra, fora de `testdata/` e de `_test.go`. `partisan` e `horizontal` não casam.
- **`pkgconfig`:** pacote do `#cgo pkg-config` que começa com o prefixo, sem caixa. Num pacote compilado, o pacote vem do campo `CgoPkgConfig` do `go list`; num `.go` fora do build, do texto da diretiva.

**O caso `wp`.** O WP-CLI entra como literal, não como palavra. Casa `exec.Command("wp", ...)`, `"sh -c 'wp plugin list'"` e o caminho `"public/wp"`. Não casam identificador, comentário, o caminho do próprio `.go` (`internal/wp/cli.go`) nem `wpa`, `WPA2`, `awp`, `wps`, `wp-cli.phar`.

**Tirar ou estreitar um sinal pede ADR**, como uma exceção, e muda `rules.txt` e o `docs/SPEC.md` no mesmo commit. Este ADR registra os dois casos pontuais decididos na leva de limpeza do M0 (commit `551af5e`), antes de existir ADR:
- o `kind` (cluster local de Kubernetes) saiu dos literais de `NG-container`: é nome comum de campo em TOML, JSON e YAML, a própria devstack lê `kind = ...`, e a tag `json:"kind"` casaria;
- o `wp` passou de `word` para `literal` em `NG-framework`: como palavra, casava identificador e comentário.

**O que o verificador lê.**
- Só o índice do git: exporta os blobs para uma pasta temporária, sem filtro; arquivo não rastreado não conta.
- Todo `.go` rastreado, compilado ou não. Sem `go.mod` rastreado, nada compila, o Go não é exigido e todo `.go` é lido como fora do build.
- O Go de `.tools/bin/go`, sem rede: `GOPROXY=off`, `-mod=readonly`, `GOWORK=off`, `GOENV=off`, `GOTOOLCHAIN=local`.

**Estrutura não analisada é achado, sem regra, e pede ADR:** pasta `vendor/`, `go.work` ou `go.work.sum`, submódulo, symlink para fora do repositório, `replace` local que não aponta para módulo rastreado e a diretiva `ignore` do `go.mod`. Symlink quebrado também é achado, corrigido sem ADR.

**Códigos.** 0 sem achado, 1 com achado, 2 incompleto: erro do Go num pacote do repositório (exceto "build constraints exclude all Go files"), `.go` ilegível, caractere de controle no caminho de um `.go` ou `go.mod`, `go list` ou `go mod edit` que falha, `.tools/bin/go` ausente com `go.mod` rastreado.

**Exceções.** Uma exceção a um sinal exige ADR e muda `rules.txt` (ou o verificador) e o `docs/SPEC.md` no mesmo commit. Hoje não há nenhuma.

## Como é verificado

`scripts/check-nongoals_test.sh`, `_evasion_test.sh`, `_literal_test.sh` e `_structure_test.sh`, rodados pelo gate (ADR 0014). Cobrem: import em bloco, com alias e em teste; testdata compilado; symlink; outro GOOS e GOARCH; `require`, `replace`, `tool` e `ignore` do `go.mod`; literais, basename, `.exe`, `.sock` e escape; `kind` não casa; `wp` só como literal; preâmbulo cgo e `go:generate`; as formas do `#cgo pkg-config`; framework por palavra e camelCase, isento em `testdata/` e `_test.go`; cada estrutura não analisada; falhas que saem 2; o repositório real passa.

## Consequências

- O que está fora do produto custa um ADR para entrar, e o ADR é visível no PR.
- O sinal pega só a forma direta. Escapam, e ficam com a revisão de outra família: nome montado em tempo de execução (`"dock" + "er"`) ou lido de configuração; dependência transitiva de terceiros; código que não é `.go` (shell, `.c` de cgo, arquivo embutido com `//go:embed`).
- Num `.go` fora do build, o import é visto como string: um import permitido que chama outro proibido por dentro não aparece.
- Quatro não-objetivos têm sinal parcial e um não tem sinal. A revisão carrega o resto.

## Alternativas descartadas

- **Grep de texto nos `.go`.** Não sabe o que compila em cada GOOS e GOARCH, nem segue symlink ou `testdata/` importado; o `go list` sabe.
- **Sinal para tudo, inclusive HTTP.** Travaria o uso legítimo (baixar um binário fixado); um sinal que dá falso positivo é desligado na primeira semana.
- **Manter `kind` e pedir exceção a cada uso.** O campo `kind` aparece em todo TOML; seria uma exceção por arquivo.
- **Tirar da tabela, sem ADR, todo sinal que der falso positivo.** Deixaria a tabela encolher sem registro; o SPEC já exige ADR para exceção.
- **A revisão como único controle do "Linux nativo e Mac"** (D05-34): sem custo, mas código de plataforma vazaria para fora do adaptador sem sinal.

## Em aberto

O D05-34 (sinal do "Linux nativo e Mac") foi decidido pelo operador em 2026-12-15 e está na Decisão. Continua em aberto:

1. **Exceções já previstas.** O serviço sshd do M3 (no Ubuntu a unit se chama `ssh`, e o literal `"ssh"` é sinal de frota) e a integração de chaves SSH depois do M4 (que deve precisar de `golang.org/x/crypto/ssh`).
   - Opção A, um ADR de exceção na abertura de cada marco, com o escopo mais estreito possível, por exemplo só o literal dentro do adaptador de plataforma (recomendada).
   - Opção B, tirar `ssh` da tabela de literais agora: menos atrito no M3; o risco é perder o sinal de frota mais comum.
