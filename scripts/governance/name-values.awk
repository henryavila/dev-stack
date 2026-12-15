# Valores das chaves "name:" de um workflow (do workflow, de job ou de
# passo), um por linha, sem aspas e sem o comentário do fim da linha.
# Uso: awk -v q="'" -f name-values.awk < workflow.yml
{ sub(/\r$/, "") }
{
  if (!match($0, "^[ ]*(-[ ]+)?[\"" q "]?name[\"" q "]?[ ]*:")) next
  v = substr($0, RLENGTH + 1)
  sub(/[ \t]+#.*$/, "", v)
  gsub(/^[ \t]+|[ \t]+$/, "", v)
  gsub("[\"" q "]", "", v)
  print v
}
