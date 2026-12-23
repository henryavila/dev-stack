# 0031. Cofre: formato, identidade, `apply` seguro e rotação

- **Status:** Proposto (2026-12-23)
- **Substitui:** nenhum. Estende os ADRs [0004](0004-tipo-secret.md), [0007](0007-toml-schema-precedencia-e-locks.md) e [0026](0026-nucleo-do-m1.md).
- **Origem:** escopo v2, "Cofre" e D20; decisões do operador 4, 5, 20, 23 e 24. Decidido pelo orquestrador em 2026-12-23, por delegação do operador.

## Contexto

O escopo diz o que o cofre faz. Faltavam o formato em disco, onde a identidade fica, como observar um destino sem pedir senha e o que acontece quando alguém edita o `.env` à mão.

## Decisão

### 1. Pacotes

- **`internal/seal`** (novo, puro, importa só `domain`; teto 500 linhas, da reserva do núcleo): age, formato do conteúdo, leitor de `.env`, merge de JSON e impressões digitais. Entra em `scripts/gate-packages.txt`, `scripts/limits/ceilings.tsv` e numa regra `seal` do `depguard`, que só `internal/provider/vault` importa.
- **`internal/provider/vault`:** o provider de `vault-item` e as operações dos verbos. O `app` as recebe pela interface do item 7; não importa `seal`.
- **Biblioteca:** `filippo.io/age` v1.4.0. Medido em 2026-12-23: três recipients abrem o mesmo arquivo; tirado um, a identidade dele não abre o novo; a cifra por senha leva cerca de 1 s, e a senha errada é erro.
- **`Reveal()`** passa a ser aceito em `internal/seal` e `internal/provider/vault` (lista do L-SEC).

### 2. Repositório do cofre

| Arquivo | Conteúdo |
|---|---|
| `recipients.toml` | `schema = 1` e uma tabela `[[recipient]]` por pessoa: `name`, `key` (`age1…`) e `recovery = true` em exatamente uma |
| `<escopo>.age` | age com armadura; o texto puro é JSON `{"schema":1,"items":{"<id>":{"kind":"…","files":[{"path":"…","mode":"0600","data":"<base64>"}]}}}` |
| `rotation.toml` | `schema = 1` e uma tabela `[[pending]]`: `id` (`<escopo>/<item>/<chave>`), `member`, `since`, `rotated` (data ou ausente) |

- Sem nenhuma `recovery`, ou com mais de uma, nada é cifrado: erro.
- `rotation.toml` mostra nome de chave, nunca valor. O repositório do cofre é privado.
- **Clone** em `Ports.Data/vault/<sha256 da url, 12 hex>`. `repo` é `dono/nome` (vira `https://github.com/dono/nome.git`), uma URL `https://` ou `file://`. Qualquer outra forma é erro. O devstack usa o `git` da máquina e as credenciais dela.
- Leitura faz `git pull --ff-only`, com limite de 60 s. Sem rede, usa o clone que há e avisa no item. Clone com commit local não enviado e remoto diferente é erro com a instrução; o devstack não faz merge.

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
- **Chave com dois donos:** uma chave que uma seção `services` ou `workers` escreve no mesmo `.env` tem de estar em `except`; se não está, é erro do `validate`. É uma conferência estática: não precisa abrir o cofre.

### 4. Identidade

- **Na máquina:** `Ports.Data/identity.txt`, 0600, sem senha, como uma chave SSH de uso diário. Por isso `install` e `check` não pedem senha.
- **Viajando:** arquivo age cifrado por senha.
- `devstack identity new --out <arquivo>` cria a identidade, pede a senha duas vezes, grava os dois arquivos e imprime a chave pública. Já existe identidade: recusa, sem opção de forçar.
- `devstack identity import <arquivo>` pede a senha uma vez. `devstack identity show` imprime só a chave pública.
- **Senha:** pelo terminal, sem eco (`golang.org/x/term` v0.45.0), ou `--passphrase-file <arquivo 0600>`; arquivo com outra permissão é recusado. Nunca por argv nem por ambiente.

### 5. Recurso e observação

`vault-item/<project.id>/<item>`; num `json` fora do projeto, o ID é `vault-item/<caminho>#<chave>`: dois projetos com fontes diferentes para a mesma chave viram conflito do `resolve`.

O provider guarda o que aplicou em `Ports.Data/vault/applied.json` (0600, dono único o `provider/vault`): por destino, o SHA-256 do `<escopo>.age` e o HMAC-SHA-256 do conteúdo, com a chave aleatória de `Ports.Data/vault/hmac.key`. Em `env-file` há um HMAC por chave; em `json`, só da subárvore `key`.

| Destino | `Observe` devolve | Efeito |
|---|---|---|
| não existe | `Exists = false` | `create` |
| igual ao aplicado, cofre igual | atributos do pedido | nada |
| igual ao aplicado, cofre mudou | `source = "mudou"` | `rewrite` |
| diferente do aplicado | atributos do pedido e `note` | nada, com aviso |
| existe e nunca foi aplicado | decifra e compara: igual, atributos; diferente, atributos e `note` | nada |

- **`domain.SpecNote = "note"`:** texto do provider. Chave que só o observado tem já é ignorada pelo `plan`; com ela, o `app` emite o item como `warn` em vez de `ok`. **Destino editado à mão nunca é sobrescrito pelo `install`**, e um `.env` editado não para a instalação dos outros recursos.
- Sem identidade na máquina: destino já aplicado é observado sem ela; nos outros casos o item é `action`, com a dica `devstack identity import`. O laço do `install` para ali, porque é erro de `Apply`: `domain.ErrNeedsUser` é tratado como o `ErrNoRoot`.

