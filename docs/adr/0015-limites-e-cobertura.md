# 0015. Limites e cobertura

- **Status:** Proposto (2026-12-15)
- **Substitui:** nenhum
- **Origem:** escopo v2 (seções: Qualidade e governança, Testes, Marcos M0 D01; decisões do operador: n.º 19)

## Contexto

O motor antigo tinha arquivos de 1.600 linhas que faziam parse, IO, UI e rollback (AP-3), e o mesh cresceu sem teto. Os pacotes puros (`config`, `resolve`, `plan`) carregam a lógica que mais quebra e são os mais baratos de testar. O operador fixou os números na decisão 19 e mandou que a CI os aplique e bloqueie o merge. Mudar um número exige ADR.

Este ADR registra, depois do fato, como `scripts/check-limits.sh`, `scripts/limits/measure.awk`, o `funlen` do golangci-lint e `scripts/check-coverage.sh` medem esses números.

## Decisão

**Limites** (`check-limits.sh` e `funlen`):

| Limite | Valor | Onde vale |
|---|---|---|
| Linhas por arquivo | ≤ 400 | `.go`, `.sh`, `.ps1`, `.psm1`, `.psd1` rastreados |
| Linhas de corpo por função | ≤ 60 (até 62 linhas físicas) | Go (`funlen`), `.sh` (shfmt) e PowerShell (`measure.awk`) |
| Linhas de hook | ≤ 150 | `.sh` sob `catalog/` ou `packs/` |
| Núcleo | ≤ 15.000 linhas de Go | `.go` sob `internal/`, sem `_test.go`, sem `internal/testkit/` e sem gerado; o teto por pacote é do ADR 0002 |

**Como conta uma função.** O corpo são as linhas entre a linha da definição e a da `}` final, sem as duas, com comentários e linhas em branco. Corpo ≤ 60, ou seja, até 62 linhas físicas contando a definição e a `}`. A regra é a mesma nas três linguagens:
- **Go:** `funlen` com `lines: 60`, `statements: -1` (sem limite de instruções) e `ignore-comments: false`.
- **`.sh`:** o `.tools/bin/shfmt` lê o arquivo como bash (`-ln bash --to-json`) e cada `FuncDecl` dá a linha de início e de fim. Uma `{` na linha seguinte à definição conta no corpo. Heredoc, string, nome com qualquer caractere e definição no meio da linha ficam com o parser. Um `.sh` que o shfmt não lê é achado "não analisável pelo shfmt" na linha 1.
- **PowerShell:** tokenização simples, sem parser. Strings, here-strings e comentários viram brancos antes de contar chaves. A definição é `function` ou `filter` (sem caixa), seguida de nome, `(...)` opcional na mesma linha e `{`; vale também `$function:Nome = {` e `${function:Nome} = {`. O que a tokenização não sabe medir é achado e nunca passa: chave sem par, `$(` em string de aspas duplas, aspas tipográficas fora de comentário, `#` colado em token, `class`, `workflow` e `configuration` (também depois de atributo), definição com parâmetros em várias linhas e escrita no drive `function:` de outra forma (`Set-Item`, `New-Item`, `si`, `ni`, `+=`).

**Como conta um arquivo.** As linhas do arquivo da árvore de trabalho; a última conta mesmo sem `\n`; BOM UTF-8 e o CR do fim da linha são tirados. CR sem LF é achado "fim de linha CR sem LF". `.go` tem a extensão com caixa (o Go só compila `.go`); `.sh` e PowerShell, em qualquer caixa. Symlink, submódulo e arquivo rastreado que sumiu da árvore não são medidos.

