# Escopo refinado: devstack (v2)

Data: 2026-12-14. Status: escopo, arquitetura e marcos fechados com o operador e consolidados depois de seis rodadas de revisão adversarial. O histórico das rodadas e de cada decisão está em `.ai/research/2026-12-14-devstack/08-revisao-adversarial-escopo-v2.md`. A tabela de decisões por padrão foi confirmada pelo operador em 2026-12-14. O M0 começa com o sim do operador.

Base: `2026-12-14-devstack.md` (v1). Da v1 continua valendo **só o Objetivo**. Todo o resto está neste documento.

Fontes: os relatórios 01–08 de `.ai/research/2026-12-14-devstack/` e o post-mortem em `2026-12-14-devstack-postmortem-mesh.md`, que justifica as seções Arquitetura, Qualidade e Marcos.

## O produto em uma frase

Uma CLI de plataforma de desenvolvimento, pública, para o time e o operador:
- cada repositório declara em `.devstack/devstack.toml` o que precisa;
- o `devstack` instala a união do que os projetos registrados pedem mais o que o perfil pessoal seleciona;
- configura sites com TLS, serviços e workers;
- replica segredos do time e pessoais por um cofre age com chave por membro.

Nativo no host, sem containers. A plataforma provada para desenvolvimento é o WSL. O adaptador `linux` (base Ubuntu) existe desde o M1, porque o `wsl` é feito sobre ele, e o preflight de prod o usa para observar o servidor. Linux nativo e Mac ficam para depois, com o contrato de plataforma já separado.

## Termos

- **Perfil pessoal:** o `profile.toml` do repositório pessoal de cada dev (`<repo-pessoal>`). Seleciona ferramentas, arquivos e o cofre pessoal.
- **Perfil de projeto:** uma seção `profiles.<nome>` do `devstack.toml`, como `prod`. O texto nunca diz só "perfil" quando os dois cabem.
- **Projeto registrado:** pasta passada a `devstack project add`, com `project.id`.
- **Consumidor:** um projeto real (app-a, app-b, app-c) ou o perfil pessoal do operador. Projeto-fixture não é consumidor; só representa, num teste, a necessidade de um consumidor nomeado.
- **Recurso:** uma coisa no host que o devstack observa e aplica, de um dos tipos da Arquitetura.
- **Provider:** o código Go de um tipo de recurso.
- **Hook:** script de um `step` do projeto ou do catálogo, rodado como processo.
- **Catálogo:** os recursos declarativos em TOML (`catalog/`, `packs/`).
- **Plataforma:** o sistema do host (`linux`, `wsl`, `macos`), atrás do contrato de plataforma.
- **Agente:** toda sessão de IA que trabalha neste repositório, o orquestrador e os executores do delegate.
- **Prova automática:** roda na CI sem pessoa. **Aceite assistido:** precisa do operador num ponto ✋ e registra a evidência no PR do marco.

## Decisões do operador (2026-12-14)

1. **Público:** time + operador, sem compromisso de comunidade. Docs e mensagens em português; código, chaves do TOML e identificadores em inglês.
2. **Poliglota:** nenhum runtime tem tratamento especial no núcleo, exceto o PHP, por causa do FPM.
3. **Tudo no host.** Sem Docker ou Podman. Serviço que não coexiste é um por máquina, com faixa de versão declarada. Pedidos que não fecham param o `install` com explicação.
4. **Cofre do time por recipients.** Entrar: PR com a chave pública no arquivo de recipients do repositório do cofre; um admin recriptografa. Sair: decisão 20.
5. **Identidade por pessoa.** Uma identidade age por dev, cifrada por senha no repositório pessoal. Máquina nova = a senha uma vez. A mesma identidade abre o cofre pessoal e o do time; não há senha do cofre do time.
6. **Núcleo em Go**, binário estático.
7. **mise** como dependência, com versão e SHA fixados. Quem instala o mise é o próprio devstack.
8. **Preflight de prod** pelo `check` do devstack, só leitura. "prod" é um perfil de projeto genérico declarado no `.devstack/` do App-A; o devstack não conhece Forge.
9. **`devstack.toml`** único por projeto.
10. **Plataformas:** o `linux` é a base Ubuntu (apt, systemd, caminhos) e aplica de verdade; o e2e Linux o usa no container. O `wsl` é o `linux` mais as partes Windows (CA no Root, hosts, firewall, `.wslconfig`). Em servidor, o preflight usa o `linux` só para observar. Linux nativo como plataforma de desenvolvimento (CA nos navegadores, hosts e firewall locais) e o Mac ficam para depois.
11. **`files` próprio** com `overwrite`, `once` e `managed_block`, templates por SO e `files capture`.
12. **Config do Claude** replicada pelo perfil pessoal (M5). Credenciais e tokens OAuth nunca viajam.
13. **Entram depois do M4, pela regra do consumidor:** `clean`, `upgrade` das ferramentas e a integração de SSH e GitHub (chaves, peers, `gh` configurado pelo devstack). Usar o `gh` do bootstrap para clonar não é essa integração. O `remove` de projeto entra no M4.
14. **Saem:** `mesh ai`, `mesh run`; auto-update entre máquinas e no login; imagem compartilhada, `mesh-guard.zsh`, `MOSHI_PAIRING_TOKEN`; FlyEnv e Flock; Syncthing, `mesh-status` e `mesh-snap`; sync da config do Claude por `.stignore`; code-server; claude-code, moshi-hook e claude-mem como bundles; o menu em TypeScript; o parser de YAML próprio; os restos do web stack.
15. **Sem rotação** de credenciais na migração git-crypt → age. A rotação da decisão 20 vale só para a saída de um membro.
16. **Marcos verticais + regra do consumidor.** Uma funcionalidade só entra quando um consumidor precisa dela, e chega com o e2e que prova essa necessidade. A CI confere (Governo do escopo).
17. **CLI primeiro.** A TUI só depois do M4.
18. **E2E real desde o M0:** Linux em container Ubuntu 26.04 com systemd na CI; Windows/WSL numa VM Windows dedicada (seção Infraestrutura de e2e).
19. **Limites duros na CI**, que bloqueiam o merge:
    - arquivo `.go`, `.sh` ou `.ps1` versionado ≤ 400 linhas, função ≤ 60 (código gerado fora);
    - núcleo ≤ 15k linhas de Go, contado em `internal/` sem `_test.go`, sem `testkit/` e sem código gerado; o ADR 2 distribui o teto por pacote;
    - hook bash ≤ 150 linhas;
    - cobertura ≥ 90% em `config`, `resolve` e `plan`;
    - regras de dependência entre pacotes.

    Mudar um número exige ADR.
20. **Saída de membro com rotação.** `recipients remove` recriptografa e lista as credenciais que o membro podia ler. Elas são rotacionadas e registradas com `vault rotated`; o `vault status` mostra as que faltam. O histórico do git guarda o ciphertext antigo, então só a rotação revoga.
21. **Cartões que mudam repositórios da org** (app-a, app-b, app-c) rodam numa sessão aberta naquele repositório, com o sim do operador. Este plano só os lista, com o resultado esperado. Uma sessão da devstack nunca commita lá.
22. **Histórico público:** o que vazou nos dois primeiros commits não é reescrito. A árvore atual é neutralizada, e a checagem de termos impede o próximo.
23. **O `.env` do App-A é do time, inteiro.** Entra no cofre do time sem filtro de chaves. As chaves que só existem no `.env` vão para o `.env.example` com valor falso, para a divergência aparecer.
24. **CA local por máquina.** Nunca viaja em cofre.
25. **Agentes numa distro WSL própria.** Todo agente que trabalha neste repositório roda na distro `devstack-agent`, com usuário, clone e token próprios. Um usuário Linux separado não bastaria: com o interop do WSL ligado, qualquer usuário da distro chama `wsl.exe -u root` e tem a autoridade do Windows. Por isso a distro dos agentes tem o interop e o automount do Windows desligados (`/etc/wsl.conf`: `[interop] enabled = false`, `[automount] enabled = false`). O token dos agentes só escreve conteúdo e PRs e não tem permissão de administração. O token `gh` do operador, o token do orquestrador da VM e a chave de assinatura ficam na distro de trabalho do operador e no Windows, que a distro dos agentes não alcança.
26. **PR de fork não entra.** O repositório tem um colaborador só. Os verificadores recusam PR vindo de fork, sem tratamento especial.

## Decisões por padrão (confirmadas em 2026-12-14)

O operador confirmou todas as linhas em 2026-12-14. O D05 as registra nos ADRs.

