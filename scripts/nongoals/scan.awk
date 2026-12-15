# Lê os registros que o check-nongoals.sh tirou do `go list` (o mesmo
# arquivo duas vezes) e analisa cada arquivo que o Go compila.
#   I <tab> pasta <tab> import   import do pacote da pasta (teste incluído)
#   F <tab> pasta <tab> arquivo  arquivo .go do pacote (inclusive ignorado
#                                por build constraint)
# Variáveis: root (árvore exportada do índice), rules.
#
# Por arquivo, fora de comentário: a string que é um import proibido do
# pacote vira achado de import naquela linha; em arquivo que não é
# _test.go, a string igual a um nome da tabela (ou caminho absoluto com
# esse basename) vira achado de literal. Em internal/ e fora de _test.go,
# o nome de framework conta na linha inteira, inclusive em comentário.

function isal(c) { return c ~ /^[A-Za-z]$/ }
function islo(c) { return c ~ /^[a-z]$/ }
function isup(c) { return c ~ /^[A-Z]$/ }

# Guarda em strs[1..nstr] as strings que abrem e fecham nesta linha.
# O estado st atravessa linhas: comentário de bloco e string crua.
function strings_of(s,   i, n, c, buf, rawhere) {
  n = length(s); i = 1; nstr = 0; rawhere = 0
  while (i <= n) {
    c = substr(s, i, 1)
    if (st == "bc") { if (substr(s, i, 2) == "*/") { st = ""; i += 2 } else i++; continue }
    if (st == "raw") {
      if (c == "`") { st = ""; if (rawhere) strs[++nstr] = buf } else buf = buf c
      i++; continue
    }
    if (st == "str" || st == "rune") {
      if (c == "\\") { buf = buf c substr(s, i + 1, 1); i += 2; continue }
      if (st == "str" && c == "\"") { st = ""; strs[++nstr] = buf }
      else if (st == "rune" && c == "\047") st = ""
      else buf = buf c
      i++; continue
    }
    if (substr(s, i, 2) == "//") break
    if (substr(s, i, 2) == "/*") { st = "bc"; i += 2; continue }
    if (c == "\"") { st = "str"; buf = "" }
    else if (c == "`") { st = "raw"; buf = ""; rawhere = 1 }
    else if (c == "\047") st = "rune"
    i++
  }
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

function check_strings(rel, dir, ln, is_test,   k, s, b) {
  for (k = 1; k <= nstr; k++) {
    s = strs[k]
    if ((dir SUBSEP s) in bad) {
      emit(rel, ln, bad[dir SUBSEP s], "import \"" s "\"")
      found[dir SUBSEP s] = 1
    }
    if (is_test) continue
    b = s
    if (b ~ /^\//) sub(/.*\//, "", b)
    if (b in lit) emit(rel, ln, lit[b], "literal \"" s "\" em código que não é teste")
  }
}

function scan_file(dir, name,   rel, path, line, r, ln, is_test, in_core, k) {
  rel = (dir == ".") ? name : dir "/" name
  path = root "/" rel
  is_test = (name ~ /_test\.go$/)
  in_core = (rel ~ /^internal\//)
  st = ""; ln = 0
  while ((r = (getline line < path)) > 0) {
    ln++
    strings_of(line)
    check_strings(rel, dir, ln, is_test)
    if (in_core && !is_test)
      for (k = 1; k <= nwd; k++)
        if (word_hit(line, wd_val[k]))
          emit(rel, ln, wd_rule[k], "nome de framework \"" wd_val[k] "\" em internal/")
  }
  if (r < 0) fail("não foi possível ler " clean(rel))
  close(path)
}

BEGIN { FS = "\t"; load_rules() }
FNR == NR {
  if ($1 == "I" && (r = import_rule($3)) != "") { bad[$2 SUBSEP $3] = r; nbad++; bdir[nbad] = $2; bpath[nbad] = $3 }
  next
}
$1 == "F" { scan_file($2, $3) }
END {
  if (aborted) exit 2
  # Import proibido que nenhuma linha mostrou: achado na pasta, sem linha.
  for (k = 1; k <= nbad; k++)
    if (!((bdir[k] SUBSEP bpath[k]) in found))
      emit(bdir[k], 0, bad[bdir[k] SUBSEP bpath[k]], "import \"" bpath[k] "\"")
}
