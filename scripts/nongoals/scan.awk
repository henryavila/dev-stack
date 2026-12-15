# Lê cada .go rastreado (um caminho por linha, no segundo arquivo) com o
# que o check-nongoals.sh tirou do `go list` (o arquivo recs):
#   I <tab> pasta <tab> import   import do pacote da pasta (teste incluído)
#   F <tab> pasta <tab> arquivo  arquivo que o Go compila em algum alvo
#   G <tab> pasta <tab> arquivo  arquivo cgo que o Go compila
#   K <tab> pasta <tab> pacote   pacote do #cgo pkg-config do pacote
# Variáveis: root (árvore exportada do índice), rules, recs.
#
# Cada string Go fora de comentário, com o escape decodificado:
#   - num arquivo que o Go compila, a string que é import proibido do
#     pacote vira achado de import; num arquivo que ele não compila, a
#     string que casa uma regra de import vira achado "fora do build";
#   - a string que não é import do pacote com barra vira achado de
#     literal quando uma palavra dela (separada por espaço ou pontuação
#     de shell), pelo basename e sem .exe, é um nome da tabela, ou quando
#     ela contém um texto da tabela (docker.sock). Vale em _test.go.
# Num arquivo cgo, o comentário (onde mora o preâmbulo C) é lido como
# código; a linha //go:generate é lida como uma string.
# O pacote de toolkit de GUI da tabela no #cgo pkg-config vira achado:
# num pacote compilado, o go list diz o pacote, e o achado vai para a
# linha da diretiva quando o texto a mostra (senão, para a pasta); num .go
# que o Go não compila, vale o texto.
# Fora de _test.go e de testdata/, o nome de framework conta no caminho e
# na linha inteira, inclusive em comentário.

function isal(c) { return c ~ /^[A-Za-z]$/ }
function islo(c) { return c ~ /^[a-z]$/ }
function isup(c) { return c ~ /^[A-Z]$/ }

# Valor dos dígitos h na base 8 ou 16; -1 se não é número.
function numv(h, base,   i, d, v) {
  if (h == "") return -1
  v = 0
  for (i = 1; i <= length(h); i++) {
    d = index("0123456789abcdef", tolower(substr(h, i, 1))) - 1
    if (d < 0 || d >= base) return -1
    v = v * base + d
  }
  return v
}

# ASCII visível fica; controle de espaço vira espaço; o resto vira ?
# (nenhum nome da tabela tem esses bytes).
function chr(v) {
  if (v >= 32 && v < 127) return sprintf("%c", v)
  if (v >= 9 && v <= 13) return " "
  return "?"
}

# Decodifica os escapes de uma string Go interpretada.
function decode(s,   out, i, n, c, w) {
  out = ""; n = length(s); i = 1
  while (i <= n) {
    c = substr(s, i, 1)
    if (c != "\\") { out = out c; i++; continue }
    c = substr(s, i + 1, 1)
    w = (c == "x") ? 2 : ((c == "u") ? 4 : ((c == "U") ? 8 : 0))
    if (w > 0) { out = out chr(numv(substr(s, i + 2, w), 16)); i += 2 + w; continue }
    if (c ~ /[0-7]/) { out = out chr(numv(substr(s, i + 1, 3), 8)); i += 4; continue }
    if (c ~ /[ntrvf]/) out = out " "
    else if (c ~ /[ab]/) out = out "?"
    else out = out c
    i += 2
  }
  return out
}

function add_str(v, at, raw) {
  nstr++
  strs[nstr] = raw ? v : decode(v)
  sln[nstr] = at
}

