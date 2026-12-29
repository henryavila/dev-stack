# Limites de um arquivo de configuração, para o AR-4 do
# scripts/adversarial-review.sh (ADR 0013): `linha<TAB>nome<TAB>valor`.
#   -v kind=tsv   scripts/limits/ceilings.tsv: pacote e os dois tetos (a
#                 coluna do ADR não é limite);
#   -v kind=yaml  .golangci.yml: lines, statements e threshold, em bloco ou em
#                 fluxo, com a chave ou o valor entre aspas.
{ sub(/\r$/, "") }
/^[ \t]*(#|$)/ { next }
kind == "tsv" { split($0, col, /\t/); print NR "\t" col[1] "\t" col[2] " " col[3]; next }
{
  sub(/[ \t]#.*/, "")
  s = $0
  if (key != "") { if (!match(s, re())) { show(s); next } show("") }
  while (match(s, re())) {
    key = substr(s, RSTART, RLENGTH)
    s = substr(s, RSTART + RLENGTH)
    gsub(/[^a-z]/, "", key)
    at = NR
    if (s !~ /^[ \t]*$/) show(s)
  }
}
END { if (key != "") show("") }
function re() { return "(^|[{, \t-])[\"\047]?(lines|statements|threshold)[\"\047]?[ \t]*:" }
function show(val) {
  sub(/[,}].*/, "", val)
  gsub(/["\047 \t]/, "", val)
  print at "\t" key "\t" val
  key = ""
}
