# Nomes dos passos do scripts/gate.sh (R3 do check-governance.sh, ADR 0017,
# D05-94): o primeiro argumento de cada "run_step <nome> ..." no começo de
# uma linha, um por linha como "n <nome>", sem as aspas de fora. Um $v ou
# ${v} do nome, dentro de "for v in <lista>; do", sai uma vez por item da
# lista quando ela é de palavras literais ou "${A[@]}" de um array literal
# A=(...) no começo de uma linha, que o arquivo só lê como ${A[@]} ou
# ${#A[@]} (qualquer outra menção a A, inclusive outra atribuição, o deixa
# desconhecido); senão o nome sai como está escrito.
# Lê o shell por linha, sem interpretá-lo; comentário (# no começo de uma
# palavra) não conta. Forma que esta leitura não acompanha sai como
# "u <o quê> (linha N)", para o R3 recusar em vez de aceitar sem ler:
# run_step fora do começo da linha (e que não seja a definição run_step()),
# sem nome na linha, com nome de aspas que não fecham, com \, ` ou $(, ou
# colado a outra palavra; linha que continua a anterior (\ no fim, fora de
# comentário) e cita run_step; texto de várias linhas (aspas abertas no fim
# da linha); here-document (<<); laço numa linha só (do ou done no meio da
# linha); done sem laço aberto e laço sem done.
# Uso: LC_ALL=C awk -f gate-steps.awk < gate.sh
function bad(what, n) { print "u " what " (linha " n ")" }
# Código da linha, sem o comentário (# no começo de uma palavra, fora de
# aspas) e sem os espaços do fim. oq: a linha acaba com aspas abertas; bs: a
# linha acaba com \ fora de aspas e de comentário (continua na seguinte).
function code(s,   i, n, ch, q, o, prev) {
  q = ""; o = ""; prev = " "; bs = 0
  n = length(s)
  for (i = 1; i <= n; i++) {
    ch = substr(s, i, 1)
    if (q == "'") { o = o ch; if (ch == "'") q = ""; continue }
    if (ch == "\\") { o = o substr(s, i, 2); bs = i == n; i++; prev = "x"; continue }
    if (q == "\"") { o = o ch; if (ch == "\"") q = ""; continue }
    if (ch == "#" && prev ~ /[ \t;&|()]/) break
    if (ch == "'" || ch == "\"") q = ch
    o = o ch
    prev = ch
  }
  oq = q != ""
  if (oq) bs = 0
  sub(/[ \t]+$/, "", o)
  return o
}
function count(s, re,   n) {
  n = 0
  while (match(s, re)) { n++; s = substr(s, RSTART + RLENGTH) }
  return n
}
# Palavra literal (com ou sem aspas, sem expansão) ou "" se não for.
function literal(w) {
  if (w ~ /^"[^"$`\\ \t]*"$/ || w ~ /^'[^' \t]*'$/) w = substr(w, 2, length(w) - 2)
  return w ~ /^[A-Za-z0-9_.,:\/+@%=-]+$/ ? w : ""
}
# Arrays A=(...) literais: an[A] itens (-1 desconhecido), ai[A, k].
function arrays(   i, c, a, body, n, w, k, v) {
  for (i = 1; i <= NR; i++) {
    c = cl[i]
    if (!match(c, /^[ \t]*[A-Za-z_][A-Za-z0-9_]*=\(/)) continue
    a = substr(c, 1, RLENGTH - 2)
    sub(/^[ \t]*/, "", a)
    body = substr(c, RLENGTH + 1)
    if (a in an || body !~ /^[^()]*\)$/) { an[a] = -1; continue }
    sub(/\)$/, "", body)
    n = split(body, w, /[ \t]+/)
    an[a] = 0
    for (k = 1; k <= n; k++) {
      if (w[k] == "") continue
      v = literal(w[k])
      if (v == "") { an[a] = -1; break }
      ai[a, ++an[a]] = v
    }
  }
  for (a in an) {
    n = 0
    for (i = 1; i <= NR; i++) {
      c = cl[i]
      n += count(c, "(^|[^A-Za-z0-9_])" a "([^A-Za-z0-9_]|$)")
      n -= count(c, "\\$\\{#?" a "\\[@\\]\\}")
    }
    if (n != 1) an[a] = -1
  }
}
# Cabeçalho "for v in <lista>": hv e hn itens em hi[k] (hn -1: desconhecido).
function header(h,   n, w, k, a, v) {
  hv = ""; hn = -1
  if (h !~ /^[ \t]*for[ \t]+[A-Za-z_][A-Za-z0-9_]*[ \t]+in([ \t;]|$)/) return
  sub(/^[ \t]*for[ \t]+/, "", h)
  hv = h
  sub(/[ \t].*$/, "", hv)
  sub(/^[A-Za-z_][A-Za-z0-9_]*[ \t]+in[ \t]*/, "", h)
  sub(/[ \t]*;?[ \t]*do$/, "", h)
  n = split(h, w, /[ \t]+/)
  hn = 0
  for (k = 1; k <= n; k++) {
    if (w[k] == "") continue
    if (w[k] ~ /^"?\$\{[A-Za-z_][A-Za-z0-9_]*\[@\]\}"?$/) {
      a = w[k]
      gsub(/^"?\$\{|\[@\]\}"?$/, "", a)
      if (!(a in an) || an[a] < 0) { hn = -1; return }
      for (v = 1; v <= an[a]; v++) hi[++hn] = ai[a, v]
      continue
    }
    v = literal(w[k])
    if (v == "") { hn = -1; return }
    hi[++hn] = v
  }
}
function push(   k) {
  sv[++depth] = hv; sn[depth] = hn
  for (k = 1; k <= hn; k++) si[depth, k] = hi[k]
  hv = ""; hn = -1
}
# Laço mais interno que liga v, com lista conhecida; 0 se nenhum.
function bound(v,   d) {
  for (d = depth; d > 0; d--) if (sv[d] == v) return sn[d] >= 0 ? d : 0
  return 0
}
# Troca cada $v e ${v} de s por x.
function subst(s, v, x,   o, tok, w) {
  o = ""
  while (match(s, VAR)) {
    tok = substr(s, RSTART, RLENGTH)
    w = tok
    gsub(/[${}]/, "", w)
    o = o substr(s, 1, RSTART - 1) (w == v ? x : tok)
    s = substr(s, RSTART + RLENGTH)
  }
  return o s
}
# Um nome por combinação dos itens dos laços que ligam as variáveis do nome.
function expand(s,   r, nr, t, nt, i, k, b, v, rest, seen) {
  nr = 1; r[1] = s; rest = s
  while (match(rest, VAR)) {
    v = substr(rest, RSTART, RLENGTH)
    rest = substr(rest, RSTART + RLENGTH)
    gsub(/[${}]/, "", v)
    if (v in seen) continue
    seen[v] = 1
    if (!(b = bound(v))) continue
    nt = 0
    for (i = 1; i <= nr; i++)
      for (k = 1; k <= sn[b]; k++) t[++nt] = subst(r[i], v, si[b, k])
    nr = nt
    for (i = 1; i <= nr; i++) r[i] = t[i]
  }
  for (i = 1; i <= nr; i++) print "n " r[i]
}
function step(raw, n,   s, q, e, name, after) {
  s = raw
  sub(/^[ \t]*run_step[ \t]*/, "", s)
  q = substr(s, 1, 1)
  if (q == "\"" || q == "'") {
    e = index(substr(s, 2), q)
    if (!e) { bad("nome de passo com aspas que não fecham na linha", n); return }
    name = substr(s, 2, e - 1)
    after = substr(s, e + 2)
  } else {
    match(s, /^[^ \t;&|<>()"'\\`]*/)
    name = substr(s, 1, RLENGTH)
    after = substr(s, RLENGTH + 1)
  }
  if (name == "") { bad("run_step sem nome na linha", n); return }
  if (after != "" && after !~ /^[ \t;&|]/) { bad("nome de passo colado a outra palavra", n); return }
  if (name ~ /[\\`]|\$\(/) { bad("nome de passo com \\, ` ou $(", n); return }
  if (q == "'") print "n " name
  else expand(name)
}
{ sub(/\r$/, ""); line[NR] = $0 }
END {
  VAR = "\\$(\\{[A-Za-z_][A-Za-z0-9_]*\\}|[A-Za-z_][A-Za-z0-9_]*)"
  for (i = 1; i <= NR; i++) { cl[i] = code(line[i]); co[i] = oq; cb[i] = bs }
  arrays()
  word = "(^|[^A-Za-z0-9_])run_step([^A-Za-z0-9_]|$)"
  for (i = 1; i <= NR; i++) {
    c = cl[i]
    if (cb[i - 1] && c ~ word) bad("run_step em linha que continua a anterior (\\ no fim)", i)
    if (co[i]) bad("texto de várias linhas (aspas abertas no fim da linha)", i)
    if (c == "") continue
    if (c ~ /(^|[^<])<<([^<]|$)/) bad("here-document (<<)", i)
    if (c ~ /[;&|][ \t]*done([ \t;&|<>)]|$)/ || c ~ /;[ \t]*do[ \t]+[^ \t]/) bad("laço numa linha só (do ou done no meio da linha)", i)
    if (c ~ /^[ \t]*done([ \t;&|<>)]|$)/) {
      if (depth == 0) bad("done sem laço aberto", i)
      else depth--
    }
    if (c ~ /^[ \t]*do$/) push()
    else if (c ~ /;[ \t]*do$/) { header(c); push() }
    else if (c ~ /^[ \t]*(for|while|until|select)([ \t]|$)/) header(c)
    if (c ~ /^[ \t]*(function[ \t]+)?run_step[ \t]*\(\)/) {
      if (count(c, word) > 1) bad("run_step fora do começo da linha", i)
    } else if (c ~ /^[ \t]*run_step([ \t]|$)/) {
      if (count(c, word) > 1) bad("run_step fora do começo da linha", i)
      else step(line[i], i)
    } else if (c ~ word) bad("run_step fora do começo da linha", i)
  }
  if (depth > 0) bad("laço sem done", NR)
}
