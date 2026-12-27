#!/usr/bin/env bash
# Verificador da camada de instruções (ADR 0013): CLAUDE.md, AGENTS.md,
# .claude/rules/ e .ai/memory/ do repositório onde este script está. Confere a
# árvore (rastreados e não ignorados), não o diff.
#
#   CTX-1  arquivo de .ai/memory/ sem link para ele no MEMORY.md.
#   CTX-2  MEMORY.md com mais de 120 linhas.
#   CTX-3  devstack-status.md com mais de 30 linhas.
#   CTX-4  regra .md sem paths: no frontmatter e fora de ALWAYS_ON.
#   CTX-5  link relativo morto num .md da camada.
#
# Uso: ai-context-lint.sh [--json] [arquivo...]. Com arquivos, só roda se
# algum for da camada; aí confere a camada inteira. Saída: `caminho: [id]
# linha N: texto`, ou o schema 1 (ADR 0006) com --json. Código 0 limpo, 1 com
# achado e 2 quando não deu para verificar.
set -euo pipefail
unset CDPATH
export LC_ALL=C

# Regras que carregam sempre, pelo caminho dentro de .claude/rules/.
readonly ALWAYS_ON=(keeping-rules-current.md)
readonly MAX_INDEX=120 MAX_STATUS=30
readonly MEMORY=.ai/memory/MEMORY.md STATUS_FILE=.ai/memory/devstack-status.md

