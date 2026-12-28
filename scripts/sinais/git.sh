#!/usr/bin/env bash
# Os sinais do scripts/sinais.sh que saem do git. Biblioteca carregada por
# `source`; usa row, judge, unmeasured, work, today_day e history do sinais.sh.

# Do sinais.sh; o declare não muda o valor.
declare -g work today_day history

git_ro() {
  git --no-pager -c log.showSignature=false -c core.fsmonitor=false -c core.hooksPath=/dev/null "$@"
}

# Grava em $work/commits "<sha> <dia> <assunto>" de cada commit que não é
# merge. history fica com o motivo quando o git não dá a história inteira.
load_history() {
  local shallow
  shallow="$(git_ro rev-parse --is-shallow-repository 2> /dev/null)" || shallow=""
  if [[ "$shallow" != false ]]; then
    history="clone raso ou sem git"
    return 0
  fi
  git_ro log --no-merges --format='%H%x09%ct%x09%s' HEAD 2> /dev/null |
    awk -F '\t' 'BEGIN { OFS = "\t" } { $2 = int($2 / 86400); print }' > "$work/commits" ||
    history="o git log falhou"
}

# Os commits dos últimos <n> dias, na mesma forma.
window() { # <n>
  awk -F '\t' -v t="$today_day" -v n="$1" '$2 <= t && t - $2 < n' "$work/commits"
}

is_type() { # <tipo> <assunto>
  local re="^$1(\([^)]*\))?!?:"
  [[ "$2" =~ $re ]]
}

# Caminhos que o commit mexe, separados por NUL.
paths_of() { # <sha>
  git_ro diff-tree --no-commit-id --name-only -r --no-renames --root -z "$1"
}

signal_fix() {
  local limit='> 40% em 30 dias' sha day subject total=0 fix=0
  [[ -z "$history" ]] || { unmeasured fix-30d "$limit" "$history"; return; }
  while IFS=$'\t' read -r sha day subject; do
    total=$((total + 1))
    ! is_type fix "$subject" || fix=$((fix + 1))
  done < <(window 30)
  judge fix-30d "$fix de $total commit(s) são fix" "$limit" $((fix * 100 > total * 40))
}

signal_files() {
  local limit='>= 5 arquivos, 3 fix cada, em 7 dias' sha day subject entry n=0
  [[ -z "$history" ]] || { unmeasured arquivo-corrigido-3x "$limit" "$history"; return; }
  : > "$work/fixed"
  while IFS=$'\t' read -r sha day subject; do
    is_type fix "$subject" || continue
    paths_of "$sha" >> "$work/fixed" ||
      { unmeasured arquivo-corrigido-3x "$limit" 'o git diff-tree falhou'; return; }
  done < <(window 7)
  while IFS= read -r -d '' entry; do
    read -r day _ <<< "$entry"
    [[ "$day" -lt 3 ]] || n=$((n + 1))
  done < <(sort -z "$work/fixed" | uniq -z -c)
  judge arquivo-corrigido-3x "$n arquivo(s)" "$limit" $((n >= 5))
}

# Linhas somadas menos apagadas desde a main de antes da janela de 7 dias.
net_growth() {
  local base
  base="$(git_ro rev-list -1 --first-parent --before="@$(((today_day - 6) * 86400 - 1))" HEAD)" || return 1
  [[ -n "$base" ]] || base="$(git_ro hash-object -t tree /dev/null)" || return 1
  git_ro diff --numstat --no-renames --no-ext-diff --no-textconv "$base" HEAD |
    awk -F '\t' '$1 != "-" { n += $1 - $2 } END { print n + 0 }'
}

