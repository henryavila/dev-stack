# Escopo refinado: devstack (v2)

Data: 2026-12-14. Status: escopo, arquitetura e marcos fechados em entrevista com o operador. Pronto para o M0.

Base: `2026-12-14-devstack.md` (v1). Este documento **substitui** da v1 as seções Decisões, Decisões em aberto, Arquitetura, Fases e Ordem. Continuam valendo da v1 o Objetivo, o fluxo de quem configura a máquina (com o ajuste da CLI no passo 5) e a lista de interações humanas.

Fontes:
- Sete investigações só de leitura feitas em 2026-12-14, salvas em `.ai/research/2026-12-14-devstack/`: mesh-workstation, mesh-identity, `machine/` do App-A, projetos consumidores, ferramentas existentes, post-mortem do mesh e padrão de decadência do `machine/`.
- O post-mortem em `2026-12-14-devstack-postmortem-mesh.md`. É ele que justifica as seções Arquitetura, Qualidade e Marcos.

## O produto em uma frase

Uma CLI de plataforma de desenvolvimento, pública, para o time e o operador:
- cada repositório declara em `.devstack/devstack.toml` o que precisa;
- o `devstack` instala a união do que os projetos registrados pedem mais o que o perfil pessoal seleciona;
- configura sites com TLS, serviços e workers;
- replica segredos do time e pessoais por um cofre age com chave por membro.

Nativo no host, sem containers. WSL agora; Linux e Mac depois, com o contrato de plataforma já separado.

## O que mudou em relação à v1

| Tema | v1 | v2 |
|---|---|---|
| Público | implícito | Time da org + operador. Repositório público, sem compromisso de comunidade. |
| Stacks | PHP + Node | **Poliglota** pelo mise. O núcleo não tem lógica por linguagem, exceto o FPM do PHP. |
| Motor | Copiar e renomear os ~21k de bash do `machine/` (D10) | **Núcleo em Go**, modelo de recursos. Porta o **comportamento** do `machine/`, não o formato. |
| Runtimes | Shims próprios + tarball de Node com SHA (D21, D22) | **mise** para todos os runtimes. PHP da Sury com FPM do devstack, CLI exposto ao mise por `mise link`. |
| Config do projeto | `project.env` + pastas de módulos | **`.devstack/devstack.toml` único**, com JSON Schema gerado do código. |
| Cofre | age por senha | **age com chave por membro**. Identidade age por pessoa, protegida por senha no repositório pessoal. |
| Preflight de prod | `deploy.sh` chama `machine/install.sh check --profile=prod` | `devstack check --project . --profile=prod`, **só leitura por tipo**, binário fixado por versão e SHA-256, em cache no servidor. |
| Interface | TUI no centro do fluxo | **CLI primeiro**. A TUI vem depois do M4, como consumidora fina do mesmo fluxo de eventos. |
| Entrega | Fases horizontais (motor → catálogo → projetos), e2e real só no fim (F7) | **Marcos verticais** (M0–M6), com e2e real desde o M0. |
| Escopo | Tudo na v1 | **Regra do consumidor**. Clean, upgrade, SSH/peers e TUI ficam para depois do M4 e só entram por essa regra. |
| Qualidade | Suíte verde | Arquitetura congelada antes do primeiro cartão, limites duros na CI, fakes provados contra o real e sinais de alerta medidos. |

## Decisões do operador (2026-12-14)

Todas as da v1 continuam, salvo as substituídas acima.

1. **Público:** time + operador. Docs e mensagens em português; código, chaves do TOML e identificadores em inglês.
2. **Poliglota:** nenhum runtime tem tratamento especial no núcleo, exceto o PHP, por causa do FPM.
3. **Tudo no host.** Sem Docker ou Podman. Serviço que não coexiste é um por máquina, com piso declarado. Pedidos que não fecham param o `install` com explicação.
4. **Cofre do time por recipients.**
   - Entrar no time: PR com a chave pública no arquivo de recipients do repositório do cofre; um admin recriptografa.
   - Sair: remover a chave e recriptografar.