# Guarda em strs[1..nstr] (linha em sln) as strings que fecham nesta
# linha. O estado st atravessa linhas: comentário de bloco e string crua,
# que é guardada com a linha onde abriu. Com cg, não há comentário.
function strings_of(s, ln, cg,   i, n, c) {
  n = length(s); i = 1; nstr = 0
  while (i <= n) {
    c = substr(s, i, 1)
    if (st == "bc") { if (substr(s, i, 2) == "*/") { st = ""; i += 2 } else i++; continue }
    if (st == "raw") {
      if (c == "`") { st = ""; add_str(buf, rawln, 1) } else buf = buf c
      i++; continue
    }
    if (st == "str" || st == "rune") {
      if (c == "\\") { buf = buf c substr(s, i + 1, 1); i += 2; continue }
      if (st == "str" && c == "\"") { st = ""; add_str(buf, ln, 0) }
      else if (st == "rune" && c == "\047") st = ""
      else buf = buf c
      i++; continue
    }
    if (!cg && substr(s, i, 2) == "//") break
    if (!cg && substr(s, i, 2) == "/*") { st = "bc"; i += 2; continue }
    if (c == "\"") { st = "str"; buf = "" }
    else if (c == "`") { st = "raw"; buf = ""; rawln = ln }
    else if (c == "\047") { st = "rune"; buf = "" }
    i++
  }
  if (st == "raw") buf = buf "\n"
  # String sem fim na linha (Go inválido): é lida assim mesmo.
  if (st == "str") add_str(buf, ln, 0)
  if (st == "str" || st == "rune") st = ""
}

# Palavra w em s, sem distinção de caixa, com fronteira de palavra ciente
# de camelCase e de sigla: "isLaravel" e "runHTTPLaravel" casam,
# "partisan" e "horizontal" não.
function word_hit(s, w,   low, off, pos, a, z, L, F, F2, E, R, R2, lok, rok) {
  low = tolower(s); off = 0
  while ((pos = index(substr(low, off + 1), w)) > 0) {
    a = off + pos; z = a + length(w) - 1
    L = (a > 1) ? substr(s, a - 1, 1) : ""
    F = substr(s, a, 1); F2 = substr(s, a + 1, 1)
    E = substr(s, z, 1); R = substr(s, z + 1, 1); R2 = substr(s, z + 2, 1)
    lok = !isal(L) || (islo(L) && isup(F)) || (isup(L) && isup(F) && islo(F2))
    rok = !isal(R) || (islo(E) && isup(R)) || (isup(E) && isup(R) && islo(R2))
    if (lok && rok) return 1
    off = a
  }
  return 0
}

function lit_msg(name, s,   t) {
  if (name == s) return "literal \"" name "\""
  t = clean(s)
  if (length(t) > 60) t = substr(t, 1, 57) "..."
  return "literal \"" name "\" em \"" t "\""
}

