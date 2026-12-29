# 0031. Cofre: formato, identidade, `apply` seguro e rotação

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende os ADRs [0004](0004-tipo-secret.md), [0007](0007-toml-schema-precedencia-e-locks.md) e [0026](0026-nucleo-do-m1.md).
- **Origem:** escopo v2, "Cofre" e D20; decisões do operador 4, 5, 20, 23 e 24. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

O escopo diz o que o cofre faz. Faltavam o formato em disco, onde a identidade fica, como observar um destino sem pedir senha e o que acontece quando alguém edita o `.env` à mão.

## Decisão

### 1. Pacotes

- **`internal/seal`** (novo, puro, importa só `domain`; teto 1.150 linhas, pelo [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md)): age, formato do conteúdo, leitor de `.env`, merge de JSON e impressões digitais. Entra em `scripts/gate-packages.txt`, `scripts/limits/ceilings.tsv` e numa regra `seal` do `depguard`, que só `internal/provider/vault` importa.
- **`internal/provider/vault`:** o provider de `vault-item` e as operações dos verbos. O `app` as recebe pela interface do item 7; não importa `seal`.
- **Biblioteca:** `filippo.io/age` v1.4.0. Medido em 2026-12-28, com a chave híbrida: três recipients abrem o mesmo arquivo; tirado um, a identidade dele não abre o novo; a cifra por senha leva cerca de 1 s, e a senha errada é erro (`TestVaultRecipients` e `TestLockIdentity`, em `internal/seal`).
- **Chave:** só a híbrida pós-quântica do age (ML-KEM-768 com X25519), `age1pq1…`. O histórico do git guarda o texto cifrado para sempre, e quem o copiar hoje abriria a chave X25519 com um computador quântico no futuro. O age v1.4.0 já marca a X25519 como obsoleta, e trocar de tipo depois obrigaria a recifrar tudo. A clássica (`age1…`) é recusada na lista e na identidade, com a instrução de criar outra. A chave pública tem 1.959 caracteres: com 50 pessoas, o `recipients.toml` mede 100 KB e cada `<escopo>.age` começa em 106 KB, dentro dos limites do pacote (512 KiB e 8 MiB; `TestFiftyRecipients`). O `rotation.toml` tem limite próprio, 8 MiB: 20 projetos, 50 chaves e 30 saídas são 30.000 linhas e 4 MB, lidos em cerca de 0,1 s (`TestRotationLarge`).
- **`Reveal()`** passa a ser aceito em `internal/seal` e `internal/provider/vault` (lista do L-SEC).

### 2. Repositório do cofre

| Arquivo | Conteúdo |
|---|---|
| `recipients.toml` | `schema = 1` e uma tabela `[[recipient]]` por pessoa: `name`, `key` (`age1pq1…`) e `recovery = true` em exatamente uma |
| `<escopo>.age` | age com armadura; o texto puro é JSON `{"schema":1,"scope":"<escopo>","items":{"<id>":{"kind":"…","files":[{"path":"…","mode":"0600","data":"<base64>"}]}}}` |
| `rotation.toml` | `schema = 1` e uma tabela `[[pending]]`: `id` (`<escopo>/<item>/<chave>`), `member`, `since`, `rotated` (data ou ausente) |

- Sem nenhuma `recovery`, ou com mais de uma, nada é cifrado: erro.
- `scope` é obrigatório e fica dentro do texto cifrado, porque o nome do arquivo não é autenticado: sem ele, quem troca dois `.age` de lugar no repositório grava os segredos de um projeto no outro. Abrir com outro escopo é erro que diz os dois nomes; escopo não é segredo.
- Escopo, id de item e nome de pessoa têm até 128 bytes, e `path` até 1.024; escopo e id não têm `/`, e nenhum deles tem caractere que não aparece na tela. O id de rotação aceita a soma das partes, para todo `path` cifrado caber nele.
- Nos dois TOML, cada linha tem até 4 KiB e cada tabela até 20 linhas com conteúdo: o tempo do leitor cresce ao quadrado do número de chaves.
- `schema` maior que o conhecido é erro que manda atualizar o devstack.
- `rotation.toml` mostra nome de chave, nunca valor. O repositório do cofre é privado.
- **Clone** em `Ports.Data/vault/<sha256 da url, 12 hex>`. `repo` é `dono/nome` (vira `https://github.com/dono/nome.git`), uma URL `https://` ou `file://`. Qualquer outra forma é erro. O devstack usa o `git` da máquina e as credenciais dela. No GitHub, a pasta do clone não diferencia a caixa da URL. O clone nasce em `<pasta>.novo` e só no fim ganha o nome.
- **Ramo que não existe no remoto**, porque sumiu ou porque o clone é de um remoto vazio que ganhou commit em outro ramo: `domain.ErrNeedsUser` com a pasta. O devstack nunca renomeia nem apaga um clone que já tem nome, e o cofre que há nele continua valendo; quem guarda o que não foi enviado e move a pasta é a pessoa. Publicado no mesmo ramo, o `pull` comum resolve (`TestCofreRamoSumiu`, `TestCofreRemotoVazio`).
- **O que o git não roda:** no clone, `core.hooksPath` e `core.fsmonitor` ficam desligados, até os do config da pessoa (`TestCofreHooksDaPessoa`), e o git nunca pergunta senha (`TestCofreSemPergunta`).
- Leitura faz `git pull --ff-only`, com limite de 60 s. Sem rede, usa o clone que há e avisa no item. Clone com commit local não enviado e remoto diferente é erro com a instrução; o devstack não faz merge.
- **Erro do `Refresh`**, que o `app` separa sem nome novo: `fs.ErrNotExist` é que não há clone nenhum; `domain.ErrNeedsUser`, que o clone e o remoto divergiram, ou que o ramo não existe no remoto; qualquer outro, que a atualização falhou e vale o clone que já existe. Os dois últimos dizem a pasta e o que fazer (`TestCofreRefresh`, `TestCofreDivergencia`, `TestCofrePullRecusado`, `TestCofreErroDizAPasta`). O git não procura repositório acima da pasta do cofre (`TestCofrePastaQueNaoEClone`), e a saída dele não vai para o erro.
- **O que o item guarda:** o `json` guarda só o valor da `key`, e não o documento, que pode ter segredo de outro. O `mode` do cofre não é usado ao gravar: o destino é sempre 0600.

### 3. `devstack.toml`

```toml
[vault]
repo = "dono/nome"
scope = "fixture-a"            # padrão: project.id

[vault.items.env]
kind = "env-file"
path = ".env"
except = ["MAIL_HOST"]         # chaves que outro dono escreve

[vault.items.composer]
kind = "json"
path = "~/.config/composer/auth.json"
key = "http-basic"

[vault.items.kit]
kind = "glob"
path = "certs/*.pem"
```

- Tipos do M2: `env-file`, `file`, `glob`, `json`. `env-token`, `login` e `machines` são "ainda não suportado nesta versão" (M5). Destino por SO espera o adaptador do Mac: não há consumidor.
- `path` é relativo e não sai do projeto. Só `json` pode começar por `~/`. `except` só existe em `env-file`; `key` é obrigatória em `json` e proibida nos outros. `glob` aceita `*` só no último segmento.
- **`repo`:** `dono/nome` sem `.git`, `https://servidor/caminho` ou `file:///caminho`, sem usuário, senha, consulta, `%` nem `..`. O pedido leva a forma canônica: no GitHub, sempre a URL com `.git`.
- **`path`:** é erro qualquer parte `.git`, em qualquer caixa, porque um hook executa comando; a pasta `.devstack` do projeto, onde moram os steps; `~` fora do `~/` do começo; e `#` em `json`, que separa o caminho da chave no ID. `glob` tem `*` e não aceita `?`, `[` nem `]`.
- **Um destino, um item:** dois itens no mesmo destino, ou um dentro do outro, são erro do `validate`, sem diferenciar a caixa; dois `json` dividem o arquivo com chaves diferentes.
- **O que é de uma pessoa nunca entra no cofre** (M2-CHAVES), nem a CA local: o cofre é lido por todos os recipients e guarda o histórico para sempre. A recusa tem duas camadas, porque nenhuma vê tudo: o caminho é conferido no `validate`, antes de existir arquivo, mas não diz o que há dentro; o conteúdo só aparece na captura e no `edit`, e pega a chave que tem nome comum (item 7). Nenhuma flag pula a recusa. Pelo caminho, em qualquer tipo e sem diferenciar a caixa (`TestLoadVaultPersonal`):

  | Recusado | Por quê |
  |---|---|
  | qualquer parte `.ssh`, `.gnupg` ou `.claude` | é onde fica chave ou credencial de uma pessoa |
  | nome `id_*` sem extensão, ou que começa por `id_rsa`, `id_dsa`, `id_ecdsa`, `id_ed25519` ou `id_xmss`; o que termina em `.pub` vale | é o nome das chaves SSH; o arquivo que só parece uma pede outro nome. `id_mapping.json` e `id_token.key` valem |
  | `.credentials.json`, e o `glob` de nome oculto que casa com ele | é a credencial do Claude |
  | `*.pem` e `*.key` direto numa pasta `devstack/ca`, e o `glob` que os casa | é a CA local, uma por máquina |

  Outro `.pem` ou `.key` (o certificado do banco, a chave de assinatura da aplicação) é uso legítimo e vale.

  **Quem já tem no cofre um item que o `validate` passou a recusar:** o `devstack.toml` com ele não carrega, e a captura guarda o item que o projeto não declara. A saída, que serve ao `file` (`TestChaveNoCofreSaiRefazendoOEscopo`): tire o item do `devstack.toml` e troque a chave por outra, porque a velha continua no histórico do git; rode `vault apply` em cada projeto do escopo, para os destinos terem tudo; no clone do cofre, `git rm <escopo>.age`, commit e push; e, num terminal, `vault capture` em cada projeto, com o sim para pôr de volta. O item de outro projeto do mesmo escopo só volta pela captura dele.