5. **Identidade por pessoa.** Uma identidade age por dev, cifrada por senha no repositório pessoal. Máquina nova = a senha uma vez.
6. **Núcleo em Go**, binário estático.
7. **mise** como dependência, com versão e SHA fixados.
8. **Preflight de prod** pelo `check` do devstack, só leitura. "prod" é um perfil genérico declarado no `.devstack/` do App-A; o devstack não conhece Forge.
9. **`devstack.toml`** único por projeto.
10. **Plataformas:** só WSL implementado e provado. Linux nativo e Mac depois.
11. **`files` próprio** com `overwrite`, `once` e `managed_block`, templates por SO e `files capture`.
12. **Config do Claude** replicada pelo perfil pessoal (M5). Credenciais e tokens OAuth nunca viajam.
13. **Entram, depois do M4 e pela regra do consumidor:** remover/limpar, `upgrade` das ferramentas, SSH e GitHub. O `remove` de projeto entra no M4, com as regras da seção Remoção.
14. **Saem:**
    - `mesh ai`, `mesh run`;
    - auto-update entre máquinas e no login;
    - imagem compartilhada, `mesh-guard.zsh`, `MOSHI_PAIRING_TOKEN`;
    - o resto da lista "Mesh: o que sai" da v1.
15. **Sem rotação** de credenciais na migração git-crypt → age.
16. **Marcos verticais + regra do consumidor.** Uma funcionalidade só entra quando um projeto registrado ou o perfil precisa dela agora, e chega com o e2e que prova essa necessidade.
17. **CLI primeiro.** A TUI só depois do M4.
18. **E2E real desde o M0:**
    - Linux em container Ubuntu 26.04 com systemd na CI;
    - Windows/WSL num runner self-hosted do GitHub Actions na máquina do operador, que cria uma distro WSL descartável.
19. **Limites duros na CI**, que bloqueiam o merge:
    - arquivo ≤ 400 linhas, função ≤ 60;
    - núcleo v1 ≤ 15k linhas de Go sem testes;
    - hook bash ≤ 150 linhas;
    - cobertura ≥ 90% em `config`, `resolve` e `plan`;
    - regras de dependência entre pacotes.

    Mudar um número exige ADR.

## Decisões por padrão (revisáveis)

Ninguém decidiu ainda. O plano segue assim se o operador não disser outra coisa.

- **Repositório e comando:** `henryavila/dev-stack`, MIT, comando `devstack`. Pasta local `~/code/dev-stack`.
- **Node global** (mdprobe, atomic-skills): `mise use -g node@lts`.
- **União da política de start:** `boot` > `demand` > `manual`.
- **Extensões de PHP por versão:** a união, por versão, dos `ext-*` do `composer.json` com a lista explícita `php.extensions` dos projetos daquela versão.
- **Identidade do projeto:** pasta registrada + `project.id`. Worktrees são checkouts do mesmo projeto, e cada uma vira uma instância de worker com isolamento declarado.
- **Estado nunca dentro do projeto.** Tudo em `~/.local/state/devstack`.
- **Site:** `https = "redirect" | "both" | "off"`, padrão `redirect`.
- **Escrita fora do projeto:** pelo tipo `json`, com merge por chave. Duas fontes na mesma chave param o `install`.
- **Composer `auth.json`:** `http-basic` no cofre do time, `github-oauth` no pessoal.
- **Forge e Cloudflare:** no cofre pessoal na migração.
- **TablePlus:** `library.json` como `file` no cofre pessoal. O merge e a reexportação não são portados.
- **`codex/config.toml`:** `files` em modo `once` com template por SO.
- **CA local:** gerada em Go (`crypto/x509`), sem mkcert.
- **Catálogo de shell:** as ferramentas que o mesh instala hoje, inclusive forgit, dust, duf, gping, xh, sd e procs. tmux e herdr: opcionais, fora do padrão.
- **Referência a estudar antes do M1:** Lerd (Go, clone do Herd para Linux e WSL; roda o PHP em Podman).