# Escreve `linha<TAB>alvo` por link de um markdown lido no stdin: [t](alvo),
# ![i](alvo) e [r]: alvo. Fica de fora o que está em bloco de código (cerca ou
# recuo de 4 fora de lista) e em crase. O texto é juntado por parágrafo,
# porque a crase pode fechar numa linha seguinte.
# shellcheck disable=SC2016 # programa awk, sem expansão do shell
readonly LINKS_AWK='
function run_of(s, i, c,   n) {
  n = 0
  while (substr(s, i + n, 1) == c) n++
  return n
}
# Troca cada trecho em crase por "x", mantendo as quebras de linha.
function no_code(s,   out, i, c, n, j, m, span, found) {
  out = ""
  for (i = 1; i <= length(s); ) {
    c = substr(s, i, 1)
    if (c == "\\") { out = out substr(s, i, 2); i += 2; continue }
    if (c != "`") { out = out c; i++; continue }
    n = run_of(s, i, "`")
    found = 0
    for (j = i + n; j <= length(s); j += m) {
      m = 1
      if (substr(s, j, 1) != "`") continue
      m = run_of(s, j, "`")
      if (m == n) { found = 1; break }
    }
    if (!found) { out = out substr(s, i, n); i += n; continue }
    span = substr(s, i, j + n - i)
    gsub(/[^\n]/, "", span)
    out = out "x" span
    i = j + n
  }
  return out
}
# Alvo do link que começa em s (depois do "("), ou "" se não fecha.
function target(s,   i, c, depth, t, rest) {
  sub(/^[ \t\n]+/, "", s)
  if (substr(s, 1, 1) == "<") {
    i = index(s, ">")
    if (!i) return ""
    t = substr(s, 2, i - 2)
    rest = substr(s, i + 1)
  } else {
    depth = 0
    for (i = 1; i <= length(s); i++) {
      c = substr(s, i, 1)
      if (c == "(") depth++
      else if (c == ")" && depth == 0) break
      else if (c == ")") depth--
      else if (c == " " || c == "\t" || c == "\n") break
    }
    t = substr(s, 1, i - 1)
    rest = substr(s, i)
  }
  sub(/^[ \t\n]+/, "", rest)
  return rest ~ /^[)"\047(]/ ? t : ""
}
function flush(   s, at, p, head, t, n, k, lines) {
  if (buf == "") return
  s = no_code(buf)
  buf = ""
  for (at = 1; (p = index(substr(s, at), "](")) > 0; at += 2) {
    at += p - 1
    if (at > 1 && substr(s, at - 1, 1) == "\\") continue
    t = target(substr(s, at + 2))
    head = substr(s, 1, at)
    if (t != "") print first + gsub(/\n/, "", head) "\t" t
  }
  n = split(s, lines, "\n")
  for (k = 1; k <= n; k++) {
    if (lines[k] !~ /^ ? ? ?\[[^]^][^]]*\]:[ \t]*[^ \t]/) continue
    t = lines[k]
    sub(/^[^]]*\]:[ \t]*/, "", t)
    t = target(t ")")
    if (t != "") print first + k - 1 "\t" t
  }
}
{
  sub(/\r$/, "")
  bare = $0
  sub(/^([ \t]*>)*[ \t]*/, "", bare)
  sub(/^([-*+]|[0-9]+[.)])[ \t]+/, "", bare)
}
fence != "" {
  if (substr(bare, 1, 1) == fence && run_of(bare, 1, fence) >= size &&
      substr(bare, run_of(bare, 1, fence) + 1) ~ /^[ \t]*$/) fence = ""
  next
}
/^[ \t]*$/ { flush(); blank = 1; next }
(bare ~ /^```/ && bare !~ /^```+.*`/) || bare ~ /^~~~/ {
  flush()
  fence = substr(bare, 1, 1)
  size = run_of(bare, 1, fence)
  blank = 0
  next
}
/^(    |\t)/ && !list && (blank || indented) { indented = 1; blank = 0; next }
{
  indented = 0
  item = $0 ~ /^[ \t]*([-*+]|[0-9]+[.)])[ \t]/
  if (item) list = 1
  else if ($0 ~ /^#/ || (blank && $0 ~ /^[^ \t]/)) list = 0
  blank = 0
  # Item de lista, título, linha de tabela e citação abrem bloco próprio.
  if (item || alone || $0 ~ /^[ \t]*[#|>]/) flush()
  alone = $0 ~ /^[ \t]*[#|]/
  if (buf == "") { first = NR; buf = $0 } else buf = buf "\n" $0
}
END { flush() }
'

root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
json=0
layer=()
tmp=""

err() {
  printf 'ai-context-lint: erro: %s\n' "$1" >&2
}

emit() { # <texto>
  printf '%s\n' "$1" || {
    err "não foi possível escrever a saída"
    exit 2
  }
}

# Não deu para verificar: avisa, emite o item unverified no --json e sai 2.
# escolha do executor: os itens ok e unverified têm o id "ai-context-lint", e
# o unverified sai sozinho, sem os achados já vistos.
unverified() { # <motivo>
  local out
  err "$1"
  if [[ "$json" -eq 1 ]] && command -v jq > /dev/null; then
    out="$(jq -n --arg d "$1" '{schema: 1, exit: 2,
      items: [{id: "ai-context-lint", state: "unverified", detail: $d}]}')" && emit "$out"
  fi
  exit 2
}

# Resolve `.`, `..` e barra repetida só no texto, num caminho sem a / inicial.
normalize() { # <caminho>
  local IFS=/ part
  local -a parts=() out=()
  read -r -a parts <<< "$1"
  for part in "${parts[@]}"; do
    case "$part" in
      '' | .) ;;
      ..)
        if [[ ${#out[@]} -gt 0 && "${out[-1]}" != .. ]]; then
          unset 'out[-1]'
        else
          out+=(..)
        fi
        ;;
      *) out+=("$part") ;;
    esac
  done
  printf '%s' "${out[*]}"
}

# O argumento é um arquivo da camada deste repositório? Vale o arquivo
# apagado, e a pasta do repositório alcançada por link.
in_layer() { # <argumento>
  local path=$1 head tail="" real
  [[ "$path" == /* ]] || path="$PWD/$path"
  # Resolve pelo ancestral mais próximo que existe e dá para entrar.
  head=$path
  while [[ "$head" == */* ]]; do
    tail="${head##*/}${tail:+/$tail}"
    head="${head%/*}"
    if real="$(cd -P -- "${head:-/}" 2> /dev/null && pwd -P)"; then
      path="$real/$tail"
      break
    fi
  done
  path="/$(normalize "$path")"
  [[ "$path" == "$root"/* ]] || return 1
  case "${path#"$root"/}" in
    CLAUDE.md | AGENTS.md | .claude/rules/* | .ai/memory/*) return 0 ;;
    *) return 1 ;;
  esac
}

# Preenche layer com os arquivos da camada; o que não dá para ler sai 2.
load_layer() {
  local f top
  local -a all=()
  top="$(git -C "$root" rev-parse --show-toplevel 2> /dev/null)" || unverified "fora de um repositório git"
  [[ "$top" == "$root" ]] || unverified "a raiz do git não é a pasta do script"
  for f in .claude .claude/rules .ai .ai/memory; do
    [[ ! -d "$root/$f" || (-r "$root/$f" && -x "$root/$f") ]] || unverified "pasta ilegível: $f"
  done
  git -C "$root" ls-files -z -co --exclude-standard -- CLAUDE.md AGENTS.md .claude/rules .ai/memory \
    > "$tmp/list" 2> "$tmp/git.err" || unverified "git ls-files falhou"
  [[ ! -s "$tmp/git.err" ]] || unverified "git ls-files avisou: $(< "$tmp/git.err")"
  sort -zu "$tmp/list" > "$tmp/sorted" || unverified "sort falhou"
  mapfile -d '' -t all < "$tmp/sorted"
  for f in "${all[@]}"; do
    [[ -e "$root/$f" || -L "$root/$f" ]] || continue
    [[ -f "$root/$f" && -r "$root/$f" ]] || unverified "arquivo ilegível: $f"
    [[ "$f" != *[$'\t\n']* ]] || unverified "nome de arquivo com TAB ou quebra de linha"
    layer+=("$f")
  done
}

links() { # <arquivo>
  awk "$LINKS_AWK" < "$root/$1"
}

finding() { # <arquivo> <id> <linha> <texto>
  printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4"
}

# escolha do executor: a "linha no MEMORY.md" é um link para o arquivo (o
# nome solto não conta). Achado do arquivo inteiro sai na linha 1; o de
# tamanho, na primeira linha além do limite.
ctx1() {
  local f line target found
  local -A indexed=()
  if [[ -f "$root/$MEMORY" ]]; then
    found="$(links "$MEMORY")" || return 2
    while IFS=$'\t' read -r line target; do
      target="${target%%#*}"
      [[ -z "$target" ]] || indexed["$(normalize ".ai/memory/${target//%20/ }")"]=$line
    done <<< "$found"
  fi
  for f in "${layer[@]}"; do
    [[ "$f" == .ai/memory/* && "$f" != "$MEMORY" && -z "${indexed[$f]:-}" ]] || continue
    finding "$f" CTX-1 1 "memória órfã: sem link no MEMORY.md"
  done
}

# Acha o arquivo com mais de <limite> linhas; a última conta sem a quebra.
too_long() { # <arquivo> <id> <limite>
  local n
  [[ -f "$root/$1" ]] || return 0
  n="$(awk 'END { print NR }' < "$root/$1")" || return 2
  [[ "$n" -le "$3" ]] || finding "$1" "$2" "$(($3 + 1))" "$n linhas (limite $3)"
}

ctx2() {
  too_long "$MEMORY" CTX-2 "$MAX_INDEX"
}

ctx3() {
  too_long "$STATUS_FILE" CTX-3 "$MAX_STATUS"
}

ctx4() {
  local f status
  for f in "${layer[@]}"; do
    [[ "$f" == .claude/rules/*.md ]] || continue
    [[ " ${ALWAYS_ON[*]} " != *" ${f#.claude/rules/} "* ]] || continue
    status=0
    awk '{ sub(/\r$/, "") }
      NR == 1 { if ($0 != "---") exit; next }
      $0 == "---" { closed = 1; exit }
      /^paths:/ { paths = 1 }
      END { exit !(closed && paths) }' < "$root/$f" || status=$?
    case "$status" in
      0) ;;
      1) finding "$f" CTX-4 1 "regra sem paths: carrega sempre e não está em ALWAYS_ON" ;;
      *) return 2 ;;
    esac
  done
}

# Só o link relativo: URL (com esquema ou //), âncora e caminho absoluto
# ficam de fora. O que sai da raiz é achado, exista ou não na máquina.
ctx5() {
  local f found line target path inside
  for f in "${layer[@]}"; do
    [[ "$f" == *.md ]] || continue
    found="$(links "$f")" || return 2
    while IFS=$'\t' read -r line target; do
      path="${target%%#*}"
      # escolha do executor: o caminho que começa com / não é link relativo.
      [[ -n "$path" && "$path" != /* && ! "$path" =~ ^[A-Za-z][A-Za-z0-9+.-]*: ]] || continue
      path="${path//%20/ }"
      [[ "$f" != */* ]] || path="${f%/*}/$path"
      inside="$(normalize "$path")"
      [[ "$inside" != .. && "$inside" != ../* && -e "$root/$path" ]] ||
        finding "$f" CTX-5 "$line" "link morto: $target"
    done <<< "$found"
  done
}

# Um lugar só formata os achados, em texto ou em JSON.
report() { # <arquivo de achados>
  local out file id line text count=0
  if [[ "$json" -eq 1 ]]; then
    out="$(jq -R -n '[inputs | split("\t") | {id: "\(.[1]):\(.[0]):\(.[2])", state: "fail",
        label: .[1], detail: "linha \(.[2]): \(.[3:] | join("\t"))"}]
      | {schema: 1, exit: (if length == 0 then 0 else 1 end),
         items: (if length == 0 then [{id: "ai-context-lint", state: "ok"}] else . end)}' < "$1")" ||
      unverified "jq falhou"
    emit "$out"
    [[ ! -s "$1" ]] || exit 1
    return 0
  fi
  while IFS=$'\t' read -r file id line text; do
    emit "$file: [$id] linha $line: $text"
    count=$((count + 1))
  done < "$1"
  [[ "$count" -eq 0 ]] || exit 1
}

main() {
  local arg check relevant=0
  local -a files=()
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --json) json=1 ;;
      --)
        shift
        files+=("$@")
        break
        ;;
      -*) unverified "uso: ai-context-lint.sh [--json] [arquivo...]" ;;
      *) files+=("$1") ;;
    esac
    shift
  done
  for arg in "${files[@]}"; do
    ! in_layer "$arg" || relevant=1
  done
  [[ ${#files[@]} -eq 0 || "$relevant" -eq 1 ]] || exit 0
  command -v jq > /dev/null || unverified "jq ausente"
  tmp="$(mktemp -d)" || unverified "mktemp falhou"
  trap 'rm -rf -- "$tmp"' EXIT
  load_layer
  : > "$tmp/raw"
  for check in ctx1 ctx2 ctx3 ctx4 ctx5; do
    "$check" >> "$tmp/raw" || unverified "$check não terminou"
  done
  sort -t $'\t' -k1,1 -k3,3n -k2,2 "$tmp/raw" > "$tmp/findings" || unverified "sort falhou"
  report "$tmp/findings"
}

main "$@"
