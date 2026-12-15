# Número (no head) da primeira linha nova do .golangci.yml que cai sob uma
# chave de exclusão (exclusions, exclude*, disable*, skip*), ou nada.
# Lê o YAML por indentação; lista compacta ("chave:" e "- item" na mesma
# coluna) conta como filha da chave.
# Uso: awk -f golangci-exclusions.awk <arquivo do head> <patch -U0>
function indent(s) { match(s, /^ */); return RLENGTH }
FILENAME == ARGV[1] {
  line = $0
  sub(/\r$/, "", line)
  if (line ~ /^[ ]*(#|$)/) { flag[FNR] = 0; next }
  ind = indent(line)
  rest = substr(line, ind + 1)
  islist = (rest ~ /^-( |$)/)
  while (sp > 0 && (sind[sp] > ind || (sind[sp] == ind && !islist))) sp--
  r = rest
  eff = ind
  if (islist) { sub(/^-[ ]*/, "", r); eff = ind + length(rest) - length(r) }
  key = ""
  if (match(r, /^[A-Za-z0-9_.-]+[ ]*:/)) { key = substr(r, 1, RLENGTH); sub(/[ ]*:$/, "", key) }
  f = (key ~ /^(exclusions|exclude[A-Za-z_-]*|disable[A-Za-z_-]*|skip[A-Za-z_-]*)$/)
  for (i = 1; i <= sp; i++) if (sflag[i]) f = 1
  flag[FNR] = f
  if (key != "") { sp++; sind[sp] = eff; sflag[sp] = f }
  next
}
/^diff --git / { h = 0; next }
/^@@ / { h = 1; split($3, a, ","); n = substr(a[1], 2) + 0; next }
h && /^\+/ { if (flag[n]) { print n; exit } n++ }
