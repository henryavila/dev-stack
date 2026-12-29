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
| Linhas por arquivo | ≤ 400 | `.go`, `.sh`, shell sem `.sh` (pelo shebang ou em `scripts/hooks/`), `.ps1`, `.psm1`, `.psd1` e `.awk` rastreados |
| Linhas de corpo por função | ≤ 60 (até 62 linhas físicas) | Go (`funlen`), `.sh` e shell sem `.sh` (shfmt) e PowerShell (`measure.awk`); a função `.awk` não é medida |
| Linhas de hook | ≤ 150 | `.sh` e shell sem `.sh` sob `catalog/` ou `packs/` |
| Núcleo | ≤ 15.000 linhas de Go | `.go` sob `internal/`, sem `_test.go`, sem `internal/testkit/` e sem gerado; o teto por pacote é do ADR 0002 |

**Como conta uma função.** O corpo são as linhas entre a linha da definição e a da `}` final, sem as duas, com comentários e linhas em branco. Corpo ≤ 60, ou seja, até 62 linhas físicas contando a definição e a `}`. A regra é a mesma nas três linguagens:
- **Go:** `funlen` com `lines: 60`, `statements: -1` (sem limite de instruções) e `ignore-comments: false`.
- **`.sh`:** o `.tools/bin/shfmt` lê o arquivo como bash (`-ln bash --to-json`) e cada `FuncDecl` dá a linha de início e de fim. Uma `{` na linha seguinte à definição conta no corpo. Heredoc, string, nome com qualquer caractere e definição no meio da linha ficam com o parser. Um `.sh` que o shfmt não lê é achado "não analisável pelo shfmt" na linha 1.
- **PowerShell:** tokenização simples, sem parser. Strings, here-strings e comentários viram brancos antes de contar chaves. A definição é `function` ou `filter` (sem caixa), seguida de nome, `(...)` opcional na mesma linha e `{`; vale também `$function:Nome = {` e `${function:Nome} = {`. O que a tokenização não sabe medir é achado e nunca passa: chave sem par, `$(` em string de aspas duplas, aspas tipográficas fora de comentário, `#` colado em token, `class`, `workflow` e `configuration` (também depois de atributo), definição com parâmetros em várias linhas e escrita no drive `function:` de outra forma (`Set-Item`, `New-Item`, `si`, `ni`, `+=`).

**Como conta um arquivo.** As linhas do arquivo da árvore de trabalho; a última conta mesmo sem `\n`; BOM UTF-8 e o CR do fim da linha são tirados. CR sem LF é achado "fim de linha CR sem LF". `.go` tem a extensão com caixa (o Go só compila `.go`); `.sh`, PowerShell e `.awk`, em qualquer caixa. Arquivo sem uma dessas extensões é shell, medido como `.sh`, quando está em `scripts/hooks/` (com ou sem shebang, como no shellcheck do gate) ou quando o shebang é de shell. Symlink, submódulo e arquivo rastreado que sumiu da árvore não são medidos; arquivo sem extensão medida que não pode ser lido sai 2, como o `.sh` ilegível.

