# Valores da chave "name:" de cada job de um workflow (a que vira o nome do
# check), um por linha como "n <valor>", sem as aspas de fora e sem o
# comentário do fim da linha. O name: do workflow, o de passo e o de uma chave dentro do job não
# contam. Corpo do job: linhas mais fundas que o id; o nível dele é o da
# primeira. Lê o YAML por indentação, como o job-ids.awk.
# Forma que esta leitura não acompanha sai como "u <o quê> (linha N)", para o
# R4 recusar em vez de aceitar sem ler: jobs: ou job com valor na mesma linha
# (fluxo, âncora, alias), linha do nível dos jobs ou do corpo de um job que
# não é chave em bloco (nem item "- " de sequência compacta), name: de job
# vazio (valor na linha seguinte), em bloco (| ou >), por alias (*), com
# aspas que não fecham na linha ou com escape (\) entre aspas duplas, e
# workflow sem jobs: na coluna 0.
# Uso: awk -v q="'" -f name-values.awk < workflow.yml
function indent(s) { match(s, /^ */); return RLENGTH }
function strip(s) { sub(/(^|[ \t]+)#.*$/, "", s); gsub(/^[ \t]+|[ \t]+$/, "", s); return s }
function bad(what) { print "u " what " (linha " NR ")" }
BEGIN { key = "^[\"" q "]?[A-Za-z0-9_.-]+[\"" q "]?[ ]*:([ ]|$)" }
{ sub(/\r$/, "") }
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
    if (!match(k, key)) bad("linha no nível dos jobs que não é chave em bloco")
    else if (strip(substr(k, RLENGTH + 1)) != "") bad("job com valor na mesma linha (fluxo, âncora ou alias)")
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
    e = index(substr(v, 2), c)
    if (!e || strip(substr(v, e + 2)) != "") { bad("name: de job com aspas que não fecham na linha"); next }
    v = substr(v, 2, e - 1)
    if (c == "\"" && index(v, "\\")) { bad("name: de job com escape entre aspas duplas"); next }
    print "n " v
    next
  }
  v = strip(v)
  if (v == "") { bad("name: de job sem valor na linha"); next }
  if (v ~ /^[|>]/) { bad("name: de job em bloco (| ou >)"); next }
  if (v ~ /^\*/) { bad("name: de job por alias"); next }
  gsub("[\"" q "]", "", v)
  print "n " v
}
END { if (!seen) bad("workflow sem jobs: na coluna 0") }