## Arquitetura

Congelada no M0, antes do primeiro cartão de funcionalidade. Mudança estrutural é um cartão próprio, com ADR e revisão do operador.

### Modelo

Recursos, como Terraform e Ansible: **desejado → observado → plano → aplicar**. O plano é puro e testável sem máquina. Cada ação declara o seu efeito.

```
devstack/                        (público, Go)
  cmd/devstack/                  main: monta as dependências e chama app
  internal/
    domain/                      tipos puros: Requirement, Resource, State, Action{Effect}, Plan, Secret, Event
    config/                      TOML → Requirements; schema JSON gerado das structs
    resolve/                     união de projetos + perfil → estado desejado; conflitos (puro)
    plan/                        desejado × observado → ações com efeito (puro)
    provider/                    um por tipo de recurso: Observe() e Apply(action)
      apt/ mise/ phpfpm/ unit/ site/ ca/ file/ vault/ hook/
    host/                        portas: Exec, FS, Clock, Platform (interfaces + implementação real)
    platform/{wsl,linux,macos}/  adaptadores do contrato de plataforma; macos responde "não suportado"
    app/                         casos de uso: install, check, remove, doctor, vault, project
    ui/cli/                      CLI: saída texto e --json schema 1, a partir de eventos
    testkit/                     fakes compartilhados (um por ferramenta) + harness de contrato
  catalog/                       recursos declarativos (TOML); hooks só onde não há driver
  packs/laravel/                 modelos de worker: horizon, reverb, schedule, pulse, vite
  windows/install-wsl.ps1
  bootstrap.sh                   só bash e curl: baixa o binário fixado com SHA
  docs/                          leitura humana: SPEC.md, adr/, contratos, macos-notes.md
  .ai/                           trabalho de agente: plans/, research/, memory/
  .claude/rules/                 regras por caminho; apontam para os ADRs
  AGENTS.md, CLAUDE.md           roteador multi-ferramenta e entrada (contrato único)
```

### Regras

- **Dependência entre pacotes** (`go-arch-lint` ou `depguard`, na CI):

  | Pacote | Pode importar |
  |---|---|
  | `domain` | nada |
  | `config`, `resolve`, `plan` | só `domain` |
  | `provider/*`, `platform/*` | `domain` e `host` |
  | `app` | `config`, `resolve`, `plan` e as **interfaces** de provider |
  | `ui/*` | só `app` e `domain` (eventos) |
  | `cmd` | monta tudo |

- **Efeito declarado.** Toda `Action` tem `Effect`: `read`, `create`, `start`, `rewrite` ou `destructive`.
  - `check` e prod usam um `ReadOnlyExecutor`, que **por tipo** não aplica.
  - `doctor --fix` só aplica efeitos permitidos no escopo: serviço parado vira `start`, nunca `create`.
- **`Secret` é um tipo.**
  - Não tem `String()`.
  - É mascarado em log e erro.
  - Chega ao cliente (mysql, psql etc.) por stdin ou arquivo 0600, nunca por argv.
  - Um lint proíbe formatar segredo.
- **Catálogo declarativo, com drivers em Go:**
  - pacote apt;
  - release do GitHub com SHA (o padrão do rtk no mesh);
  - ferramenta do mise;
  - unidade systemd;
  - arquivo.
- **Hook bash é exceção:**
  - só onde não há driver;
  - roda como **processo separado**, nunca por `source`;
  - entrada por env/JSON, saída em schema 1;
  - no máximo 150 linhas, shellcheck obrigatório;
  - `check` sempre sem sudo.
- **Sem estado global mutável** e sem variável de ambiente como costura de teste no código de produção. Dependências entram por construtor.
- **Vocabulários tipados** (estado de unidade, efeito, item) definidos uma vez. Nada de string comparada em vários arquivos.
- **Fonte única:** schema JSON, help da CLI e tabelas do README gerados do código. A CI falha se divergirem.
- **A UI não tem regra.** CLI hoje e TUI depois consomem o mesmo fluxo de `Event`. O TTY é preservado: nunca rodar o motor atrás de `| tee`.