- **Repositório e comando:** `henryavila/dev-stack`, MIT, comando `devstack`. Pasta local `~/code/dev-stack`.
- **Node global** (mdprobe, atomic-skills): `mise use -g node@lts`, com a versão resolvida travada no `profile.lock` do perfil pessoal (mesmo formato da seção de runtimes do `devstack.lock`; ADR 7).
- **União da política de start:** `boot` > `demand` > `manual`.
- **Extensões de PHP por versão:** a união, por versão, dos `ext-*` do `composer.json`, da lista `php.extensions` dos projetos daquela versão e das extensões que cada serviço declarado exige (`pdo_mysql` para mysql, `mongodb` para mongod, `redis` para redis).
- **Identidade do projeto:** pasta registrada + `project.id`. Worktrees são checkouts do mesmo projeto, e cada uma vira uma instância de worker com isolamento declarado.
- **Estado nunca dentro do projeto.** Tudo em `~/.local/state/devstack`, com um dono por arquivo.
- **Site:** `https = "redirect" | "both" | "off"`, padrão `redirect`.
- **Escrita fora do projeto:** pelo tipo `json`, com merge por chave. Duas fontes na mesma chave param o `install`.
- **Composer `auth.json`:** `http-basic` no cofre do time, `github-oauth` no pessoal.
- **Forge e Cloudflare:** no cofre pessoal na migração.
- **TablePlus:** `library.json` como `file` em modo `once` no cofre pessoal. Só cria o arquivo e nunca sobrescreve os campos locais da máquina (`DatabasePath`, `TlsKeyPaths`, `Recently*`). O merge e a reexportação não são portados.
- **`codex/config.toml`:** `files` em modo `once` com template por SO.
- **CA local:** gerada em Go (`crypto/x509`), sem mkcert.
- **Catálogo de shell:** as ferramentas que o mesh instala hoje, inclusive forgit, dust, duf, gping, xh, sd e procs. tmux e herdr: opcionais, fora do padrão.
- **Referência a estudar antes do M1:** Lerd (Go, clone do Herd para Linux e WSL; roda o PHP em Podman).

## Arquitetura

**Congelamento.** O que é transversal fica congelado ao fim do M0: ADRs do D05 aceitos, tabela acima confirmada e esqueleto do D06 revisado. O desenho de um só marco é congelado na abertura dele, antes do primeiro cartão: site no M1, cofre no M2, worker no M3, `files` no M5. Depois de congelado, mudança estrutural é um cartão próprio, com ADR e revisão do operador.

### Modelo

Recursos, como Terraform e Ansible: **desejado → observado → plano → aplicar**. O plano é puro e testável sem máquina. Cada ação declara o seu efeito.

```
devstack/                        (público, Go)
  cmd/devstack/                  main: monta as dependências e chama app
  internal/
    domain/                      tipos puros: Requirement, Resource, State, Action{Effect}, Plan, Secret, Event
    config/                      TOML → Requirements; lê catalog/ e packs/; schema JSON gerado das structs
    resolve/                     união de projetos + perfil pessoal → estado desejado; conflitos (puro)
    plan/                        desejado × observado → ações com efeito (puro)
    state/                       dono único do estado do host, do registry e do journal
    provider/                    interfaces + um subpacote por tipo de recurso: Observe() e Apply(action)
      package/ tool/ php/ service/ worker/ site/ ca/ file/ vault/ step/
    host/                        portas (só interfaces): Exec (com timeout), FS, Clock, Lock, Platform
      real/                      implementação real das portas; só `cmd` importa
    platform/{linux,wsl,macos}/  adaptadores; wsl = linux + partes Windows; macos responde "não suportado"
    app/                         casos de uso: validate, install, check, remove, doctor, ensure, step, vault, identity, project, profile, files, version
    ui/cli/                      CLI: saída texto e --json schema 1, a partir de eventos
    testkit/                     fakes compartilhados (um por ferramenta) + harness de contrato
  catalog/                       recursos declarativos (TOML); hooks só onde não há driver
  packs/laravel/                 modelos de worker: horizon, reverb, schedule, pulse, vite
  preflight/fetch.sh             baixa o binário fixado com SHA-256 e cache verificado; o deploy.sh dos projetos o chama
  windows/install-wsl.ps1
  e2e/windows/                   script que cria a imagem da VM do e2e WSL
  bootstrap.sh                   só bash, curl e apt: instala git e gh, baixa o binário fixado e confere o SHA-256
  docs/                          leitura humana: SPEC.md, consumers.md, adr/, contratos, macos-notes.md
  .ai/                           trabalho de agente: plans/, research/, memory/
  .claude/rules/                 regras por caminho; apontam para os ADRs
  AGENTS.md, CLAUDE.md           roteador multi-ferramenta e entrada (contrato único)
```

### Tipos de recurso e providers

Um provider por tipo, sem sobra nem falta. Units do systemd, launchd e caminhos do sistema são detalhes do adaptador de plataforma, nunca do modelo.

| Tipo | Provider | Observação |
|---|---|---|
| `package` | `provider/package` | apt pelo adaptador de plataforma |
| `tool` | `provider/tool` | drivers mise e release do GitHub com SHA; os runtimes genéricos são `tool`; observar confere que o binário roda |
| `php` | `provider/php` | versão da Sury, FPM e socket por versão, extensões, `mise link` |
| `service` | `provider/service` | serviço do sistema, pelo gestor de serviços da plataforma |
| `worker` | `provider/worker` | serviço de usuário por projeto ou worktree, pelo mesmo gestor |
| `site` | `provider/site` | vhost do nginx, certificado e hosts |
| `ca` | `provider/ca` | CA local e a confiança dela no host |
| `file` | `provider/file` | modos `overwrite`, `once` e `managed_block`, com permissões, backup e marcador |
| `vault-item` | `provider/vault` | destinos do cofre |
| `step` | `provider/step` | hook do projeto ou do catálogo |

### Dependência entre pacotes

Conferida por `go-arch-lint` ou `depguard`, na CI. `catalog/` e `packs/` são dados, sem Go; só `config` os lê.

| Pacote | Pode importar |
|---|---|
| `domain` | nada |
| `config`, `resolve`, `plan` | só `domain` |
| `host` (interfaces) | só `domain` |
| `host/real` | `domain` e `host`; importado só por `cmd` |
| `state` | `domain` e as interfaces de `host` |
| `provider` (interfaces, na raiz) | só `domain` |
| `provider/*`, `platform/*` | `domain`, as interfaces de `host` e a interface de provider |
| `app` | `domain`, `config`, `resolve`, `plan`, `state`, e as **interfaces** de provider e de `host` (D05-31) |
| `ui/*` | só `app` e `domain` (eventos) |
| `testkit` | `domain`, interfaces de `host` e de provider; importado só por `_test.go` |
| `cmd` | monta tudo |

### Regras de código

- **Efeito declarado.** Toda `Action` tem `Effect`: `read`, `create`, `start`, `rewrite` ou `destructive`.
  - Um teste de contrato garante que toda ação `read` deixa o fake igual e que toda ação que muda o fake declara outro efeito.
  - `doctor --fix` só aplica `start` (serviço parado), nunca `create`. Ampliar isso exige ADR.
- **`Secret` é um tipo:** sem `String()`, mascarado em log e erro, entregue ao cliente (mysql, psql etc.) por stdin ou arquivo 0600, nunca por argv. Um lint proíbe formatar segredo.
- **Catálogo declarativo, com drivers em Go:** pacote apt; release do GitHub com SHA (o padrão do rtk no mesh); ferramenta do mise; serviço do sistema e de usuário; arquivo.
- **Hook bash é exceção:** só onde não há driver; roda como processo separado, nunca por `source`; entrada por env/JSON, saída em schema 1; no máximo 150 linhas, shellcheck obrigatório; `check` sempre sem sudo.
- **Sem estado global mutável** e sem variável de ambiente como costura de teste no código de produção. Dependências entram por construtor. Um lint recusa variável mutável de pacote e leitura de ambiente fora de `cmd` e `config` (AP-2).
- **Vocabulários tipados** (estado de unidade, efeito, item) definidos uma vez. Um lint recusa literal comparado a um campo de vocabulário (AP-5).
- **Um dono por arquivo de estado.** Só o pacote `state` escreve em `~/.local/state/devstack`, com escrita atômica; um lint recusa escrita nesse caminho fora dele (AP-14).
- **Fonte única:** schema JSON, help da CLI e tabelas do README gerados do código. A CI falha se divergirem.
- **A UI não tem regra.** CLI hoje e TUI depois consomem o mesmo fluxo de `Event`. O TTY é preservado: nunca rodar o motor atrás de `| tee`.

### Execução do `install`, `remove` e `ensure` (ADR 10)

- **Um por vez por host:** uma trava global serializa as operações que mudam o host; `check` não trava.
- **Journal:** o `state` registra cada ação antes e depois de aplicar.
- **Falha no meio:** a ação N falha, o plano para, o journal diz o que foi feito, e o próximo `install` recalcula o plano a partir do observado. Ação `destructive` nunca roda sozinha numa retomada.
- **Origem:** só uma ação `create` com "antes" e sem "depois" no journal vale como origem "criado". Qualquer outra ação interrompida (`start`, `rewrite`) mantém a origem que o recurso já tinha. Um recurso que já estava como o desejado sem entrada no journal ganha a origem "adotado" (Remoção, regra 4).
- **Timeout:** toda chamada da porta `Exec` tem limite, e cancelar encerra os processos filhos.

### `check` e prod só leitura (ADR 3)

