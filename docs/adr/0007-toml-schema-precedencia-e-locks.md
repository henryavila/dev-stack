# 0007. TOML, schema gerado, precedência de fontes, perfis de projeto e locks

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: O arquivo do projeto; Arquitetura, Regras de código; Decisões por padrão; decisões do operador: n.º 1, 9 e 11)

## Contexto

O motor antigo descrevia cada módulo com um `module.env` próprio, numa pasta por módulo, e o plano v1 propunha um `project.env` plano com essas pastas. Esse formato não expressa listas de itens com estrutura (sites, workers, itens do cofre, steps) sem convenção de nome de chave: a app-a sozinha tinha 16 pastas de segredo, site e step. O mesh mantinha um parser de YAML próprio, que sai (decisão 14).

Os projetos já declaram versões em arquivos que outras ferramentas leem (`composer.json`, `package.json`, `.nvmrc`, `.tool-versions`, `mise.toml`). Repetir a versão no arquivo da devstack cria uma segunda fonte que diverge. E uma versão como `node@lts` muda com o tempo: sem lock, duas máquinas instalam versões diferentes do mesmo pedido.

## Decisão

**Um arquivo por projeto** (decisão 9): `.devstack/devstack.toml`, com `schema = 1` no topo. Chaves e identificadores em inglês; mensagens em português (decisão 1).

**Seções** do `devstack.toml`:

| Seção | Conteúdo |
|---|---|
| `project` | `id` e a faixa de versões do devstack que o projeto aceita |
| `php` | versão, extensões, pisos de extensão e `binary_env` (variável que aponta o PHP do servidor; só para perfis de projeto que só checam) |
| `runtimes` | o que o mise instala quando não sai das fontes |
| `apt` | pacotes |
| `services` | faixa de versão (`min`, `max` opcional), start, `needed_when`, banco e usuário a partir de chaves do `.env`, env que o serviço escreve |
| `sites` | domínio, aliases, root, template e `https` |
| `workers` | `cmd`, `needs`, porta com chave de env, `singleton = "host"` e isolamento por worktree |
| `vault` | repositório e itens |
| `steps` | `check` + `run` ou `script`, com `after` |
| `doctor` | comando do projeto que emite schema 1, `read_only` e `scratch` |
| `profiles.<nome>` | perfil de projeto |

Os campos de `sites`, `workers` e `vault` acima são os que o escopo já fixa. O resto do formato dessas três seções fica com os ADRs de site (M1), cofre (M2) e worker (M3).

**Schema.** O JSON Schema do `devstack.toml` é gerado das structs Go de `internal/config`. Ninguém o escreve à mão. A CI falha se o schema versionado divergir do gerado.

**Catálogo e packs.** `catalog/` e `packs/` são dados em TOML, sem Go. Só `internal/config` os lê.

**Fontes e precedência.** O devstack lê as fontes que existem e o TOML declara só o resto.
1. TOML > `mise.toml` e `.tool-versions` > `composer.json`, `package.json` e `.nvmrc`.
2. Valor explícito no TOML vence. O `validate` avisa quando ele diverge de uma fonte.
3. Sem valor no TOML, duas fontes cujas faixas não se cruzam são erro do `validate`, que cita as duas.
4. Fonte com faixa (`"php": "^8.3"`): vale a maior versão suportada pela Sury dentro dela, salvo `php.version` no TOML. Se mais de uma versão cabe, o `validate` sugere fixar no TOML.

**Seleção por pasta.** Quando a versão vem de fonte que o mise não lê, o devstack escreve um bloco gerenciado no `mise.local.toml` do projeto, sem tocar no resto do arquivo, e exige que o `mise.local.toml` esteja no `.gitignore`.

**Perfis de projeto.** O texto diz "perfil de projeto" (`profiles.<nome>`) ou "perfil pessoal" (`profile.toml`), nunca só "perfil".
- `inherit = true` (padrão): listas e mapas se fundem por chave com a base, e o perfil pode desligar seções inteiras.
- `inherit = false`: vale só o que o perfil declara, mais o `project`.
- `prod` é sempre `inherit = false`. Declara só o que o servidor precisa (apt, ferramentas, PHP pelo `binary_env`, faixa dos serviços, pisos de extensão) e só checa.