**Shebang de shell.** O `check-limits.sh`, o shellcheck do `gate.sh` e o R3 do `check-governance.sh` (ADR 0017) usam a mesma função, `shell_shebang`, de `scripts/shell/shebang.sh` (biblioteca do ADR 0021):
- lê a primeira linha até 8.192 bytes, sem o BOM UTF-8 do começo, o CR do fim e os bytes nulos; ela começa com `#!`;
- o comando é a primeira palavra depois do `#!`, com qualquer caminho ou sem caminho. Sendo `env`, pula as opções do `env` do GNU coreutils (`-S bash`, `-Sbash`, `--split-string=bash`, `-i`, `-0`, `-v`, `-u NOME`, `-C pasta`, `--default-signal`, `--ignore-signal`, `--block-signal`, `--list-signal-handling`, `--debug`, `-`, `--` e as formas longas) e as atribuições `VAR=valor` até o comando;
- shell é só a lista fechada `SHELL_SHEBANG_NAMES`, os nomes que o shellcheck 0.12 fixado lê: `sh`, `bash`, `dash` e `ksh` (o `--help` dele), `oksh` e `bats` (aceitos sem aviso) e `ash`, que ele lê como `dash` com o aviso SC2187 (o aviso é achado, e o autor do script põe a diretiva com motivo). O nome pode vir com versão (`-` opcional e `[0-9][0-9.-]*`: `bash5`, `bash-5.2`, `ksh93`, `ksh2020`) e/ou com `.exe` (`sh.exe`, `bash5.exe`), formas que o shellcheck do `.tools` também lê. Mais `busybox sh`. Limite aceito: o shellcheck fixado também lê, sem aviso, nomes com outro sufixo (`bashx`, `bash.`, `sh-`), e a função não os trata como shell; um arquivo assim fica fora do shellcheck e dos tetos, e é raro o bastante para não pedir regra. Outro interpretador não é shell: `pwsh`, `xonsh`, `elvish`, `ssh-agent`, `zsh` (também `zsh5`), `fish`, `csh`, `mksh`, `busybox ash`, `busybox` sem `sh`;
- `env busybox sh` (e `env -S busybox sh`) dá shell, mas o shellcheck fixado não reconhece esse shebang (SC1008): o arquivo vira achado do shellcheck, o que falha fechado;
- `env` com opção que a função não conhece (inclusive opções curtas juntas, como `-iS`) dá 2: quem chama sai 2, incompleto, em vez de adivinhar. Nenhum arquivo rastreado do repositório cai nisso hoje;
- `.ps1`, `.psm1` e `.psd1` são PowerShell pela extensão, antes do shebang, no `check-limits` e no gate.

**O que fica de fora.**
- **Gerado:** há duas regras, e elas não são iguais.
  - O `check-limits` (`measure.awk`) dá como gerado só o `.go` cuja primeira linha que não é vazia nem `//go:build` casa `^// Code generated .* DO NOT EDIT\.$`. Esse arquivo fica fora do limite de linhas e do núcleo.
  - O golangci-lint, com `generated: strict`, segue a convenção do Go (`ast.IsGenerated`): o cabeçalho vale em qualquer comentário antes da linha `package`. O arquivo gerado fica fora de todos os linters, inclusive do `funlen`.
  - Consequência: um `.go` com licença, linha vazia e depois o cabeçalho de gerado é medido pelo `check-limits` (arquivo e núcleo), mas o `funlen` não o vê, e uma função de 61 linhas nele passa.
  - **O `check-limits` acusa o cabeçalho fora da primeira linha útil** (decidido pelo operador em 2026-12-15, D05-32): o `.go` com o cabeçalho de gerado num comentário antes do `package`, mas fora da primeira linha útil, é achado do `check-limits`. A brecha do `funlen` fecha sem mudar o golangci; um gerado legítimo com licença antes do cabeçalho põe o cabeçalho na primeira linha. **Implementado (D06):** o `measure.awk` percorre os comentários e brancos antes do `package` (o `package` dentro de `/* */` não para a busca) e acusa a primeira linha que termina com `// Code generated .* DO NOT EDIT.` e não é a forma exata: fora da primeira linha útil (inclusive dentro de `/* */`), ou nela com recuo. O achado é "cabeçalho de gerado fora da primeira linha útil ou com recuo (ADR 0015)". O arquivo continua medido. O mesmo texto na linha do `package`, depois dela ou dentro de uma função não é gerado nem achado. Verificado em `scripts/check-limits-go_test.sh` e no caso do gerado de `scripts/check-limits_test.sh`.
  - **Cabeçalho forjado** (decidido pelo operador em 2026-12-15, D05-33): limite aceito até existir código gerado. Um `.go` escrito à mão com o cabeçalho na primeira linha útil foge dos limites e do núcleo; a recusa fica com o verificador de governança ([ADR 0017](0017-governanca-protegida.md)). O [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md) segue a mesma posição. Só texto.
  - Nenhuma outra exclusão existe.
- **Função `.awk`:** o `.awk` tem só o teto de arquivo (D05-21, abaixo).
- Arquivo sem uma das extensões acima, fora de `scripts/hooks/` e sem shebang de shell (por exemplo, `#!/usr/bin/env python3` ou `#!/bin/zsh`); o shellcheck do gate também não o lê.

