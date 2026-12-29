# 0024. Analisador próprio do gate

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum. Detalha o D05-96, registrado no [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md), e o "analisador próprio" do [ADR 0004](0004-tipo-secret.md), item 5 (D05-27).
- **Origem:** decisões do operador de 2026-12-15: D05-27 (lints do D01 num cartão de gate próprio, na leva do D06), D05-29, D05-34, D05-96 (biblioteca e lugar do analisador), D05-97 (`Reveal()`), D05-98 (onde o `Reveal()` é permitido, também nos logs de teste), D05-99 (exceções do AP-2 e de plataforma), D05-100 (o que é vocabulário) e D05-101 (`eval`); rascunho do cartão D06-LINT

## Contexto

O D05-27 pôs os lints do D01 que faltam num cartão de gate próprio, na leva do D06, e escolheu um analisador próprio para o `Secret`, porque o `forbidigo` só casa nome e não enxerga tipo. Vários outros lints do cartão também pedem tipo: o vocabulário do AP-5 é "todo tipo nomeado de `domain` com base `string` ou inteira" (D05-100), e a exceção do AP-2 depende da forma da declaração (D05-99). Os linters embutidos do golangci-lint fixado não expressam essas regras.

O D05-96 decidiu a biblioteca (`golang.org/x/tools/go/analysis`, em versão fixada) e que o analisador mora numa raiz própria fora do núcleo, com linha no `scripts/gate-packages.txt`. Este ADR diz o lugar, a ligação ao gate, os lints que entram e o custo. Ele não muda `scripts/` nem `go.mod`: isso é do cartão D06-LINT.

## Decisão

### Lugar

1. **Pacote `gatelint`, na raiz do repositório** (`gatelint/`), `package main`, no mesmo módulo do produto. Fica fora do núcleo: não está sob `internal/` nem `cmd/`, nenhum pacote do produto o importa, e o binário do `devstack` não o liga.
2. **Um pacote só.** Cada lint é um `*analysis.Analyzer` num arquivo próprio do pacote, devolvido por uma função construtora. Não há variável de pacote: o próprio `gatelint` passa no lint do AP-2.
3. **Importações.** `gatelint` importa a biblioteca padrão e `golang.org/x/tools`, e nada do módulo do produto: ele acha os tipos do produto pelo caminho de importação, como texto da configuração. Nenhum outro pacote importa `golang.org/x/tools`. O cartão D06-LINT põe as duas regras no `depguard`, com fixture no `scripts/depguard_test.sh`.
4. **Configuração em código.** Os caminhos de que os lints dependem são constantes do `gatelint`, não flags: o tipo `Secret` (`<módulo>/internal/domain`, tipo `Secret`, método `Reveal`), o pacote do vocabulário (`<módulo>/internal/domain`), a lista de pacotes onde `Reveal()` é permitido (D05-98; `internal/seal` e `internal/provider/vault`, pelo [ADR 0031](0031-cofre.md)) e os pacotes das exceções. Mudar um deles muda o `gatelint` e passa pela governança (abaixo).
5. **Tamanho.** Os limites de arquivo (400 linhas) e de função (`funlen`, 60) valem como em todo `.go`. O `gatelint` não conta no teto do núcleo, porque está fora de `internal/`. O teto do pacote é 1.500 linhas sem teste, conferido pelo `check-limits` junto com a tabela do D05-30. O [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) sobe o teto para 1.600. O [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe o teto total do núcleo para 26.000 e não muda o do `gatelint`.

### Versão fixada

6. `golang.org/x/tools` entra no `go.mod` da raiz numa versão exata, com as dependências dela no `go.sum`. A versão é a mais nova publicada que compila com o Go fixado em `scripts/tools.versions`; o cartão D06-LINT a escolhe, grava no `go.mod` e escreve o número nesta linha antes do aceite. Medido em 2026-12-15: a v0.54.0 é a mais nova publicada e compila com o Go 1.27.5, com o `checker` e o `go/packages` usados abaixo. Confirmado pelo cartão D06-LINT no mesmo dia (`go list -m -versions golang.org/x/tools` termina em v0.54.0): o `go.mod` traz `golang.org/x/tools v0.54.0`, e o `go mod tidy` acrescentou as indiretas `golang.org/x/mod v0.44.0` e `golang.org/x/sync v0.25.0`. Mudar a versão muda o `go.mod`, e o verificador de governança já recusa isso sem ADR novo no PR (R5, [ADR 0017](0017-governanca-protegida.md)).

### Como o gate o roda

7. **Módulos.** O gate ganha um passo "módulos Go", antes dos verificadores `check-*`, com o ambiente do gate (`GOTOOLCHAIN=local`, `GOFLAGS=''`, `GOENV=off`, `GOWORK=off`). Ele separa a falta de rede (2) do `go.mod` ou `go.sum` incompleto (1), sem escrever no repositório ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)):
   - **Baixar.** Copia o `go.mod` e o `go.sum` da árvore para uma pasta de `mktemp -d` fora do repositório e roda `go mod download -modfile="$tmp/go.mod" all`, que enche o cache com os módulos do `go.mod` e os dos testes das dependências. Medido: com os módulos no cache e o `go.sum` completo, não usa a rede; com uma linha faltando no `go.sum`, consulta o banco de somas (`GOSUMDB`, por padrão `sum.golang.org`), e sem rede sai 2. Falha aqui (sem rede quando precisa dela, proxy ou banco de somas fora do ar) sai 2. O `-modfile` existe só para o download não gravar na árvore: medido com o Go 1.27.5, o `go mod download` sem ele grava no `go.sum` da árvore a linha `/go.mod` que falta. O `all` é necessário porque o `tidy -diff` seguinte, com `GOPROXY=off`, procura os módulos dos testes das dependências (o `go-cmp` dos testes do `x/tools`) e falha num cache vazio; verificado em `scripts/gate-gatelint_test.sh`.
   - **Conferir.** Roda `go mod tidy -diff` na árvore, com `GOPROXY=off`. O `GOPROXY=off` desliga o proxy, não o banco de somas: o `tidy -diff` ainda consulta o `sum.golang.org` para a linha que falta no `go.sum`. Medido com o Go 1.27.5: ele não grava nada; sai 0 quando não há o que mudar; sai 1 com a diferença no stdout (começando por `diff `) quando o `go.mod` ou o `go.sum` está incompleto ou sobrando; e também sai 1, com o stdout vazio e o erro no stderr, quando falta um módulo no cache. O passo traduz: 0 → 0; 1 com diferença no stdout → 1 (achado; o conserto é rodar `go mod tidy` e fazer commit do resultado); qualquer outro caso → 2.

   O passo real mantém o banco de somas ligado. Só o teste do passo no `scripts/gate_test.sh` roda sem rede: `GOPROXY=file://` apontando para um proxy de fixture numa pasta `testdata` (o cartão escolhe o lugar, pelo [ADR 0021](0021-modos-de-script-e-auxiliares-do-gate.md)), com um módulo mínimo, `GOSUMDB=off` e um `GOMODCACHE` próprio em `mktemp -d`. Essas três variáveis valem só dentro do teste.

   O passo vem antes dos verificadores porque o `check-nongoals` roda o `go list -deps` com `GOPROXY=off`: com um módulo de fora no `go.mod` e o cache vazio, ele sairia 2.