- `check` e prod usam um `ReadOnlyExecutor`, que **por tipo** não aplica. Os providers recebem portas só de leitura: FS sem escrita e Exec restrito aos comandos de observação que cada provider declara.
- **Código do projeto** (`step.check` e o `doctor` do projeto):
  - **Em prod, nunca roda.** O preflight só observa pelos providers.
  - **No `check` de desenvolvimento, roda sem sudo dentro do `bwrap`:**
    - o sistema inteiro é montado só leitura;
    - o `/run` vira um `tmpfs` vazio, sem os sockets do D-Bus e do systemd, para o código não pedir ao systemd que execute algo fora da sandbox;
    - os sockets dos bancos que o projeto declara (`/run/mysqld`, `/run/postgresql`) voltam montados só leitura, para o `doctor` falar com o banco. O socket do FPM nunca entra: por ele, uma requisição FastCGI executaria PHP no processo do host, fora da sandbox;
    - `/tmp` e as pastas que o projeto declara como rascunho (`doctor.scratch`, por exemplo `storage/` do Laravel) ganham `tmpfs` descartável;
    - a rede do host fica.
  - **O que o devstack garante:** o `check` não muda arquivos, serviços nem pacotes do host. Os dados do banco ficam sob o contrato do projeto: o `doctor` só roda no `check` se o projeto declarar `doctor.read_only = true`.
  - **Sem `bwrap` usável**, o código do projeto não roda e o item sai "não verificado", com o código 2 (ADR 6). A CI trata o código 2 como falha.
- As opções exatas do `bwrap` e do container saem do experimento do D04 e ficam no ADR 3.

### Contrato de plataforma (ADR 9)

Um adaptador por sistema cobre: pacotes; gestor de serviços (sistema e usuário); caminhos do sistema (configuração de serviço, vhosts, CA, sockets); CA e hosts; rede e firewall; terminal; PATH de sessão SSH.

Nenhum código fora de `platform/` testa o nome da plataforma nem escreve um caminho absoluto do sistema. As duas coisas são verificadas por lint.

## O arquivo do projeto

`.devstack/devstack.toml`, com `schema = 1` e a faixa do devstack aceita.

**Lock** (`.devstack/devstack.lock`): versão do devstack e SHA-256 do binário de cada plataforma; schema; versões resolvidas dos runtimes (o lock do mise), para `node@lts` não variar entre máquinas. Atualizar o lock é um comando explícito. Há outros dois locks, com o mesmo princípio: o `profile.lock` do perfil pessoal (ADR 7) e o lock do host, que guarda no `state` a versão escolhida de cada serviço único (ADR 8).

**Fontes.** O arquivo lê o que já existe (`composer.json`, `package.json`, `.nvmrc`, `.tool-versions`, `mise.toml`) e só declara o resto.
- **Precedência:** TOML > `mise.toml` e `.tool-versions` > `composer.json`, `package.json` e `.nvmrc`. Um valor explícito no TOML vence, e o `validate` avisa da divergência. Sem valor no TOML, duas fontes cujas faixas não se cruzam são erro do `validate`, com as duas citadas.
- **Faixa em vez de versão:** quando a fonte traz uma faixa (`"php": "^8.3"`), vale a maior versão suportada pela Sury dentro dela, salvo `php.version` no TOML. Se mais de uma cabe, o `validate` sugere fixar no TOML.
- **Seleção por pasta:** quando a versão vem de fonte que o mise não lê, o devstack escreve um bloco gerenciado no `mise.local.toml` do projeto, sem tocar no resto do arquivo, e exige que ele esteja no `.gitignore`. Com o mise ativado no shell (D13), é assim que `php -v` muda com a pasta.

**Seções:**
- `project`: id e faixa do devstack.
- `php`: versão, extensões, pisos de extensão e `binary_env` (a variável que aponta o binário PHP do servidor, usada só por perfis de projeto que só checam, como o `prod`).
- `runtimes`: o que o mise instala, quando não sai das fontes.
- `apt`.
- `services`: faixa de versão (`min`, `max` opcional), start, `needed_when`, criação de banco e usuário a partir de chaves do `.env`, env que o serviço escreve.
- `sites`: domínio, aliases, root, template, https.
- `workers`: cmd, needs, porta com chave de env, `singleton = "host"`, isolamento por worktree.
- `vault`: repositório e itens.
- `steps`: `check` + `run` ou `script`, com `after`.
- `doctor`: comando do projeto que emite schema 1, `read_only` e `scratch`.
- `profiles.<nome>`: perfil de projeto, com `inherit = true | false`.
  - Com `inherit = true` (padrão), listas e mapas se fundem por chave com a base, e o perfil pode desligar seções inteiras.
  - Com `inherit = false`, vale só o que o perfil declara, mais o `project`.
  - `prod` é sempre `inherit = false`: declara só o que o servidor precisa (apt, ferramentas, PHP pelo `binary_env`, faixa dos serviços, pisos de extensão) e só checa.

**Serviços que só existem uma vez por máquina:** o resolver calcula a interseção das faixas de todos os pedidos. Com versão instalada dentro dela, usa a instalada. Sem nenhuma, instala a maior versão disponível dentro da interseção e a grava no lock do host. Sem interseção, o `install` para e explica. Nunca migra dados entre versões maiores sozinho.

**Contrato devstack ↔ projeto:**
- **Lê** o TOML, o lock, `steps/*` e as fontes que o TOML nomeia, inclusive o `.env` para `needed_when` e as referências `env:`.
- **Escreve no projeto** só: os destinos do cofre; as saídas dos steps; as chaves de `.env` que o TOML declara; o bloco gerenciado do `mise.local.toml`; as ACLs da raiz do site.
- **Expõe** uma CLI pública estável (ADR 11): `devstack ensure --service=mysql --json`, `devstack step run <id> --json`, `devstack check`, `devstack doctor`. O código PHP do App-A passa a chamar isso, não caminhos de `machine/`. O devstack chama de volta o `doctor` do projeto, que emite schema 1.
- **Schema 1 da saída JSON** é API versionada.

O exemplo completo do App-A e o curto do app-c estão no relatório de consumidores (04). Vão para `docs/` com nomes neutros e para `app-a/.devstack/` no M4.

## Cofre

- **Formato:** age pela biblioteca Go (`filippo.io/age`). Arquivo de recipients e um arquivo cifrado por escopo no repositório do cofre.
- **Tipos de item:** `env-file`, `file`, `glob` e `json` (merge por chave), que o App-A usa no M2; `env-token` e `login` (check + login interativo), que o perfil pessoal usa no M5.
- **Filtro por máquina** em cada item e **resolvedores de destino por SO.**
- **Verbos:**
  - `capture` monta o texto puro em pasta 0700, abre o editor, mostra resumo e diferença, cifra e oferece commit e push;
  - `apply`, `list`, `edit`;
  - `status` compara HMAC com chave, nunca o texto puro, e mostra as credenciais com rotação pendente;
  - `recipients add|remove` recriptografa; `remove` lista as credenciais que o membro podia ler;
  - `rotated <item>` registra que o admin rotacionou uma credencial.
- **`apply` seguro:** destino 0600 por padrão; escrita atômica (temporário no mesmo diretório + rename); recusa symlink que sai do destino; recusa destino dentro do projeto que não está no `.gitignore`.
- **Drift local:** destino editado desde o último `apply` (HMAC diferente) não é sobrescrito sem `--force`. O devstack mostra a diferença por chave, sem valores.
- **`.env` com duas fontes:** cada chave tem um dono só, o cofre ou o serviço que a declara. Uma chave reivindicada pelos dois é erro do `validate`. O `.env` do App-A inteiro é do cofre (decisão 23).
- **Nunca imprime valor fora do editor.** A garantia vem do tipo `Secret`.
- **CA local e chaves privadas** (SSH, gpg, credenciais do Claude, tokens OAuth) nunca entram no cofre.

**Identidade:**
- `devstack identity new|import` cria ou importa a identidade age. Até o M5 é assim que ela chega à máquina; depois, o perfil pessoal a traz cifrada por senha.
- **Recuperação:** cada cofre tem um recipient de recuperação. A chave pública está no arquivo de recipients; a identidade privada fica offline, fora das máquinas, com os admins (papel ou token de hardware).
- **Identidade perdida:** a pessoa cria uma nova, e um admin, com a identidade de recuperação, troca a chave pública dela em cada cofre.
- **Identidade comprometida:** remoção + rotação (decisão 20).

**Migração do repositório pessoal (M5):**
- Pode rodar nesta máquina, que já tem a chave git-crypt e o texto puro.
- **Escrita dupla:** `secrets/` (git-crypt) continua no `main` até o Mac sair do mesh.
- O hook de pre-commit do repositório pessoal depende do mesh-workstation e precisa ser trocado antes de arquivá-lo.
- Tirar o filtro git-crypt: o bloco do `.gitattributes` e o `git rm secrets/` vão no mesmo commit; depois, `unset filter.git-crypt.*` em cada clone.
- Rollback: tag no último commit git-crypt. A chave fica no 1Password até a A19 passar e o perfil pessoal funcionar na máquina nova (A7).