- **Chave com dois donos:** uma chave que uma seção `services` ou `workers` escreve no mesmo `.env` tem de estar em `except`; se não está, é erro do `validate`. É uma conferência estática: não precisa abrir o cofre.

### 4. Identidade

- **Na máquina:** `Ports.Data/identity.txt`, 0600, sem senha, como uma chave SSH de uso diário. Por isso `install` e `check` não pedem senha.
- **Viajando:** arquivo age cifrado por senha, com fator de trabalho 18 no scrypt (cerca de 1 s e 256 MiB). Ao abrir, 18 é também o máximo: o padrão do age é 22, e um arquivo hostil gastaria cerca de 4 GiB.
- `devstack identity new --out <arquivo>` cria a identidade, pede a senha duas vezes, grava os dois arquivos e imprime a chave pública. Já existe identidade: recusa, sem opção de forçar.
- `devstack identity import <arquivo>` pede a senha uma vez. `devstack identity show` imprime só a chave pública.
- **Senha:** pelo terminal, sem eco (`golang.org/x/term` v0.45.0), ou `--passphrase-file <arquivo 0600>`; arquivo com outra permissão é recusado. Nunca por argv nem por ambiente. Quem a digita na linha de comando recebe erro de uso que não a repete: nos verbos de `identity` e de `vault`, o argumento a mais, a flag desconhecida e o valor de flag recusado, também o do `--project`, não aparecem na mensagem, que só diz o nome da flag que o comando tem (`TestBinarioNaoRepeteArgumento`).

### 5. Recurso e observação

`vault-item/<project.id>/<item>`; num `json` fora do projeto, o ID é `vault-item/<caminho>#<chave>`: dois projetos com fontes diferentes para a mesma chave viram conflito do `resolve`.

O `Spec` leva `kind`, `path`, `repo`, `scope`, `dir` (a pasta do projeto), `except` em `env-file` e `key` em `json`. O do `json` em `~/` não leva `dir`, para dois projetos com a mesma fonte darem um recurso só, e leva `item`, o nome do item no cofre, que o ID não diz.

O provider guarda o que aplicou em `Ports.Data/vault/applied.json` (0600, dono único o `provider/vault`): por destino, o SHA-256 do `<escopo>.age` e o HMAC-SHA-256 do conteúdo, com a chave aleatória de `Ports.Data/vault/hmac.key`. Em `env-file` há um HMAC por chave; em `json`, só da subárvore `key`, sem os brancos. O formato é o do [ADR 0046](0046-pacote-vaultdisk.md): o que o destino tem de diferente do cofre fica à parte e nunca conta como aplicado. A impressão não leva o nome da chave: quem guarda é por nome, e recusa `hmac.key` vazia.

| Destino | `Observe` devolve | Efeito |
|---|---|---|
| não existe | `Exists = false` | `create` |
| igual ao aplicado, cofre igual | atributos do pedido | nada |
| igual ao aplicado, cofre mudou | `source = "mudou"` | `rewrite` |
| igual ao cofre, e outros usuários podem ler | `source = "aberto"` e `note` | `rewrite`, em 0600 |
| diferente do aplicado | atributos do pedido e `note` | nada, com aviso |
| existe e nunca foi aplicado | decifra e compara: igual, atributos; diferente, atributos e `note` | nada |

- **Destino que já era igual ao cofre e nunca foi aplicado** fica fora do `applied.json`: nada o grava. Quando o cofre mudar, ele sai como diferente, com a `note`, e quem decide é a pessoa.
- **Chave que a pessoa já tinha** no `.env`, e que o cofre passa a ter com outro valor, fica como ela a pôs. O destino sai com a `note`, e conta como editado até os dois valores serem iguais (`TestTabela`).
- **`glob`:** a linha vale por arquivo. O editado fica, os outros são gravados, e o arquivo que saiu do cofre passa a ser da pessoa (`TestGlob`). Com todos editados, uma versão nova do cofre ainda pede um `rewrite`, porque pode trazer arquivo novo; o registro do editado guarda essa versão (`seen`), e o pedido não se repete (`TestGlobTodosEditados`). O `file` e o `json` em que o destino ficou com o valor da pessoa seguem a mesma regra (`TestInstallDestinoDaPessoa`).
- **Destino que o `Apply` recusaria** (link no caminho, outra caixa, o que não é arquivo comum, `~/` dentro de um projeto) sai com os atributos do pedido e `note`: o item não tem efeito, e o `install` dos outros projetos segue. O mesmo vale para o `git check-ignore` que falha, com o código dele, e para o `<escopo>.age` que não é arquivo comum. No `Apply`, tudo isso é erro (`TestObserveNaoPara`, `TestGlobComLink`, `TestBinarioCofreLink`). O `git` que nem chega a rodar continua sendo erro também no `Observe`.
- **Temporário que sobrou** (`.devstack-<número>`, 0600) na pasta do destino tem segredo: se algum destino do item não foi editado, pede `rewrite`; se todos foram, ou se um é recusado, a `note` diz o caminho (`TestSobra`, `TestGlobComLink`).
- **Destino que outros usuários podem ler** (qualquer bit de grupo ou de outros): o que é igual ao cofre é regravado em 0600, também o que nunca foi aplicado; o editado fica, e a `note` diz `chmod 600` (`TestDestinoAberto`, `TestAbertoNuncaAplicado`). A `note` diz, por arquivo, "tem o que o cofre tem, mas outros usuários podem ler", com `vault apply` ou `chmod 600` como saída; não diz "igual", porque o destino pode ter chave a mais. A chave de `except` não entra na comparação: com ela em outro valor, ou ausente, a frase sai do mesmo jeito. Com o conteúdo do arquivo atrasado, sem o cofre para comparar ou com chave que não o acompanha, ela diz só a permissão (`TestMotivoSemAfirmarConteudo`). Com algo atrasado, ou outro arquivo do `glob` ausente, `source` é `"mudou"`. O `status` mostra os dois motivos, e o estado continua `atrasado`; o `check` e o plano do `install` mostram `source` e `note` (`TestBinarioMotivoDoAtraso`, `TestMotivoNoGlob`). **Disco que não guarda permissão** (`/mnt/c` sem metadata): se depois da gravação o 0600 não pegou, vale como aplicado, com `note`, e não é regravado em laço; o registro guarda o modo que ficou, e um modo diferente dele volta a ser fechado (`TestDiscoSemPermissao`).
- **Outros avisos na `note`:** chave do cofre que muda o shell ou o Node (`PATH`, `BASH_ENV`, `NODE_OPTIONS` e afins), valor que o dotenv do Node pode ler com barras a mais, cofre que voltou a uma versão já trocada nesta máquina, destino que o git não ignora e projeto fora do git (`TestAvisos`, `TestVersaoAntiga`).

- **`domain.SpecNote = "note"`:** texto do provider. Chave que só o observado tem já é ignorada pelo `plan`; com ela, o `app` emite o item como `warn` em vez de `ok`. **Destino editado à mão nunca é sobrescrito pelo `install`**, e um `.env` editado não para a instalação dos outros recursos.
- **Sem identidade na máquina:** destino já aplicado é observado sem ela; destino ausente é `Exists = false`, também sem ela; destino que existe e nunca foi aplicado devolve os atributos e `note` = "não comparado: falta a identidade". Só o `Apply` precisa abrir o cofre: sem identidade ele devolve `domain.ErrNeedsUser`, o item sai `action` com a dica `devstack identity import`, e o laço para ali, como no `ErrNoRoot`. O `Observe` nunca devolve `ErrNeedsUser`: erro de observação na hora de mostrar o plano impede o `install` inteiro (ADR 0026).
- **Quem atualiza o clone:** o `Observe` só lê e não pode. O `install` chama `Vault.Refresh` uma vez, depois de ler os projetos e antes de observar; falha de rede com clone existente vira um item `warn` `vault/<repo>`, e sem clone nenhum vira `fail` e nada é aplicado. O `check` não atualiza: sem clone, vale a `note` "cofre não clonado".

### 6. Gravar um destino