8. **Compilação.** `go build -o "$tmp/gatelint" ./gatelint`, com o GOOS nativo, numa pasta de `mktemp -d` fora do repositório, apagada no fim. O gate não escreve no repositório ([ADR 0014](0014-gate-unico-e-ferramentas-fixadas.md)). Falha de compilação: passo 2.
9. **Execução.** Um passo por GOOS do gate (`linux`, `darwin`, `windows`), como o `go vet`: `GOOS=<goos> "$tmp/gatelint" ./...`. O `main` do `gatelint` não usa o `multichecker`:
   - carrega os pacotes com `golang.org/x/tools/go/packages`, com os testes;
   - tira da lista os pacotes `main` que o `go test` gera (`<pkg>.test`) pelo caminho do pacote, que termina em `.test`, e não por `ast.IsGenerated`;
   - roda os lints pela API pública `golang.org/x/tools/go/analysis/checker` (`checker.Analyze`) e escreve os diagnósticos.

   Os `_test.go` entram na análise; cada lint diz se vale em teste. Rodar nos três GOOS faz cada arquivo com build constraint ser visto em algum deles; arquivo fora de todo build já é achado do passo "arquivos Go fora do build".
10. **Códigos.** O `gatelint` decide os próprios códigos:
    - 0: nenhum diagnóstico;
    - 1: algum diagnóstico, com todos os pacotes carregados sem erro;
    - 2: pacote que não carrega, erro de tipo, lint que devolve erro, ou o tipo do item 11 ausente. Erro de carga vence diagnóstico: com erro num pacote e diagnóstico noutro, sai 2 e escreve os dois. No mesmo pacote, só o erro sai, porque os lints não rodam sobre pacote com erro.

    O `go/packages` com os testes devolve o pacote `p` e a variante `p [p.test]`, que repete os arquivos de `p`. O `gatelint` deduplica os diagnósticos por posição e mensagem: um achado num arquivo de `p` sai uma vez.

    O passo do gate repassa 0 e 1, e qualquer outro código vira 2 (inclusive o 2 do pânico do Go). O motivo da escolha é o que o `multichecker` faz, medido com o `x/tools` v0.54.0 e o Go 1.27.5: sai 0 sem diagnóstico, 3 com diagnóstico e 1 tanto para pacote que não existe quanto para erro de tipo, e também 1 com diagnóstico num pacote e erro de tipo noutro. Esses códigos são do driver, não da API, e o driver não deixa o `main` escolher os pacotes. Com o `checker`, os códigos são do `gatelint`, e o teste dele os prova.