## Remoção (sem repetir o mesh)

O uninstall do mesh não funciona e dá muito erro. Regras:

1. **Só remove o que o próprio devstack criou**, registrado no estado do host com a origem e o hash do que foi escrito.
2. **Nada sai sem plano.** `remove` mostra o plano; aplicar exige `--apply`.
3. **Contagem de referências.** Item pedido por outro projeto ou pelo perfil pessoal não sai.
4. **Pacotes apt, dados e recursos com origem "adotado"** (bancos, diretórios de dados de serviço, o que um instalador anterior criou) nunca saem por padrão: exigem flag própria e confirmação por item.
5. **`files`:** só remove se o hash bater. Se o arquivo foi editado à mão, avisa e mantém.
6. **Todo provider que tem `Apply` de criação tem a remoção testada no contrato, ou declara que não remove.** O harness de contrato do `testkit` lista os providers registrados e recusa o que não tiver nenhum dos dois, desde o primeiro provider (M1). O comando `remove` chega no M4.
7. **Remover é idempotente e continua depois de uma falha**, com um relatório único no fim.

## Infraestrutura de e2e

### Container Linux

Ubuntu 26.04 fixado por digest, sem `--privileged`, com namespace de cgroup próprio, cgroups v2 delegado em `/sys/fs/cgroup`, `tmpfs` em `/run` e `/tmp`, systemd como PID 1 e TTY.
- O usuário de teste não tem sudo irrestrito: só as regras de sudoers e polkit que o devstack instala.
- O gestor de usuário sobe por `loginctl enable-linger`.
- As opções de seccomp, AppArmor (o Ubuntu 26.04 traz o perfil `bwrap-userns-restrict`) e namespace de usuário, no container e no host da CI, saem do experimento do D04 e ficam no ADR 3 e no ADR 12.

### VM Windows do e2e WSL

- **Imagem:** nasce do script de `e2e/windows/`, que liga o WSL pelo `windows/install-wsl.ps1`. Trocar de máquina é rodar o script de novo.
- **Host:** precisa de virtualização aninhada, para o WSL2 rodar dentro da VM.
- **Conta:** administradora, dedicada, sem credenciais do operador e com o UAC desligado, então o e2e não passa pelo prompt. O caminho real do UAC é provado na A7.
- **Confiança:** roda push e PR de branches do próprio repositório. PR de fork é recusado antes (decisão 26).
- **No M0:** só código do mantenedor, sem restauração a cada job.
- **Do M1 em diante, o orquestrador (D11)** é um serviço no host:
  - consulta a cada minuto os jobs na fila que pedem a VM. Cada execução de workflow tem **um único job** que usa a VM, com um rótulo único no `runs-on` (`wsl-e2e-<run_id>-<attempt>`). O verificador de governança recusa workflow com dois jobs nesse rótulo ou com matriz nele;
  - roda uma VM e um job por vez, com uma trava no host. O próximo job espera a VM anterior desligar;
  - para cada job, restaura o checkpoint limpo, pede uma configuração JIT de runner efêmero **para aquele rótulo** e sobe a VM. Como o runner só aceita aquele rótulo, ele não pega outro job;
  - o token dele é de granularidade fina, só deste repositório, com a permissão de administração que o JIT exige. Fica no Windows do host, fora da VM, do repositório e do alcance da distro `devstack-agent` (decisão 25).
- **Sessão assistida** (fatias M4 da A1 e da A17): pega a trava do orquestrador, deixa o runner desregistrado enquanto dura, recebe o login e a identidade do operador na hora, e termina com a restauração do checkpoint.
- **Indisponível:** o PR que precisa do e2e WSL espera e não entra na `main` sem ele. Um job agendado repõe na fila os que esperam, porque o GitHub derruba um job parado há mais de 24 h. Esperar mais de 7 dias é sinal de alerta.
- **Fallback:** o mesmo script sobe a VM e o orquestrador em outra máquina do operador, nunca na distro de trabalho nem no Windows de uso, que são compartilhados com o `machine/`. O job roda como sempre, pelo runner JIT, e o check vem do próprio Actions: não há atestado nem check publicado à mão.

### Como um PR prova o e2e

- No e2e de PR, o `bootstrap.sh` recebe o binário construído no próprio job (`DEVSTACK_BINARY=<arquivo>` com o SHA-256 dele), nunca a release publicada. A release publicada tem o seu próprio job, no D15.
- Um check obrigatório que só vale para alguns caminhos decide por condição dentro do job e reporta sucesso quando não se aplica; nunca por `paths:` no workflow, que deixaria o check pendente para sempre.
- **O cartão fecha consultando os check runs do GitHub no SHA final** (`gh api repos/<repo>/commits/<sha>/check-runs`): o check da área precisa estar `success` naquele SHA. Pulado, cancelado ou sem casos não conta.

## Qualidade e governança

### Testes

| Camada | O que prova | Como |
|---|---|---|
| Unidade pura | config, resolve, plan: união, conflito, efeitos, precedência de fontes e de perfis de projeto | Tabela + golden. Propriedades: a união é comutativa e um plano aplicado vira plano vazio. Cobertura ≥ 90%. |
| Contrato de provider | O fake se comporta como o real | A mesma suíte roda contra o fake (sempre) e contra o real: Linux no container, toda noite e em todo PR que mexe no provider; partes Windows do `wsl` (certutil, tarefa SYSTEM, Root store, hosts, firewall) na VM, toda noite e em todo PR que mexe nelas ou nos fakes delas. Fake que diverge quebra a CI. Fakes vivem só em `testkit/`. |
| E2E Linux | Critérios de aceite sem a parte Windows | `devstack` de verdade sobre projetos-fixture, no container, em todo PR. |
| E2E WSL | Critérios com Windows: CA, hosts, firewall, `wsl --shutdown` | Na VM, com distro WSL descartável, em todo PR cujo conjunto afetado (pacotes mudados + quem os importa) toca o caminho WSL, e antes de cada release. O seletor tem teste próprio. |
| Lints | As classes de bug já conhecidas | Regras do mesh portadas (sem `eval`, sem `grep -q` em pipe, sem caminho de outro repo), mais tamanho, `dupl`, dependências, plataforma, caminho absoluto, segredo, AP-2, AP-5, AP-14 e assert de texto. |

**Proibido:**
- assert de grep estático, do tipo "o texto existe no arquivo" (lint: teste que lê arquivo-fonte `.go` ou `.sh` falha);
- conferir argv exato, salvo quando o argv é o contrato;
- fechar cartão só com fakes.

**Casos de borda viram testes, um por caso**, vindos dos commits de correção do `machine/` e das memórias `feedback_*` do mesh:
- o `test` do uutils ignora ACL;
- `certutil -store` sai com 0 sem o certificado;
- `ss -p` sem root não vê o pid;
- `ssh.socket` dono da porta no 26.04;
- duas chaves de assinatura da Microsoft;
- serviço parado vira `start`, não reinstalação;
- TTY sob `tee`;
- `pipefail` com `grep -q`;
- binfmt do WSLInterop;
- `sudo -n -v` em pts;
- instaladores que editam o rc (zinit, atuin), inclusive o bloco do mise;
- script e hash da tarefa SYSTEM graváveis por usuário comum (o usuário troca script, hash ou entrada e nada roda como SYSTEM);
- processo que trava e cria filhos (o timeout encerra a árvore inteira);
- porta de site (443) com outro dono: o `install` recusa e diz quem é o dono.

### Governo do escopo

- **`docs/SPEC.md`** com objetivos e **não-objetivos**: containers; gestão de frota e comandos em várias máquinas; sincronização entre máquinas fora do cofre; GUI; auto-update no login; lógica de framework no núcleo (fica em `packs/`); Linux nativo como plataforma de desenvolvimento e Mac antes do adaptador completo. Cada não-objetivo tem um sinal verificável (import de cliente de container, comando que fala com outra máquina), e a CI recusa o sinal.
- **Estrutura nova exige ADR, por caminho:** um PR que muda `internal/domain/**`, os `.go` da raiz de `internal/host/` ou de `internal/provider/`, um `go.mod` ou `go.work` em qualquer pasta, ou cria um pacote de topo ou um `.go` fora de `internal/` e `cmd/` (ou em pasta ou arquivo que começa por `_` ou `.`, fora de `testdata/`), traz no próprio diff um ADR novo (ou um que substitui o anterior) e a regra por caminho afetada (`keeping-rules-current`). Citar um ADR antigo não basta.
- **Regra do consumidor** (decisão 16), com verificador (D11):
  - `docs/consumers.md` lista, com um id por linha, as necessidades de cada consumidor real, tiradas do relatório 04. É caminho de governança.
  - Todo PR de funcionalidade traz `Consumidor: <id>` e `Prova: <teste>`. A CI confere que o id existe, que o teste existe, que ele passou no SHA do PR e que cita o mesmo id.
  - O verificador não prova que o teste exercita a capacidade. Isso é pergunta obrigatória da revisão de outra família.
  - Nos marcos M1–M3, o consumidor é a necessidade real que o marco nomeia, e o M4 a prova com o projeto.