**O que fica de fora.**
- **Gerado:** há duas regras, e elas não são iguais.
  - O `check-limits` (`measure.awk`) dá como gerado só o `.go` cuja primeira linha que não é vazia nem `//go:build` casa `^// Code generated .* DO NOT EDIT\.$`. Esse arquivo fica fora do limite de linhas e do núcleo.
  - O golangci-lint, com `generated: strict`, segue a convenção do Go (`ast.IsGenerated`): o cabeçalho vale em qualquer comentário antes da linha `package`. O arquivo gerado fica fora de todos os linters, inclusive do `funlen`.
  - Consequência: um `.go` com licença, linha vazia e depois o cabeçalho de gerado é medido pelo `check-limits` (arquivo e núcleo), mas o `funlen` não o vê, e uma função de 61 linhas nele passa.
  - **O `check-limits` acusa o cabeçalho fora da primeira linha útil** (decidido pelo operador em 2026-12-15, D05-32): o `.go` com o cabeçalho de gerado num comentário antes do `package`, mas fora da primeira linha útil, é achado do `check-limits`. A brecha do `funlen` fecha sem mudar o golangci; um gerado legítimo com licença antes do cabeçalho põe o cabeçalho na primeira linha. **Ainda não implementado (D06):** um caso no `measure.awk` e um teste, no cartão de lints do D06; até lá, a brecha fica aberta.
  - **Cabeçalho forjado** (decidido pelo operador em 2026-12-15, D05-33): limite aceito até existir código gerado. Um `.go` escrito à mão com o cabeçalho na primeira linha útil foge dos limites e do núcleo; a recusa fica com o verificador de governança ([ADR 0017](0017-governanca-protegida.md)). O [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) segue a mesma posição. Só texto.
  - Nenhuma outra exclusão existe.
- **`.awk`:** hoje não é medido. Os programas awk do gate (`scripts/limits/measure.awk`, `scripts/nongoals/scan.awk` e os de `scripts/governance/`) ficam fora dos limites.
- Arquivo sem uma das extensões acima, inclusive script com shebang e sem extensão (`scripts/hooks/*`). Hoje o `scripts/hooks/pre-push` (123 linhas) passa pelo shellcheck, mas não pelos limites.

**Fechar as duas brechas:**
- **`.awk` com teto de arquivo** (decidido pelo operador em 2026-12-15, D05-21): o `check-limits.sh` mede o tamanho do `.awk` rastreado (≤ 400 linhas), sem medir função, que pediria um parser de awk. O maior hoje é o `scan.awk`, com 255. **Ainda não implementado:** entra, com um caso de teste, na próxima leva de código.
- **Shell sem `.sh` medido pelo shebang** (decidido pelo operador em 2026-12-15, D05-22): o `check-limits.sh` mede também o arquivo rastreado com shebang de `sh`, `bash`, `dash` ou `ksh`, o mesmo critério do shellcheck do gate. Em `catalog/` e `packs/`, o hook usa `.sh` minúsculo ([ADR 0005](0005-hooks-como-processo.md)). **Ainda não implementado:** entra, com um caso de teste, na próxima leva de código; até lá o `pre-push` fica sem teto.

**Cobertura** (`check-coverage.sh`):
- Lista fixa: `internal/config`, `internal/resolve` e `internal/plan`. Mudar a lista exige ADR.
- Cada pacote dessas pastas e dos subpacotes, com `.go` que não é teste, precisa de cobertura de instruções ≥ 90,0%, medida por `go test -coverprofile` do próprio pacote. A comparação é em inteiros, sem arredondar: 89,95% falha.
- Pacote sem teste conta 0,0%. `go test` que falha é achado. Perfil sem bloco, com instruções no pacote (`TestMain` que não chama `m.Run`), conta 0,0%. Pasta com `.go` de produção que o build exclui no linux é achado.
- Pasta que não existe sai como linha informativa, sem achado. Hoje nenhuma das três existe.
- Alvo fixo: `GOOS=linux`, `CGO_ENABLED=1`, `GOARCH` do host, com o Go de `.tools/bin` e `GOTOOLCHAIN=local`, `GOFLAGS=''`, `GOENV=off`, `GOWORK=off`. Num host que não é linux, sai 2 sem medir. Sem compilador C no `PATH`, o `go test` de um pacote com cgo, ou que importa `net`, falha com "C compiler ... not found"; o verificador reconhece essa mensagem e sai 2, porque é o ambiente. Pacote sem cgo e sem `net` é medido normalmente sem compilador C.