# O núcleo como o scripts/check-limits.sh o conta.
core_lines() {
  local f
  git_ro ls-files -z -- 'internal/*.go' > "$work/go" || return 1
  while IFS= read -r -d '' f; do
    [[ "$f" != *_test.go && "$f" != internal/testkit/* && -f "$f" && ! -L "$f" ]] || continue
    awk 'BEGIN { g = "^// Code generated .* DO NOT EDIT\\.$" }
      !seen && !/^[ \t\r]*$/ && !/^\/\/go:build/ { seen = 1; sub(/\r$/, ""); if ($0 ~ g) exit }
      { n++ } END { print n + 0 }' < "$f" || return 1
  done < "$work/go" | awk '{ n += $1 } END { print n + 0 }'
}

signal_growth() {
  local limit='> 5000 linhas na semana ou núcleo > 15000' grown core
  [[ -z "$history" ]] || { unmeasured crescimento "$limit" "$history"; return; }
  if ! grown="$(net_growth)" || ! core="$(core_lines)"; then
    unmeasured crescimento "$limit" 'o git falhou'
    return
  fi
  judge crescimento "$grown linhas na semana, núcleo $core" "$limit" $((grown > 5000 || core > 15000))
}

# 0 se o commit só mexe em docs ou plano.
only_docs() { # <sha>
  local path any=1
  while IFS= read -r -d '' path; do
    case "$path" in
      docs/* | .ai/* | .claude/* | *.md) any=0 ;;
      *) return 1 ;;
    esac
  done < <(paths_of "$1")
  return "$any"
}

signal_docs() {
  local limit='> 50% em 30 dias' sha day subject total=0 docs=0
  [[ -z "$history" ]] || { unmeasured commits-so-docs "$limit" "$history"; return; }
  while IFS=$'\t' read -r sha day subject; do
    total=$((total + 1))
    ! only_docs "$sha" || docs=$((docs + 1))
  done < <(window 30)
  judge commits-so-docs "$docs de $total commit(s) são só de docs" "$limit" $((docs * 100 > total * 50))
}

signal_busy_day() {
  local limit='> 30 commits num dia sem e2e verde no dia, últimos 7 dias'
  local n day most=0 bad=0 found
  [[ -z "$history" ]] || { unmeasured commits-num-dia "$limit" "$history"; return; }
  while read -r n day; do
    [[ "$n" -le "$most" ]] || most=$n
    [[ "$n" -gt 30 ]] || continue
    found="$(green_on "$(date -u -d "@$((day * 86400))" +%F)")" ||
      { unmeasured commits-num-dia "$limit" 'a API não respondeu'; return; }
    [[ "$found" -gt 0 ]] || bad=$((bad + 1))
  done < <(window 7 | cut -f 2 | sort | uniq -c)
  judge commits-num-dia "maior dia com $most commit(s), $bad dia(s) sem e2e verde" "$limit" $((bad > 0))
}

# O id do trailer Entrega do commit, só se for D<n> ou avulso.
delivery_of() { # <sha>
  local line
  while IFS= read -r line; do
    [[ "$line" =~ ^Entrega:\ (D[0-9]+|avulso)$ ]] || continue
    printf '%s\n' "${BASH_REMATCH[1]}"
    return 0
  done < <(git_ro log -1 --format=%B "$1" | git_ro interpret-trailers --parse --no-divider)
}

signal_cost() {
  local limit='>= 1 entrega com mais fix que feat em 30 dias' sha day subject id
  local total=0 without=0 n=0 names=""
  local -A fix=() feat=()
  [[ -z "$history" ]] || { unmeasured custo-por-entrega "$limit" "$history"; return; }
  while IFS=$'\t' read -r sha day subject; do
    total=$((total + 1))
    id="$(delivery_of "$sha")"
    [[ -n "$id" ]] || { without=$((without + 1)); continue; }
    [[ "$id" != avulso ]] || continue
    ! is_type fix "$subject" || fix[$id]=$((${fix[$id]:-0} + 1))
    ! is_type feat "$subject" || feat[$id]=$((${feat[$id]:-0} + 1))
  done < <(window 30)
  if [[ $((without * 2)) -gt "$total" ]]; then
    unmeasured custo-por-entrega "$limit" "$without de $total commit(s) sem o trailer Entrega"
    return
  fi
  for id in "${!fix[@]}"; do
    [[ "${fix[$id]}" -gt "${feat[$id]:-0}" ]] || continue
    n=$((n + 1))
    names+=" $id"
  done
  judge custo-por-entrega "$n entrega(s)${names:+:$names}; $without de $total sem trailer" "$limit" $((n > 0))
}