- **Limites** (decisão 19).
- **Regra de corte:** funcionalidade com mais `fix` que `feat` em 30 dias vai para revisão de desenho ou sai. Do D16 em diante, todo commit traz o trailer `Entrega: <id>`, conferido pelo hook de commit e pela CI, e é por ele que os sinais juntam os commits de uma funcionalidade.

### Governança protegida (AP-9)

O repositório tem um colaborador só, e o GitHub não deixa o autor aprovar o próprio PR. A proteção não depende de revisão obrigatória.
- **Checks obrigatórios:** um ruleset, configurado fora do repositório e mudado só pelo operador, torna obrigatórios os checks da CI na `main` (`governance-verifier`, `terms-verifier` e `gate`) e só permite merge commit (squash e rebase desligados). Ele exige PR para a `main`, sem bypass, e branch atualizada antes do merge; não há fila de merge, porque no `merge_group` o workflow viria do commit da fila, que inclui o PR (ADRs 0016 e 0017, D05-02 e D05-03). Quando o ruleset ligar, toda mudança na `main`, inclusive o fechamento de uma leva, entra por PR, com a aprovação assinada quando toca governança; o push direto da `main` deixa de existir.
- **Agentes sem admin:** os agentes rodam na distro `devstack-agent`, sem interop nem automount do Windows, com token sem permissão de administração, e não alcançam o ruleset nem os tokens do operador (decisão 25). O D03 tem um teste negativo disso.
- **Verificadores da `main`:** o de governança e o de termos rodam pelo `pull_request_target`, com o código da `main`. O conteúdo do PR é baixado pelo SHA do head numa pasta separada, com `persist-credentials: false` e token só de leitura, e nunca é executado. Os checks dos dois verificadores têm os nomes reservados `governance-verifier` e `terms-verifier`, e o de governança recusa PR que crie, fora do `governance.yml`, um job com um desses nomes. O nome `gate`, o terceiro check obrigatório, também é reservado, aceito só no job `gate` do `ci.yml` (D05-90). PR de fork é recusado.
- **Caminhos de governança:** `.github/`; `scripts/` inteira (o gate, os verificadores e o que eles chamam) e as configurações de lint (`.golangci.*`); `.mcp.json`; os arquivos e as pastas de instrução de agente em qualquer pasta (`.claude/`, `CLAUDE.md`, `AGENTS.md` e os de outras ferramentas); `.ai/memory/`; `docs/adr/`, `docs/consumers.md`. A lista exata fica no ADR 0017.
- **Aprovação assinada:**
  - o agente abre o PR; o operador revisa e empurra no topo da branch um commit vazio assinado, feito com `git commit-tree -S` sobre a árvore do topo revisado, de um clone com a `main` em checkout e sem checkout da branch do PR, para nenhum hook nem arquivo do PR rodar (`docs/signing.md`);
  - o verificador roda `git verify-commit` no head do PR contra o `.github/allowed_signers` da `main` e recusa o PR que muda caminho de governança sem esse head assinado. Um commit novo depois da aprovação a invalida;
  - o merge commit leva o commit assinado para a `main` como está, e o botão de merge do GitHub serve;
  - a chave é de hardware (FIDO2, `ed25519-sk`) e exige toque físico. No WSL, o `gpg.ssh.program` aponta para um script de assinatura do D03: ele copia o conteúdo que o git entrega para uma pasta temporária do Windows, chama o `ssh-keygen.exe` do OpenSSH do Windows (que enxerga o token USB) com os caminhos convertidos por `wslpath -w`, e devolve o `.sig` ao lado do arquivo que o git espera. A versão do OpenSSH do Windows, com suporte a FIDO, fica fixada no D03, no `scripts/wsl-ssh-sign.versions`, com o SHA-256 do `ssh-keygen.exe` conferido a cada assinatura (D05-13); trocar a versão é mudar esse arquivo, sem ADR novo (D05-14);
  - o `allowed_signers` tem uma segunda chave, de reserva, guardada offline. O principal de cada linha fica público e é um identificador que pode ser público, nunca e-mail da organização (D05-93);
  - o primeiro `allowed_signers` e o verificador entram num commit do operador antes de o ruleset ser ligado. O operador assina esse commit pelo bootstrap do `docs/signing.md`, instalando o programa de assinatura do commit local conferido (D05-92).
- **O que o verificador recusa:** tirar um check obrigatório ou um passo do gate, desligar um hook ou job, mudar o `shell:` ou os `defaults:` de um workflow, ou acrescentar exclusão de lint sem ADR (ADR 0017). O teste negativo é unitário, sobre diffs de fixture.

### Processo com o delegate

1. O cartão implementa contra os ADRs e as interfaces congeladas e nunca inventa estrutura.
2. **Orçamento de retrabalho por entrega:** mais de 2 rodadas de correção numa mesma entrega (cartões de continuação contam) param o trabalho para uma revisão de desenho. O veredito registra a causa: lacuna de spec, de arquitetura, fake divergente ou erro do executor.
3. **Uma worktree por execução.** O runner recusa pasta suja ou compartilhada.
4. **Sem "não mexa em X" que force cópia.** Código compartilhado nasce num cartão próprio, na fila antes.
5. **O cartão só fecha com o check da área verde no SHA final** (Infraestrutura de e2e).
6. **Status com no máximo 30 linhas** (`.ai/memory/devstack-status.md`), reescrito e não acumulado; o `ai-context-lint` confere. Plano encerrado vai para `.ai/plans/archive/`.
7. **Cartão em repositório da org** segue a decisão 21.

**Dependência externa:** o runner do delegate ainda não recusa rodada pelo orçamento por entrega (item 2) nem bloqueia a leva quando há issue de sinal aberta (Sinais de alerta). Um cartão no repositório da skill entrega os dois antes do D11. Até lá, o orquestrador confere à mão na abertura de cada leva e registra no veredito.

### Sinais de alerta

Do D16 em diante, um script na CI calcula estes sinais toda semana. Sinal disparado abre uma issue com o operador como dono, e issue de sinal aberta bloqueia a abertura da próxima leva até o operador fechá-la com uma decisão: revisão de desenho, corte ou justificativa.

| Sinal | Alerta quando |
|---|---|
| Commits `fix` | > 40% em 30 dias (mesh: 48–52%) |
| Mesmo arquivo corrigido 3× em 7 dias | ≥ 5 arquivos (mesh: 62) |
| Último e2e real verde | > 14 dias ou > 100 commits |
| PR esperando o e2e WSL | > 7 dias |
| Crescimento | > 5k linhas/semana, ou núcleo acima de 15k |
| Estrutura nova sem ADR | qualquer ocorrência |
| Commits num dia | > 30 sem e2e verde no mesmo dia |
| Commits só de docs ou plano | > 50% (repositório pessoal: 74%) |
| Testes estáticos (texto em vez de comportamento) | > 5% dos testes |
| Custo de correção por funcionalidade | commits `fix` de uma funcionalidade > commits `feat` dela |

## O que vem do mesh e para onde vai

| Origem | Destino | Marco |
|---|---|---|
| foundation/base, `gh` + wslu | `package`/`tool` | M5 |
| git (config, tombstones, lazygit, gpg) | `tool` + `file` | M5 |
| shell (ferramentas, zsh/zinit/p10k, nvim) | `tool` + `file` | M5 |
| fontes e Windows Terminal | adaptador `wsl` (o check de hoje é falso: reescrever) | M5 |
| sshd | `service` | M3 |
| mosh, Tailscale (MTU 1200) | `tool` + `file` | M5 |
| mdprobe, atomic-skills, rtk | `tool` | M5 |
| deploy.map | `file` (vários `dst` permitidos) | M5 |
| segredos git-crypt | cofre age pessoal | M5 |
| config do Claude | `file` + `step` | M5 |
| integração SSH/GitHub, peers, `mesh clean`, `wsl-compact.ps1`, `mesh upgrade` | regra do consumidor | depois do M4 |
| menu TS, parser YAML, `mesh run`, auto-update, mesh-status, mesh-snap, Syncthing, code-server, FlyEnv, Flock, bundles de IA, `mesh ai` | saem | — |

## Fluxo de quem configura a máquina (aceite do produto)

1. **Windows, PowerShell de administrador:** baixa e roda `windows/install-wsl.ps1 -Reboot`, que liga o WSL, instala o Windows Terminal e o Ubuntu 26.04 e reinicia. Na primeira abertura, o Ubuntu pede usuário e senha. ✋
2. **Ubuntu:** `curl -fsSL <url fixa do bootstrap> | bash`. Instala git e gh pelo apt, baixa o binário fixado do devstack, confere o SHA-256 e o põe no PATH. Sem Go e sem TUI; o mise vem no primeiro `install`.
3. **Perfil pessoal (opcional):** `gh auth login --web` ✋. Depois `devstack profile add <usuario>/<repo-pessoal>`. A senha da identidade age é pedida uma vez ✋, os dotfiles entram e as ferramentas do perfil pessoal são instaladas. Quem não tem perfil pessoal importa a identidade com `devstack identity import`.
4. **Projetos:** `gh repo clone` da app-a, da app-b e da app-c, e `devstack project add` em cada uma. A identidade abre o cofre do time, sem senha extra. O `.env`, o `auth.json` e o kit de IA são gravados.
5. **`devstack install`:** mostra o plano, pede um UAC ✋ para CA, hosts e firewall, e sobe os serviços.
6. **Pronto:** `https://app-a.test`, `https://app-b.test` e `https://app-c.test` com cadeado no Chrome e no Edge. Depois de um `wsl --shutdown`, tudo volta sem comando.