### Contrato de plataforma

Igual à v1. Um adaptador por sistema cobre:
- pacotes;
- serviços;
- CA e hosts;
- rede e firewall;
- terminal;
- PATH de sessão SSH.

Nenhum código fora de `platform/` testa o nome da plataforma. Isso é verificado por lint.

### Tipos de recurso

`package` (apt), `tool` (mise ou release), `service` (unit), `site`, `worker` (unit de usuário), `ca`, `file`, `vault-item` e `step` (hook do projeto).

`runtime` e `php-ext` deixam de ser módulos e viram responsabilidade dos providers `mise` e `phpfpm`.

## Qualidade e governança

### Testes

| Camada | O que prova | Como |
|---|---|---|
| Unidade pura | config, resolve, plan: união, conflito, efeitos | Tabela + golden. Propriedades: a união é comutativa e um plano aplicado vira plano vazio. Cobertura ≥ 90%. |
| Contrato de provider | O fake se comporta como o real | **A mesma suíte** roda contra o fake (sempre) e contra o real num container Ubuntu 26.04 com systemd (toda noite e em todo PR que mexe no provider). Fake que diverge quebra a CI. Fakes vivem só em `testkit/`. |
| E2E Linux | Critérios de aceite sem a parte Windows | `devstack` de verdade sobre projetos-fixture, no container com systemd, em todo PR. |
| E2E WSL | Critérios com Windows: CA, hosts, firewall, `wsl --shutdown` | Runner self-hosted no Windows do operador, com distro WSL descartável, em todo PR que mexe em `platform/wsl`, `site` ou `ca`, e antes de cada release. |
| Lints | As classes de bug já conhecidas | Regras do mesh portadas: sem `eval`, sem `grep -q` em pipe, sem caminho de outro repo. Mais tamanho, duplicação (`dupl`), dependências, plataforma e segredo. |

**Proibido:**
- assert de grep estático, do tipo "o texto existe no arquivo";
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
- instaladores que editam o rc (zinit, atuin).

### Governo do escopo

- **`docs/SPEC.md`** com objetivos e **não-objetivos**:
  - containers;
  - gestão de frota e comandos em várias máquinas;
  - sincronização entre máquinas fora do cofre;
  - GUI;
  - auto-update no login;
  - lógica de framework no núcleo (fica em `packs/`);
  - Mac e Linux antes da F9.
- Uma dependência nova em `go.mod` ou um pacote novo de topo exige ADR. A CI confere.
- **Regra do consumidor** (decisão 16).
- **Limites** (decisão 19).
- **Regra de corte:** funcionalidade com mais `fix` que `feat` em 30 dias vai para revisão de desenho ou sai.

### Processo com o delegate

1. O cartão implementa contra os ADRs e as interfaces do M0 e nunca inventa estrutura.
2. **Orçamento de retrabalho:** mais de 2 rodadas de correção num cartão param o trabalho para uma revisão de desenho. O veredito registra a causa: lacuna de spec, de arquitetura, fake divergente ou erro do executor.
3. **Uma worktree por execução.** O runner recusa pasta suja ou compartilhada.
4. **Sem "não mexa em X" que force cópia.** Código compartilhado nasce num cartão próprio, na fila antes.
5. **O cartão só fecha com o e2e da área verde.**
6. **Status com no máximo 30 linhas** (`.ai/memory/devstack-status.md`), reescrito e não acumulado. Plano encerrado vai para `.ai/plans/archive/`.

### Sinais de alerta

Um script na CI calcula estes sinais toda semana e publica o resultado no resumo do job.