### 6. Gravar um destino

1. Caminho resolvido sem seguir link: qualquer componente dentro do projeto que seja link para fora é erro.
2. Dentro do projeto, `git check-ignore -q` tem de sair 0. Fora do git, o item leva `note`.
3. Temporário na mesma pasta, 0600, e renomeação. Pasta nova é 0700.
4. **`env-file`:** destino ausente recebe os bytes exatos do cofre. Destino existente: troca o valor das chaves do cofre na linha em que estão, acrescenta as que faltam no fim e não toca nas de `except` nem nas que o cofre não tem.
5. **`json`:** lê o objeto, troca só `key` e grava com dois espaços. Destino que não é objeto JSON é erro.
6. Atualiza o `applied.json` só depois da renomeação.

**Leitor de `.env`:** `CHAVE=valor`, `export` opcional, aspas simples e duplas, comentário e linha em branco preservados. Valor de várias linhas só entre aspas duplas. Linha que não se encaixa é erro com o número dela e **sem** o texto. Chave repetida é erro.

### 7. Verbos

O `provider` ganha a interface que o `app` usa:

```go
type VaultRef struct{ Project, Dir, Repo, Scope string; Items []domain.Resource }
type VaultDiff struct{ Item, Key, Change string } // Change: "nova", "mudou", "saiu"
type Pending struct{ ID, Member, Since string }
type Vault interface {
	Capture(ctx context.Context, v VaultRef) (Draft, []VaultDiff, error)
	Apply(ctx context.Context, v VaultRef, item string, force bool) ([]VaultDiff, error)
	Status(ctx context.Context, v VaultRef) ([]VaultDiff, []Pending, error)
	Recipients(ctx context.Context, repo string) ([]Recipient, error)
	SetRecipients(ctx context.Context, repo string, want []Recipient, identity domain.Secret) ([]Pending, error)
	Rotated(ctx context.Context, repo string, ids []string) error
	Publish(ctx context.Context, repo, message string, push bool) error
}
type Recipient struct{ Name, Key string; Recovery bool }
type Draft interface{ Edit(ctx context.Context) error; Seal(ctx context.Context) error; Discard() error }
```

| Comando | O que faz |
|---|---|
| `vault capture [--project]` | junta os destinos num rascunho em pasta 0700, abre o editor, mostra a diferença por chave, cifra |
| `vault edit [--project]` | o mesmo, partindo do conteúdo do cofre |
| `vault apply [--item <id>] [--force]` | grava os destinos; `--force` é o único jeito de sobrescrever o editado à mão, e guarda cópia 0600 em `Data/vault/backup/` |
| `vault status`, `vault list` | por item: aplicado, editado, atrasado; e as rotações pendentes. Sai 1 com rotação pendente |
| `vault recipients list` | nomes e chaves públicas |
| `vault recipients add <nome> <chave>`, `remove <nome>`, `replace <nome> <chave>` | muda `recipients.toml` e recifra **todos** os `*.age` do repositório |
| `vault rotated <id>…` | marca como rotacionada; `<escopo>/<item>/` marca todas do item |

- **`--identity <arquivo>`** nos verbos de recipients usa outra identidade, a de recuperação: é o caminho da A12.
- **`remove`** grava em `rotation.toml` uma linha por chave que a pessoa podia ler, e as lista. Muitas não são segredo (`APP_NAME`); quem decide é o admin, com `vault rotated`.
- **Recipient que o devstack ainda não viu nesta máquina** pede confirmação antes de cifrar, com nome e chave. Sem isso, um PR que põe uma chave no `recipients.toml` receberia o próximo `capture`. A lista vista fica em `applied.json`.
- **Commit e push:** com terminal, pergunta cada um. Sem terminal, só com `--commit` e `--push`.
- **Nada de valor na saída**, em nenhum verbo: nem no erro, nem com `--json`.

### 8. Portas

`host` ganha `Prompt interface{ Secret(ctx, label) (domain.Secret, error); Confirm(ctx, text) (bool, error); Interactive() bool }` e `Call.TTY bool` (o processo herda o terminal; só o editor usa, com limite de 4 h). `host/real` lê de `/dev/tty`. `Ports` ganha `Prompt`; `ReadPorts`, não. O editor é o `$EDITOR` lido pelo `cmd`, com `nano` como padrão.

## Como entra

Primeiro commit da `m2/d20`: este ADR, a linha do índice, as regras e a regra nova `.claude/rules/vault.md`.

## Como é verificado

| Prova | Caso do e2e no container |
|---|---|
| A4 | `cofre_ida_e_volta`: `capture`, máquina limpa, `apply`; `.env` byte a byte. A saída inteira, os logs e o JSON não têm nenhum dos valores. Editado à mão fica; com `--force`, volta |
| A10, parte 1 | `cofre_remove_pessoa` |
| A12 | `cofre_recuperacao` |
| A1-M2 | `a1_m2`, no runner Windows |

## Consequências

- Quem tem a conta do usuário lê a identidade e o `.env`. É o mesmo alcance de hoje.
- O histórico do git guarda o texto cifrado antigo; só a rotação revoga.
- `rotated` é a palavra do admin: o devstack não confere que a credencial mudou no provedor.

## Alternativas descartadas

- **Pedir senha a cada `install`:** as pessoas a colocariam num arquivo.
- **Guardar só o hash do conteúdo:** um `.env` curto se descobre por tentativa; por isso o HMAC.
- **Parar o `install` no arquivo editado:** todo mundo edita o `.env`.
- **sops:** outro binário, e cifra por chave deixa os nomes à vista no git, sem ganho aqui.

## Em aberto

Nenhum item.