Interações humanas: administrador e reboot, usuário do Linux, login do GitHub, senha da identidade age, UAC.

## Marcos

Cada marco é vertical: termina com algo usável de ponta a ponta e com o e2e real verde. Cada prova cai no marco que entrega o que ela exige. Os itens de cada marco estão na ordem de execução. Cada tarefa de código passa pela skill `atomic-skills:delegate`, nas regras do Processo.

Até o M4, o `machine/` do App-A continua servindo o App-A sem mudança, e o devstack usa nomes próprios no host e roda só em distro descartável ou na VM do e2e, nunca na distro de trabalho, que usa a mesma porta 443 e os mesmos `.test`.

### M0. Fundação (nenhuma funcionalidade)

- **D01. Repositório e gate.** Licença, README, `docs/SPEC.md` (objetivos, não-objetivos e o sinal de cada um) e o comando único do gate, com as versões das ferramentas fixadas, publicado no `CLAUDE.md`; o hook e a CI chamam o mesmo comando. A CI cobre `go test`, `golangci-lint`, os limites da decisão 19, as regras de dependência, `dupl`, shellcheck, os lints de plataforma, caminho absoluto, segredo, AP-2, AP-5, AP-14 e assert de texto, e os sinais dos não-objetivos. Cada limite, lint e exclusão de gerado tem uma fixture que precisa falhar, e a cobertura tem um pacote de fixture abaixo de 90%.
- **D02. Termos proibidos** em todo arquivo versionado, inclusive `.ai/` e `.claude/`:
  - na CI, a lista é o segredo de Actions `FORBIDDEN_TERMS`, lido pelo verificador da `main`; no pre-push, o arquivo de `DEVSTACK_FORBIDDEN_TERMS` (padrão `~/.config/devstack-dev/forbidden-terms.txt`), que o cofre pessoal do operador replica;
  - sem lista, falha fechada; a saída diz arquivo e linha, nunca o termo.
- **D03. Governança.** A distro `devstack-agent` com usuário, clone e token próprios, sem interop nem automount do Windows; o ruleset; o verificador de governança com os seus nomes de check reservados; o script de assinatura do WSL e a versão fixada do OpenSSH do Windows; o `allowed_signers` com a chave principal e a de reserva; a regra de ADR por caminho. Aceite:
  - de dentro da distro `devstack-agent`, `wsl.exe` e `/mnt/c` não existem, e nenhum arquivo do operador é legível (teste negativo);
  - um commit assinado no ambiente real do operador, a partir do WSL, passa no `git verify-commit` do verificador, e um não assinado é recusado;
  - os diffs de fixture do AP-9 são recusados.
- **D04. Experimento do container e do `bwrap`.** Curto e só de descoberta: as opções do container e do host da CI (seccomp, AppArmor, namespace de usuário) com que systemd, polkit e `bwrap` funcionam sem `--privileged`. O resultado vai para o ADR 3 e o ADR 12.
- **D05. ADRs transversais** (orquestrador), cada um com a regra por caminho que aponta para ele. Incluem a tabela de decisões por padrão, já confirmada.
  1. modelo de recursos e o mapa tipo ↔ provider;
  2. regras de dependência, definição de núcleo e o teto por pacote;
  3. efeitos, executor só leitura, portas de observação e o `bwrap` (com o resultado do experimento do D04);
  4. `Secret`;
  5. hooks como processo: entrada, saída, códigos e sudo;
  6. saída schema 1 e códigos 0/1/2 (2 = incompleto, "não verificado");
  7. TOML, schema gerado, precedência de fontes, perfis de projeto, `devstack.lock` e `profile.lock`;
  8. estado do host, registry, journal, proveniência, origem, lock do host e dono único;
  9. contrato de plataforma, com caminhos e gestor de serviços;
  10. execução: trava global, journal, retomada e timeouts;
  11. CLI pública (`ensure`, `step run`, `check`, `doctor`) como API versionada;
  12. estratégia de testes: camadas, contrato fake × real, container, VM do e2e WSL, elevação e fechamento pelo check run;
  13. hooks de IA (`ai-context-lint` e `adversarial-review`).
- **D06. Esqueleto.** Pacotes com as interfaces (`domain`, portas de `host`, interface de provider, `state`, `Event`), `testkit` com o harness de contrato (que já recusa provider sem remoção testada nem declaração) e o `cmd` mínimo com `devstack version --json` em schema 1. Cartão estrutural, revisado pelo operador. Com o D05 aceito e o D06 revisado, o transversal está congelado.
- **D07. Infraestrutura de e2e**, com as opções do D04:
  - o container da seção Infraestrutura de e2e;
  - o `windows/install-wsl.ps1` portado (liga o WSL, instala o Windows Terminal e o Ubuntu 26.04), usado pela imagem da VM e pela A7;
  - a VM Windows, só com código do mantenedor;
  - o hello: no container, `devstack version --json` em schema 1, um provider de teste do `testkit` cria e remove um arquivo de fixture com o estado igual depois, uma regra de polkit de fixture deixa o usuário de teste subir uma unit do sistema sem sudo, ele sobe uma unit de usuário, e o `bwrap` funciona (sem ele o hello falha); na VM, o job cria a distro descartável, roda `devstack version --json` e destrói a distro.
- **D08. Camada de instruções para IA**, adaptada da app-a, depois do ADR 13.
  - **Já feito em 2026-12-14:** `AGENTS.md` (roteador), `CLAUDE.md` (entrada e HARD GATES), `.claude/rules/` com `keeping-rules-current` (sempre ativa) e `placement`, `.ai/memory/` com índice e o registro de antipadrões AP-1..AP-14, `autoMemoryDirectory` local.
  - **Falta (código, pelo delegate), com o contrato do ADR 13** (entrada: os arquivos alterados; saída schema 1; códigos 0/1/2; rodam no pre-commit, no hook do Claude e na CI):
    - `ai-context-lint`: memória órfã, índice acima de 120 linhas, status acima de 30 linhas, regra que carrega sempre fora da lista, link morto;
    - `adversarial-review`: impressões digitais dos AP-x numa edição (`--no-verify`, `//nolint`, `t.Skip`, limite reduzido, exclusão nova em config de lint, `source` de hook, `| grep -q`, assert de texto);
    - cada um com fixtures negativas.
  - **Regras por caminho:** escritas junto com cada ADR, apontando para ele, e listadas no `CLAUDE.md`.
  - **Não portar da app-a:** `.context/`, `.ai/guidelines/`, gerador de ponteiros do Cursor, doctor de adapters, `AGENTS.md` aninhados e ledgers. Só entram se houver consumidor.
- **Provas:** A6, o hello nos dois ambientes, o aceite do D03 e as fixtures negativas do D01 e do D08.

### M1. Esqueleto andando

Um projeto-fixture com um site estático servido pelo nginx e um redis, do zero ao site com cadeado. As necessidades vêm de `docs/consumers.md`: site com HTTPS (app-a, app-b e app-c) e redis (app-a, para o Horizon). Na abertura do marco, o ADR de site (template, https, ACLs).

- **D10. Linha de base do comportamento:** `machine/tests` na CI da app-a. Cartão da decisão 21, numa sessão na app-a. O resultado chega como relatório neutralizado em `.ai/research/`, com a lista dos comportamentos a portar. Aceite: o relatório existe, a CI da app-a roda os testes verde, e o D14 cita o relatório.
- **D11. Verificador de consumidor e orquestrador da VM**, antes do primeiro cartão de funcionalidade e antes de qualquer teste que mexa no Windows. Aceite do orquestrador:
  - um job planta CA e bloco de hosts no Windows, e o job seguinte os encontra limpos;
  - dois jobs na fila rodam um de cada vez, cada um no seu rótulo.
- **D12. Núcleo:** `config` + `devstack validate`, `registry` (`project add/list`), `state` com journal, origem e trava global, `resolve`, `plan`, executor com timeouts, CLI com `--json`.
- **D13. Providers e ativação do mise:**
  - `package`, `tool` (mise, um runtime genérico), `service` (nginx e redis, com start `boot`), `ca`, `site` (template `static`), cada um com remoção testada ou "não remove";
  - a ativação do mise no shell, por um bloco gerenciado mínimo no rc. É o mesmo mecanismo que o `managed_block` do `file` generaliza no M5.