function check_literal(rel, ln, s,   k, n, t, b) {
  for (k = 1; k <= ncont; k++)
    if (index(s, ct_val[k])) emit(rel, ln, ct_rule[k], lit_msg(ct_val[k], s))
  n = split(s, t, /[[:space:]'";|&()<>=,]+/)
  for (k = 1; k <= n; k++) {
    b = t[k]
    sub(/^.*[\/\\]/, "", b)
    sub(/\.[eE][xX][eE]$/, "", b)
    if (b in lit) emit(rel, ln, lit[b], lit_msg(b, s))
  }
}

# Regra do primeiro prefixo de pkg-config que casa com o pacote p, ou "".
function pkgconfig_rule(p,   j) {
  p = tolower(p)
  for (j = 1; j <= npc; j++)
    if (index(p, pc_val[j]) == 1) return pc_rule[j]
  return ""
}

# Pacotes da diretiva #cgo pkg-config da linha em pk[1..n], ou 0. Aceita
# // ou /* antes, build constraint, espaço antes do :, aspas e */ no fim.
function pkgconfig_args(line, pk,   i, f, n, t, k) {
  sub(/^[ \t]*(\/\/|\/\*)?[ \t]*/, "", line)
  if (line !~ /^#cgo[ \t]/ || (i = index(line, ":")) == 0) return 0
  n = split(substr(line, 5, i - 5), f, /[ \t]+/)
  if (f[n] == "") n--
  if (n < 1 || f[n] != "pkg-config") return 0
  line = substr(line, i + 1)
  sub(/\*\/.*/, "", line)
  gsub(/["\047]/, "", line)
  n = split(line, t, /[ \t]+/); i = 0
  for (k = 1; k <= n; k++)
    if (t[k] != "") pk[++i] = t[k]
  return i
}

function check_pkgconfig(rel, dir, ln, line, cmp,   pk, n, k, r, m) {
  n = pkgconfig_args(line, pk)
  for (k = 1; k <= n; k++) {
    m = "pkg-config \"" clean(pk[k]) "\""
    if (cmp) {
      if ((dir SUBSEP pk[k]) in pbad) {
        emit(rel, ln, pbad[dir SUBSEP pk[k]], m)
        pfound[dir SUBSEP pk[k]] = 1
      }
    } else if ((r = pkgconfig_rule(pk[k])) != "") emit(rel, ln, r, m " fora do build")
  }
}

function check_strings(rel, dir, cmp,   k, s, r, ln) {
  for (k = 1; k <= nstr; k++) {
    s = strs[k]; ln = sln[k]
    if (cmp) {
      if ((dir SUBSEP s) in bad) {
        emit(rel, ln, bad[dir SUBSEP s], "import \"" s "\"")
        found[dir SUBSEP s] = 1
      }
      if (index(s, "/") && ((dir SUBSEP s) in imps)) continue
    } else if ((r = import_rule(s)) != "") {
      emit(rel, ln, r, "import \"" clean(s) "\" fora do build")
      continue
    }
    check_literal(rel, ln, s)
  }
}

function scan_file(rel,   dir, path, line, r, ln, cmp, cg, words, k, g) {
  dir = rel
  if (!sub(/\/[^\/]*$/, "", dir)) dir = "."
  path = root "/" rel
  cmp = (rel in compiled)
  cg = (rel in cgo)
  words = (rel !~ /_test\.go$/ && ("/" rel) !~ /\/testdata\//)
  if (words)
    for (k = 1; k <= nwd; k++)
      if (word_hit(rel, wd_val[k]))
        emit(rel, 0, wd_rule[k], "nome de framework \"" wd_val[k] "\" no caminho")
  st = ""; ln = 0
  while ((r = (getline line < path)) > 0) {
    ln++
    strings_of(line, ln, cg)
    check_strings(rel, dir, cmp)
    if (cg || !cmp) check_pkgconfig(rel, dir, ln, line, cmp)
    if (line ~ /^\/\/go:generate[ \t]/) {
      g = line; sub(/^\/\/go:generate[ \t]+/, "", g)
      nstr = 0; add_str(g, ln, 0); check_strings(rel, dir, cmp)
    }
    if (words)
      for (k = 1; k <= nwd; k++)
        if (word_hit(line, wd_val[k]))
          emit(rel, ln, wd_rule[k], "nome de framework \"" wd_val[k] "\"")
  }
  if (r < 0) fail("não foi possível ler " clean(rel))
  close(path)
  # String crua sem fim no arquivo (Go inválido): é lida assim mesmo.
  if (st == "raw") { nstr = 0; add_str(buf, rawln, 1); check_strings(rel, dir, cmp) }
}

BEGIN { FS = "\t"; load_rules() }
FILENAME == recs {
  if ($1 == "I") {
    imps[$2 SUBSEP $3] = 1
    if ((r = import_rule($3)) != "") { bad[$2 SUBSEP $3] = r; nbad++; bdir[nbad] = $2; bpath[nbad] = $3 }
  } else if ($1 == "K") {
    if ((r = pkgconfig_rule($3)) != "") { pbad[$2 SUBSEP $3] = r; npb++; pbdir[npb] = $2; pbpkg[npb] = $3 }
  } else if ($1 == "F" || $1 == "G") {
    k = ($2 == ".") ? $3 : $2 "/" $3
    compiled[k] = 1
    if ($1 == "G") cgo[k] = 1
  }
  next
}
{ scan_file($0) }
END {
  if (aborted) exit 2
  # Import proibido que nenhuma linha mostrou: achado na pasta, sem linha.
  for (k = 1; k <= nbad; k++)
    if (!((bdir[k] SUBSEP bpath[k]) in found))
      emit(bdir[k], 0, bad[bdir[k] SUBSEP bpath[k]], "import \"" bpath[k] "\"")
  # Pacote proibido do pkg-config que nenhuma linha mostrou: na pasta.
  for (k = 1; k <= npb; k++)
    if (!((pbdir[k] SUBSEP pbpkg[k]) in pfound))
      emit(pbdir[k], 0, pbad[pbdir[k] SUBSEP pbpkg[k]], "pkg-config \"" clean(pbpkg[k]) "\"")
}