**Contrato de leitura e escrita no projeto.**
- **Lê:** o TOML, o lock, `.devstack/steps/*` e as fontes que o TOML nomeia, inclusive o `.env` para `needed_when` e as referências `env:`.
- **Escreve no projeto só:** os destinos do cofre; as saídas dos steps; as chaves de `.env` que o TOML declara; o bloco gerenciado do `mise.local.toml`; as ACLs da raiz do site. Estado nunca fica no projeto ([0008](0008-estado-do-host.md)).

**Locks.** Todos seguem o mesmo princípio: o que foi resolvido fica gravado, e atualizar é um comando explícito.

| Lock | Onde | Conteúdo |
|---|---|---|
| `devstack.lock` | `.devstack/devstack.lock`, versionado no projeto | versão do devstack e SHA-256 do binário de cada plataforma; `schema`; versões resolvidas dos runtimes (o lock do mise) |
| `profile.lock` | repositório do perfil pessoal | versões resolvidas dos runtimes do perfil pessoal, no mesmo formato da seção de runtimes do `devstack.lock` (ex.: `mise use -g node@lts`) |
| lock do host | estado do host | versão escolhida de cada serviço único por máquina ([0008](0008-estado-do-host.md)) |

**Perfil pessoal.** O `profile.toml` seleciona ferramentas, arquivos e o cofre pessoal. Ele, o `profile.lock` e o provider `file` (modos `overwrite`, `once` e `managed_block`, templates por SO, `files capture`; decisão 11) chegam no M5, com o ADR de `files` aberto naquele marco.

**Decisões de 2026-12-22**

- **Faixa do devstack** (decidido pelo operador em 2026-12-22, D05-53): a chave é `project.devstack`, por exemplo `">=0.3,<0.4"`.
- **Faixa com vários projetos** (decidido pelo operador em 2026-12-22, D05-54): em desenvolvimento, o binário instalado cabe na faixa de todos os projetos registrados, e o `validate` acusa quem não cabe. Em prod vale a versão exata do `devstack.lock`. Um projeto atrasado segura a atualização dos outros; dois binários disputariam o mesmo estado.
- **Schema ou chave desconhecidos** (decidido pelo operador em 2026-12-22, D05-55): os dois são erro do `validate`, com o caminho da chave.
- **Desligar uma seção** (decidido pelo operador em 2026-12-22, D05-56): com `inherit = true`, o perfil lista as seções em `disable`, por exemplo `disable = ["workers"]`. Cada seção mantém um tipo só no schema. Nome que não é seção, `project` ou seção que o mesmo perfil também declara são erro do `validate`.
- **`prod` com `inherit = true`** (decidido pelo operador em 2026-12-22, D05-57): erro do `validate`.
- **`devstack.lock` na lista de escrita** (decidido pelo operador em 2026-12-22, D05-58): o `.devstack/devstack.lock` entra no que o devstack escreve no projeto, só pelo `devstack update`, nunca por `install` ou `check`.
- **Comando que atualiza os locks** (decidido pelo operador em 2026-12-22, D05-59): `devstack update`. Ele resolve de novo as versões e grava os locks; não aplica nada no host.
- **Efeito do step** (consequência do D05-44, [ADR 0003](0003-efeitos-executor-so-leitura-e-sandbox.md)): cada item de `steps` declara em `effects` os efeitos além de `read`; sem declaração, o `step run` recusa.

Desta lista, **implementado**:
- Schema ou chave desconhecidos são erro, com o caminho da chave e a linha. A biblioteca aceita `ID` no lugar de `id`; o `config` recusa e diz a forma certa (`TestLoadProblems`, `TestLoadExample`).
- `project.devstack` é a faixa. O `app` a confere contra a versão do binário em cada projeto que lê: no `validate`, no `check`, no `project add` e, no `install`, em todos os registrados. Fora da faixa é falha; versão que não é de release é aviso (`TestValidate`).
- `disable` e `prod` com `inherit = true` ("Perfis de projeto", abaixo).
- A versão exata do lock em prod ("`devstack.lock` no `config`", abaixo).

**Ainda não implementados:** o `devstack update`, que grava os locks, e o efeito do step: a seção `steps` é recusada.