| Sinal | Alerta quando |
|---|---|
| Commits `fix` | > 40% em 30 dias (mesh: 48–52%) |
| Mesmo arquivo corrigido 3× em 7 dias | ≥ 5 arquivos (mesh: 62) |
| Último e2e real verde | > 14 dias ou > 100 commits |
| Crescimento | > 5k linhas/semana, ou núcleo acima de 15k |
| Dependência ou pacote de topo sem ADR | qualquer ocorrência |
| Commits num dia | > 30 sem e2e verde no mesmo dia |
| Commits só de docs ou plano | > 50% (mesh-identity: 74%) |

## O arquivo do projeto

`.devstack/devstack.toml`, com `schema = 1` e a faixa do devstack aceita. O lock exato fica em `.devstack/devstack.lock`: tag, SHA e schema. O arquivo lê o que já existe nas fontes do projeto (`composer.json`, `package.json`, `.nvmrc`, `.tool-versions`, `mise.toml`) e só declara o resto.

Seções:
- `project`: id e faixa do devstack.
- `php`: versão, extensões, pisos de extensão.
- `runtimes`: o que o mise instala, quando não sai das fontes.
- `apt`
- `services`: piso, start, `needed_when`, criação de banco e usuário a partir de chaves do `.env`, env que o serviço escreve.
- `sites`: domínio, aliases, root, template, https.
- `workers`: cmd, needs, porta com chave de env, `singleton = "host"`, isolamento por worktree.
- `vault`: repositório e itens.
- `steps`: `check` + `run` ou `script`, com `after`.
- `doctor`: comando do projeto que emite schema 1.
- `profiles.<nome>`: sobreposição; `prod` só checa.

O exemplo completo do App-A e o curto do app-c estão no relatório de consumidores. Vão para `docs/` da devstack com nomes neutros e para `app-a/.devstack/` no M4.

**Contrato devstack ↔ projeto:**
- **Lê** o TOML, o lock, `steps/*` e as fontes que o TOML nomeia, inclusive o `.env` para `needed_when` e as referências `env:`.
- **Escreve no projeto** só os destinos do cofre, as saídas dos steps, as chaves de `.env` que o TOML declara e as ACLs da raiz do site.
- **Expõe** uma CLI pública estável: `devstack ensure --service=mysql --json`, `devstack step run <id> --json`, `devstack check`. O código PHP do App-A passa a chamar isso, não caminhos de `machine/`.
- **Schema 1 da saída JSON** é API versionada.

## Cofre

- **Formato:** age pela biblioteca Go (`filippo.io/age`). Arquivo de recipients e um arquivo cifrado por escopo no repositório do cofre.
- **Tipos de item:**
  - `env-file`, `file`, `glob` e `json` (merge por chave), que o App-A usa no M2;
  - `env-token` e `login` (check + login interativo), que o perfil usa no M5.
- **Filtro por máquina** em cada item.
- **Resolvedores de destino por SO.**
- **Verbos:**
  - `capture` monta o texto puro em pasta 0700, abre o editor, mostra resumo e diferença, cifra e oferece commit e push;
  - `apply`, `list`, `edit`;
  - `status` compara HMAC com chave, nunca o texto puro;
  - `recipients add|remove` recriptografa.
- **Nunca imprime valor fora do editor.** A garantia vem do tipo `Secret`.
- **CA local e chaves privadas** (SSH, gpg, credenciais do Claude, tokens OAuth) nunca entram no cofre.

**Migração do mesh-identity (M5):**
- Pode rodar nesta máquina, que já tem a chave git-crypt e o texto puro.
- **Escrita dupla:** `secrets/` (git-crypt) continua no `main` até o Mac sair do mesh.
- O hook de pre-commit do mesh-identity depende do mesh-workstation e precisa ser trocado antes de arquivá-lo.
- Tirar o filtro git-crypt: o bloco do `.gitattributes` e o `git rm secrets/` vão no mesmo commit; depois, `unset filter.git-crypt.*` em cada clone.
- Rollback: tag no último commit git-crypt. A chave fica no 1Password até a A5 passar em duas máquinas.

