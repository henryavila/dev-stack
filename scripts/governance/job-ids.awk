# Ids de job de um workflow do GitHub Actions: as chaves do primeiro nível sob
# "jobs:" (a chave também entre aspas simples ou duplas), uma por linha. Lê
# o YAML por indentação, sem interpretá-lo de verdade (forma de fluxo, âncoras
# e chaves com escape ficam de fora).
# Uso: awk -v q="'" -f job-ids.awk < workflow.yml
function indent(s) { match(s, /^ */); return RLENGTH }
{ sub(/\r$/, "") }
/^[ ]*(#|$)/ { next }
$0 ~ "^(jobs|\"jobs\"|" q "jobs" q ")[ ]*:[ ]*(#.*)?$" { injobs = 1; jind = -1; next }
!injobs { next }
{
  ind = indent($0)
  if (ind == 0) { injobs = 0; next }
  if (jind < 0) jind = ind
  if (ind != jind) next
  k = substr($0, ind + 1)
  if (!match(k, "^[\"" q "]?[A-Za-z0-9_.-]+[\"" q "]?[ ]*:([ ]|$)")) next
  k = substr(k, 1, RLENGTH)
  sub(/[ ]*:[ ]?$/, "", k)
  gsub("[\"" q "]", "", k)
  print k
}