**Limites e recusas do `config`** (decididos pelo orquestrador na revisão do M1-05, 2026-12-27; **implementado**):
- **Tamanho:** `devstack.toml` acima de 64 KiB é erro, antes de decodificar. Prova: `TestLoadSizeLimit`.
- **Chaves desconhecidas:** saem uma a uma até 100; depois, um problema a mais diz quantas ficaram de fora e a partir de que linha. Acima de 100, as que têm o mesmo pai desconhecido viram uma linha só, sem conta; as de caixa errada não passam pelo limite nem entram na conta. A biblioteca gasta o quadrado do número delas. Prova: `TestLoadManyUnknown`.
- **Nome em `apt`:** casa `^[a-z0-9][a-z0-9+.-]*[a-z0-9+]$`. O apt lê `nginx-` como remover e `nginx=1` como versão. O padrão não basta: se o pacote não existe, o apt lê o `+` do fim como instalar (`nginx+` instala o `nginx`) e o ponto como expressão regular (`libc6.dev` casa `libc6-dev`), e há pacote real com os dois. O provider de `package` tem de conferir que o nome exato existe antes de instalar. Prova: `TestLoadAptName`.
- **`sites.<nome>.root`:** recusa caractere de controle e `;`, `{`, `}`, `$`, `"`, `'`, `\`, `#` e crase, que têm sentido na configuração do nginx. O provider de `site` continua obrigado a escapar o que grava. Prova: `TestLoadRootChars`.
- **Mensagens:** o erro de TOML do `devstack.toml` sai como a biblioteca escreve, sem corte; o caractere de controle e o de inversão de texto saem escapados, como os nomes de perfil listados. Valor citado de um arquivo, também do `devstack.toml`, é cortado em 100 bytes sem partir caractere, e o motivo do erro sai inteiro. Prova: `TestLoadTOMLErrorText`, `TestLoadTOMLErrorBidi`, `TestLoadProfileNames`, `TestLoadSourceMessages` e `TestLoadCitaCortado`.
- **`schema = 1.0`:** o `config` recusa; o JSON Schema o lê como o inteiro 1, e a descrição do schema avisa. Prova: `TestSchemaFloatVersion`.

**Perfis de projeto no `config`** (**implementado**, cartão M1-06):
- A base e o perfil pedido são fundidos e validados uma vez só; a chave e a linha do erro, e o `Requirement.Key`, apontam para onde a coisa está escrita (`profiles.dev.apt`). Perfil que não existe é erro que lista os que existem. Prova: `TestLoadProfileMerge` e `TestLoadProfileProblems`.
- O `disable` inválido e o `prod` com `inherit = true` são erro em qualquer perfil do arquivo, pedido ou não. O `disable` aceita também o nome de seção ainda não suportada, como `workers`. Prova: `TestLoadProfileProblems` e `TestLoadProfileMerge`.
- Com `inherit = false` ou `runtimes` no `disable`, o perfil não lê as fontes de versão. Prova: `TestLoadProfileSources`.

**Fontes de versão do node no `config`** (**implementado**, cartão M1-06; [ADR 0026](0026-nucleo-do-m1.md), item 4):
- **Ordem no mesmo nível** (escolha do executor): `mise.toml`, `.tool-versions`, `.nvmrc`, `package.json`. O pedido leva a faixa da primeira, com o nome do arquivo em `Requirement.Key`; duas legíveis que não se cruzam são erro. Prova: `TestLoadSourcePairs`.
- **Com `runtimes.node` no TOML:** é aviso a fonte que não se lê e a que não contém toda a faixa do TOML. Prova: `TestLoadSourceTOML` e `TestLoadSourceUnreadable`.
- **Fonte que não se lê** (`lts/*`, `latest`, `||`, arquivo inválido, mais de uma versão): erro quando é a primeira, aviso quando não é. Prova: `TestLoadSourceUnreadable` e `TestLoadSourceShapes`.
- **Espaço depois de `>=`, `>`, `<=`, `<`, `^` e `~`** é tirado nas fontes, e só nelas. Prova: `TestLoadSourceSpaces`.
- **Tamanho:** 64 KiB por fonte; 1 MiB no `package.json` (escolha do executor). Prova: `TestLoadSourceSize`.