## Remoção (sem repetir o mesh)

O uninstall do mesh não funciona e dá muito erro. Regras:

1. **Só remove o que o próprio devstack instalou**, registrado no estado do host com a origem e o hash do que foi escrito.
2. **Nada sai sem plano.** `remove` mostra o plano; aplicar exige `--apply`.
3. **Contagem de referências.** Item pedido por outro projeto ou pelo perfil não sai.
4. **Pacotes apt e dados** (bancos, diretórios de dados de serviço) nunca saem por padrão: exigem flag própria e confirmação por item.
5. **`files`:** só remove se o hash bater. Se o arquivo foi editado à mão, avisa e mantém.
6. **Todo provider que tem `Apply` de criação tem a remoção testada no contrato**, ou declara que não remove. O validador do catálogo recusa o que não tiver nenhum dos dois.
7. **Remover é idempotente e continua depois de uma falha**, com um relatório único no fim.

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
| SSH/GitHub, peers, `mesh clean`, `wsl-compact.ps1`, `mesh upgrade` | regra do consumidor | depois do M4 |
| menu TS, parser YAML, `mesh run`, auto-update, mesh-status, mesh-snap, Syncthing, code-server, FlyEnv, Flock, bundles de IA, `mesh ai` | saem | — |

## Marcos

Cada marco é vertical: termina com algo usável de ponta a ponta e com o e2e real verde. Cada tarefa de código passa pela skill `atomic-skills:delegate`, nas regras do Processo acima. O `machine/` do App-A continua servindo o App-A sem mudança até o M4.

### M0. Fundação (nenhuma funcionalidade)

- **D01.** Repositório, licença, README e `docs/SPEC.md` (objetivos e não-objetivos). A CI cobre:
  - `go test`, `golangci-lint`, limites de tamanho, regras de dependência, `dupl`, shellcheck;
  - checagem de termos proibidos em todo arquivo versionado, inclusive `.ai/` e `.claude/` (lista fora do repositório público; também no pre-push);
  - o script dos sinais de alerta.
- **D02.** ADRs (orquestrador):
  1. modelo de recursos;
  2. regras de dependência;
  3. efeitos e executor só-leitura;
  4. `Secret`;
  5. hooks como processo;
  6. saída schema 1 e códigos 0/1/2;
  7. TOML e schema gerado;
  8. estado do host e proveniência;
  9. contrato de plataforma.
- **D03.** Esqueleto de pacotes com as interfaces (`domain`, portas de `host`, interface de provider, `Event`) e `testkit` com o harness de contrato. É um cartão estrutural, revisado pelo operador.
- **D04.** Infraestrutura de e2e: container Ubuntu 26.04 com systemd na CI e runner self-hosted no Windows do operador com distro WSL descartável. Um e2e "hello" verde nos dois.
- **D05.** Pôr `machine/tests` na CI da app-a, como linha de base do comportamento a portar.
- **D06.** Camada de instruções para IA, adaptada da app-a.
  - **Já feito em 2026-12-14:** `AGENTS.md` (roteador), `CLAUDE.md` (entrada e HARD GATES), `.claude/rules/` com `keeping-rules-current` (sempre ativa) e `placement`, `.ai/memory/` com índice e o registro de antipadrões AP-1..AP-14, `autoMemoryDirectory` local.
  - **Falta (código, pelo delegate):**
    - hook `ai-context-lint`: memória órfã, índice acima de 120 linhas, regra que carrega sempre fora da lista, link morto;
    - hook `adversarial-review`: impressões digitais dos AP-x numa edição (`--no-verify`, `//nolint`, `t.Skip`, limite reduzido, `source` de hook, `| grep -q`);
    - rodar os dois também na CI.
  - **Regras por caminho:** escritas junto com cada ADR do D02, apontando para ele.
  - **Não portar da app-a:** `.context/`, `.ai/guidelines/`, gerador de ponteiros do Cursor, doctor de adapters, `AGENTS.md` aninhados e ledgers. Só entram se houver consumidor.

