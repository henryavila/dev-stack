# Valores da chave "name:" de cada job de um workflow (a que vira o nome do
# check), um por linha, sem aspas e sem o comentário do fim da linha. O
# name: do workflow, o de passo e o de uma chave dentro do job não contam.
# Corpo do job: linhas mais fundas que o id; o nível dele é o da primeira.
# Lê o YAML por indentação, como o job-ids.awk.
# Uso: awk -v q="'" -f name-values.awk < workflow.yml
function indent(s) { match(s, /^ */); return RLENGTH }
{ sub(/\r$/, "") }
/^[ ]*(#|$)/ { next }
$0 ~ "^(jobs|\"jobs\"|" q "jobs" q ")[ ]*:[ ]*(#.*)?$" { injobs = 1; jind = -1; bind = -1; next }
!injobs { next }
{
  ind = indent($0)
  if (ind == 0) { injobs = 0; next }
  if (jind < 0) jind = ind
  if (ind <= jind) { bind = -1; next }
  if (bind < 0) bind = ind
  if (ind != bind) next
  if (!match($0, "^[ ]*[\"" q "]?name[\"" q "]?[ ]*:")) next
  v = substr($0, RLENGTH + 1)
  sub(/[ \t]+#.*$/, "", v)
  gsub(/^[ \t]+|[ \t]+$/, "", v)
  gsub("[\"" q "]", "", v)
  print v
}