**Fechar as duas brechas:**
- **`.awk` com teto de arquivo** (decidido pelo operador em 2026-12-15, D05-21): o `check-limits.sh` mede o tamanho do `.awk` rastreado (≤ 400 linhas), sem medir função, que pediria um parser de awk. O maior hoje é o `scan.awk`, com 255. **Implementado:** o `.awk` (em qualquer caixa) é o tipo `awk` do `check-limits.sh`, que o `measure.awk` mede só em linhas e CR sem LF. Verificado em `scripts/check-limits_test.sh`: 400 linhas dão 0 e 401 dão 1, em `.awk` e `.AWK`, e uma função awk de 61 linhas não é achado.
- **Shell sem `.sh` medido pelo shebang** (decidido pelo operador em 2026-12-15, D05-22): o `check-limits.sh` mede também o arquivo rastreado com shebang de `sh`, `bash`, `dash` ou `ksh`, o mesmo critério do shellcheck do gate. Em `catalog/` e `packs/`, o hook usa `.sh` minúsculo ([ADR 0005](0005-hooks-como-processo.md)). **Implementado:** o arquivo sem extensão medida que o `shell_shebang` reconhece (acima), e todo arquivo de `scripts/hooks/`, é medido como `.sh`: 400 linhas, função de 60 pelo shfmt e, sob `catalog/` ou `packs/`, hook de 150. O `scripts/hooks/pre-commit` e o `pre-push` passam a ter teto. Verificado:
  - em `scripts/shell-shebang_test.sh`, a função sozinha: as formas diretas, sem caminho e por `env` (`-S bash`, `-Sbash`, que prova o ramo do `-S` colado, `--split-string=`, `VAR=1`, `-i -u -C`, as opções de sinal, `-0 -v --debug -`, formas longas e `--`), BOM, CR, tab, shebang com mais de 64 bytes, `ksh88`, `ksh93`, `oksh`, `bats`, `ash`, `bash5`, `bash-5.2`, `ksh2020`, `sh.exe`, `bash5.exe`, `dash-0.5`, `oksh7` e `busybox sh` (direto, por `env` e por `env -S`) são shell; `pwsh` (direto e por `env`), `xonsh`, `elvish`, `ssh-agent bash`, `env --default-signal python3 -Wshell`, `mksh`, `ash5x`, `zsh5`, `bash.exe5`, `sh-`, `busybox ash`, `busybox` sozinho, `bashful`, `python3`, `perl`, `zsh`, `fish`, `csh`, `env` sem comando, `#!` sozinho, shebang fora da primeira linha, sem shebang, vazio e binário não são; opção longa, curta ou junta desconhecida do `env` dá 2; symlink e arquivo que não existe dão 1 e arquivo ilegível dá 2;
  - em `scripts/check-limits-sh_test.sh`: dez formas de shebang (inclusive `env -Sbash`, `env VAR=1 bash`, BOM, shebang longo e `ksh93`) e um hook de `scripts/hooks/` sem shebang com 400 linhas dão 0 e com 401 dão 1; `python3`, `zsh`, `pwsh`, `xonsh`, `ssh-agent`, sem shebang e shebang fora da primeira linha não são medidos; função de 61 e hook de 151 sem extensão são achados; shell sem `.sh` ou `.sh` ilegível, e `env` com opção desconhecida, saem 2; nenhum dos dois scripts tem cópia própria da função, e sem a biblioteca o `check-limits` sai 2;
  - em `scripts/gate_test.sh`, as mesmas formas no shellcheck; `pwsh`, `xonsh`, `ssh-agent`, um `.ps1` com `#!/usr/bin/env pwsh` e um `.PSM1` com `#!/bin/bash` fora do shellcheck; arquivo ilegível, `env` com opção desconhecida e biblioteca ausente dão 2. A exigência do `.sh` minúsculo no catálogo fica para o primeiro hook (ADR 0005).

