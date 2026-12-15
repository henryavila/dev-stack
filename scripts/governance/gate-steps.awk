# Primeira linha de comando removida do gate.sh que não volta idêntica entre
# as acrescentadas. Linha vazia e comentário não contam; espaços das pontas
# são ignorados, para que reindentar não conte como remover.
# Uso: awk -f gate-steps.awk <linhas acrescentadas> <linhas removidas>
function trim(s) {
  sub(/^[ \t]+/, "", s)
  sub(/[ \t\r]+$/, "", s)
  return s
}
FILENAME == ARGV[1] { keep[trim($0)] = 1; next }
{
  t = trim($0)
  if (t != "" && t !~ /^#/ && !(t in keep)) { print t; exit }
}
