# Lê um arquivo de shell (ou um workflow, com -v yaml=1) para o
# scripts/adversarial-review.sh (ADR 0013). Sem parser de verdade: junta o
# comando quebrado com `\` ou por aspa aberta, tira as aspas e o comentário, e
# lembra em que linha cada caractere estava. Escreve um candidato por linha,
# `primeira<TAB>última<TAB>regra<TAB>texto`:
#   AR-1  --no-verify, também partido por aspas, `\` ou quebra de linha;
#   AR-6  source ou . em posição de comando, com catalog/, packs/, steps/ ou
#         hooks/ no caminho (só em shell, também dentro de "bash -c '...'"); a
#         redireção antes dele, com ou sem espaço, também com {fd}> e com texto
#         colado depois de $(...) no alvo, não o tira da posição.
# $"..." é lido como "...".
# Com -v names=<regex>, escreve só `linha<TAB>nome<TAB>valor` das atribuições
# às variáveis cujo nome casa (AR-4). Em ((...)) e em argumento de let, o
# valor vai até o fim da expressão, o ((...)) quebrado em linhas é um só, e ++
# e -- também contam. Fora deles, o valor leva inteiro o $(...), o trecho
# entre aspas e o entre crases, também quando continuam na linha seguinte.
#
# O workflow e o corpo de heredoc são lidos linha a linha (só o `\` no fim
# junta), porque lá um apóstrofo solto é texto. O shell com aspa que não fecha
# também: melhor reler tudo assim do que perder o resto do arquivo.
# Fica de fora o que só existe em execução: caminho ou opção em variável,
# escape como \x2d, e o cd para a pasta antes do source.
BEGIN {
  gap = "([\"\047\\\\]|\\\\\n|[$]\")*"
  flag = "--no-verify"
  # Começo de uma redireção: >, 2>, {fd}> e as parecidas.
  redirection = "^([{][A-Za-z_][A-Za-z0-9_]*[}]|[0-9]*)[<>]"
  for (i = 1; i <= length(flag); i++) no_verify = no_verify (i > 1 ? gap : "") substr(flag, i, 1)
  no_verify = no_verify "([^A-Za-z0-9_-]|$)"
}
{ sub(/\r$/, ""); lines[NR] = $0 }
END {
  if (yaml || !strict()) {
    nout = 0
    for (n = 1; n <= NR; n++) loose(lines[n], yaml)
    finish()
  }
  for (n = 1; n <= nout; n++) print out[n]
}

# Lê o arquivo como shell; 0 se no fim sobra aspa aberta.
function strict(   d, text) {
  depth = 0
  stack[0] = "C"
  for (n = 1; n <= NR; n++) {
    if (body) {
      text = lines[n]
      if (dash[body]) sub(/^\t+/, "", text)
      if (text != doc[body]) { loose(lines[n], 0); continue }
      finish()
      if (++body > ndoc) body = ndoc = 0
      continue
    }
    scan(lines[n])
    if (joined) join_line()
    else if (stack[depth] ~ /[SADB]/) { put("\n", 1); join_line() }
    else if (names != "" && value_open()) { put("\n", 0); join_line() }
    else {
      finish()
      if (ndoc) body = 1
    }
  }
  finish()
  for (d = depth; d > 0; d--) if (stack[d] ~ /[SADB]/) return 0
  return 1
}

# Para o AR-4: o fim da linha está dentro de ((...)), de crase ou de um $(...)
# entre aspas. Com heredoc à espera, o corpo vem antes.
function value_open(   d) {
  if (stack[depth] == "P" && arith[depth]) return 1
  if (ndoc) return 0
  for (d = depth; d > 0; d--) if (stack[d] ~ /[SADB]/) return 1
  return tick
}

# Uma linha com estado próprio, sem heredoc.
function loose(text, trim,   d) {
  if (trim && joined) sub(/^[ \t]+/, "", text)
  d = depth
  stack[++depth] = "C"
  reading_loose = 1
  scan(text)
  reading_loose = 0
  depth = d
  if (joined) join_line()
  else finish()
}

# T é o texto sem aspas; V, do mesmo tamanho, traz \001 no lugar do
# caractere especial que estava entre aspas ou escapado, e Q traz 1 em todo
# caractere que estava. t, v e q são a linha.
function put(c, quoted) {
  t = t c
  q = q (quoted ? "1" : substr("000", 1, length(c)))
  v = v (quoted && c !~ /[A-Za-z0-9_.\/=:~+,@%-]/ ? "\001" : c)
}
function join_line() {
  if (first == 0) first = n
  T = T t; V = V v; Q = Q q; t = v = q = ""
  brk[++nbrk] = length(T)
}
function line_of(p,   k, l) {
  l = first
  for (k = 1; k <= nbrk && p > brk[k]; k++) l++
  return l
}
function finish() {
  if (first == 0) first = n
  T = T t; V = V v; Q = Q q
  if (names != "") { values(); steps() }
  else {
    find_flag()
    if (!yaml) find_source(T, V, 0, 0)
  }
  T = V = Q = t = v = q = ""
  nbrk = first = joined = tick = 0
}
function push(kind, arithmetic) {
  stack[++depth] = kind
  arith[depth] = arithmetic
}

