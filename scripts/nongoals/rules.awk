# Funções comuns de scan.awk e gomod.awk: carregam rules.txt e imprimem
# achados no formato do contrato ("caminho:linha: [regra] mensagem").
# Variável de entrada: rules (caminho de rules.txt).

function fail(msg) {
  printf "erro: %s; nada foi verificado\n", msg > "/dev/stderr"
  aborted = 1
  exit 2
}

function load_rules(   line, f, r, g) {
  while ((r = (getline line < rules)) > 0) {
    if (line ~ /^[ \t]*(#|$)/) continue
    split(line, f, " ")
    if (f[2] == "import") { nimp++; imp_rule[nimp] = f[1]; imp_val[nimp] = f[3] }
    else if (f[2] == "literal") lit[f[3]] = f[1]
    else if (f[2] == "contains") { ncont++; ct_rule[ncont] = f[1]; ct_val[ncont] = f[3] }
    else if (f[2] == "word") { nwd++; wd_rule[nwd] = f[1]; wd_val[nwd] = f[3] }
    else if (f[2] == "pkgconfig") { npc++; pc_rule[npc] = f[1]; pc_val[npc] = f[3] }
    else if (f[2] == "goal") { g = line; sub(/^[^ ]+ goal /, "", g); goal[f[1]] = g }
    else fail("linha inválida na tabela de regras: " line)
  }
  if (r < 0) fail("não foi possível ler a tabela de regras")
  close(rules)
  if (nimp == 0) fail("tabela de regras sem regra de import")
}

# Regra do primeiro prefixo de import que casa com o caminho p, ou "".
function import_rule(p,   i) {
  for (i = 1; i <= nimp; i++)
    if (p == imp_val[i] || index(p, imp_val[i] "/") == 1) return imp_rule[i]
  return ""
}

# Caracteres de controle do caminho aparecem como ?.
function clean(label) {
  gsub(/[[:cntrl:]]/, "?", label)
  return label
}

function emit(label, ln, rule, msg,   key) {
  key = label SUBSEP ln SUBSEP rule SUBSEP msg
  if (key in emitted) return
  emitted[key] = 1
  if (ln > 0) printf "%s:%d: [%s] %s: não-objetivo \"%s\" (docs/SPEC.md)\n", clean(label), ln, rule, msg, goal[rule]
  else printf "%s: [%s] %s: não-objetivo \"%s\" (docs/SPEC.md)\n", clean(label), rule, msg, goal[rule]
}