11. **Falha fechada.** Antes de rodar os lints, o `main` do `gatelint` carrega `<módulo>/internal/domain` e confere que o tipo `Secret` com o método `Reveal` e o pacote do vocabulário existem. Se faltar algum, o `gatelint` sai 2, nunca 0.
12. **Teste.** O `gatelint` entra no `./...` do módulo: o `go vet`, o `go test` e o `golangci-lint` do gate já o cobrem. As fixtures são geradas em `t.TempDir()` pelos testes e rodadas com `analysistest`; não há fixture versionada. O teste do `main` prova os três códigos, o diagnóstico com erro de carga saindo 2, o erro e o diagnóstico no mesmo pacote saindo só o erro, o diagnóstico de `p` e de `p [p.test]` saindo uma vez e o pacote `.test` fora da análise. Um teste do `scripts/gate_test.sh` prova os três códigos do passo e os do passo "módulos Go", sem rede (item 7): `go.sum` sem uma linha de um módulo do proxy de fixture → 1 e a árvore igual depois; cache vazio com o proxy apontando para uma pasta vazia → 2.

### Lints do analisador

Cada lint tem a fixture que viola (1), a que cumpre (0) e o caso em que a ferramenta falta ou quebra (2). "Teste" é arquivo `_test.go`.

| Id | Recusa | Onde vale | Exceções | Fonte |
|---|---|---|---|---|
| L-AP2a | (a) variável de pacote; (b) atribuição a variável de pacote, de qualquer pacote, fora da declaração (`pkg.ErrX = ...`); (c) chamada que muda o estado global da biblioteca padrão de log: `slog.SetDefault`, `slog.SetLogLoggerLevel`, `log.SetOutput`, `log.SetFlags` e `log.SetPrefix` | (a): todo `.go` que não é teste; (b) e (c): todo `.go`, inclusive teste | (a): só as duas formas do D05-99: `var ErrX = errors.New("...")` (um nome que começa por `Err`, uma chamada a `errors.New` com literal) e `var _ I = (*T)(nil)`; (b) e (c): nenhuma, nem em teste. O logger entra por construtor (ADR 0002); o teste que precisa de log monta o próprio, como `log.New(&buf, "", 0)` e `slog.New(slog.NewTextHandler(&buf, nil))` ou `slog.NewJSONHandler`, e não muda o padrão do pacote | [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md), AP-2, D05-99 |
| L-AP2b | ler ou mudar o ambiente do processo: `os.Getenv`, `os.LookupEnv`, `os.Environ`, `os.ExpandEnv`, `os.Setenv`, `os.Unsetenv`, `os.Clearenv`, `syscall.Getenv`, `syscall.Environ`, e as funções que leem o ambiente por dentro: `os.UserHomeDir`, `os.UserConfigDir`, `os.UserCacheDir`, `os.TempDir`, e `exec.LookPath`, `exec.Command` e `exec.CommandContext`, que resolvem o programa pelo `PATH` | todo `.go` que não é teste | `cmd/devstack` e `internal/config`, menos as três de `os/exec`; `internal/host/real` só para as três de `os/exec`: é o único lugar que resolve programa pelo `PATH` ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), regra 6). O ajudante de e2e que roda o binário mora em `_test.go`, onde o L-AP2b não vale, ou o ADR do e2e decide a exceção | ADR 0002, AP-2 |
| L-PORT | chamada, ou valor de função ou método sem chamada, das funções que leem o host por dentro sem o pacote estar na lista de negação: `path/filepath.Walk`, `WalkDir`, `Glob`, `EvalSymlinks` e `Abs` (que lê o diretório corrente); `ParseFiles` e `ParseGlob` de `text/template` e de `html/template`, a função do pacote e o método de `*Template`; `archive/zip.OpenReader`; o `Open` de `debug/elf`, `debug/macho` (e o `OpenFat`), `debug/pe` e `debug/plan9obj`; `debug/buildinfo.ReadFile`. `filepath.Join`, `Clean`, `Rel`, `Base`, `Dir`, `Ext`, `Match` e as outras que só mexem no texto do caminho são livres, e as funções de `io/fs` e o `ParseFS` também, porque recebem o `fs.FS` da porta | `internal/provider/**` e `internal/platform/**`, todo `.go`, inclusive teste | nenhuma | [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), regra 6 |
| L-CGO | (a) cgo. Com cgo ligado, o `go/packages` entrega a sintaxe já processada, sem o `import "C"`; o sinal é o arquivo gerado que importa `runtime/cgo`, e o lint recusa o pacote fora da biblioteca padrão que importa `runtime/cgo`. Com cgo desligado, o arquivo com `import "C"` fica fora da análise, e um pacote só com cgo some do `./...`; o lint confere também o `IgnoredFiles` de cada pacote e, em cada pasta de `internal/` e `cmd/`, os arquivos que o `go list` relata como `CgoFiles`. Um `.c` sem cgo vira erro de carga, que sai 2: falha fechado; (b) arquivo de fonte que não é Go no pacote (`.s`, `.syso` e os outros do `OtherFiles` e do `IgnoredFiles`); (c) a diretiva `//go:linkname` | `internal/**` e `cmd/**`, todo arquivo, inclusive teste | nenhuma: o produto não usa cgo. O `check-coverage` liga o cgo só para medir, e isso não é uso de cgo pelo código | [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), regra 6 |
| L-AP5 | expressão constante (literal de texto ou inteiro, constante sem tipo com nome, como `const read = "read"`, ou expressão entre constantes) cujo tipo, depois da conversão implícita, é um tipo de vocabulário e que não é a referência direta a uma constante declarada em `domain`: comparação, `case`, conversão explícita (`domain.Effect("read")`), campo de struct, argumento, retorno, atribuição | todo `.go`, inclusive teste | `internal/domain` e os testes dele | ADRs 0002 e 0003, AP-5, D05-100 |
| L-SEC | (a) valor cujo tipo contém `Secret` (o próprio, ponteiro, slice, array, mapa, canal, struct com campo `Secret`, exportado ou não, em qualquer profundidade) como argumento de função ou método de `fmt`, `log`, `log/slog` (inclusive os construtores de `slog.Attr` e os métodos de `*log.Logger` e `*slog.Logger`) e `errors`, dos métodos `Log`, `Logf`, `Error`, `Errorf`, `Fatal`, `Fatalf`, `Skip`, `Skipf`, `Attr` e `Run` (o nome) de `testing.T`, `testing.B`, `testing.F` e `testing.TB`, e das funções embutidas `print`, `println` e `panic`; (b) o resultado de `Reveal()`, direto ou convertido (`string(s.Reveal())`), como argumento desses mesmos destinos, de todo método `Write` ou `WriteString` (o `os.Stderr`, o `io.Writer` de `t.Output()` e qualquer outro) e de `io.WriteString`; (c) uso de `Reveal`: a chamada, o valor de método sem chamada (`f := s.Reveal`), a expressão de método (`domain.Secret.Reveal`) e a chamada de um método `Reveal` por interface | (a) e (b): todo `.go`, inclusive teste; (c): fora da lista | (a) e (b): os `_test.go` de `internal/domain`, que provam a máscara com `%v` e com o `slog` e a cópia do `Reveal` (D06-SEC); (b): nos pacotes da lista do (c), só a escrita por `Write`, `WriteString` e `io.WriteString` fica liberada, que é a entrega por stdin ou arquivo 0600 (ADR 0004, item 4); `fmt`, `log`, `slog`, `errors`, `testing` e os embutidos continuam recusados ali. A lista tem `internal/seal` e `internal/provider/vault`, por pacote exato ([ADR 0031](0031-cofre.md)); (c): os pacotes da lista e o pacote que declara o tipo, cujo teste prova a cópia | [ADR 0004](0004-tipo-secret.md), D05-27, D05-39, D05-97, D05-98 |
| L-PLAT | (a) comparação ou `case` com `runtime.GOOS`, com valor de `domain.PlatformID`, inclusive convertido em texto (também no `switch` sobre ele), ou com literal de nome de plataforma (`linux`, `darwin`, `windows`, `wsl`, `macos`); (b) build constraint com GOOS e sufixo de GOOS no nome do arquivo (`_linux.go`) | todo `.go`, inclusive teste | (a) e (b): `internal/platform/`; (a): também o `gatelint`, que guarda os nomes (escolha 3), e, só para o valor de `PlatformID`, inclusive o das constantes declaradas com esse tipo, `internal/domain`, que o declara (literal de nome de plataforma e `runtime.GOOS` continuam recusados ali); (b): também `internal/host/real` | [ADR 0009](0009-contrato-de-plataforma.md), D05-34, D05-99 |
| L-ABS | literal de texto que começa por `/etc`, `/usr`, `/var`, `/run`, `/lib` ou `/opt`, seguido de `/` ou do fim | todo `.go` que não é teste | `internal/platform/` e o `gatelint`, que guarda os prefixos | ADR 0009, D05-34 |
| L-AP14 | literal de texto que contém `.local/state` | todo `.go` que não é teste | `internal/state`, `cmd/devstack`, que monta a raiz padrão (D05-61), e o `gatelint` | [ADR 0008](0008-estado-do-host.md), AP-14 |
| L-AP13 | `os.Stdout.Fd()` e `os.Stdout.Stat()`: TTY testado no stdout em vez do `/dev/tty` | todo `.go` que não é teste | nenhuma | ADR 0002, AP-13 |
| L-TXT | num teste, leitura de arquivo (`os.ReadFile`, `os.Open`, `os.OpenFile`, `fs.ReadFile`) cujo caminho literal, ou o último literal de um `filepath.Join`, termina em `.go` ou `.sh` | só teste | nenhuma | [ADR 0012](0012-estrategia-de-testes.md), AP-11 |

