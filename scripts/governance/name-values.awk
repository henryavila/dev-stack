# Valores da chave "name:" de cada job de um workflow (a que vira o nome do
# check), um por linha como "n <id do job> <valor>" (o id sem aspas, como no
# job-ids.awk), sem as aspas de fora do valor (com '' lido
# como ' entre aspas simples) e sem o comentário do fim da linha. O name: do
# workflow, o de passo e o de uma chave dentro do job não contam. Corpo do
# job: linhas mais fundas que o id; o nível dele é o da primeira. Lê o YAML
# por indentação, como o job-ids.awk. Roda com LC_ALL=C (bytes).
# Forma que esta leitura não acompanha sai como "u <o quê> (linha N)", para o
# R4 recusar em vez de aceitar sem ler: quebra de linha que o YAML vê e o awk
# não (CR fora do fim da linha, NEL, U+2028, U+2029), linha que começa com
# TAB, jobs: ou job com valor na mesma linha (fluxo, âncora, alias), linha do
# nível dos jobs ou do corpo de um job que não é chave em bloco (nem item
# "- " de sequência compacta), name: de job vazio (valor na linha seguinte),
# em bloco (| ou >), por alias (*), com aspas que não fecham na linha ou com
# escape (\) em aspas duplas, e workflow sem jobs: na coluna 0.
# Falso positivo conhecido: sequência em fluxo de várias linhas com o ] no
# nível das chaves do corpo do job.
# Uso: LC_ALL=C awk -v q="'" -f name-values.awk < workflow.yml
function indent(s) { match(s, /^ */); return RLENGTH }
function strip(s) { sub(/(^|[ \t]+)#.*$/, "", s); gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
function jobid(k) { sub(/[ ]*:[ ]?$/, "", k); gsub("[\"" q "]", "", k); return k }
function bad(what) { print "u " what " (linha " NR ")" }
BEGIN { key = "^[\"" q "]?[A-Za-z0-9_.-]+[\"" q "]?[ ]*:([ ]|$)" }
{ sub(/\r$/, "") }
/\r/ { bad("CR no meio da linha (quebra de linha para o YAML)"); next }
/\302\205|\342\200[\250\251]|(^|[^\200-\377])\205/ { bad("NEL, U+2028 ou U+2029 (quebra de linha para o YAML)"); next }
/^\t/ { bad("linha que começa com TAB"); next }
/^[ ]*(#|$)/ { next }
match($0, "^(jobs|\"jobs\"|" q "jobs" q ")[ ]*:([ ]|$)") {
  seen = 1
  if (strip(substr($0, RLENGTH + 1)) != "") bad("jobs: com valor na mesma linha (fluxo, âncora ou alias)")
  injobs = 1; jind = -1; bind = -1; next
}
!injobs { next }
{
  ind = indent($0)
  if (ind == 0) { injobs = 0; next }
  if (jind < 0) jind = ind
  if (ind <= jind) {
    bind = -1
    if (ind < jind) next
    k = substr($0, ind + 1)
    id = ""
    if (!match(k, key)) { bad("linha no nível dos jobs que não é chave em bloco"); next }
    id = jobid(substr(k, 1, RLENGTH))
    if (strip(substr(k, RLENGTH + 1)) != "") bad("job com valor na mesma linha (fluxo, âncora ou alias)")
    next
  }
  if (bind < 0) bind = ind
  if (ind != bind) next
  b = substr($0, ind + 1)
  if (b !~ /^-([ ]|$)/ && !match(b, key)) { bad("linha no corpo do job que não é chave em bloco"); next }
  if (!match(b, "^[\"" q "]?name[\"" q "]?[ ]*:([ ]|$)")) next
  v = substr(b, RLENGTH + 1)
  sub(/^[ \t]+/, "", v)
  c = substr(v, 1, 1)
  if (c == "\"" || c == q) {
    rest = substr(v, 2)
    v = ""
    while ((e = index(rest, c)) && c == q && substr(rest, e + 1, 1) == q) {
      v = v substr(rest, 1, e)
      rest = substr(rest, e + 2)
    }
    if (c == "\"" && index(e ? substr(rest, 1, e - 1) : rest, "\\")) { bad("name: de job com escape em aspas duplas"); next }
    if (!e || strip(substr(rest, e + 1)) != "") { bad("name: de job com aspas que não fecham na linha"); next }
    print "n " id " " v substr(rest, 1, e - 1)
    next
  }
  v = strip(v)
  if (v == "") { bad("name: de job sem valor na linha"); next }
  if (v ~ /^[|>]/) { bad("name: de job em bloco (| ou >)"); next }
  if (v ~ /^\*/) { bad("name: de job por alias"); next }
  gsub("[\"" q "]", "", v)
  print "n " id " " v
}
END { if (!seen) bad("workflow sem jobs: na coluna 0") }
