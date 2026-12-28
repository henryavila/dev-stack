#!/usr/bin/env bash
# Leitor do release.yml para o release-workflow_test.sh. O gate não tem parser
# YAML, e este não é um completo: lê só mapas e listas em bloco, valor simples
# numa linha e texto "|". O que foge disso (aspas, fluxo, âncora, tag, "<<",
# ">", TAB, chave repetida, valor que continua na outra linha) é recusado, com
# código 1, para nenhuma forma escapar da conferência.

# Escreve uma linha "<caminho>=<valor>" por valor, com o caminho em chaves e
# índices (jobs.build.steps[0].run); o texto de "|" sai como "<caminho>|<linha>".
flatten() { # <arquivo>
  awk '
    function refuse(why) { printf "linha %d: %s\n", NR, why > "/dev/stderr"; bad = 1; exit 1 }
    # Fecha a chave que ficou sem valor.
    function empty() { if (pending != "") { print pending "="; pending = "" } }
    function open_level(indent, type) {
      if (depth && indent <= ind[depth]) refuse("recuo")
      depth++; ind[depth] = indent; kind[depth] = type; path[depth] = pending; pending = ""; n[depth] = -1
    }
    # Acha o nível do recuo; mais fundo, só logo depois de chave sem valor.
    function level(indent, type) {
      if (depth && indent > ind[depth]) {
        if (pending == "") refuse("continuação de valor")
        open_level(indent, type)
        return
      }
      empty()
      while (depth && ind[depth] > indent) depth--
      if (!depth || ind[depth] != indent || kind[depth] != type) refuse("recuo")
    }
    function scalar(where, value) {
      sub(/[ ]+#.*$/, "", value); sub(/[ ]+$/, "", value)
      if (value !~ /^[A-Za-z0-9$.\/]/ || value ~ /: / || value ~ /:$/) refuse("valor fora da forma simples")
      print where "=" value
    }
    function entry(indent, text,   key, value, where) {
      if (!match(text, /^[A-Za-z0-9_-]+:/)) refuse("chave fora da forma simples")
      key = substr(text, 1, RLENGTH - 1); value = substr(text, RLENGTH + 1)
      if (value != "" && value !~ /^ /) refuse("chave sem espaço depois")
      sub(/^ +/, "", value); if (value ~ /^#/) value = ""
      where = (path[depth] == "" ? "" : path[depth] ".") key
      if (where in seen) refuse("chave repetida")
      seen[where] = 1
      if (value == "|") { block = where; block_min = indent; block_indent = 0 }
      else if (value == "") pending = where
      else scalar(where, value)
    }
    BEGIN { depth = 1; ind[1] = 0; kind[1] = "map"; path[1] = "" }
    {
      match($0, /^ */); indent = RLENGTH; text = substr($0, indent + 1)
      if (block != "") {
        if (text == "") { blank += block_indent > 0; next }
        if (!block_indent && indent > block_min) block_indent = indent
        if (block_indent && indent >= block_indent) {
          for (; blank; blank--) print block "|"
          print block "|" substr($0, block_indent + 1); next
        }
        if (indent > block_min) refuse("recuo no texto")
        block = ""; blank = 0
      }
      if (text == "" || text ~ /^#/) next
      if (index($0, "\t") || index($0, "\r")) refuse("TAB ou CR")
      if (text !~ /^- /) { level(indent, "map"); entry(indent, text); next }
      level(indent, "seq")
      n[depth]++
      item = path[depth] "[" n[depth] "]"; text = substr(text, 3)
      if (match(text, /^[A-Za-z0-9_-]+:( |$)/)) {
        pending = item; open_level(indent + 2, "map"); entry(indent + 2, text)
      } else scalar(item, text)
    }
    END { if (!bad) empty(); exit bad }' "$1"
}

# O corpo do texto "|" de <caminho>, tirado da saída do flatten na entrada.
block_of() { # <caminho>
  local line
  while IFS= read -r line; do
    [[ "$line" != "$1|"* ]] || printf '%s\n' "${line#"$1|"}"
  done
}