**O que cada lint deixa passar** (vai para o ADR dono de cada regra, pelo cartão). Os buracos baratos de fechar já estão fechados na tabela: `slog.SetDefault` e as funções de `log` que mudam o estado global, a resolução pelo `PATH` fora do `host/real`, `t.Attr`, o nome do `t.Run`, `print`, `println`, `panic`, a escrita por `Write` (inclusive no `os.Stderr` e no `t.Output()`), o valor de método e a chamada por interface do `Reveal`, a atribuição a `ErrX` de outro pacote, as funções `os.User*Dir` e `os.TempDir` e a constante sem tipo com nome. O que continua passando:
- **Todos.** Nenhum lint segue fluxo de dado. Um segredo copiado para uma variável `[]byte` e depois formatado passa no L-SEC (b); a defesa é a lista do (c), que mostra quem lê segredo, e a revisão. Um caminho montado aos pedaços (`"/e" + "tc"`, `".local" + "/state"`) passa no L-ABS e no L-AP14.
- **L-SEC (a).** Não vê o `Secret` atrás de uma interface (`any` que guarda um `Secret`, inclusive no `panic(any(s))` e no `t.Output()` recebido como `io.Writer` e passado adiante), nem um destino de fora da lista (outra biblioteca de log, um `Write` de quem recebe o `Secret` inteiro por outro método). Os tipos da saída (`domain.Item`, `domain.Event`) não têm campo para `Secret` ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md)).
- **L-SEC (c).** Só olha o método `Reveal`. Um método de outro nome que devolva o valor seria um furo do tipo, e o teste de reflexão do `Secret` (D06-SEC) recusa método exportado além dos da lista do ADR 0004. Também não vê a chamada que não aparece no código Go: `{{.Reveal}}` num `text/template` ou `html/template` que recebe o `Secret`, `reflect.Value.MethodByName("Reveal").Call(nil)` e `reflect.NewAt(...).Elem().Call(nil)` sobre o campo interno, que dão o valor sem `import "unsafe"` (medidos na revisão do D06-SEC). O primeiro é o caminho natural do A4, que gera `.env`; a defesa até lá é a revisão, e o ponto de entrega do M2 decide se o L-SEC passa a recusar o `Secret` como dado de `Execute`.
- **L-AP2a.** O (b) só vê a atribuição ao nome da variável. Não vê a escrita indexada ou por campo numa variável de outro pacote (`pkg.M["k"] = v`, `pkg.S.F = v`), a escrita por ponteiro (`p := &pkg.X; *p = v`), a mudança por `reflect` ou `unsafe`, nem outro estado global de biblioteca além das cinco funções de log do (c).
- **L-AP2b.** Não vê `os.Getwd`, que pode ler o `PWD`; `os/user`, que pode ler `USER` e `HOME`; `exec.Cmd` montado à mão com `Path` sem barra; `os.MkdirTemp("", ...)` e `os.CreateTemp("", ...)`, que leem o `TMPDIR`; nem a leitura de `/proc/self/environ` como arquivo, nem o `exec.Cmd` com `Env` nulo, que passa o ambiente inteiro ao filho.
- **L-AP5.** Não vê o texto de vocabulário guardado numa `string` sem tipo (`if s == "read"`, com `s string`), porque ali não há tipo para reconhecer, nem a conversão de uma variável `string` (`domain.Effect(s)`).
- **L-PURE** (no `depguard`, abaixo). A lista de negação (regra 4 do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md)) não tem `fmt`, `log` nem `log/slog`: `fmt.Println`, `log.Printf` e `slog.Info` em `domain`, `plan`, `resolve`, `seal`, `provider/**` e `platform/**` passam e ficam com a revisão. Fechar isso no analisador é um lint novo, por ADR. A lista é de pacotes negados: um pacote de IO fora dela passa, e com ele `unsafe` e `reflect`.
- **L-PORT.** É uma lista de funções: uma função que lê o host por dentro e não está nela passa. As conhecidas que ficam de fora, porque leem só dado do sistema e não o que o provider observa: `time.LoadLocation` (o fuso), `mime.TypeByExtension` (as tabelas de tipo) e `crypto/x509.SystemCertPool` (os certificados). E as que leem arquivo pelo nome, fora da lista: `go/parser.ParseFile` com `src` nulo, `go/parser.ParseDir` e `mime/multipart.(*Reader).ReadForm`, que grava em arquivo temporário. Um `fs.FS` que não veio da porta também passa, mas fora dela só o `os.DirFS` o monta, e o `os` está na lista.
- **L-CGO.** Não vê `unsafe` nem `reflect`, que mexem na memória do processo sem chegar ao host por si.
- **L-PLAT (a).** Não vê um nome de plataforma montado em tempo de execução, nem o nome passado a uma função em vez de comparado (`strings.EqualFold(runtime.GOOS, "linux")`). Também não vê o `PlatformID` usado como índice de mapa, passado a `slices.Contains`, dentro de um `struct` ou ponteiro comparado, redeclarado como outro tipo, nem copiado para uma `string` que depois é comparada com outra variável.
- **L-AP13.** Não vê o `| tee` no lado do Go; esse fica com o lint de shell.