### M1. Esqueleto andando

Um projeto-fixture, do zero ao site com cadeado.

- **D10.** `config` + `devstack validate`, `registry` (`project add/list`), `resolve`, `plan`, executor, CLI com `--json`.
- **D11.** Providers `apt`, `mise` (um runtime genérico), `unit` (redis), `ca`, `site` (template `static`).
- **D12.** Adaptador `wsl`, com o comportamento portado do `machine/platform/wsl`:
  - tarefa SYSTEM com SHA e heartbeat;
  - hosts limitado a `.test`;
  - CA no Root do Windows;
  - firewall e `.wslconfig`;
  - binfmt do WSLInterop e caminhos absolutos do `powershell.exe`;
  - limpeza dos nomes antigos (`AppWindowsSync`, `app-sites`, `app-root-ca`, `app-sshd`, `/etc/app-a`).
- **D13.** `devstack check` só leitura, build estático, release com SHA-256 e `bootstrap.sh`.
- **Provas:** A1 parcial (passos 2, 4 e 5 da v1 com o fixture), A2 e A6.

### M2. Cofre

- **D20.** `vault` com recipients, identidade por pessoa, os tipos `env-file`, `file`, `glob` e `json`, filtro por máquina, e `capture/apply/list/status/edit/recipients`.
- **Provas:** A4 e A10.

### M3. PHP, serviços e workers

- **D30.** Provider `phpfpm`: versões da Sury em paralelo, um FPM e um socket por versão, extensões por versão, `mise link`. Workers chamam o binário da versão do projeto.
- **D31.** Serviços mysql, postgres, mongod, mailpit, nginx e sshd:
  - start boot/demand/manual, polkit, parada por ociosidade, `ensure` com lock;
  - banco e usuário a partir de chaves do `.env`, com `Secret` por stdin;
  - conflito de serviço único para o `install` com explicação.
- **D32.** Templates de site `laravel` e `wordpress`, opção `https`. Workers e pack `laravel`: horizon, reverb com as duas portas, schedule com `singleton = "host"`, pulse, vite, isolamento por worktree.
- **Provas:** A3 com PHP 8.3 e 8.5.

### M4. App-A, app-b e app-c migrados

- **D40.** `.devstack/` no app-a, no app-b (`main`) e no app-c. Cada repositório declara só os próprios sites.
- **D41.** `deploy.sh`: o preflight baixa o devstack fixado (versão + SHA, cache, falha fechado) e roda `devstack check --project . --profile=prod`. O código PHP do App-A chama a CLI pública.
- **D42.** Cofre do time: `devstack vault capture` no App-A, push em `<org>/team-dev-secrets`. O `.env.example` ganha as chaves que faltam, com valor falso.
- **D43.** `project remove` e `remove` com as regras de Remoção.
- **D44.** Remover o motor de `machine/`. Fica só `server/gotenberg`, com o `common.sh` de que precisa. Regras, memória e docs do App-A atualizadas no mesmo commit.
- **Provas:** A1 completo pelo README numa distro limpa, A8 e A9.

### M5. Perfil pessoal e workstation

- **D50.** Provider `file` com os três modos, vários destinos, templates por SO e `files capture`. `profile.toml`.
- **D51.** Catálogo da workstation (tabela acima) e cofre pessoal com `env-token` e `login`.
- **D52.** mesh-identity vira o pacote pessoal:
  - `deploy.map` → `file`;
  - git-crypt → age, com escrita dupla;
  - config do Claude (`CLAUDE.md`, `settings.json`, hooks, agents) + o step do `claude-replicate` e do `mcps-user.sh`;
  - os arquivos que o workstation lia por caminho passam a ser declarados.
- **Provas:** A5.

### M6. Aposentar o mesh e limpar esta máquina