**Cofre no `config`** (**implementado**, cartão M2-04; [ADR 0031](0031-cofre.md), itens 3 e 5):
- **Pedido:** cada item vira `vault-item/<project.id>/<item>`, com `kind`, `path` limpo, `repo` canônico, `scope` e `dir`; `env-file` leva `except`, mesmo vazio, e `json` leva `key`. O `json` em `~/` é `vault-item/<path>#<key>`, com `item` e sem `dir`. Prova: `TestLoadVaultExample`, `TestLoadVaultSpec` e `TestMergeVault`.
- **`repo`:** as formas do ADR 0031, item 3; qualquer outra é erro, e a mensagem não mostra o valor, que pode trazer um token. O pedido leva a forma canônica: `dono/nome` e `https://github.com/dono/nome`, com e sem `.git`, viram `https://github.com/dono/nome.git`; nos outros servidores, só o nome do servidor vai para minúsculas. Prova: `TestLoadVaultRepo`.
- **`path`:** só texto. No texto cru, é erro o absoluto, o `~` fora do `~/` do começo, `\` e o que termina em `/`, `.` ou `..`, que é pasta. No caminho limpo, é erro o que sai do projeto ou da pasta pessoal, o espaço na ponta, o caractere que não aparece na tela, qualquer parte `.git`, a pasta `.devstack` do projeto, `#` em `json`, `*` fora do último segmento de um `glob` e `?`, `[` e `]` em `glob`. Link, `git check-ignore` e o arquivo que o `glob` traz são do provider. Prova: `TestLoadProblems`.
- **Um item por destino:** dois itens no mesmo arquivo, um dentro do outro ou num `glob` que casa com ele são erro, sem diferenciar a caixa. Dois `json` dividem o arquivo com chaves diferentes. Prova: `TestLoadVaultClash`. Entre projetos, dois caminhos em `~/` que só diferem na caixa são pedidos diferentes aqui: quem os confere é o provider (M2-05).
- **`except`:** o nome ruim sai pela posição na lista, porque o elemento pode ser um `CHAVE=valor` colado. A regra da chave com dois donos olha só o item de caminho `.env`, e nenhuma seção escreve nele ainda. Prova: `TestLoadVaultProfile` e `TestExceptProblems`.
- **Perfil:** `repo`, `scope` e os campos do item se fundem; a lista `except` é a união. Prova: `TestLoadProfileFields` e `TestLoadVaultProfile`.
**`devstack.lock` no `config`** (**implementado**, cartão M1-42; [ADR 0030](0030-release-bootstrap-e-preflight.md), item 3): o `config` lê a versão do lock, e o `check --profile prod` a exige (D05-54). A seção de runtimes e a escrita pelo `devstack update` seguem **ainda não implementadas**.

## Como é verificado

- **Pureza do `config`:** o `depguard` do `.golangci.yml` (regra `pure`) já recusa import de `config` fora de `domain`.
- **Cobertura ≥ 90% em `config` e `resolve`:** o `scripts/check-coverage.sh` já mede `internal/config`, `internal/resolve` e `internal/plan` (ADR 0015).
- **Precedência, faixa e perfis:** testes de tabela no `config` (`source_test.go`, `profile_test.go`) e no `resolve` ([0012](0012-estrategia-de-testes.md)).
- **Schema gerado:** o `TestSchema` (`internal/config/schema_test.go`) compara `docs/schema/devstack-1.schema.json` com o gerado, no `go test` do gate, e regenera com `-update`.
- **Seleção por pasta e faixa da Sury:** a prova A3 (M3).
- **Mudança de formato:** mudar o `devstack.toml`, o `profile.toml` ou um lock exige atualizar este ADR e a regra `config-state` no mesmo commit (`keeping-rules-current`, item 2).

## Consequências

- O projeto declara pouco: o que já está no `composer.json` ou no `mise.toml` não se repete.
- O schema dá autocompletar no editor e erro com caminho no `validate`.
- O `config` precisa de leitores para cinco formatos de fonte, e cada divergência entre fontes vira mensagem do `validate`.
- O devstack escreve um arquivo do projeto (`mise.local.toml`), limitado a um bloco gerenciado e fora do git.
- Três locks com o mesmo princípio e donos diferentes: o projeto, o perfil pessoal e o `state`.

## Alternativas descartadas

- **`project.env` com pastas de módulo:** não expressa listas de itens com estrutura sem convenção de nome; a app-a precisaria de cerca de 20 pastas.
- **YAML com parser próprio:** o parser próprio do mesh sai (decisão 14); TOML é o formato do mise, que já é dependência.
- **Compilar o TOML para a árvore de `module.env` do motor bash:** mantinha as 34 mil linhas de bash; o núcleo é reescrito em Go (decisão 6).
- **Vários arquivos por projeto:** a decisão 9 fixa um arquivo único.
- **Versão só no TOML, sem ler as fontes:** duplica o que o `composer.json` e o `mise.toml` já dizem, e as cópias divergem.
- **Schema escrito à mão:** diverge das structs; a regra de fonte única pede gerar.

## Em aberto

Nenhum item.