### Fora do analisador

| Id | Onde fica | Cartão |
|---|---|---|
| L-PURE | regra do `depguard` (D05-29): nega a `plan`, `resolve`, `domain` e `seal` ([ADR 0031](0031-cofre.md)) a lista de negação da regra 4 do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), que casa o caminho exato (`pkg$`) e traz com barra (`pkg/`) só as árvores de IO; a mesma lista vale para `internal/provider/**` e `internal/platform/**` (regra 6 do ADR 0023) | D06-LINT |
| L-EVAL (todo `eval`, D05-101), L-GREPQ, L-TXT de shell, L-AP13 de shell (`\| tee` no caminho do executor) | verificador de shell novo `scripts/check-*.sh`, no padrão dos atuais | D06-LINT |
| L-REPO | fica de fora até ter definição (D05-101) | nenhum |
| Teto por pacote (D05-30), com a linha do `gatelint`, e cabeçalho de gerado fora da primeira linha útil (D05-32) | `scripts/check-limits.sh` e `scripts/limits/measure.awk` | D06-LIMITS |

### Governança

13. `gatelint/` entra nos caminhos de governança (`GOV_PATHS`, R2, [ADR 0017](0017-governanca-protegida.md)): enfraquecer um lint é enfraquecer o gate, e pede o head assinado como o resto de `scripts/`.
14. O `scripts/gate-packages.txt` ganha a linha `gatelint`, e o comentário dele passa a citar este ADR. Um subpacote do `gatelint` é pacote novo e pede ADR.
15. Hoje o R5 recusa sem ADR todo `.go` novo fora de `internal/` e `cmd/`, e isso inclui cada arquivo novo do `gatelint` (escolha 1). No PR do D06, o R5 passa: este ADR entra no mesmo PR, no primeiro commit da `m0/d06` ([ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), "Como entra").
16. Mudanças do cartão D06-LINT, no mesmo commit do código (`keeping-rules-current`):
    - `scripts/gate.sh`, `scripts/gate-packages.txt`, `go.mod` e `go.sum`;
    - `.golangci.yml`: as regras do `gatelint` e do `x/tools` (item 3), a pureza do D05-29 e a regra 6 do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md), que estende a lista da regra 4 do 0023 a `internal/provider/**` e `internal/platform/**`. O `scripts/depguard_test.sh` ganha uma fixture para cada uma, inclusive um provider de mentira que importa `os` e `os/exec` e sai 1, e um que importa `net/url` e sai 0, que prova o casamento exato;
    - o proxy de fixture do teste do passo "módulos Go" (item 7), numa pasta `testdata`;
    - as linhas da seção "Comandos" do `CLAUDE.md`, a linha do passo novo no `docs/SPEC.md` e a linha do comando na regra `.claude/rules/gate.md`.

    Entram com este ADR, no primeiro commit da `m0/d06`, e não com o cartão: a linha da regra `gate` que aponta para ele, `gatelint/**`, `go.mod` e `go.sum` no `paths:` da regra `gate`, e o 0024 na linha da regra `gate` da tabela "Regras por contexto" do `CLAUDE.md` (ADR 0023, "Como entra").