- **D14. Adaptadores** `linux` (base Ubuntu: apt, systemd, caminhos) e `wsl` sobre ele, com o comportamento portado do `machine/platform/wsl` a partir do relatório do D10 e nomes próprios do devstack:
  - tarefa SYSTEM com SHA e heartbeat, com script e hash numa pasta que só o administrador escreve;
  - hosts limitado a `.test`;
  - CA no Root do Windows;
  - firewall e `.wslconfig`;
  - binfmt do WSLInterop e caminhos absolutos do `powershell.exe`.
- **D15. `check`, release e bootstrap:** `devstack check` só leitura, build estático, release com SHA-256, `bootstrap.sh` e `preflight/fetch.sh`. Aceite: um job depois de cada release roda o `bootstrap.sh` contra a release publicada e falha fechado com um SHA trocado.
- **D16. Sinais e trailer:** no fim do M1, o script dos sinais de alerta, que abre a issue, e o trailer `Entrega:` no hook de commit e na CI.
- **Provas:** A1-M1, A2 parte 1, A9, A11 parte 1, A18, o aceite do D10, do D11 e do D15, e as fixtures negativas do D11 e do D16.

### M2. Cofre

Na abertura, o ADR do cofre (recipients, identidade, recuperação, saída com rotação, `apply` seguro).

- **D20.** `vault` com recipients, identidade por pessoa (`identity new/import`), recipient de recuperação, os tipos `env-file`, `file`, `glob` e `json`, filtro por máquina, `apply` seguro e os verbos `capture/apply/list/status/edit/recipients/rotated`.
- **Provas:** A1-M2, A4, A10 parte 1 e A12.

### M3. PHP, serviços e workers

Na abertura, o ADR de worker (isolamento por worktree, `singleton`).

- **D30. Provider `php`:**
  - versões da Sury em paralelo, um FPM e um socket por versão;
  - extensões por versão, inclusive as que os serviços exigem;
  - `sqlsrv` e `pdo_sqlsrv`, de fora da Sury, pelo repositório e pela chave da Microsoft, com o driver ODBC, que a app-a usa no 8.5;
  - `~/.local/share/devstack/php/<versão>/bin` com links para os binários da Sury (`php`, `php-fpm`, `phpize`, `php-config`), apresentado ao mise por `mise link php@<versão>`, e o bloco gerenciado do `mise.local.toml`;
  - atualização: patches da Sury entram pelo `apt upgrade` normal; a versão menor só muda pelo TOML; depois de um upgrade, o `check` acusa FPM parado ou extensão desativada, e o `install` reinicia o FPM e reativa as extensões;
  - workers chamam o binário da versão do projeto.
- **D31. Serviços** mysql, postgres, mongod, mailpit e sshd (o nginx veio no M1):
  - start `demand` e `manual`, polkit, parada por ociosidade, `ensure` com trava;
  - banco e usuário a partir de chaves do `.env`, com `Secret` por stdin;
  - senha divergente: observar tenta entrar com o valor do `.env`; se falha, a ação é `rewrite` (`ALTER USER` com `Secret` por stdin). É assim que a rotação chega ao banco;
  - faixa de versão e conflito de serviço único, com explicação.
- **D32. Sites e workers:** templates `laravel` e `wordpress`, opção `https`; pack `laravel` com horizon, reverb nas duas portas, schedule com `singleton = "host"`, pulse e vite, e isolamento por worktree.
- **D33. Provider `step` e a CLI pública** `ensure`, `step run` e `doctor` (com a chamada ao `doctor` do projeto e o `bwrap`), que o App-A vai usar no lugar dos caminhos de `machine/`.
- **Provas:** A2 completa, A3, A10 parte 2, A11 parte 2, A13 e A17-M3.

### M4. App-A, app-b e app-c migrados

- **D40.** `.devstack/` no app-a, no app-b (`main`) e no app-c. Cada repositório declara só os próprios sites. Cartões da decisão 21.
- **D41. Preflight de prod:** o adaptador `linux` em modo de observação, sem registry; o `deploy.sh` da app-a (cartão da decisão 21) chama o `preflight/fetch.sh` e roda `devstack check --project . --profile=prod`; o código PHP do App-A chama a CLI pública. Aceite na app-a: a CI dela roda o `deploy.sh` em dry-run contra o binário fixado.
- **D42. Cofre do time:** `devstack vault capture` no App-A, push em `<org>/team-dev-secrets`. O `.env.example` ganha as chaves que faltam, com valor falso.
- **D43.** `project remove` e `remove` com as regras de Remoção.
- **D44. Migração do `machine/`** (cartões da decisão 21 nos passos que mexem na app-a):
  - **Adoção genérica, sem comando novo:** o `install` dá a origem "adotado" ao que já está como o desejado (ADR 8). Vale para qualquer instalador anterior.
  - **Migração privada:** a limpeza dos nomes antigos do `machine/` e a volta segura são um script no repositório privado da app-a. Antes de mexer, ele guarda o estado anterior (cópia dos arquivos, definição da tarefa, impressão digital da CA, bloco de hosts) e tem o modo de desfazer. Os nomes reais nunca entram no repositório público.
  - **Código:** a tag do último commit com o motor restaura o código da app-a.
  - **Depois:** o motor de `machine/` sai, e o `expose` (túnel ngrok) sai junto. Fica só `server/gotenberg`, com o `common.sh` de que precisa, e regras, memória e docs do App-A são atualizadas no mesmo commit.
- **Provas:** A1-M4 e A17-M4 (assistidas, antes do D44 tirar o motor), A8, A11 parte 3, A14, A16 e o aceite do D41.

### M5. Perfil pessoal e workstation

Na abertura, o ADR de `files` (modos, templates, drift).

- **D50.** Provider `file` com os três modos, vários destinos, templates por SO e `files capture`. `profile.toml` e `profile.lock`.
- **D51.** Catálogo da workstation (tabela do mesh) e cofre pessoal com `env-token` e `login`.
- **D52.** O repositório pessoal vira o pacote pessoal:
  - `deploy.map` → `file`;
  - git-crypt → age, com escrita dupla;
  - a identidade age passa a viajar no perfil pessoal, cifrada por senha;
  - config do Claude (`CLAUDE.md`, `settings.json`, hooks, agents) + o step do `claude-replicate` e do `mcps-user.sh`;
  - os arquivos que o workstation lia por caminho passam a ser declarados.
- **Provas:** A1-M5, A5, A8b e A19.

### M6. Aposentar o mesh e limpar esta máquina

- **D60.** `docs/macos-notes.md` com o que está só em código que vai sair:
  - wrapper de LaunchAgent (TCC em volume `noowners`);
  - cura do volume fantasma, hoje quebrada: aponta para `topics/web/mac/launchdaemon-hardening.sh`, que foi apagado;
  - escada do prefixo do brew, PATH do sshd por `/etc/paths.d`, `otool -L`;
  - Remote Login por `launchctl print-disabled`;
  - `gui/<uid>` por SSH, MTU do Tailscale no `utun`;
  - `onboard-mac.md` e as memórias `feedback_*`.
- **D61.** Arquivar `henryavila/mesh-workstation` (público), com README apontando para a devstack. Antes: trocar o hook de pre-commit do repositório pessoal e limpar os restos.
- **D62.** Limpar esta máquina: FlyEnv e os fragmentos do web stack; o `command=` do `[boot]`; `~/.config/mesh` e `~/.local/state/mesh` (depois da A5); `~/Sync/mesh-status` e `mesh-history`.
- **D63.** Arquivar `<org>/wsl-legado`.
- **D64.** Recriar a VM do e2e WSL e o orquestrador na máquina nova, pelo script de `e2e/windows/`. Aceite: a VM recriada recebe um job real e o check run fica verde no SHA.
- **Provas:** A7, A15 e o aceite do D64.

### Depois (cada item pela regra do consumidor)

- TUI (Bubble Tea, paleta estática, só eventos).
- `clean`, `upgrade`, integração SSH/GitHub, peers.
- `expose` (túnel ngrok do `machine/`).
- **Hot file órfão do Vite.** Consumidor nomeado: app-f, que entra quando for registrado. Desenho previsto: um hook `step` do pack `laravel` lê cada `hotFile` declarado (`public/hot`, `public/inertia.hot`) e testa a porta com um connect de timeout curto (no WSL espelhado uma porta fechada em 127.0.0.1 espera em vez de recusar); arquivo com porta fechada falha com a dica "Vite parado: apague o arquivo ou suba o `npm run dev`"; o conserto move o arquivo para a quarentena pela API do `state`, sem apagar. Exige um ADR que amplie os efeitos do `doctor --fix`.
- Adaptador Linux completo (instalação) e adaptador Mac (com o operador, a partir de `docs/macos-notes.md`).

## Provas

"Auto" roda na CI. "Assistida" precisa do operador num ponto ✋ e registra a evidência no PR do marco.

### A1. O Fluxo, copiado do README, termina verde numa distro WSL limpa