**Códigos.** Os dois verificadores saem 0 sem achado, 1 com achado e 2 quando não conseguem medir (fora de repositório, argumento, ferramenta ausente, `git ls-files` ou `go list` que falha, saída inesperada do shfmt ou do awk).

## Como é verificado

- `scripts/check-limits_test.sh`, `scripts/check-limits-sh_test.sh` e `scripts/check-limits-ps1_test.sh`: 400 passa e 401 falha em cada linguagem, 150 e 151 no hook, 15.000 e 15.001 no núcleo, gerado só no cabeçalho exato e só em `.go`, as formas de PowerShell que viram achado, shfmt ausente sai 2.
- `scripts/gate-go_test.sh`: `funlen` com 60 passa e 61 falha, comentários contam.
- `scripts/check-coverage_test.sh` e `scripts/check-coverage-pacote_test.sh`: abaixo e acima de 90%, 90,0% exato, 89,95%, sem teste, teste quebrado, cgo, alvo fixo, host não linux e sem compilador C saem 2.
- Os números vivem em `check-limits.sh` (`MAX_FILE`, `MAX_FUNC`, `MAX_HOOK`, `MAX_CORE`), em `check-coverage.sh` (`MIN_TENTHS`, `PACKAGES`) e no `.golangci.yml`. Os três são caminhos de governança: mudar exige a aprovação assinada do ADR 0017. O verificador de governança não reconhece um número afrouxado; quem confere é a revisão, contra este ADR.

## Consequências

- Arquivo-deus e função longa param no gate, em qualquer das linguagens do produto.
- O shfmt passa a ser ferramenta do gate só para medir funções `.sh`.
- PowerShell com forma que a tokenização não entende não passa: o autor reescreve em forma simples. É mais rígido que o necessário, de propósito.
- A cobertura só é medida num host Linux; em outro, o verificador sai 2. Num Linux sem compilador C, sai 2 quando algum pacote medido usa cgo ou importa `net`.
- Um `.go` escrito à mão com o cabeçalho de gerado forjado foge dos limites. O verificador de governança recusa linha nova com esse cabeçalho sem ADR no mesmo PR (ADR 0017), mas um arquivo forjado com ADR passaria. É limite aceito até existir código gerado (D05-33).
- Os limites leem a árvore de trabalho, não o índice. No `pre-commit`, um arquivo com mudanças fora do índice é medido como está no disco.

## Alternativas descartadas

- **Contar a função da definição à `}`, inclusive as duas.** Diverge do `funlen`; as três linguagens contariam diferente.
- **Parser de PowerShell de verdade.** Exige `pwsh` no gate. A tokenização com recusa do que não entende cobre o uso previsto (`windows/install-wsl.ps1`).
- **Cobertura do módulo inteiro.** Diluiria os pacotes puros com o código de IO, que o contrato de provider e o e2e cobrem.
- **Deixar os `.awk` fora, ou medir também a função deles** (D05-21): fora, o awk do gate cresce sem teto; a função pediria um parser de awk, com o risco das formas não reconhecidas do PowerShell.
- **Medir shell só pela extensão** (D05-22): segue a letra da decisão 19, mas um hook sem extensão cresce sem teto.
- **Contar funções `.sh` por regex.** Errava em heredoc, string e definição no meio da linha; o shfmt resolve pelo parser.
- **O `check-limits` adotar a regra do Go para gerado** (D05-32): as duas regras ficariam iguais, mas o arquivo com licença antes do cabeçalho sairia também do limite de linhas, e a brecha dependeria só do ADR 0017.
- **Medir funções Go também no `check-limits`** (D05-32): mais forte, mas pede um parser de Go no verificador.
- **Exigir que todo gerado venha de um `//go:generate` rastreado** (D05-33): mais forte, mas custa um verificador novo antes de existir código gerado.

## Em aberto

Nenhum item. Os dois que havia (D05-32, as duas regras de gerado, e D05-33, cabeçalho forjado) foram decididos pelo operador em 2026-12-15 e estão na Decisão; o D05-32 diz "Ainda não implementado (D06)". O aceite deste ADR é do operador.