function word_start(line, i,   last) {
  if (i > 1 && substr(line, i - 1, 1) !~ /[ \t;|&()`]/) return 0
  last = v != "" ? substr(v, length(v)) : substr(V, length(V))
  return last == "" || last ~ /[ \t;|&()`]/
}

# Tipos da pilha: C código, P parêntese, B ${...}, S aspa simples, A $'...' e
# D aspa dupla.
function scan(line,   i, len, c, nx, k) {
  len = length(line)
  joined = 0
  for (i = 1; i <= len; i++) {
    c = substr(line, i, 1); nx = substr(line, i + 1, 1); k = stack[depth]
    if (k == "S") { if (c == "\047") depth--; else put(c, 1); continue }
    if (c == "\\") {
      # No fim da linha não há caractere escapado: put("") deixaria V maior que
      # T, e o find_source não andaria. Em $'...' a \ fica no texto.
      if (i == len) { if (k != "A") { joined = 1; return } put(c, 1); continue }
      if (k == "D" && nx !~ /["\\$`]/) put(c, 1)
      else { put(nx, 1); i++ }
      continue
    }
    if (k == "A") { if (c == "\047") depth--; else put(c, 1); continue }
    if (c == "$" && nx == "(") { put(c, 0); put(nx, 0); i++; push("P", substr(line, i + 1, 1) == "("); continue }
    if (c == "$" && nx == "{") { put(c, 1); put(nx, 1); i++; push("B", k == "D"); continue }
    if (k == "D") { if (c == "\"") depth--; else put(c, 1); continue }
    if (c == "$" && nx == "\"") continue
    if (c == "\"") { push("D", 0); continue }
    if (k == "B") {
      if (c == "\047" && !arith[depth]) { push("S", 0); continue }
      if (c == "}") depth--
      put(c, 1)
      continue
    }
    if (c == "\047") { push("S", 0); continue }
    if (c == "$" && nx == "\047") { push("A", 0); i++; continue }
    if (c == "#" && word_start(line, i)) return
    if (c == "(") push("P", arith[depth] || nx == "(")
    else if (c == ")" && k == "P") depth--
    else if (c == "<" && nx == "<") {
      if (substr(line, i + 2, 1) == "<") { put("<<<", 0); i += 2; continue }
      put("<<", 0); i++
      if (arith[depth]) continue
      # Para o AR-4, \002 em V marca o heredoc: o valor que o tem não é lido.
      if (names != "") v = substr(v, 1, length(v) - 2) "\002\002"
      if (!reading_loose) heredoc(substr(line, i + 1))
      continue
    }
    if (c == "`") tick = !tick
    put(c, 0)
  }
}

function heredoc(rest,   strip, q, d) {
  strip = sub(/^-/, "", rest)
  sub(/^[ \t]*/, "", rest)
  sub(/^[$]"/, "\"", rest)
  q = substr(rest, 1, 1)
  if (q == "\"" || q == "\047") {
    rest = substr(rest, 2)
    d = substr(rest, 1, index(rest, q) - 1)
  } else if (match(rest, /^[^ \t;|&()<>]+/)) {
    d = substr(rest, 1, RLENGTH)
    gsub(/["\047\\]/, "", d)
  }
  if (d == "") return
  doc[++ndoc] = d
  dash[ndoc] = strip
}

function hit(from, to, id, text) {
  out[++nout] = line_of(from) "\t" line_of(to) "\t" id "\t" text
}

function find_flag(   s, off, last) {
  s = T
  while (match(s, no_verify)) {
    last = RSTART + RLENGTH - 1
    if (substr(s, last, 1) != "y") last--
    hit(off + RSTART, off + last, "AR-1", flag " pula o gate; corrija a causa (AP-9)")
    off += last
    s = substr(s, last + 1)
  }
}

# Fim do argumento que começa em i: até o branco ou separador fora de
# parêntese e de crase.
function arg_end(vw, i,   c, d, tick) {
  for (; i <= length(vw); i++) {
    c = substr(vw, i, 1)
    if (c == "`") tick = !tick
    else if (c == "(") d++
    else if (c == ")" && d-- <= 0) break
    else if (!d && !tick && c ~ /[ \t\n;|&]/) break
  }
  return i - 1
}

# O argumento do source que começa em i (pulando -- e redirecionamento) passa
# por uma das pastas de hook? Devolve onde ele termina, ou 0.
function hook_path(tx, vw, i,   e, a, op) {
  for (; i <= length(vw); i = e + 1) {
    while (substr(vw, i, 1) ~ /[ \t]/) i++
    if (substr(vw, i, 2) == "&>") i++
    e = arg_end(vw, i)
    if (e < i) return 0
    a = substr(tx, i, e - i + 1)
    if (a == "--") continue
    # Em {fd}>caminho, o caminho ainda conta.
    if (a ~ /^[{].*(catalog|packs|steps|hooks)\//) return e
    if (a ~ redirection && a !~ /^<\(/) {
      # O alvo pode acabar noutro operador (1>, f>), com o alvo dele. Sem alvo
      # (fim do texto, ; ou )) o fim não avança, e o laço sai.
      for (op = 0; e > op && substr(vw, e, 1) ~ /[<>]/; ) {
        op = e
        if (substr(vw, e + 1, 1) ~ /[&|]/) e++
        while (substr(vw, ++e, 1) ~ /[ \t]/);
        e = arg_end(vw, e)
      }
      continue
    }
    return a ~ /(catalog|packs|steps|hooks)\// ? e : 0
  }
  return 0
}

# Anda pelas palavras; cmd diz se a próxima está em posição de comando. O
# texto entre aspas com branco é lido de novo, como comando próprio (nested).
function find_source(tx, vw, off, nested,   i, c, w, e, cmd, tick, np, saved, at, redir, till, keep) {
  cmd = 1
  for (i = 1; i <= length(vw); ) {
    c = substr(vw, i, 1)
    if (c ~ /[ \t]/) { i++; continue }
    # Passado o alvo de uma redireção, inteiro, quem estava em posição de
    # comando antes dele continua. Aqui ela só liga, nunca desliga: com crase
    # aberta em outra linha o fim do alvo sai errado, e o erro que se aceita é
    # o achado falso.
    if (till && i > till) { cmd = cmd || keep; till = 0 }
    if (redir && !till) { till = arg_end(vw, i); keep = cmd }
    if (c ~ /[\n;|&()`]/) {
      redir = 0
      if (c == "(") {
        saved[++np] = substr(vw, i - 1, 1) ~ /[$<>=]/ && i > 1 ? cmd : 1
        cmd = !(i > 1 && substr(vw, i - 1, 1) == "=")
      } else if (c == ")") cmd = np > 0 ? saved[np--] : 1
      else if (c == "`" && (tick = !tick)) { at = cmd; cmd = 1 }
      else cmd = c == "`" ? at : 1
      i++
      continue
    }
    match(substr(vw, i), /^[^ \t\n;|&()`]+/)
    w = substr(tx, i, RLENGTH)
    c = substr(vw, i, RLENGTH)
    if (!nested && c ~ /\001/) find_source(w, w, off + i - 1, 1)
    e = i + length(w)
    # O alvo de redireção separado por espaço não muda a posição de comando.
    if (redir) { redir = 0; if (w == "{") cmd = 1 }
    else if (w ~ (redirection "[<>]*-?$")) {
      # O operador sozinho não muda cmd.
    } else if (cmd && (w == "source" || w == ".")) {
      c = hook_path(tx, vw, e)
      if (c) hit(off + i, off + c, "AR-6", "source de hook: rode como processo separado (AP-1)")
      cmd = 0
    } else if (w ~ redirection) {
      if (!till) { till = arg_end(vw, i); keep = cmd }
    } else if (w == "{" || (cmd && w ~ /^(!|then|do|else|elif|if|while|until|time|command|builtin|coproc|eval)$/)) cmd = 1
    else if (w !~ /^([A-Za-z_][A-Za-z0-9_]*(\[[^]]*\])?\+?=|-)/) cmd = 0
    # O operador no fim da palavra, sozinho ou colado (1>, >f>), leva o & ou o
    # | dele e faz da próxima o alvo. Em {fd}>, só o & que duplica um descritor.
    if (substr(vw, i, e - i) ~ /[<>]-?$/) {
      if (substr(vw, e, 1) ~ /[&|]/ && (w !~ /^[{]/ || substr(vw, e, 2) ~ /&[0-9]/)) { e++; redir = 1 }
      else redir = substr(vw, e, 1) ~ /[ \t]/
    }
    i = e
  }
}

# Onde está a atribuição que começa em p: "((" dentro de ((...)), "let" em
# argumento de let e "" fora de expressão aritmética.
# escolha do executor: o $[...], forma antiga, fica de fora.
function context(p,   i, c, d, arithmetic) {
  for (i = 1; i < p; i++) {
    c = substr(V, i, 1)
    if (c == "(") { d++; arithmetic[d] = arithmetic[d - 1] || substr(V, i + 1, 1) == "(" }
    else if (c == ")" && d > 0) d--
  }
  if (d > 0 && arithmetic[d]) return "(("
  return substr(V, 1, p) ~ /(^|[ \t\n;&|({])let[ \t]+[^;&|\n]*$/ ? "let" : ""
}

# O valor em T a partir de i: a expressão inteira. Os separadores vêm de V,
# então os que estão entre aspas (o argumento do let) são parte dela; a
# vírgula fora de parênteses, que separa expressões, a encerra.
function expression(i, kind,   from, c, p, d, val) {
  for (from = i; i <= length(V); i++) {
    c = substr(V, i, 1)
    if (kind == "let") {
      p = substr(T, i, 1)
      if (c ~ /[ \t\n;&|]/ || (!d && (p == "," || p == ")"))) break
      d += (p == "(") - (p == ")")
    } else if (c == "(") d++
    else if (c == ")") { if (d-- <= 0) break }
    else if (c == ";" || (c == "," && !d)) break
  }
  fim = i
  val = substr(T, from, i - from)
  gsub(/[ \t\n]+/, " ", val)
  sub(/^ /, "", val)
  sub(/ $/, "", val)
  return val
}

# O valor de atribuição fora de expressão: a palavra em i, até o primeiro
# branco, ;, ) ou }, com o $(...) dela inteiro. Se o = não está entre aspas, o
# que aspas ou crases abertas depois dele guardam é parte do valor.
function word(i, spaced,   from, c, d, val, quoted, outer, open) {
  quoted = substr(Q, i - 1, 1) == "1"
  val = substr(V, 1, i - 1)
  outer = gsub(/`/, "", val) % 2
  if (spaced) while (substr(T, i, 1) ~ /[ \t]/) i++
  for (from = i; i <= length(T); i++) {
    c = substr(V, i, 1)
    if (c == "`" && !outer) open = !open
    else if (c == "(" && (d || substr(V, i - 1, 2) == "$(")) d++
    else if (c == ")" && d) d--
    else if (!d && !open && (quoted || substr(Q, i, 1) != "1") && substr(T, i, 1) ~ /[ \t\n;)}]/) break
  }
  fim = i
  val = substr(T, from, i - from)
  gsub(/[ \t\n]+/, " ", val)
  return val
}

function values(   s, off, w, val, kind) {
  s = T
  while (match(s, "(^|[^A-Za-z0-9_$])(" names ")(\\[[^]]*\\])?[ \t]*(<<|>>|[-+*/%:&^|])?=")) {
    w = substr(s, RSTART, RLENGTH)
    kind = context(off + RSTART)
    off += RSTART + RLENGTH - 1
    s = substr(s, RSTART + RLENGTH)
    if (substr(s, 1, 1) == "=") { sub(/^=+/, "", s); off = length(T) - length(s); continue }
    sub(/^[^A-Za-z0-9_]/, "", w)
    val = kind != "" ? expression(off + 1, kind) : word(off + 1, w ~ /[ \t]/)
    if (index(substr(V, off + 1, fim - off - 1), "\002")) val = "ilegível (heredoc), arquivo " digest()
    c = w
    sub(/[^A-Za-z0-9_].*/, "", c)
    sub(/^[A-Za-z0-9_]+[ \t]*/, "", w)
    out[++nout] = line_of(off) "\t" c "\t" (w == "=" ? "" : w) val
  }
}

# Resumo do arquivo inteiro: o valor ilegível muda quando o arquivo muda, e o
# AR-4 falha fechado sem ler o corpo do heredoc.
function digest(   l, i, h, ord) {
  for (i = 1; i < 256; i++) ord[sprintf("%c", i)] = i
  for (l = 1; l <= NR; l++)
    for (i = 1; i <= length(lines[l]) + 1; i++) h = (h * 131 + ord[substr(lines[l], i, 1)]) % 1000000007
  return h + 0
}

# ++ e -- mudam o valor sem =: só em ((...)) e em argumento de let.
function steps(   s, off, w, at, name) {
  s = T
  while (match(s, "(^|[^A-Za-z0-9_$])((" names ")(\\[[^]]*\\])?[ \t]*([+][+]|--)|([+][+]|--)[ \t]*(" names "))")) {
    w = substr(s, RSTART, RLENGTH)
    at = off + RSTART
    off += RSTART + RLENGTH - 1
    s = substr(s, RSTART + RLENGTH)
    if (context(at) == "" || (w !~ /([+][+]|--)$/ && s ~ /^[A-Za-z0-9_]/)) continue
    match(w, "(" names ")")
    name = substr(w, RSTART, RLENGTH)
    out[++nout] = line_of(off) "\t" name "\t" (index(w, "++") ? "++" : "--")
  }
}