| Fatia | Passos | Tipo | Marco |
|---|---|---|---|
| A1-M1 | 2, 5 e 6 com o projeto-fixture registrado, sem cofre | Auto na VM | M1 |
| A1-M2 | mais o 4, com o cofre do fixture e a identidade importada | Auto na VM | M2 |
| A1-M4 | 2, 4, 5 e 6 com os três projetos reais e o cofre real do time | Assistida na VM (sessão assistida) | M4 |
| A1-M5 | 2 a 6, com o perfil pessoal de fixture | Auto na VM | M5 |

O passo 1 fica com a A7.

### Demais provas

| Prova | O que prova | Tipo | Marco |
|---|---|---|---|
| **A2** | Parte 1: depois de `wsl --shutdown`, os sites respondem sem comando. Completa: com todos os terminais fechados por 10 minutos, os workers continuam ativos. | Auto | parte 1 no M1, completa no M3 |
| **A3** | Dois projetos-fixture com PHP 8.3 e 8.5 (as versões que a app-c e a app-a usam), sem `mise.toml` nem `.tool-versions`, com a versão só no `composer.json` (`~8.3.0` e `~8.5.0`): os dois sites respondem, cada um na sua versão, e `php -v` muda com a pasta pelo bloco gerenciado do `mise.local.toml`, num shell novo com o mise ativado. Um terceiro fixture com `^8.3` resolve para a maior versão da Sury, e o `validate` avisa. | Auto | M3 |
| **A4** | `vault capture` seguido de `vault apply` numa máquina limpa recria o `.env` byte a byte. Nenhum valor aparece em stdout, stderr, log ou JSON. Destino editado à mão não é sobrescrito sem `--force`. | Auto | M2 |
| **A5** | Perfil pessoal numa distro limpa: dotfiles, ferramentas e cofre pessoal aplicados; `devstack doctor` verde. | Auto | M5 |
| **A6** | A checagem de termos passa no repositório público e falha com um termo plantado, sem imprimir o termo. | Auto | M0 |
| **A7** | Na máquina nova do operador, Windows formatado: o passo 1 e depois o Fluxo inteiro, com o UAC real. | Assistida | M6 |
| **A8** | Dois projetos-fixture, um removido: só o que era exclusivo dele sai; nada de apt ou de dados sai sem flag; `remove` duas vezes é idempotente. | Auto | M4 |
| **A8b** | Um `file` editado à mão fica no `remove`. | Auto | M5 |
| **A9** | O `preflight/fetch.sh`, com um projeto-fixture público, baixa o binário fixado, confere o SHA-256 e falha fechado com um SHA trocado. Cache adulterado falha fechado; cache válido funciona sem rede; uma versão nova entra por troca atômica. | Auto | M1 |
| **A10** | Parte 1: `recipients remove` de um membro-fixture: a identidade dele não abre mais o cofre, o comando lista as credenciais a rotacionar, e o `status` as mostra até cada `vault rotated`. Parte 2: a senha de banco de um fixture, rotacionada por esse fluxo, faz o serviço recusar o valor antigo. | Auto | parte 1 no M2, parte 2 no M3 |
| **A11** | O estado do host (arquivos, serviços, pacotes) é igual antes e depois. Parte 1: `check` sobre os providers do M1. Parte 2: um `step.check` e um `doctor` de fixture rodam no `bwrap`; o `doctor` lê o banco pelo socket montado, e as tentativas de escrever fora do `scratch`, de rodar `systemctl --user start` e `busctl` falham sem mudar o host; sem `bwrap`, o item sai com o código 2. Parte 3: `check --profile=prod` num servidor-fixture não roda código do projeto. | Auto | parte 1 no M1, parte 2 no M3, parte 3 no M4 |
| **A12** | Identidade perdida: com a identidade de recuperação, um admin troca a chave pública da pessoa, e ela volta a abrir o cofre com a identidade nova. | Auto | M2 |
| **A13** | Serviços, sites e workers: (1) mysql, postgres, mongod, mailpit, nginx e sshd sobem e respondem; (2) banco e usuário criados a partir do `.env`; (3) dois `ensure` ao mesmo tempo não duplicam; (4) conflito de serviço único para com explicação; (5) em máquina limpa, o serviço único instala a maior versão da interseção; (6) start `boot`, `demand` e `manual` e parada por ociosidade; (7) templates `laravel` e `wordpress` com `https` em `redirect`, `both` e `off`; (8) reverb nas duas portas; (9) `schedule` com `singleton` roda uma vez com duas worktrees; (10) horizon isolado por worktree. | Auto | M3 |
| **A14** | Adoção genérica: numa distro com CA, serviço e o vhost de um site já iguais ao desejado, criados por um instalador-fixture, o `install` registra a origem "adotado" sem reinstalar; um `remove` seguinte não os retira; com a flag e a confirmação por item, retira. O script de migração da app-a tem o seu teste lá (decisão 21). | Auto | M4 |
| **A15** | Esta máquina depois do D62: novo login e reinício sem erro, nada chama recursos do mesh, o Mac segue funcionando com o mesh, e os repositórios do D61 e do D63 aparecem arquivados no GitHub. | Assistida | M6 |
| **A16** | Preflight saudável em Linux: num container Ubuntu sem WSL, sem registry e sem nada de desenvolvimento, só com o que o `profiles.prod` declara, `devstack check --project . --profile=prod` sai 0; tirando um pacote ou baixando o piso de uma extensão, sai 1 com a explicação. | Auto | M4 |
| **A17** | Contrato nos dois sentidos: o código PHP chama `devstack ensure` e `devstack step run` pela CLI pública, e o devstack chama o `doctor` do projeto e valida o schema 1. A17-M3 com um projeto-fixture Laravel; A17-M4 com a app-a, antes do D44. | Auto no M3; assistida na VM no M4 | M3, M4 |
| **A18** | `install` interrompido (processo morto entre aplicar uma ação e gravar o estado): o `install` seguinte converge pelo observado, um `create` interrompido fica com a origem "criado" (não "adotado"), um `rewrite` interrompido sobre recurso adotado continua "adotado", e nada `destructive` roda sozinho. | Auto | M1 |
| **A19** | Escrita dupla do cofre pessoal: o `secrets/` git-crypt e o cofre age têm o mesmo conteúdo, e restaurar da tag git-crypt devolve o estado anterior. | Auto | M5 |

## Riscos

- **Reescrita do núcleo em Go.** Mitigação: o comportamento e os casos de borda do `machine/` como especificação (D10); o `machine/` segue servindo o App-A até o M4.
- **Escopo voltando a crescer.** Mitigação: regra do consumidor com verificador, sinais de não-objetivo na CI, limites duros, sinais de alerta que bloqueiam a próxima leva.
- **Fakes mentindo.** Mitigação: contrato de provider contra o real, inclusive o Windows, e cartão só fecha com o check verde no SHA.
- **VM do e2e WSL indisponível.** Mitigação: o PR espera, a fila é reposta, sinal após 7 dias, a mesma VM e o mesmo orquestrador em outra máquina, imagem reproduzível.
- **Código de PR na VM do e2e.** Mitigação: forks recusados, VM sem credenciais e, do M1 em diante, restaurada a cada job.
- **Governança com um colaborador só.** Mitigação: checks obrigatórios no ruleset, agentes numa distro WSL sem interop e sem acesso aos tokens do operador, verificadores da `main` e aprovação assinada com chave de hardware.
- **`bwrap` bloqueado no ambiente.** Mitigação: experimento do D04 antes do ADR 3, e código 2 tratado como falha.
- **mise como dependência.** Mitigação: versão e SHA fixados, versões dos runtimes no lock. O PHP não depende do mise para funcionar.
- **Deploy dependente do GitHub Releases.** Mitigação: cache verificado no servidor, SHA-256, falha fechada (A9).
- **Vazamento no repositório público.** Mitigação: checagem de termos (D02, A6) e árvore neutralizada; o histórico não é reescrito (decisão 22).
- **Credencial que um ex-membro viu.** Mitigação: rotação obrigatória (decisão 20, A10).
- **Identidade perdida.** Mitigação: recipient de recuperação (A12).
- **Remoção destrutiva.** Mitigação: regras de Remoção, origem "adotado", A8 e A14.
- **Install interrompido.** Mitigação: trava global, journal e retomada pelo observado (ADR 10, A18).
- **Mac durante a transição.** Mitigação: escrita dupla do `secrets/` e o Mac no mesh até o adaptador Mac.

## Pendências

**Antes do D11:**
1. Cartão no repositório da skill do delegate: recusar rodada pelo orçamento por entrega e bloquear a leva com issue de sinal aberta.

**Do lado dos projetos (decidir no M4):**
1. app-b: PHP 8.3 (composer e CI) ou 8.5 (módulo de hoje)?
2. app-c: `LOCAL_SITE_URL` em `https://app-c.test`, ou o site com `https = "off"`?
3. app-a e app-b têm `APP_NAME="App-A"` e o mesmo prefixo do Horizon no mesmo Redis. O app-b ganha prefixo próprio ou não roda workers?
4. `auth.json` versionado no `main` do app-b: tirar do git e passar para o cofre.
5. Quem são os admins do cofre do time, e onde fica a identidade de recuperação?
6. app-d entra como projeto-fixture sem PHP (Node + uv)?
