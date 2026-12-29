# Lê um .go para o scripts/adversarial-review.sh (ADR 0013) e escreve um
# candidato por linha, `primeira<TAB>última<TAB>regra<TAB>texto`:
#   AR-2  //nolint em qualquer ponto da linha;
#   AR-3  .Skip(, .Skipf( ou .SkipNow( sem #<n> nem URL de issue na linha,
#         também com o ponto ou o parêntese noutra linha;
#   AR-8  (só com -v test=1) ReadFile, Open ou OpenFile com um literal que
#         termina em .go ou .sh entre os argumentos, em uma ou mais linhas.
# Com -v testdata=1, só o AR-8 vale. AR-2 e AR-3 contam também em comentário
# e em string, como no R3 do check-governance; o AR-8, não. Fica de fora o
# método guardado em variável (f := t.Skip) e o caminho em variável.
{
  sub(/\r$/, "")
  line[NR] = $0
  if (!testdata && tolower($0) ~ /\/\/[ \t]*nolint/) hit(NR, NR, "AR-2", "nolint novo sem ADR novo no diff (AP-9)")
  if ($0 ~ /\.[ \t]*Skip(f|Now)?[ \t]*\(/) skip(NR, NR)
  scan($0)
}
function hit(from, to, id, text) { print from "\t" to "\t" id "\t" text }
function skip(from, to) {
  if (testdata || line[from] ~ /#[0-9]+|https?:\/\/[^ \t]*\/issues\/[0-9]+/) return
  hit(from, to, "AR-3", "teste pulado sem issue na linha (AP-9)")
}
# mode: "" código, * comentário de bloco, e a própria aspa num literal. name é
# o último identificador; frame[] guarda quem abriu cada parêntese.
function scan(s,   i, c, k) {
  for (i = 1; i <= length(s); i++) {
    c = substr(s, i, 1)
    if (mode == "*") { if (substr(s, i, 2) == "*/") { mode = ""; i++ }; continue }
    if (mode != "") {
      if (c == "\\" && mode != "`") { literal = literal substr(s, i, 2); i++ }
      else if (c != mode) literal = literal c
      else end_literal()
      continue
    }
    if (c ~ /[ \t]/) continue
    if (substr(s, i, 2) == "//") return
    if (substr(s, i, 2) == "/*") { mode = "*"; i++; continue }
    if (match(substr(s, i), /^[A-Za-z_][A-Za-z0-9_]*/)) {
      name = substr(s, i, RLENGTH); named = NR; dotted = before == "."
      i += RLENGTH - 1; before = "a"
      continue
    }
    before = c
    if (c == ")") { if (depth) depth--; continue }
    if (c == "(") {
      if (dotted && name ~ /^Skip(f|Now)?$/) skip(named, NR)
      frame[++depth] = name; opened[depth] = named
    } else if (c ~ /["\047`]/) { mode = c; literal = "" }
    name = ""; dotted = 0
  }
  # Só o literal com crase passa da linha.
  if (mode == "\"" || mode == "\047") mode = ""
}
function end_literal(   k) {
  if (test && literal ~ /\.(go|sh)$/)
    for (k = depth; k > 0; k--)
      if (frame[k] ~ /^(ReadFile|Open|OpenFile)$/) {
        hit(opened[k], NR, "AR-8", "teste que lê o fonte; teste o comportamento (AP-11)")
        break
      }
  mode = ""
}
