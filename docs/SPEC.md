# devstack — objetivos e não-objetivos

Leitura humana. As decisões completas, a arquitetura e os marcos estão no escopo vigente, indicado no `CLAUDE.md`. Este documento diz o que o produto é, o que ele não é e como a CI recusa o que ele não é.

## Objetivos

- **Uma CLI de plataforma de desenvolvimento**, pública, para um time pequeno e o seu operador.
- **Cada repositório declara o que precisa** em `.devstack/devstack.toml`. O `devstack` instala no host a união do que os projetos registrados pedem mais o que o perfil pessoal de cada dev seleciona.
- **Configura sites com TLS, serviços e workers** a partir dessa declaração, com uma CA local por máquina.
- **Replica segredos** do time e pessoais por um cofre age, com uma chave por pessoa.
- **Nativo no host.** A plataforma provada para desenvolvimento é o WSL (Ubuntu). O adaptador `linux` existe porque o `wsl` é feito sobre ele, e o preflight de produção o usa só para observar um servidor.
- **Previsível:** desejado, observado, plano e aplicar. O plano é puro e testável sem máquina, e cada ação declara o seu efeito.
- **Uma funcionalidade só entra quando um consumidor real precisa dela**, e chega com o teste de ponta a ponta que prova essa necessidade.

## Não-objetivos

Cada não-objetivo tem um sinal que a CI recusa, conferido por `scripts/check-nongoals.sh`. A regra citada é o identificador que o verificador imprime em cada achado (`caminho:linha: [regra] ...`). Onde não há sinal mecânico honesto, isto está dito, e o não-objetivo fica com a revisão.

O verificador lê os `.go` e `go.mod` rastreados. Imports contam em todo `.go`, inclusive `_test.go`. Literais contam só em código que não é teste e fora de comentário. Pastas `testdata/` ficam fora, porque o Go não as compila.

| Regra | Não-objetivo | Por quê | Sinal que a CI recusa |
|---|---|---|---|
| `NG-container` | Containers | Tudo roda no host; serviço que não coexiste é um por máquina, com faixa de versão. | Import de cliente de container (docker, moby, containers/podman, containerd, opencontainers, testcontainers, compose, Kubernetes); literal `"docker"`, `"docker-compose"`, `"podman"`, `"nerdctl"` ou `"kubectl"` em código que não é teste. |
| `NG-fleet` | Frota e comandos em várias máquinas | O `devstack` cuida da máquina onde roda; o preflight de produção roda no próprio servidor. | Import de cliente SSH, SFTP, SCP ou WinRM (`golang.org/x/crypto/ssh` e subpacotes, entre outros); literal `"scp"` ou `"sftp"` em código que não é teste. |
| `NG-sync` | Sincronização entre máquinas fora do cofre | O cofre é o único caminho de um dado entre máquinas; o resto vem do git de cada repositório. | **Parcial:** import de Syncthing. Sincronizar por git ou HTTP não se separa, por sinal mecânico, do uso legítimo dos dois; fica com a revisão. |
| `NG-gui` | GUI | CLI primeiro; uma TUI só depois do M4. | Import de toolkit de GUI ou de bandeja (fyne, gio, webview, walk, wails, Qt, GTK, andlabs/ui, lorca, systray, GLFW). |
| `NG-autoupdate` | Auto-update no login | O binário é fixado por versão e SHA-256; trocar de versão é um comando explícito. | **Parcial:** import de biblioteca que troca o próprio binário (go-update, selfupdate e afins). Pôr um gatilho no login (bloco no rc do shell, unit de usuário) não se separa, por sinal mecânico, dos blocos legítimos que o `devstack` grava; fica com a revisão. |
| `NG-framework` | Lógica de framework no núcleo | O núcleo não conhece framework; os modelos de Laravel e WordPress são dados em `packs/` e no catálogo. | Nome `laravel`, `artisan`, `horizon` ou `wordpress` em `.go` sob `internal/` que não é `_test.go`, inclusive em comentário. Casa como palavra e em camelCase (`isLaravel`); `partisan` e `horizontal` não casam. |
| — | Linux nativo como plataforma de desenvolvimento, e Mac antes do adaptador completo | O WSL é a única plataforma provada; as outras esperam o contrato de plataforma e um consumidor. | **Sem sinal mecânico honesto neste verificador.** Código novo de plataforma vive atrás do contrato de plataforma, e o adaptador `macos` responde "não suportado". Testar o nome da plataforma fora de `platform/` é assunto dos lints de plataforma do gate, não deste verificador. Fica com a revisão. |

## Exceções

Uma exceção a um sinal (por exemplo, a integração de chaves SSH prevista para depois do M4) exige um ADR que a justifique, e muda `scripts/check-nongoals.sh` e esta tabela no mesmo commit. Hoje não há exceção.