## Como é verificado

| O quê | Verificador | Situação |
|---|---|---|
| Cada lint pega o que diz e deixa passar o que cumpre | testes do `gatelint` com `analysistest`, fixtures em `t.TempDir()`; mutação: desligar a regra derruba o teste dela | D06-LINT |
| Passo do gate sai 0, 1 e 2; `go.sum` incompleto é achado (1); cache vazio sem rede é 2 | `scripts/gate_test.sh`, sem rede: proxy de fixture com `GOPROXY=file://`, `GOSUMDB=off` e `GOMODCACHE` próprio (item 7) | D06-LINT |
| Códigos do `gatelint`, pacote `.test` fora, diagnóstico de `p [p.test]` deduplicado, tipo `Secret` ausente sai 2 | teste do `main` do `gatelint` | D06-LINT |
| O gate não escreve no repositório | `scripts/gate_test.sh`: `git status --porcelain` vazio depois do gate, com o `go.sum` sem uma linha | D06-LINT |
| `x/tools` só no `gatelint`; `gatelint` sem o módulo; sem `os` e `os/exec` em `provider/**` e `platform/**`, com `net/url` livre | `depguard` e `scripts/depguard_test.sh` | D06-LINT |
| Leitura do host sem porta e cgo | L-PORT e L-CGO, com `analysistest`: `filepath.WalkDir` num provider sai 1 e `filepath.Join` sai 0; `import "C"` em `internal/` sai 1 com cgo ligado e com cgo desligado; um `.s` e um `//go:linkname` em `internal/` saem 1; um `.c` sem cgo sai 2 | D06-LINT |
| `gatelint` na árvore fechada | passo "pacotes permitidos" | D06-LINT |
| Árvore do D06 sem achado | o gate inteiro na `m0/d06`, com todos os cartões integrados | D06-LINT, no fim da leva |