1. Caminho resolvido sem seguir link: qualquer componente que seja link, da pasta do projeto (ou da pessoal, em `~/`) até o destino, é erro, e também o nome que o disco já tem em outra caixa. O HOME que é link, ou passa por um, vale: é o que a pessoa configurou (`TestCofreHomePorLink`). Em `~/`, é recusado o destino com uma `.devstack` numa das pastas acima dele, porque está dentro de um projeto, e o que passa por uma pasta `devstack`, onde ficam o estado e os dados (`TestHostil`).
2. Dentro do projeto, `git -c core.fsmonitor=false check-ignore -q` tem de sair 0. Ele roda na pasta mais funda que já existe no caminho do destino, que pode ser de outro repositório (`TestCofreRepositorioAninhado`). O `core.fsmonitor` e a busca de objeto num clone parcial (`GIT_NO_LAZY_FETCH=1`) rodariam um comando do config do projeto (`TestCofreConfigDoProjeto`). Fora do git, o item leva `note`.
3. Temporário na mesma pasta, 0600, e renomeação. Pasta nova é 0700, criada depois de conferido o caminho (`TestCofreLinkNoMeio`). O temporário que um processo morto deixou sai no começo do `Apply`, com o caminho conferido e antes de qualquer recusa.
4. **`env-file`:** destino ausente recebe os bytes do cofre depois do `Inert`, que são os exatos quando nada neles é ativo. Destino existente: troca o valor das chaves do cofre na linha em que estão, acrescenta as que faltam no fim e não toca nas de `except` nem nas que o cofre não tem. O valor vai como está escrito no cofre: `"${APP_NAME}"`, que a aplicação expande, não vira texto fixo. Valor simples que já é igual não muda a linha. Chave nova entra com o `export` que tem no cofre e termina a linha, com a quebra que o arquivo usa.
5. **`json`:** lê o objeto, troca só `key` e reindenta o documento com dois espaços; a ordem, os números e os escapes ficam, e o mesmo valor não muda nenhum byte. Destino que não é objeto JSON, ou com chave repetida em qualquer nível, é erro.
6. Antes da renomeação, o `applied.json` recebe a intenção (`next`: o cofre e as impressões do que vai ser gravado), ao lado do que estava aplicado; depois dela, a intenção vira o aplicado. Quem morre entre os dois deixa um destino que é uma das duas versões registradas: não passa por edição da pessoa, e o `install` seguinte termina (`TestQueda`). A intenção é conferida antes do aplicado (`TestQuedaENovaVersao`). Chave que sai do cofre fica no `.env` e passa a ser da pessoa: se volta com outro valor, vale o da pessoa, com aviso.
7. Logo antes de gravar, o caminho e o conteúdo são conferidos de novo, e o que mudou não é trocado (`TestCorrida`). **Limite aceito:** a edição que a pessoa salvar entre essa conferência e a renomeação, enquanto o temporário é gravado e sincronizado, se perde.

**Leitor de `.env`:** `CHAVE=valor`, `export` opcional, aspas simples e duplas, comentário e linha em branco preservados. Valor de várias linhas só entre aspas duplas. Linha que não se encaixa é erro com o número dela e **sem** o texto. Chave repetida é erro. O arquivo tem até 256 KiB, ao ler e ao gravar.

- Sem aspas, o valor vai até o branco e é literal, como no phpdotenv: `$`, crase, barra e aspas ficam, e o bash os trocaria. O `#` colado faz parte do valor, como no bash: `A=a#b` é `a#b`, e o phpdotenv e o dotenv do Node leem `a`. Entre aspas duplas valem `\n`, `\"`, `\\` e `\$`; outra barra fica como está. `${NOME}` não é trocado. CR sozinho termina a linha.
- **Também é erro** o que o phpdotenv aceita e o bash lê de outro jeito ou recusa: branco em volta do `=`, `#` colado nas aspas que fecham, ponto no nome da chave.

**Forma que o `Set` grava:** a que o bash, o phpdotenv (5.6 a 5.8) e o dotenv do Node leem igual; sem uma, a do bash e do phpdotenv.

| Valor | Forma | Leem igual |
|---|---|---|
| só `[A-Za-z0-9_./:@%+,=-]`, ou vazio | sem aspas | os três |
| sem `"`, `$`, crase nem `\` | aspas duplas, com a quebra de linha real | os três |
| com um deles, sem `'` nem quebra de linha | aspas simples | os três; se o valor termina em `\` e há outra `'` adiante no arquivo, o do Node pode juntar as linhas |
| com `"`, `$` ou `\` e também `'` ou quebra de linha; ou com `="` e aspas sem par | aspas duplas, com `\"`, `\$` e `\\` | bash e phpdotenv; o do Node deixa as barras |
| crase num desses casos, que o bash executaria; última linha só de `\`; CR; NUL | erro | nenhuma forma comum |

O phpdotenv até a 5.7.0 não conta a aspa que abre uma linha, a não ser sozinha nela. Por isso o comentário depois de um valor que termina em quebra de linha vai para uma linha própria, logo abaixo. Um comentário com `="` também pode fazê-lo juntar linhas; o `Set` escolhe a forma que evita isso, ou é erro.

O `TestSetReadByConsumers` confere a tabela com o bash real e com as regras do phpdotenv 5.6.2, 5.7.0 e 5.8.1 e do dotenv 16.

