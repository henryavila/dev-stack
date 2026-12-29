# devstack

CLI de plataforma de desenvolvimento. Cada repositório declara em `.devstack/devstack.toml` o que precisa, e o `devstack` instala e configura isso direto no host, sem containers.

**O que já funciona:** site estático com HTTPS, redis, pacotes apt, node e o cofre de segredos do time, para o WSL com Ubuntu 26.04 em amd64.

Isso está provado na CI em Ubuntu 26.04, num container Linux e num Windows real com WSL: do `bootstrap.sh` ao site com cadeado, inclusive depois de um `wsl --shutdown`; e, com a devstack já instalada, do cofre ao `.env` no lugar. Falta provar o que o runner não mostra: recusar o pedido de administrador (UAC), sair e entrar na sessão do Windows e suspender a máquina.

**O que ainda não funciona:** PHP, Laravel e WordPress, workers, cofre pessoal, perfil pessoal e o comando `remove`.

## 1. No Windows

Abra o PowerShell **como administrador**, com a sua própria conta, e rode:

```powershell
Invoke-WebRequest -UseBasicParsing https://github.com/henryavila/dev-stack/releases/latest/download/install-wsl.ps1 -OutFile install-wsl.ps1
powershell -ExecutionPolicy Bypass -File .\install-wsl.ps1
```

O script liga o WSL e instala o Windows Terminal e a distro `Ubuntu-26.04`. Rodar de novo não muda o que já está feito.

| Código | O que fazer |
|---|---|
| 0 | Pronto. Siga para o passo 2. |
| 1 | Falhou. Leia a mensagem, corrija e rode de novo. |
| 2 | Falta reiniciar o Windows: reinicie e rode de novo. O mesmo código sai se o PowerShell não é de administrador ou roda com outra conta. A mensagem diz qual é o caso. |

## 2. No Ubuntu

Abra o `Ubuntu-26.04` no Windows Terminal. Na primeira vez ele pede usuário e senha. Depois rode:

```bash
curl -fsSL https://github.com/henryavila/dev-stack/releases/latest/download/bootstrap.sh | bash
```

O script instala `git` e `gh` se faltam, baixa o `devstack`, confere o SHA-256 e o põe em `~/.local/bin`. Se ele avisar que essa pasta não está no `PATH`, feche e abra o terminal. Confira com `devstack version`.

## 3. No repositório do projeto

Clone o repositório dentro da sua pasta pessoal (`~`), no Linux. Fora dela, o `devstack` não abre as permissões das pastas para o servidor web.

Crie o arquivo `.devstack/devstack.toml`:

```toml
schema = 1

[project]
id = "meu-site"

[runtimes]
node = "22"

[services.redis]
min = "7"

[sites.main]
domain = "meu-site.test"
root = "public"
template = "static"
```

- O domínio termina em `.test`.
- A pasta de `root` precisa existir antes do `install`. Para testar: `mkdir -p public && echo ola > public/index.html`.
- Para o `node` aparecer no terminal, crie na raiz um `mise.toml` com a mesma versão:

```toml
[tools]
node = "22"
```

Pacotes do Ubuntu entram numa linha como `apt = ["jq"]`, antes do primeiro `[...]`.

## 4. Registrar, conferir e instalar

Na raiz do projeto:

```bash
devstack project add .   # valida e registra o projeto
devstack check           # diz o que falta, sem mudar nada
sudo -v                  # autentica o sudo
devstack install         # mostra o plano e aplica, sem perguntar
```

O que esperar:

- Antes do `install`, o `check` sai com código 1 e lista o que falta.
- O `install` atende todos os projetos registrados de uma vez.
- O `devstack` não pede a senha do `sudo`. Sem o `sudo -v` antes, o `install` para e pede por ele.
- No WSL, o Windows pode pedir permissão de administrador (UAC), para confiar no certificado local e registrar o domínio. Aceite.
- Se algo falhar ou for interrompido, corrija o que a mensagem pede, rode `sudo -v` e `devstack install` de novo. Ainda não há comando para desfazer.

No fim, rode `devstack check`, abra um terminal novo para usar o `node` e acesse `https://meu-site.test` no navegador do Windows.

## 5. Segredos do time (opcional)

O cofre é um repositório git privado com arquivos cifrados. Cada pessoa abre com a própria chave.

No `.devstack/devstack.toml`:

```toml
[vault]
repo = "dono/cofre"

[vault.items.env]
kind = "env-file"
path = ".env"
```

O `.env` precisa estar no `.gitignore`. Depois:

```bash
devstack identity new --out ~/identidade.age   # uma vez; guarde a cópia e a senha fora da máquina
devstack identity show                         # a sua chave pública: quem já abre o cofre põe você nele
devstack vault apply                           # grava o .env; o que você editou à mão não é trocado
devstack vault capture                         # leva ao cofre o que você mudou
devstack vault status                          # diz o que está aplicado, editado ou atrasado
```

- Em outra máquina, use `devstack identity import <cópia>`.
- Quem já abre o cofre põe e tira pessoas com `devstack vault recipients add` e `remove`.
- Quando alguém sai, o `remove` lista o que trocar. O histórico do git guarda o texto cifrado antigo: só trocar a credencial tira o acesso.
- Ainda não há comando para criar o cofre: com o repositório vazio, o `vault capture` diz em que pasta criar o `recipients.toml`, e o formato está no [ADR 0031](docs/adr/0031-cofre.md).

Códigos de saída do `devstack`: 0, tudo certo; 1, algo falhou ou espera uma ação sua; 2, não deu para verificar ou o comando foi digitado errado.

Mais detalhes: [comandos da CLI](docs/cli.md) e [objetivos e não-objetivos](docs/SPEC.md).

## Para quem desenvolve o devstack

```bash
bash scripts/tools.sh          # baixa as ferramentas fixadas para .tools/
bash scripts/install-hooks.sh  # liga os hooks de commit e push
bash scripts/gate.sh           # roda todos os verificadores
```

O gate precisa da lista de termos proibidos, em `FORBIDDEN_TERMS` ou no arquivo de `DEVSTACK_FORBIDDEN_TERMS`. Sem as duas variáveis, ele lê `~/.config/devstack-dev/forbidden-terms.txt`. Sem lista, o gate não passa. O contrato para agentes de IA está em [`CLAUDE.md`](CLAUDE.md) e [`AGENTS.md`](AGENTS.md).

## Licença

[MIT](LICENSE).