O D06-LINT fecha pelo gate e pelo check `gate` no SHA final do PR da leva (N15 do processo do D06).

## Consequências

- O gate depende de um módulo de fora pela primeira vez. A primeira execução numa máquina precisa de rede para baixá-lo; depois, o cache basta. A CI baixa em toda execução sem cache.
- O `go.mod` do produto passa a ter um `require` que o binário do `devstack` não usa. O `check-nongoals` passa a ver o grafo do `x/tools`; o cartão confirma que ele não tem achado.
- Um lint novo é um arquivo do `gatelint`, com teste, e passa pela governança. Uma regra que depende de tipo deixa de depender de casar nome.
- O gate ganha `1 + 1 + 3` passos (módulos, compilação e um por GOOS). O tempo cresce com o tamanho do código; com o código do D06, é pequeno.
- A lista de pacotes do `Reveal()` vira o registro de quem lê segredo: cada ponto de entrega novo (cliente do banco, `apply` do cofre) põe o seu pacote nela, e isso muda o `gatelint`.

## Alternativas descartadas

- **`forbidigo` ou outro linter embutido** (D05-27): casa nome, não tipo; não acha o `Secret` dentro de uma struct nem o vocabulário pelo tipo de base.
- **Plugin do golangci-lint** (sistema de módulos da v2): pede um binário do golangci-lint compilado na máquina, fora do que o `scripts/tools.sh` instala com checksum, e outra versão fixada.
- **`go vet -vettool`**: o `go vet` sai 1 tanto para achado quanto para pacote que não compila, e o gate não separaria 1 de 2.
- **Driver `multichecker`**: os códigos medidos (item 10) são do driver, não da API; ele sai 1 com diagnóstico e erro de tipo juntos, e não deixa o `main` tirar os pacotes `.test`.
- **`import "C"` no `depguard`**: o `depguard` não vê o pseudopacote `C`; por isso o L-CGO é do analisador.
- **`go mod download` direto na árvore**: grava no `go.sum` a linha que falta (medido, item 7), e o gate não escreve no repositório.
- **Comparar a cópia do `-modfile` com a árvore**: só pega a falta de uma linha `/go.mod` que o download grava; não pega o `go.sum` sem a linha `h1` nem o `require` sobrando. O `go mod tidy -diff` pega os três.
- **Módulo próprio para o `gatelint`** (`gatelint/go.mod`): o `./...` da raiz não o cobriria, e o gate precisaria de passos próprios de teste e lint para ele; o `go.work` está fora do gate (`GOWORK=off`).
- **`vendor/` do `x/tools`**: tiraria a rede do gate, mas o `check-nongoals` trata `vendor/` como achado, e o repositório público ganharia milhares de linhas de terceiros.
- **Baixar os módulos no `scripts/tools.sh`**: o gate ficaria sem rede, mas, a cada versão nova no `go.mod`, todos os clones sairiam 2 até rodar o `tools.sh` de novo; o `go mod download` no gate usa o cache e só vai à rede quando falta o módulo.
- **Um pacote por lint**: cada um seria uma linha da árvore fechada e um ADR; num pacote só, os lints dividem a carga dos tipos.
- **Configuração por flag do binário**: o passo do gate teria de passar os caminhos, e um erro na linha de comando desligaria um lint sem achado.