**Cobertura** (`check-coverage.sh`):
- Lista fixa: `internal/config`, `internal/resolve` e `internal/plan`. Mudar a lista exige ADR.
- Cada pacote dessas pastas e dos subpacotes, com `.go` que não é teste, precisa de cobertura de instruções ≥ 90,0%, medida por `go test -coverprofile` do próprio pacote. A comparação é em inteiros, sem arredondar: 89,95% falha.
- Pacote sem teste conta 0,0%. `go test` que falha é achado. Perfil sem bloco, com instruções no pacote (`TestMain` que não chama `m.Run`), conta 0,0%. Pasta com `.go` de produção que o build exclui no linux é achado.
- Pasta que não existe sai como linha informativa, sem achado. Hoje nenhuma das três existe.
- Alvo fixo: `GOOS=linux`, `CGO_ENABLED=1`, `GOARCH` do host, com o Go de `.tools/bin` e `GOTOOLCHAIN=local`, `GOFLAGS=''`, `GOENV=off`, `GOWORK=off`. Num host que não é linux, sai 2 sem medir. Sem compilador C no `PATH`, o `go test` de um pacote com cgo, ou que importa `net`, falha com "C compiler ... not found"; o verificador reconhece essa mensagem e sai 2, porque é o ambiente. Pacote sem cgo e sem `net` é medido normalmente sem compilador C.

**Códigos.** Os dois verificadores saem 0 sem achado, 1 com achado e 2 quando não conseguem medir (fora de repositório, argumento, ferramenta ausente, `git ls-files` ou `go list` que falha, saída inesperada do shfmt ou do awk).

**Mudança posterior:** o [ADR 0043](0043-total-do-nucleo-e-tetos-ate-o-m5.md) sobe o teto do núcleo de 15.000 para 21.000 linhas. Os outros limites deste ADR não mudam, e os testes passam a conferir 21.000 e 21.001. O [ADR 0048](0048-total-do-nucleo-em-26000-e-tetos-ate-o-m5.md) sobe para 26.000, e os testes passam a conferir 26.000 e 26.001.

## Como é verificado

- `scripts/check-limits_test.sh`, `scripts/check-limits-sh_test.sh` e `scripts/check-limits-ps1_test.sh`: 400 passa e 401 falha em cada linguagem (inclusive `.awk` e shell sem `.sh`, pelo shebang ou em `scripts/hooks/`), 150 e 151 no hook, 15.000 e 15.001 no núcleo, gerado só no cabeçalho exato e só em `.go`, as formas de PowerShell que viram achado, shfmt ausente sai 2.
- `scripts/check-limits-go_test.sh`: o cabeçalho de gerado depois de licença e linha vazia, dentro de `/* */` ou depois de um `package` em comentário é achado; na primeira linha útil é gerado; depois do `package` não é nada (D05-32). Os casos do teto por pacote estão no [ADR 0002](0002-dependencias-nucleo-e-teto-por-pacote.md).
- `scripts/shell-shebang_test.sh`: o reconhecimento do shebang de shell, comum ao `check-limits` e ao shellcheck do gate.
- `scripts/gate-go_test.sh`: `funlen` com 60 passa e 61 falha, comentários contam.
- `scripts/check-coverage_test.sh` e `scripts/check-coverage-pacote_test.sh`: abaixo e acima de 90%, 90,0% exato, 89,95%, sem teste, teste quebrado, cgo, alvo fixo, host não linux e sem compilador C saem 2.
- Os números vivem em `check-limits.sh` (`MAX_FILE`, `MAX_FUNC`, `MAX_HOOK`, `MAX_CORE`), em `scripts/limits/ceilings.tsv` (o teto por pacote do ADR 0002), em `check-coverage.sh` (`MIN_TENTHS`, `PACKAGES`) e no `.golangci.yml`. Os quatro são caminhos de governança: mudar exige a aprovação assinada do ADR 0017. O verificador de governança não reconhece um número afrouxado; quem confere é a revisão, contra este ADR.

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

Nenhum item. Os dois que havia (D05-32, as duas regras de gerado, e D05-33, cabeçalho forjado) foram decididos pelo operador em 2026-12-15 e estão na Decisão; o D05-32 foi implementado no D06. O aceite deste ADR é do operador.
