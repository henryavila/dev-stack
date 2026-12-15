# Lê o `go mod edit -json` (stdin) de um go.mod e confere os caminhos de
# módulo de require, tool e replace (os dois lados) contra as regras de
# import. A diretiva ignore vira achado sem regra: o verificador lê a pasta
# assim mesmo, e tirá-la do build pede um ADR.
# Replace local (./, ../ ou absoluto) não é sinal: vai para o arquivo
# `locals`, e o check-nongoals.sh analisa esse módulo também.
# Variáveis: rules, gomod (arquivo, para achar a linha), label, locals.

function gomod_line(p,   line, f, n, i, r, ln, t) {
  ln = 0
  while ((r = (getline line < gomod)) > 0) {
    ln++
    sub(/\/\/.*/, "", line)
    n = split(line, f, " ")
    for (i = 1; i <= n; i++) {
      t = f[i]; gsub(/["`]/, "", t)
      if (t == p) { close(gomod); return ln }
    }
  }
  if (r < 0) fail("não foi possível ler " label)
  close(gomod)
  return 0
}

BEGIN { load_rules() }
# Nível 1 do JSON: o nome da seção (Module, Require, Replace, Exclude...).
/^\t"[A-Za-z]+": / { sect = $1; gsub(/[":\t]/, "", sect); side = ""; next }
/^\t\t\t"(Old|New)": / { side = $1; gsub(/[":\t]/, "", side); next }
/"Path": / {
  p = $0; sub(/^[^:]*: "/, "", p); sub(/",?[ \t]*$/, "", p)
  if (sect == "Replace" && side == "New" && p ~ /^(\.|\/)/) { print p > locals; next }
  if (sect == "Ignore") {
    ln = gomod_line(p)
    printf "%s%s: diretiva ignore não suportada (exige ADR)\n", clean(label), (ln > 0) ? ":" ln : ""
    next
  }
  if (sect != "Require" && sect != "Replace" && sect != "Tool") next
  r = import_rule(p)
  if (r != "") emit(label, gomod_line(p), r, tolower(sect) " \"" p "\"")
}
END { if (aborted) exit 2 }