**`Inert`:** quem grava no repositório do cofre não executa comando pelo valor de uma variável na máquina de quem faz `source .env`. O valor que o bash executaria é regravado como texto, e o bash e o phpdotenv leem o mesmo valor. O dotenv do Node lê igual nas formas em que lê igual o que o `Set` grava: um valor ativo com `'` junto de `$`, `"` ou `\` ganha barras nele.

- **Ativo**, fora de aspas simples: crase, `$(`, `$[`, NUL, `${` que não seja `${NOME}`, `\` seguido de quebra de linha (o bash apaga os dois antes de ler); e, sem aspas, `;&|<>()`, uma aspa solta ou `\` no fim, que fariam o bash juntar a linha seguinte. O BOM sai e o CR sozinho vira LF, porque com eles o bash não vê o começo de um comentário.
- **É erro, com a chave,** o valor ativo que tem também `${NOME}`, que não tem forma comum ou que o phpdotenv lê de outro jeito que o devstack (`\t`, `\` antes de quebra de linha, `#` sem aspas). Também é erro `RANDOM`, `SRANDOM`, `HISTCMD`, `OPTIND`, `SECONDS` e `MAILCHECK` com valor que não é só dígitos, até entre aspas simples: o bash faz a conta do valor, e `a[$(…)]` executa. No bash 5.3, testadas todas as variáveis que ele conhece, as quatro primeiras executam na atribuição e a `MAILCHECK` no prompt seguinte; a `SECONDS` entra por ter o atributo de inteiro.
- O `MergeEnv` o aplica ao que vem do cofre. O destino da pessoa nunca é regravado: uma aspa solta que já esteja nele ainda desalinha as aspas do resto do arquivo no bash.
- **O que não faz:** fora dessas, não julga o nome da variável. `BASH_ENV` e `PATH` continuam possíveis, e também `PROMPT_COMMAND`, `PS0` e `PS1`, que o bash interativo executa no prompt seguinte ao `source`: quem lê o cofre confia em quem grava nele.

O `TestInertRunsNothing` prova com o bash real.

### 7. Verbos

O `provider` ganha a interface que o `app` usa:

```go
type VaultRef struct{ Project, Dir, Repo, Scope string; Items []domain.Resource }
type VaultDiff struct{ Item, Key, Change string } // Change: "nova", "mudou", "saiu", OnlyHere, Behind
const OnlyHere = "só aqui, retirada do cofre"
const Behind = "diferente daqui, e vale o do cofre"
type Pending struct{ ID, Member, Since string }
type Vault interface {
	Capture(ctx context.Context, v VaultRef) (Draft, []VaultDiff, error)
	Apply(ctx context.Context, v VaultRef, item string, force bool) ([]VaultDiff, error)
	Status(ctx context.Context, v VaultRef) ([]VaultDiff, []Pending, error)
	Ready(ctx context.Context, repo string) error // recusa o clone com algo por gravar ou enviar
	Recipients(ctx context.Context, repo string) (list []Recipient, sent bool, err error)
	Proposals(ctx context.Context, repo string) ([]string, error) // os outros ramos com arquivo do cofre
	SetRecipients(ctx context.Context, repo string, want []Recipient, identity, pass domain.Secret) ([]Pending, error)
	Rotated(ctx context.Context, repo string, ids []string) (marked bool, err error)
	Publish(ctx context.Context, repo, message string, push bool) error
	Refresh(ctx context.Context, repo string) error // clona ou faz pull --ff-only
}
type Recipient struct{ Name, Key string; Recovery bool }
type Draft interface{ Edit(ctx context.Context) ([]VaultDiff, error); Seal(ctx context.Context) error; Discard() error }
```

| Comando | O que faz |
|---|---|
| `vault capture [--project] [--commit [--push]]` | junta os destinos num rascunho em pasta 0700, abre o editor, mostra a diferença por chave, cifra |
| `vault edit [--project] [--commit [--push]]` | o mesmo, partindo do conteúdo do cofre |
| `vault apply [--project] [--item <id>] [--force]` | grava os destinos; `--force` é o único jeito de sobrescrever o editado à mão, e guarda cópia 0600 em `Data/vault/backup/` |
| `vault status [--project]`, `vault list [--project]` | por item: aplicado, editado, atrasado; e as rotações pendentes. Sai 1 com rotação pendente |
| `vault recipients list [--project]` | nomes e impressões; a chave pública inteira só no `--json` |
| `vault recipients add <nome> <chave>`, `remove <nome>`, `replace <nome> [<chave>]`, com `[--project] [--identity <arquivo> [--passphrase-file <arquivo>]] [--commit [--push]]` | muda `recipients.toml` e recifra **todos** os `*.age` do repositório |
| `vault rotated <id>… [--project] [--commit [--push]]` | marca como rotacionada; `<escopo>/<item>/` marca todas do item |

- **`--identity <arquivo>`** nos verbos de recipients usa outra identidade, a de recuperação: é o caminho da A12.
- **`remove`** grava em `rotation.toml` uma linha por chave que a pessoa podia ler, e as lista. Muitas não são segredo (`APP_NAME`); quem decide é o admin, com `vault rotated`.
- **Lista de pessoas que mudou** desde a aceita nesta máquina pede confirmação antes de cifrar: quem entrou, com nome e chave, quem saiu e a chave de recuperação que passou a ser outra. Sem isso, um PR que põe uma chave no `recipients.toml` receberia o próximo `capture`. A lista vista fica em `applied.json`.
- **Commit e push:** com terminal, pergunta cada um. Sem terminal, só com `--commit` e `--push`.
- **Nada de valor na saída**, em nenhum verbo: nem no erro, nem com `--json`.

**Implementado** (M2-07) em `internal/provider/vault` (`capture.go`, `draft.go`, `publish.go`), `internal/vaultgit` (o git: conferir o clone, commit e push; [ADR 0044](0044-pacote-vaultgit.md)), `internal/vaultdisk` (o registro, a escolha em três vias e os caminhos; [ADR 0046](0046-pacote-vaultdisk.md)) e `internal/app` (`vault.go`, `vault_items.go`): `capture`, `edit`, `apply`, `status` e `list`. Os de recipients e o `rotated` (M2-08) estão em `recipients.go`, no `provider/vault` e no `app`, e em `whole.go`, no `vaultgit`.

- **Interface:** o `Edit` devolve a diferença, porque a do `Capture` é a de antes do editor. `VaultRef.Dir` vazio no `Capture` parte do cofre, sem olhar os destinos: é o `vault edit`. `Publish` sem `message` não faz commit e devolve `ErrNeedsUser` com a pasta e os comandos.
- **Três vias:** por chave no `env-file` e por arquivo nos outros, vai para o cofre o que a pessoa mudou desde o que foi aplicado nesta máquina; o resto é do cofre. O que os dois mudaram é erro, com a chave e as duas saídas. O que há em cada estado está na tabela abaixo. Chave de `except` não troca a do cofre; a que o cofre não tem aparece como `nova` (`TestCapturaTresVias`, `TestCapturaExcept`). Destino ausente não tira nada do cofre, salvo o arquivo de um `glob` em que outros ficaram (`TestCapturaOutrosTipos`). Link e destino que o git não ignora são recusados (`TestCapturaRecusaDestino`).
- **Regra única.** Só é "aplicado por esta máquina" o valor que veio de um commit que o remoto tem **e** cuja gravação terminou, ou que o destino mostra igual à intenção. Tudo o mais é dúvida: sem terminal recusa, com terminal pergunta. A regra é uma função só, por chave (`TestBase`), e a tabela sai dela. Sem terminal, a captura nunca troca nem tira do cofre um valor que esta máquina não aplicou, e o `apply` sem `--force` nunca troca um valor que não veio do remoto.

**Tabela da captura** (`TestCapturaTabela`, um caso por célula e tipo). A unidade é a chave no `env-file`, o arquivo no `glob`, e o item no `file` e no `json`. `v1` é o que o cofre tinha na última aplicação, `v2` outro valor dele, `meu` um valor da pessoa, `-` a unidade ausente e `vazio` o arquivo sem conteúdo. No destino, `v2` só difere de `meu` quando o cofre também o tem. `v0` é o que o cofre tinha antes do `v1`.

- **vai:** a mudança entra no cofre, também sem terminal com `--commit --push`.
- **pergunta:** só com o sim da pessoa no terminal; sem terminal é `ErrNeedsUser`, e nada é gravado.
- **conflito:** erro com a chave e as duas saídas, com ou sem terminal.
- **só aqui:** nada muda no cofre; a chave é listada como `só aqui, retirada do cofre`.
- **atrasado:** nada muda no cofre; a chave é listada como `diferente daqui, e vale o do cofre`, com a dica do `vault apply`. Se o destino difere do cofre, a captura nunca diz que está tudo igual; só as chaves de `except`, que são de outro dono, ficam de fora.
- **nada:** o destino e o cofre são iguais, ou nenhum dos dois tem a unidade. **não há:** o item não existe no cofre nem no destino, e é erro.

| Última aplicação | Destino | Cofre | `env-file` | `file` | `glob` | `json` |
|---|---|---|---|---|---|---|
| aplicado | `v1` | `v1` | nada | nada | nada | nada |
| aplicado | `v1` | `v2` | atrasado | atrasado | atrasado | atrasado |
| aplicado | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| aplicado | `v2` | `v2` | nada | nada | nada | nada |
| aplicado | `meu` | `v1` | vai | vai | vai | vai |
| aplicado | `meu` | `v2` | conflito | conflito | conflito | conflito |
| aplicado | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| aplicado | - | `v1` | vai | atrasado | vai | atrasado |
| aplicado | - | `v2` | conflito | atrasado | atrasado | atrasado |
| aplicado | - | - | nada | não há | nada | não há |
| aplicado | vazio | `v1` | pergunta | pergunta | pergunta | atrasado |
| aplicado | vazio | `v2` | conflito | conflito | conflito | atrasado |
| aplicado | vazio | - | pergunta | pergunta | pergunta | não há |
| nunca aplicado | `v1` | `v1` | nada | nada | nada | nada |
| nunca aplicado | `v1` | `v2` | pergunta | pergunta | pergunta | pergunta |
| nunca aplicado | `v1` | - | vai | vai | vai | vai |
| nunca aplicado | `v2` | `v2` | nada | nada | nada | nada |
| nunca aplicado | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| nunca aplicado | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| nunca aplicado | `meu` | - | vai | vai | vai | vai |
| nunca aplicado | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| nunca aplicado | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| nunca aplicado | - | - | nada | não há | nada | não há |
| nunca aplicado | vazio | `v1` | atrasado | pergunta | pergunta | atrasado |
| nunca aplicado | vazio | `v2` | atrasado | pergunta | pergunta | atrasado |
| nunca aplicado | vazio | - | atrasado | vai | vai | não há |
| mantido pelo `apply` | `v1` | `v1` | nada | nada | nada | nada |
| mantido pelo `apply` | `v1` | `v2` | pergunta | pergunta | pergunta | pergunta |
| mantido pelo `apply` | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| mantido pelo `apply` | `v2` | `v2` | nada | nada | nada | nada |
| mantido pelo `apply` | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| mantido pelo `apply` | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| mantido pelo `apply` | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| mantido pelo `apply` | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| mantido pelo `apply` | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| mantido pelo `apply` | - | - | nada | não há | nada | não há |
| mantido pelo `apply` | vazio | `v1` | pergunta | pergunta | pergunta | atrasado |
| mantido pelo `apply` | vazio | `v2` | pergunta | pergunta | pergunta | atrasado |
| mantido pelo `apply` | vazio | - | pergunta | pergunta | pergunta | não há |
| `apply --force` que falhou | `v1` | `v1` | nada | nada | nada | nada |
| `apply --force` que falhou | `v1` | `v2` | atrasado | atrasado | atrasado | atrasado |
| `apply --force` que falhou | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| `apply --force` que falhou | `v2` | `v2` | nada | nada | nada | nada |
| `apply --force` que falhou | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| `apply --force` que falhou | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| `apply --force` que falhou | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| `apply --force` que falhou | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| `apply --force` que falhou | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| `apply --force` que falhou | - | - | nada | não há | nada | não há |
| `apply --force` que falhou | vazio | `v1` | atrasado | pergunta | pergunta | atrasado |
| `apply --force` que falhou | vazio | `v2` | atrasado | pergunta | pergunta | atrasado |
| `apply --force` que falhou | vazio | - | atrasado | pergunta | pergunta | não há |
| `edit` sem mudança | `v1` | `v1` | nada | nada | nada | nada |
| `edit` sem mudança | `v1` | `v2` | pergunta | pergunta | pergunta | pergunta |
| `edit` sem mudança | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| `edit` sem mudança | `v2` | `v2` | nada | nada | nada | nada |
| `edit` sem mudança | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| `edit` sem mudança | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| `edit` sem mudança | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| `edit` sem mudança | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| `edit` sem mudança | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| `edit` sem mudança | - | - | nada | não há | nada | não há |
| `edit` sem mudança | vazio | `v1` | pergunta | pergunta | pergunta | atrasado |
| `edit` sem mudança | vazio | `v2` | pergunta | pergunta | pergunta | atrasado |
| `edit` sem mudança | vazio | - | pergunta | pergunta | pergunta | não há |
| commit que não chegou ao remoto | `v1` | `v1` | nada | nada | nada | nada |
| commit que não chegou ao remoto | `v1` | `v2` | pergunta | pergunta | pergunta | pergunta |
| commit que não chegou ao remoto | `v1` | - | vai | vai | vai | vai |
| commit que não chegou ao remoto | `v2` | `v2` | nada | nada | nada | nada |
| commit que não chegou ao remoto | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| commit que não chegou ao remoto | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| commit que não chegou ao remoto | `meu` | - | vai | vai | vai | vai |
| commit que não chegou ao remoto | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| commit que não chegou ao remoto | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| commit que não chegou ao remoto | - | - | nada | não há | nada | não há |
| commit que não chegou ao remoto | vazio | `v1` | pergunta | pergunta | pergunta | atrasado |
| commit que não chegou ao remoto | vazio | `v2` | pergunta | pergunta | pergunta | atrasado |
| commit que não chegou ao remoto | vazio | - | pergunta | vai | vai | não há |
| commit enviado à mão depois | `v1` | `v1` | nada | nada | nada | nada |
| commit enviado à mão depois | `v1` | `v2` | atrasado | atrasado | atrasado | atrasado |
| commit enviado à mão depois | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| commit enviado à mão depois | `v2` | `v2` | nada | nada | nada | nada |
| commit enviado à mão depois | `meu` | `v1` | vai | vai | vai | vai |
| commit enviado à mão depois | `meu` | `v2` | conflito | conflito | conflito | conflito |
| commit enviado à mão depois | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| commit enviado à mão depois | - | `v1` | vai | atrasado | vai | atrasado |
| commit enviado à mão depois | - | `v2` | conflito | atrasado | atrasado | atrasado |
| commit enviado à mão depois | - | - | nada | não há | nada | não há |
| commit enviado à mão depois | vazio | `v1` | pergunta | pergunta | pergunta | atrasado |
| commit enviado à mão depois | vazio | `v2` | conflito | conflito | conflito | atrasado |
| commit enviado à mão depois | vazio | - | pergunta | pergunta | pergunta | não há |
| reposição que falhou | `v1` | `v1` | nada | nada | nada | nada |
| reposição que falhou | `v1` | `v2` | atrasado | atrasado | atrasado | atrasado |
| reposição que falhou | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| reposição que falhou | `v2` | `v2` | nada | nada | nada | nada |
| reposição que falhou | `meu` | `v1` | vai | vai | vai | vai |
| reposição que falhou | `meu` | `v2` | conflito | conflito | conflito | conflito |
| reposição que falhou | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| reposição que falhou | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| reposição que falhou | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| reposição que falhou | - | - | nada | não há | nada | não há |
| reposição que falhou | vazio | `v1` | atrasado | pergunta | pergunta | atrasado |
| reposição que falhou | vazio | `v2` | atrasado | conflito | conflito | atrasado |
| reposição que falhou | vazio | - | atrasado | pergunta | pergunta | não há |
| gravou e caiu | `v1` | `v1` | nada | nada | nada | nada |
| gravou e caiu | `v1` | `v2` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu | `v1` | `v0` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| gravou e caiu | `v2` | `v2` | nada | nada | nada | nada |
| gravou e caiu | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu | `meu` | `v0` | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu | - | - | nada | não há | nada | não há |
| gravou e caiu | vazio | `v1` | atrasado | pergunta | pergunta | atrasado |
| gravou e caiu | vazio | `v2` | atrasado | pergunta | pergunta | atrasado |
| gravou e caiu | vazio | - | atrasado | pergunta | pergunta | não há |
| gravou e caiu, na primeira vez | `v1` | `v1` | nada | nada | nada | nada |
| gravou e caiu, na primeira vez | `v1` | `v2` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu, na primeira vez | `v1` | - | só aqui | só aqui | só aqui | só aqui |
| gravou e caiu, na primeira vez | `v2` | `v2` | nada | nada | nada | nada |
| gravou e caiu, na primeira vez | `meu` | `v1` | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu, na primeira vez | `meu` | `v2` | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu, na primeira vez | `meu` | - | pergunta | pergunta | pergunta | pergunta |
| gravou e caiu, na primeira vez | - | `v1` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu, na primeira vez | - | `v2` | atrasado | atrasado | atrasado | atrasado |
| gravou e caiu, na primeira vez | - | - | nada | não há | nada | não há |
| gravou e caiu, na primeira vez | vazio | `v1` | atrasado | pergunta | pergunta | atrasado |
| gravou e caiu, na primeira vez | vazio | `v2` | atrasado | pergunta | pergunta | atrasado |
| gravou e caiu, na primeira vez | vazio | - | atrasado | pergunta | pergunta | não há |

- **Commit que ainda não chegou ao remoto** não muda o registro. O que a captura leva, inclusive o que a pessoa apagou, e o que um `apply` grava de um commit que só este clone tem ficam numa **pendência** à parte. A da captura é escrita antes de o `<escopo>.age` ser gravado no clone, e portanto antes da pergunta do commit: quem o recusa e faz commit e push à mão não a perde (`TestRecusaOCommitEEnviaAMao`, `TestPendenciaAntesDoCofre`). Um destino pode ter várias, uma por cofre: a de uma proposta em revisão e a da captura seguinte.
- **Ramo do cofre** é o que o clone acompanha desde que nasceu: o primeiro `branch.<nome>.merge` do config dele, em `refs/remotes/origin/`. O `@{upstream}` não serve: não existe no meio de um rebase, e num ramo de proposta com `-u` é o da proposta (`TestPendenciaNumaProposta`).
- **Base da pendência:** o commit do ramo do cofre quando ela nasceu. Fica no registro, e não muda enquanto a pendência for a do mesmo cofre. Com o remoto vazio, não há base.
- **Chegou:** o `<escopo>.age` da pendência aparece no ramo do cofre depois da base, na história que levou ao arquivo que o ramo tem. Outro ramo do remoto não conta (`TestPropostaNaoEChegada`), nem versão anterior à base (`TestVersaoAntigaNaoEChegada`), nem a proposta que entrou com o conflito resolvido pelo arquivo do outro lado (`TestPendenciaNumaProposta`). Conta também se outra pessoa já o trocou (`TestCaiuEEnviouAMao`). A pendência passa a valer como aplicada.
- **Se perdeu:** não chegou, e não está na pasta do clone, nem no índice, nem em commit que o ramo do cofre não tem e que `HEAD`, um ramo local ou um ramo do remoto alcança. O ramo do remoto entra porque a proposta enviada ainda pode ser aceita, mesmo com o clone já limpo. A pendência é descartada, e vale o registro de antes, inteiro: o que a pessoa apagou continua apagado (`TestApagadoSemChegarAoRemoto`), e o que só esteve naquele commit é novo, e não retirado (`TestNovoSemChegarAoRemoto`). O destino fica com o que a pessoa pôs (`TestApplyDeCommitNaoEnviado`, `TestApplyDepoisDeMoverOClone`).
- **A ordem das pendências de um destino:** a que chega descarta as mais velhas, de qualquer cofre: o que elas dizem do destino é de antes. Se a proposta velha entra depois no ramo do cofre, com o arquivo dela, o valor daqui continua sendo o aplicado, a captura não o leva de volta e o `apply` traz o do cofre (`TestPropostaVelhaEntraPorUltimo`). A mais velha que chega com a nova ainda esperando vale, e a nova continua (`TestPropostaVelhaEntraPrimeiro`). A nova que se perde, ou que é só reaplicada, não descarta nada (`TestPropostaVelhaContinuaEsperando`). Com dois cofres no destino, a captura pergunta (`TestPropostaVelhaDeOutroCofre`). O destino que um `apply` ou uma captura achou igual ao ramo do cofre corrige o que as pendências dizem dessas chaves (`TestPropostaVelhaDepoisDeIgualAoCofre`), e as do mesmo cofre passam a conhecer também a chave que nasceu depois delas: se a proposta entra sem ela, a chave sai como `só aqui, retirada do cofre`, e não volta sozinha (`TestPropostaSemAChaveNova`); se nenhum dos dois rodou antes de a proposta entrar, o devstack não viu a mudança, e ela sai como `mudou`: rode `vault apply` depois de editar o destino à mão.
- **Nem um nem outro:** a pendência fica, e o registro de antes continua valendo. É o caso do commit não enviado, da proposta aberta e do rebase no meio, em que o ramo local ainda aponta para o commit antigo (`TestPendenciaNoClone`, `TestApplyNoMeioDoRebase`, `TestSoNoCloneNaoEChegada`).
- **A base sumiu do clone,** ou não está mais no ramo do cofre (histórico reescrito, clone refeito): não há como dizer que chegou, e a pendência nunca é promovida. Enquanto o arquivo ainda está no clone, ela espera; depois, se perde (`TestPendenciaEnviada`). A saída da pessoa: com o arquivo no remoto, `devstack vault apply` anota como aplicado o que o destino tem igual; se o remoto já tem outro valor, a captura pergunta, e `vault apply --force --item <item>` fica com o de lá, com cópia do daqui.
- **Limite: retirada proposta num cofre, com outro cofre no mesmo destino:** a pessoa apaga uma chave e propõe a retirada no primeiro; antes de a proposta entrar, o destino recebe valor do segundo, e a pendência da retirada é descartada. Quando ela entra, a chave que está no destino aparece como `nova` no primeiro, e não como retirada, e uma captura sem terminal a põe de volta. A saída: ler a diferença antes do `--commit` e, para manter a retirada, apagar a chave do destino antes de capturar.
- **Limite: ramo do cofre apagado no clone** (`git branch -D main`) depois de uma proposta enviada com `-u`: o primeiro `branch.<nome>.merge` que sobra é o da proposta, e o devstack passa a medir por ela, como se fosse o ramo do cofre. A saída: mover a pasta do clone para outro lugar, e o comando seguinte clona de novo. Se um comando do cofre já rodou nesse meio-tempo, a pendência já contou como aplicada, e a chave que só a proposta tem sai como `só aqui, retirada do cofre`: num terminal, `vault capture` pergunta e a põe de volta.
- **Limite: envio à mão que outra pessoa descarta ao juntar** (`merge -s ours`, ou o conflito resolvido só com o arquivo dela) antes de qualquer `Refresh` desta máquina: o ramo do cofre fica com o arquivo do outro lado, a pendência sai como "se perdeu", e a chave que a pessoa retirou aparece como `nova`. A saída: depois de um envio à mão, rode `vault apply`, que atualiza o clone e anota a chegada (o `vault status` não atualiza). Se já aconteceu, leia a diferença antes do sim: para aceitar a retirada, apague a chave do destino.
- **Enquanto a pendência espera,** o clone é visto com ela, e a `note` diz que falta o envio. Enviado é o `<escopo>.age` do clone igual ao do ramo do cofre. O `apply` anota fora da pendência só o que ficou igual a um cofre que o ramo tem, tinha quando o clone se separou dele, ou já teve igual ao do clone: isso foi aplicado de qualquer jeito. Por isso o `apply` de uma versão antiga, posta no clone à mão, não faz o valor dela parecer edição da pessoa, e o que veio do remoto num commit que se separou dele, e depois saiu de lá, não volta como novo (`TestCommitSeparadoNaoRessuscita`). A chave que falta porque o `apply` repôs o arquivo inteiro com uma versão que não a tem não é "apagado pela pessoa" (`TestVersaoAntigaNaoApaga`). Depois do envio à mão, voltar ao valor de antes ou apagar a chave é mudança daqui, como em toda chave aplicada (`TestVoltaDepoisDoEnvioAMao`).
- **O `Refresh` de um repositório** só resolve as pendências dele (`TestRefreshDeOutroCofre`).
- **Reposição que falhou:** a pessoa apagou a unidade, o `apply` ia repô-la e morreu. O destino ausente com a intenção pendente não é "apagado".
- **Gravou e caiu:** o destino foi trocado e o registro ainda tem a intenção. Cada chave é comparada com ela: a que é igual foi aplicada, e a que a pessoa editou depois é dúvida. Na primeira vez, só a intenção está no registro, e a retirada também a lembra (`TestRetiradaDepoisDoApply`).
- **Retirado do cofre por outra pessoa** são as linhas com `-` no cofre. O registro guarda a impressão do que saiu, também depois de um `apply`: o mesmo valor não volta sozinho, e um valor novo pergunta (`TestCapturaRetirada`, `TestCapturaGlobRetirado`).
- **As duas saídas do que foi retirado** valem nos quatro tipos (`TestRetiradaDuasSaidas`). Pôr de volta: `vault capture` num terminal pergunta por item, e com o sim o valor daqui vai. Aceitar a retirada: apagar do destino e, se o item saiu inteiro do cofre, tirá-lo do `devstack.toml`. O `vault apply --force` não serve: o cofre não tem o que gravar. A chave retirada do cofre e apagada aqui não é edição: um `apply` ou uma captura a larga do registro, e as outras mudanças chegam (`TestRetiradaAceitaNaoEEdicao`).
- **A pergunta e o erro dizem o item e a chave,** e o que resolve cada dúvida. Onde o cofre tem outro valor, `vault apply --force --item <item>` fica com o de lá e guarda cópia do daqui (`TestDuvidaSegueOForce`).
- **Limite:** o registro só lembra o que o cofre tinha se um `apply` ou uma captura viu o item aqui.
- **Mantido pelo `apply`:** a pessoa já tinha `meu` quando o cofre passou a ter `v1`. O `apply` não o troca, e o registro não diz que foi aplicado.
- **`apply --force` que falhou** antes da renomeação deixa só a intenção: ela vale como aplicada se o destino é igual a ela, e só então.
- **Esvaziar pergunta:** o arquivo que ficou vazio, e a mudança que tiraria todas as chaves do item. A captura nunca deixa o item sem nenhum arquivo; o `edit` de um `glob` com tudo apagado tira o item do cofre, depois do sim. Nos outros tipos, o arquivo apagado do rascunho é erro, e nada sai (`TestEditRascunhoApagado`). No `.env` esvaziado, mesmo com o sim, só saem as chaves que tinham sido aplicadas aqui.
- **Destino ausente** não tira nada do cofre, salvo o arquivo de um `glob` aplicado aqui, que o cofre não mudou e em que outros ficaram.
- **Outro repositório ou escopo** não tem base aqui: é como nunca aplicado (`TestCapturaDeOutroCofre`). O repositório é comparado pela pasta do clone: `dono/nome` e a URL são o mesmo.
- **Item renomeado:** a captura só recusa o destino que esta máquina aplicou com o nome antigo, se o cofre ainda tem o item com esse nome e o `devstack.toml` não o declara. O registro guarda o nome, no caminho completo do destino. Sem esse registro, segue como item novo (`TestItemRenomeado`).
- **Outro projeto no mesmo escopo** não é item renomeado. O formato do cofre não guarda o mesmo `path` em dois itens de um escopo, salvo no `json`: a captura recusa antes do editor, diz o item que já o tem e manda pôr outro `scope`. Dois `glob` com arquivos de nomes diferentes cabem (`TestDoisProjetosNoEscopo`).
- **Sequências sorteadas** (`TestSequenciasSorteadas`): duas máquinas, um cofre, os quatro tipos, quedas em ponto sorteado e o que a pessoa faz à mão no clone (commit desfeito, envio a um ramo de proposta que entra ou não, volta a uma versão antiga e rebase com conflito), com semente fixa, que sai na falha. Conferem que o `apply` sem `--force` não destrói edição, que a captura sem terminal não troca nem tira o que não foi aplicado aqui, que o retirado não volta sem pergunta, que o apagado pela pessoa não volta sem `--force` enquanto o cofre não o muda, que "retirada do cofre" só sai para o que o remoto já teve, que um projeto não muda o item do outro, que o renomeado é recusado e que a diferença sempre aparece.

- **Rascunho:** `Data/tmp/vault-<aleatório>/`, 0700, com um arquivo por item (uma pasta por `glob`), e no `json` só o valor da `key`. Sai inteira, com o que o editor deixar, no sucesso, no erro e no sinal. A de um processo morto sai no `Refresh` seguinte, com a trava, sem seguir link (`TestBinarioVaultEditor`, `TestBinarioVaultRascunho`). Texto que não se lê volta ao editor, se a pessoa quiser (`TestBinarioVaultEditorDeNovo`). Arquivo que não é texto não abre no editor.
- **Arquivo novo no rascunho,** no `edit` e na captura: o que o editor cria direto na pasta de um `glob`, com nome que casa, entra no cofre como `nova`, pelas regras da captura: arquivo comum, até 8 MiB, sem a chave de uma pessoa, sem repetir nome em outra caixa nem caminho de outro item do escopo. A recusa vem antes de qualquer cópia (`TestBinarioRascunhoNovo`, `TestBinarioRascunhoNovoNaCaptura`, `TestRascunhoNovoRecusado`).
- **O que não entra** (não casa, link, dentro de subpasta, fora da pasta de um `glob`) é erro com o caminho no rascunho, nada é gravado e o comando sai 1. A pergunta de voltar ao editor diz antes que, sem isso, o rascunho é apagado: enquanto ela espera, a pessoa ainda pode mover o arquivo ou guardá-lo noutro lugar. Com o não, o rascunho sai inteiro. Deixá-lo no disco poria um segredo em claro fora do cofre, e apagar sem dizer perderia o que a pessoa escreveu (`TestBinarioRascunhoRecusaNovo`). A pasta vale pelo que tem dentro: a vazia não é erro.
- **Temporário do editor** é ignorado em qualquer pasta do rascunho, não entra e sai com ele: `nome~`, `.nome.swp` (de `.swa` a `.swp`, também sem nome), `.nome.kate-swp`, `#nome#`, `.#nome`, também como link, e o `4913` vazio, que é o teste de escrita do vim; o `4913` com conteúdo é arquivo como os outros. Se o próprio `glob` pede um nome assim (`*~`), ele também é (`TestRascunhoTemporario`). **Limite aceito:** quem dá a um arquivo seu um desses nomes o perde sem aviso.
- **Limite aceito:** o histórico que o editor guarda fora da pasta (`~/.viminfo`) é dele.
- **O clone nunca é desfeito nem refeito:** sem `user.name` ou `user.email`, com mudança sem commit no `<escopo>.age` ou no `recipients.toml`, ou com commit sem envio, a captura para antes de gravar e diz a pasta e o comando (`TestCapturaParaAntes`, `TestBinarioVaultSemCommit`). O commit leva só os arquivos que o comando gravou (`TestCapturaIndiceDaPessoa`). O push nunca é forçado: se o remoto andou, o commit fica no clone, e o erro diz o caminho sem perda: mover a pasta do clone, `vault apply`, que clona de novo e não troca o editado, e repetir a captura, que só para na chave que os dois mudaram (`TestCapturaRemotoAndou`, `TestCapturaRemotoAndouAteOFim`).
- **Destino capturado** só conta como aplicado depois que o commit chega ao remoto (`TestCapturaRegistra`); até lá é a pendência.
- **Recifrar é tudo ou nada** (M2-08): todos os `*.age` são abertos e cifrados na memória, e só então o primeiro arquivo é gravado. Escopo que não abre, nome ou chave repetida e lista sem recuperação não mudam nada no disco (`TestSetRecipientsNadaMuda`). Os verbos de recipients e o `rotated` pedem o clone inteiro limpo: sem commit por enviar e sem mudança em arquivo nenhum, porque o `.age` apagado do clone ficaria cifrado para a lista velha (`TestRecifraArquivoApagado`). A queda no meio deixa mudança sem commit, que o comando seguinte recusa com `git stash push --include-untracked`: um `git checkout` deixaria o índice e o `rotation.toml` novo (`TestRecifraQueda`). Com o remoto que andou, vale o caminho da captura (`TestRecifraRemotoAndou`).
- **Recifrar não é edição:** muda o blob de todos os arquivos e valor nenhum. A captura não vê diferença em máquina nenhuma, e a pendência que espera continua esperando (`TestRecifraNaoEEdicao`, `TestRecifraNaoMexeNaPendencia`, `TestRecifraComPropostaAberta`). **Limite aceito:** o `status` não abre o cofre e diz `atrasado` até o próximo `apply`.
- **Proposta aberta antes da recifragem** traz de volta um `<escopo>.age` que quem saiu abre, e refazer a captura não o recifra, porque o valor é igual. O `remove` e o `replace` avisam de cada outro ramo do remoto que tem `.age` e ainda não foi juntado (`TestProposals`, `TestPropostaComAcento`): é aviso, não impede. O certo é fechar a proposta e refazer a mudança. Se já entrou, `vault recipients replace <nome>`, sem a chave, recifra tudo sem mudar a lista (com a mesma chave digitada, também) e põe as rotações do que voltou: quem podia ler está no `recipients.toml` dos commits que gravaram aquele arquivo (`TestPropostaVelhaDepoisDoRemove`). **Limite aceito:** se esse commit já não está em ramo nenhum do remoto, como num squash com o ramo apagado, não há como saber, e a mensagem manda trocar os segredos. **Limite aceito:** a proposta juntada por squash, com o ramo ainda aberto no remoto, continua no aviso do `remove` e do `replace`, porque o git não a vê como contida no ramo do cofre; o aviso para quando o ramo é apagado.
- **Commit por enviar** para os quatro verbos que gravam antes de olhar a lista, com o comando de envio, e o `list` avisa que o remoto tem outra (`TestBinarioRecipientsPorEnviar`).
- **Tirar a chave desta máquina** pede um sim à parte, num terminal, mesmo com `--commit` (`TestVaultRecipientsEuMesmo`).
- **A pergunta** da mudança mostra o nome e a impressão da chave antes de gravar, e o sim, ou o `--commit`, vale pela aceitação da lista, que entra em `people` com o commit. Por quem a pessoa está pondo ou tirando não há segunda pergunta; pelo resto que mudou na lista, há (`TestNaoPerguntaPorQuemSai`, `TestBinarioRemoveDeNovo`). Quem não está no terminal e não pôs `--commit` não grava nada (`TestVaultSetRecipients`, `TestBinarioRecipientsPergunta`).
- **`--identity`** recebe o arquivo do `identity new`, que é cifrado: por isso o `SetRecipients` recebe também a senha, e só o `provider/vault` o abre. O arquivo tem de ser comum e 0600. A identidade da máquina não muda (`TestSetRecipientsOutraIdentidade`, `TestBinarioRecipientsRecuperacao`).
- **Rotação:** o `remove` põe uma linha por chave no `env-file` e uma por arquivo no resto; a que a pessoa já devia não se repete (`TestOwe`). A única chave de recuperação não sai, só troca. O `replace` não cria linha para a pessoa trocada (`TestReplaceNaoCriaRotacao`), e avisa que, se a chave vazou, os segredos também se trocam. O `rotated` com um id que não existe não marca nenhum; o de rotação já feita sai 0 e não faz commit; e o prefixo só vale com a barra no fim (`TestRotated`, `TestRotate`).
- **Repositório vazio** é o cofre que vai nascer: a pessoa cria o `recipients.toml` no clone, e a primeira captura o leva no mesmo commit (`TestCapturaPrimeiroCofre`).
- **Pessoa nova** aparece com o nome e a impressão curta do `identity import`, porque a chave tem 1.959 caracteres. As aceitas ficam em `people` do `applied.json`, por clone (`TestCapturaPessoaNova`, `TestPessoaQueSai`). A pergunta diz se quem entra, ou sai, é a chave de recuperação (`TestPerguntaDaRecuperacao`). A lista é conferida antes de abrir o editor e de novo antes de cifrar: um não depois do editor jogaria fora o que a pessoa digitou (`TestPessoasAntesDoEditor`). Sem terminal, é recusa.
- **Sem terminal,** o `capture` não abre editor, e sem `--commit` nada é gravado; `--push` exige `--commit`; o `edit` recusa (`TestBinarioVaultSemTerminal`).
- **`apply --force`:** a cópia é `Data/vault/backup/<AAAAMMDD-HHMMSS>-<item>`, uma pasta no `glob`, nunca por cima de outra. Fica pronta antes da primeira gravação; sem ela, nada é trocado (`TestBinarioVaultApply`, `TestBinarioVaultApplySemCopia`, `TestForcaCopiaGlob`).
- **`status` e `list`** não usam a rede nem gravam. O estado vai em `data.state`; editado e atrasado são `warn`, e o que não se conseguiu comparar é `unverified`. O `rotation.toml` ilegível é um item próprio, `rotation`, e não esconde o estado dos outros (`TestBinarioVaultStatus`).
- **O editor** recebe `TERM`, e o `git commit` do cofre, `SSH_AUTH_SOCK`, para a pessoa que assina os commits; nenhum outro processo os recebe (`TestBinarioVaultAmbiente`).
- **Valor ruim que já está no cofre** não impede o `vault edit`, que é o conserto; os outros verbos dizem que ele está no cofre e apontam o `edit`. O conserto não pede confirmação; o `.env` que nem se lê aparece inteiro na diferença, como `.env: mudou` (`TestValorRuimNoCofre`).
- **Chave privada de uma pessoa** (M2-CHAVES) é recusada pelo conteúdo na captura e no `edit`, nos quatro tipos: `BEGIN OPENSSH PRIVATE KEY`, `BEGIN PGP PRIVATE KEY BLOCK` e `AGE-SECRET-KEY-`, também dentro de um valor do `.env` com a quebra de linha escapada, ou num comentário dele. `BEGIN PRIVATE KEY`, `BEGIN RSA PRIVATE KEY` e `BEGIN EC PRIVATE KEY` passam: são as formas das chaves de aplicação. O `validate` só vê o padrão do `glob`, e o nome de cada arquivo é conferido aqui, pela mesma regra do item 3 (`TestNomeDeChaveNosDois`); se não há chave dentro, o erro diz que a recusa é só pelo nome, e que basta dar outro. Noutro `id_*`, em qualquer tipo e menos no `.pub`, `PRIVATE KEY` e `PuTTY-User-Key-File` também são recusados: `id_trabalho.pem` passa no `validate`, e a chave RSA dentro dele é de uma pessoa (`TestCapturaChaveDeAplicacaoComNomeDePessoa`). O erro diz o item e a chave, ou o arquivo, e nunca o valor. A captura recusa antes de gravar o rascunho e o clone, também quando a chave já estava no cofre (`TestCapturaChavePessoal`, `TestCapturaChavePessoalNoEnv`, `TestCapturaChavePessoalDoCofre`, `TestCapturaNomeDeChaveNoGlob`). O `edit` abre o cofre que já a tem, porque é por ele que ela sai: num `glob`, o arquivo apagado do rascunho sai do cofre, e também o esvaziado que tem nome de chave. O que já estava lá e a pessoa não mudou não trava o `edit` do resto (`TestEditTiraChaveDoGlob`). O que a pessoa cola fica só no rascunho, que é apagado (`TestEditChavePessoal`). A chave que já esteve no cofre continua no histórico do git: tem de ser trocada.
- **O que a recusa não vê:** token OAuth ou de API num `.env`, que não tem forma própria; chave pessoal em formato de aplicação (`BEGIN RSA PRIVATE KEY` do `ssh-keygen -m PEM`) com nome que não é `id_*` ou cópia da chave da CA com outro nome, iguais às de aplicação; chave codificada (base64, `\u` do JSON), em UTF-16, compactada ou em outro formato, como o do PuTTY fora de um `id_*`. O `apply` não confere: grava o que o cofre já tem. Isso fica com quem captura, que vê o nome de cada chave na diferença.
- **A mudança aparece antes de cada pergunta,** só com nome de chave: está no texto dela, porque com `--json` os itens só saem no fim (`TestVaultCaptureMostraAntes`).

### 8. Portas

`host` ganha `Prompt interface{ Secret(ctx, label) (domain.Secret, error); Confirm(ctx, text) (bool, error); Interactive() bool }` e `Call.TTY bool` (o processo herda o terminal; só o editor usa, com limite de 4 h). `host/real` lê de `/dev/tty`. `Ports` ganha `Prompt`; `ReadPorts`, não. `ReadFS` ganha `Lstat(path string) (fs.FileInfo, error)`: sem ela não há como recusar link no caminho. O `FS.WriteFile` real já grava em temporário na mesma pasta e renomeia; não escreva outro. O editor é o `$EDITOR` lido pelo `cmd`, com `nano` como padrão.

**Leitura do terminal** (decidido pelo orquestrador no M2-03, a confirmar no aceite deste ADR). O `host/real` põe o terminal em modo cru (`golang.org/x/term`) e só lê quando o `select` diz que há o que ler, sem `term.ReadPassword` numa goroutine: depois de um cancelamento, nada fica lendo, e o que a pessoa digita em seguida não é consumido (`TestPromptCanceladoNaoComeOSeguinte`). A leitura não bloqueia, num descritor aberto pelo próprio prompt: outro leitor que leve o byte não a prende (`TestPromptDoisLeitores`). Sem eco, a fila de entrada é descartada em todo fim, para o resto de um texto colado não chegar ao shell; na confirmação ela fica (`TestPromptNadaSobra`). Depois do Enter, o que ainda chega é descartado até o terminal ficar 50 ms sem nada novo, com no máximo 1 s de espera e respeitando o cancelamento (`TestPromptColaAosPoucos`, `TestPromptColaSemFim`); a pergunta interrompida não espera. **Limite aceito:** o que chegar depois disso fica para quem ler o terminal em seguida, o shell inclusive. A resposta de mais de 4.096 bytes é lida até o Enter antes do erro. O Ctrl-U apaga a linha, e outra tecla de controle faz a pergunta devolver erro no Enter (`TestPromptTeclas`, `TestPromptEcoDeControle`). O Ctrl-C e o Ctrl-D chegam como teclas e voltam como erro com `context.Canceled`, e o estado do terminal é devolvido em todo caminho (`TestPromptSemResposta`). Sinal que mate o processo no meio da pergunta deixa o terminal sem eco.

## Nomes exportados

Além dos do item 7:

```go
package seal // só o provider/vault importa
type File struct{ Path string; Mode fs.FileMode; Data domain.Secret }
type Item struct{ ID, Kind string; Files []File }
type Recipient struct{ Name, Key string; Recovery bool }
type Pending struct{ ID, Member, Since, Rotated string }
func ParseRecipients(b []byte) ([]Recipient, error)
func FormatRecipients(r []Recipient) ([]byte, error)
func ParseRotation(b []byte) ([]Pending, error)
func FormatRotation(p []Pending) ([]byte, error)
func Owe(rows *[]Pending, scope string, items []Item, member, since string) []Pending // acrescenta e devolve o que member podia ler
func Rotate(rows []Pending, id, date string) bool // marca; falso é que não há nenhuma
func Encrypt(scope string, items []Item, to []Recipient) ([]byte, error) // recusa zero ou duas recovery
func Decrypt(age []byte, scope string, identity domain.Secret) ([]Item, error) // recusa outro escopo
func NewIdentity() (identity domain.Secret, public string, err error)
func PublicKey(identity domain.Secret) (string, error)
func LockIdentity(identity, pass domain.Secret) ([]byte, error)
func UnlockIdentity(b []byte, pass domain.Secret) (domain.Secret, error)

type Env struct{ /* não exportado: linhas com os bytes originais */ }
func ParseEnv(b domain.Secret) (Env, error)
func (e Env) Keys() []string
func (e Env) Get(key string) (domain.Secret, bool)
func (e Env) Set(key string, value domain.Secret) (Env, error) // devolve outro Env
func (e Env) Bytes() domain.Secret
func (e Env) Inert() (Env, error) // nenhum valor que o bash execute
func MergeEnv(dst, src Env, except []string) (Env, error)
func SubtreeJSON(doc domain.Secret, key string) (domain.Secret, bool, error)
func MergeJSON(doc domain.Secret, key string, value domain.Secret) (domain.Secret, error)
func Fingerprint(key, data domain.Secret) string // HMAC-SHA-256 em hexadecimal

package provider
type Identity interface {
	New(ctx context.Context, out string, pass, again domain.Secret) (public string, err error)
	Import(ctx context.Context, file string, pass domain.Secret) (public string, err error)
	Show(ctx context.Context) (public string, err error)
}

package real // internal/host/real
func NewPrompt() host.Prompt

package vault // internal/provider/vault
func Describe() provider.Descriptor
func NewObserver(ro host.ReadPorts) provider.Observer
func NewApplier(rw host.Ports) provider.Applier
func NewVault(rw host.Ports, editor []string) provider.Vault
func NewIdentity(rw host.Ports) provider.Identity
```

- Os do `vaultgit` e do `vaultdisk` estão nos ADRs [0044](0044-pacote-vaultgit.md) e [0046](0046-pacote-vaultdisk.md).
- As duas senhas são comparadas em `provider/vault`: o `app` não pode chamar `Reveal()`.
- `app.Deps` ganha `Vault provider.Vault`, `Identity provider.Identity` e `Prompt host.Prompt`. `testkit` ganha `NewPrompt`. `config.Project` ganha `Vault VaultConfig`, com `type VaultConfig struct{ Repo, Scope string }`.
- `Command` ganha um valor por linha da tabela do item 7 e por verbo do item 4, com o texto que se digita (`"vault recipients add"`).

## Como entra

Primeiro commit da `m2/d20`: este ADR, a linha do índice, as regras e a regra nova `.claude/rules/vault.md`.

## Como é verificado

| Prova | Caso do e2e no container |
|---|---|
| A4, máquina nova | `cofre_aplica`: `identity import` e `install`; `.env` byte a byte e 0600. Editado à mão fica; com `vault apply --force`, volta, em 0600. Nenhum valor na saída, com e sem `--json`, no estado nem no journal |
| A4 | `cofre_ida_e_volta`: `capture` com o editor, máquina limpa, `install`; `.env` byte a byte. A saída inteira, os logs, o JSON, os objetos git dos clones e os outros arquivos não têm nenhum dos valores. Editado à mão fica; com `--force`, volta. Sem terminal, a captura não publica a chave que o `apply` manteve, o destino de um `apply --force` que falhou, nem o arquivo de um `glob` que esta máquina não aplicou |
| Item 7, captura | `cofre_captura`: a chave apagada numa captura que não chegou ao remoto não volta ao `.env`; na pasta de um `glob`, o arquivo com nome de chave SSH e a chave com outro nome são recusados, cada um pela sua regra, e não ficam no clone, nem num objeto git, nem em temporário |
| A10, parte 1 | `cofre_remove_pessoa`: três identidades; quem sai não abre nenhum `.age`, também depois de juntada a proposta que ela tinha aberta e do `replace <nome>`; o `status` sai 1 até a última rotação |
| A12 | `cofre_recuperacao`: identidade perdida, `replace` com a `--identity` de recuperação; a nova abre, e a perdida não |
| A1-M2 | `a1_m2`, no runner Windows |

**A1-M2 (M2-10):** o `a1_m2`, em `e2e/suite/windows_vault_test.go`, está escrito e ainda não rodou: a prova é o job `e2e-wsl`. Ele roda na distro que o `a1_m1` instalou, depois dos casos que comparam o bloco do `hosts`; do zero, nele, são o cofre e a identidade, e o bootstrap é a prova do `a1_m1`. Cria o cofre `file://` com o `age` oficial baixado pelo próprio caso, importa a identidade por `--passphrase-file` e, num projeto com site, confere o `.env` byte a byte e em 0600, o `check` 0 e o cadeado visto do Windows, sem pedir administrador. A importação, o registro, o `install` e o `.env` são o auxiliar que o `cofre_aplica` usa no container.

## Consequências

- Quem tem a conta do usuário lê a identidade e o `.env`. É o mesmo alcance de hoje.
- O age não diz quem cifrou. Quem tem a lista pública e grava no repositório do cofre pode pôr nele um conteúdo próprio ou uma versão antiga; a defesa é o acesso ao repositório e o histórico do git. O `seal` só garante o formato e o escopo.
- O histórico do git guarda o texto cifrado antigo; só a rotação revoga.
- `rotated` é a palavra do admin: o devstack não confere que a credencial mudou no provedor.

## Alternativas descartadas

- **Pedir senha a cada `install`:** as pessoas a colocariam num arquivo.
- **Guardar só o hash do conteúdo:** um `.env` curto se descobre por tentativa; por isso o HMAC.
- **Parar o `install` no arquivo editado:** todo mundo edita o `.env`.
- **sops:** outro binário, e cifra por chave deixa os nomes à vista no git, sem ganho aqui.

## Em aberto

Nenhum item.