## Escolhas do operador (2026-12-15)

Os quatro itens abaixo estavam em aberto. O operador escolheu a recomendação em todos em 2026-12-15 ("Aceitar todas"), e a Decisão já tem a forma escolhida. O texto de cada item fica como registro das opções e do custo de cada uma. Na escolha 3, a exceção de `domain` no L-PLAT caiu junto com o `PlatformID` (escolha 6 do ADR 0023); só a do `gatelint` vale. O `PlatformID` voltou com o [ADR 0028](0028-plataforma-linux-e-providers-do-m1.md), e com ele a exceção de `internal/domain`, só para o valor do tipo.


1. **R5 e os arquivos do `gatelint`.** O verificador de governança recusa sem ADR todo `.go` novo fora de `internal/` e `cmd/` (R5 amplo, D05-12). Com o `gatelint` na raiz, todo PR que acrescenta um arquivo dele, inclusive de teste, pede ADR. O PR do D06 passa, porque traz este ADR. Opções:
   - (a) o R5 trata `gatelint/` como pacote existente, e só um subpacote novo pede ADR; o R2 continua exigindo o head assinado. Custo: uma linha em `scripts/governance/paths.sh` e um caso no teste dele, no D06-LINT. Desfaz em parte o D05-12, que escolheu o R5 amplo de propósito: abre uma pasta fora de `internal/` e `cmd/` onde `.go` novo entra sem ADR. E só vale depois do merge, porque o verificador roda o código da `main`: até lá, o R5 antigo continua valendo;
   - (b) manter o R5 como está: todo PR que acrescenta arquivo ao `gatelint` traz um ADR. Na prática, quase todo arquivo novo do `gatelint` é um lint novo, e lint novo já pede ADR pela regra `gate` ("mudar um passo do gate pede ADR novo"). O custo é o arquivo de teste novo de um lint existente, que vai no `_test.go` que já existe;
   - (c) pôr o analisador sob `internal/` (`internal/gatelint`), onde o R5 já o trata como pacote, ao custo de ele contar no teto do núcleo e de o `depguard` precisar de uma regra para um pacote de `internal/` que o produto não usa.

   Recomendação: (b). Não mexe no D05-12, não depende do merge e custa pouco além do que a regra `gate` já cobra.
2. **Mecanismo do L-AP14.** O [ADR 0008](0008-estado-do-host.md) pede o lint do dono único sem dizer o mecanismo. Este ADR propõe o literal `.local/state` fora de `internal/state` e `cmd/devstack`: com a raiz vinda do `XDG_STATE_HOME` só no `cmd` (D05-61) e a leitura de ambiente presa ao `cmd` e ao `config` (L-AP2b), o literal é o único caminho direto até o estado. Alternativa: deixar o L-AP14 só com a revisão até o `state` existir (D12).
   - Custo: um lint de literal, com exceções para `state`, `cmd/devstack` e o `gatelint`. Deixa passar o caminho que chega por parâmetro de outro pacote e o montado aos pedaços.
   - Recomendação: aceitar. O custo é pequeno, e o lint já vale antes de o `state` existir, quando o caminho do estado ainda pode vazar para outro pacote.
3. **Exceções que este ADR acrescenta.** O D05-99 só dá ao lint de plataforma a exceção de build constraint em `internal/host/real`. Este ADR acrescenta, sem decisão do operador:
   - o próprio `gatelint`, que guarda como literais os nomes e os prefixos que procura (L-PLAT a, L-ABS e L-AP14). Sem ela, o analisador acusaria a si mesmo;
   - `internal/domain` no L-PLAT (a), só enquanto `domain` tiver o vocabulário `PlatformID`, que ele valida por comparação. Se a escolha 6 do [ADR 0023](0023-esqueleto-do-d06-assinaturas-go.md) tirar `PlatformID` e a porta `Platform` do D06 (a recomendação de lá), esta exceção some.

   Recomendação: aceitar a do `gatelint` e decidir a de `domain` junto com o 0023-6.
4. **L-AP5 em teste.** A regra vale em teste fora de `domain`; um teste que precisa de valor inválido usa o valor zero (`var s domain.ItemState`). Alternativa: tirar os testes do L-AP5.
   - Custo de valer em teste: o teste que precisa de um valor inválido diferente do zero não tem como escrevê-lo fora de `domain`; hoje nenhum teste do D06 precisa.
   - Custo da alternativa: o literal volta aos testes, que são o lugar onde o vocabulário em texto mais aparece, e um teste comparando com `"read"` passa a esconder a troca de um valor.
   - Recomendação: vale em teste. Se um teste precisar de outro valor inválido, ele vai para os testes de `domain`, onde o literal é permitido.

## Em aberto

Nenhum item.