- **D60.** `docs/macos-notes.md` com o que está só em código que vai sair:
  - wrapper de LaunchAgent (TCC em volume `noowners`);
  - cura do volume fantasma, hoje quebrada: aponta para `topics/web/mac/launchdaemon-hardening.sh`, que foi apagado;
  - escada do prefixo do brew, PATH do sshd por `/etc/paths.d`, `otool -L`;
  - Remote Login por `launchctl print-disabled`;
  - `gui/<uid>` por SSH, MTU do Tailscale no `utun`;
  - `onboard-mac.md` e as memórias `feedback_*`.
- **D61.** Arquivar `henryavila/mesh-workstation`, com README apontando para a devstack. Antes: trocar o hook de pre-commit do mesh-identity e limpar os restos.
- **D62.** Limpar esta máquina:
  - FlyEnv e os fragmentos do web stack;
  - o `command=` do `[boot]`;
  - `~/.config/mesh` e `~/.local/state/mesh` (depois da A5);
  - `~/Sync/mesh-status` e `mesh-history`.
- **D63.** Arquivar `<org>/wsl-legado`.
- **A7:** a máquina nova do operador, Windows formatado.

### Depois (cada item pela regra do consumidor)

- TUI (Bubble Tea, paleta estática, só eventos).
- `clean`, `upgrade`, SSH/GitHub/peers.
- Adaptadores Linux e Mac (F9 da v1, com o operador).

### Ajuste no fluxo da v1

O passo 5 deixa de ser "No `devstack`: Instalar, Windows, Iniciar tudo" e passa a ser `devstack install`, que mostra o plano, pede um UAC para CA, hosts e firewall, e sobe os serviços.

## Provas

A1–A7 da v1 continuam, distribuídas nos marcos acima. Todas são automatizadas. A A7 é o teste final na máquina do operador.

Novas:
- **A8.** Dois projetos-fixture, um removido:
  - só o que era exclusivo dele sai;
  - `file` editado à mão fica;
  - nada de apt ou de dados sai sem flag;
  - rodar `remove` duas vezes é idempotente.
- **A9.** O preflight do `deploy.sh` em dry-run baixa o binário fixado, confere o SHA e falha fechado com um SHA trocado.
- **A10.** `vault recipients remove` de um membro-fixture: a identidade dele não abre mais o cofre recriptografado.

## Riscos

- **Reescrita do núcleo em Go.** Mitigação: o comportamento e os casos de borda do `machine/` como especificação; o `machine/` segue servindo o App-A até o M4.
- **Escopo voltando a crescer.** Mitigação: regra do consumidor, SPEC com não-objetivos verificado na CI, limites duros, sinais de alerta.
- **Fakes mentindo.** Mitigação: contrato de provider rodado contra o real e cartão só fecha com e2e verde.
- **Runner self-hosted indisponível** (máquina desligada). Mitigação: os PRs que tocam a parte WSL esperam o runner; o resto segue pela CI Linux.
- **mise como dependência.** Mitigação: versão e SHA fixados. O PHP não depende do mise para funcionar.
- **Deploy dependente do GitHub Releases.** Mitigação: cache no servidor, SHA, falha fechada.
- **Vazamento no repositório público.** Mitigação: checagem de termos e A6.
- **Remoção destrutiva.** Mitigação: regras de Remoção e A8.
- **Mac durante a transição.** Mitigação: escrita dupla do `secrets/` e o Mac no mesh até a F9.

## Pendências do lado dos projetos (decidir no M4)

1. app-b: PHP 8.3 (composer e CI) ou 8.5 (módulo de hoje)?
2. app-c: `LOCAL_SITE_URL` em `https://app-c.test`, ou o site com `https = "off"`?
3. app-a e app-b têm `APP_NAME="App-A"` e o mesmo prefixo do Horizon no mesmo Redis. O app-b ganha prefixo próprio ou não roda workers?
4. `auth.json` versionado no `main` do app-b: tirar do git e passar para o cofre.
5. Quem são os admins do cofre do time?
6. app-d entra como projeto-fixture sem PHP (Node + uv)?
