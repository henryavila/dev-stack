# Programa awk do scripts/check-shell-lints.sh (ADR 0024, "Fora do
# analisador"; auxiliar na subpasta do verificador, ADR 0021). Lê os
# arquivos de shell dados e escreve um achado por linha,
# `arquivo:linha: [L-X] mensagem`, e no fim `total: N achado(s)`. As regras
# e o que fica de fora estão no cabeçalho do verificador.
function reset_file() { depth = 0; stack[0] = "C"; ndoc = 0; indoc = 0 }

# Lê a linha com o estado das aspas que vem da linha anterior. Devolve em
# CODE a linha sem comentário e com o conteúdo das aspas trocado por "_"
# (mesmo comprimento) e em RAW a linha só sem o comentário.
function scan(line,    i, n, c, nx, top, out) {
  n = length(line); out = ""
  for (i = 1; i <= n; i++) {
    c = substr(line, i, 1); nx = substr(line, i + 1, 1); top = stack[depth]
    if (top == "S") { if (c == "\047") { depth--; out = out c } else out = out "_"; continue }
    if (top == "A" || top == "D") {
      if (c == "\\") { out = out "__"; i++; continue }
      if ((top == "A" && c == "\047") || (top == "D" && c == "\"")) { depth--; out = out c; continue }
      if (top == "D" && c == "$" && nx == "(") { stack[++depth] = "P"; out = out "$("; i++; continue }
      out = out "_"; continue
    }
    if (c == "\\") { out = out c nx; i++; continue }
    if (c == "#" && (i == 1 || substr(line, i - 1, 1) ~ /[ \t;|&()]/)) break
    if (c == "\047") stack[++depth] = "S"
    else if (c == "$" && nx == "\047") { stack[++depth] = "A"; out = out c; c = nx; i++ }
    else if (c == "\"") stack[++depth] = "D"
    else if (c == "(") stack[++depth] = "P"
    else if (c == ")" && top == "P") depth--
    out = out c
  }
  CODE = out; RAW = substr(line, 1, length(out))
}

# Os heredocs abertos na linha: o corpo deles é pulado.
function heredocs(    s, r, i, d, strip) {
  s = CODE; r = RAW
  while ((i = index(s, "<<")) > 0) {
    if (substr(s, i + 2, 1) == "<") { s = substr(s, i + 3); r = substr(r, i + 3); continue }
    s = substr(s, i + 2); r = substr(r, i + 2)
    strip = (substr(r, 1, 1) == "-")
    d = r; sub(/^-?[ \t]*/, "", d); sub(/^[\047"]/, "", d)
    if (!match(d, /^[A-Za-z_][A-Za-z0-9_]*/)) continue
    doc[++ndoc] = substr(d, 1, RLENGTH); dstrip[ndoc] = strip
  }
}

function hit(id, msg) {
  printf "%s:%d: [%s] %s\n", FILENAME, FNR, id, msg
  found++
}

# Opções de um grep: as palavras até o fim do comando (| ; & ou )).
function grep_quiet(rest,    seg, w, n, k) {
  seg = rest; sub(/[|;&)].*/, "", seg)
  n = split(seg, w, /[ \t]+/)
  for (k = 1; k <= n; k++) {
    if (w[k] == "--") return 0
    if (w[k] ~ /^--(quiet|silent)$/ || w[k] ~ /^-[A-Za-z]*q[A-Za-z]*$/) return 1
  }
  return 0
}

# Os arquivos de um grep: as palavras do comando (separadas onde o CODE tem
# branco, para a aspa com espaço ficar numa palavra só, e lidas no RAW) até
# o fim do comando ou um redirecionamento, sem as opções e sem o padrão (a
# primeira palavra que não é opção, se não veio -e nem -f).
function grep_script(code, rest,    end, w, k, opts, pat) {
  if ((end = match(code, /[|;&)<>]/)) > 0) { code = substr(code, 1, end - 1); rest = substr(rest, 1, end - 1) }
  opts = 1; pat = 0
  while (match(code, /[^ \t]+/)) {
    w = substr(rest, RSTART, RLENGTH)
    code = substr(code, RSTART + RLENGTH); rest = substr(rest, RSTART + RLENGTH)
    gsub(/[\047"]/, "", w)
    if (opts && w == "--") { opts = 0; continue }
    if (opts && w ~ /^-/) { if (w ~ /^(-[A-Za-z]*[ef]|--regexp|--file)$/) k = 1; if (w ~ /^-[A-Za-z]*[ef].|^--(regexp|file)=/) pat = 1; continue }
    if (k) { k = 0; pat = 1; continue }
    if (!pat) { pat = 1; continue }
    if (w ~ /\.sh$/ || w ~ /(^|\/)scripts\/hooks\//) return 1
  }
  return 0
}

function lints(    s, r, at) {
  if (CODE ~ /(^|[^A-Za-z0-9_$.{=\/-])eval([^A-Za-z0-9_=.\/-]|$)/)
    hit("L-EVAL", "eval proibido (D05-101)")
  s = CODE
  while (match(s, /\|&?[ \t]*(command[ \t]+)?[ef]?grep([ \t]|$)/)) {
    s = substr(s, RSTART + RLENGTH)
    if (grep_quiet(s)) { hit("L-GREPQ", "grep -q em pipe: com pipefail, o SIGPIPE de quem escreve derruba o pipe"); break }
  }
  if (CODE ~ /\|&?[ \t]*(command[ \t]+)?tee([ \t]|$)/)
    hit("L-AP13", "| tee no caminho do executor (AP-13)")
  if (!is_test) return
  s = CODE; r = RAW
  while (match(s, /(^|[^A-Za-z0-9_.\/-])[ef]?grep([ \t]|$)/)) {
    at = RSTART + RLENGTH; s = substr(s, at); r = substr(r, at)
    if (grep_script(s, r)) { hit("L-TXT", "teste que faz grep em script; teste o comportamento (AP-11)"); break }
  }
}

FNR == 1 { reset_file(); is_test = (FILENAME ~ /_test\.sh$/); pend = ""; pendraw = ""; pending = 0 }
{
  sub(/\r$/, "")
  if (indoc) {
    line = $0; if (dstrip[indoc]) sub(/^\t+/, "", line)
    if (line == doc[indoc]) indoc = (indoc < ndoc) ? indoc + 1 : 0
    if (!indoc) ndoc = 0
    next
  }
  scan($0)
  if (pending) { CODE = pend CODE; RAW = pendraw RAW }
  if (continues()) {
    if (CODE ~ /\\$/) { CODE = substr(CODE, 1, length(CODE) - 1); RAW = substr(RAW, 1, length(RAW) - 1) }
    pend = CODE; pendraw = RAW; pending = 1
    next
  }
  pending = 0
  if (depth == 0 || stack[depth] == "P") heredocs()
  lints()
  if (ndoc > 0) indoc = 1
}

# A linha lógica continua na seguinte: `\` no fim (fora de aspa simples) ou
# `|`/`|&` no fim, fora de aspa e de comentário.
function continues() {
  if (CODE ~ /\\$/) return 1
  return CODE ~ /\|&?[ \t]*$/
}
END { printf "total: %d achado(s)\n", found + 0 }
