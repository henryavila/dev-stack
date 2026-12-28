#!/usr/bin/env bash
# Os sinais do scripts/sinais.sh que saem do git. Biblioteca carregada por
# `source`; usa row, judge, unmeasured, work, today_day e history do sinais.sh.

# Do sinais.sh; o declare não muda o valor.
declare -g script_dir work today_day history

git_ro() {
  git --no-pager -c log.showSignature=false -c core.fsmonitor=false -c core.hooksPath=/dev/null "$@"
}

# Grava em $work/commits "<sha> <dia> <dia da entrada> <assunto>" de cada commit
# que não é merge. O dia é o do committer; a entrada é o dia do primeiro commit
# da cadeia first-parent do HEAD que o trouxe. history fica com o motivo quando
# o git não dá a história inteira.
load_history() {
  local shallow
  shallow="$(git_ro rev-parse --is-shallow-repository 2> /dev/null)" || shallow=""
  if [[ "$shallow" != false ]]; then
    history="clone raso ou sem git"
    return 0
  fi
  git_ro log --format='%H%x09%ct%x09%P%x09%s' HEAD 2> /dev/null | awk -F '\t' '
    { id[NR] = $1; ct[$1] = int($2 / 86400); par[$1] = $3; subject[$1] = $4 }
    END {
      for (c = id[1]; c != ""; c = p[1]) { chain[++n] = c; delete p; split(par[c], p, " ") }
      for (i = n; i >= 1; i--) {
        top = 0
        stack[++top] = chain[i]
        while (top > 0) {
          x = stack[top--]
          if (x in arrived || !(x in ct)) continue
          arrived[x] = ct[chain[i]]
          m = split(par[x], q, " ")
          for (j = 1; j <= m; j++) stack[++top] = q[j]
        }
      }
      for (i = 1; i <= NR; i++) {
        x = id[i]
        if (split(par[x], q, " ") < 2) printf "%s\t%d\t%d\t%s\n", x, ct[x], arrived[x], subject[x]
      }
    }' > "$work/commits" || history="o git log falhou"
}

# Os commits com data nos <n> dias até hoje, inclusive.
window() { # <n>
  awk -F '\t' -v t="$today_day" -v n="$1" '$2 <= t && t - $2 < n' "$work/commits"
}

# Os que entraram na main nos 7 dias completos antes de hoje.
week() {
  awk -F '\t' -v t="$today_day" '$3 < t && t - $3 <= 7' "$work/commits"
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
  local limit='> 40% em 30 dias' sha subject total=0 fix=0
  [[ -z "$history" ]] || { unmeasured fix-30d "$limit" "$history"; return; }
  while IFS=$'\t' read -r sha _ _ subject; do
    total=$((total + 1))
    ! is_type fix "$subject" || fix=$((fix + 1))
  done < <(window 30)
  judge fix-30d "$fix de $total commit(s) são fix" "$limit" $((fix * 100 > total * 40))
}

signal_files() {
  local limit='>= 5 arquivos, 3 fix cada, em 7 dias' sha subject entry n=0 count
  [[ -z "$history" ]] || { unmeasured arquivo-corrigido-3x "$limit" "$history"; return; }
  : > "$work/fixed"
  while IFS=$'\t' read -r sha _ _ subject; do
    is_type fix "$subject" || continue
    paths_of "$sha" >> "$work/fixed" ||
      { unmeasured arquivo-corrigido-3x "$limit" 'o git diff-tree falhou'; return; }
  done < <(week)
  while IFS= read -r -d '' entry; do
    read -r count _ <<< "$entry"
    [[ "$count" -lt 3 ]] || n=$((n + 1))
  done < <(sort -z "$work/fixed" | uniq -z -c)
  judge arquivo-corrigido-3x "$n arquivo(s)" "$limit" $((n >= 5))
}

# O último commit da main antes do dia <dia>, ou a árvore vazia.
main_before() { # <dia desde 1970>
  local sha
  sha="$(git_ro rev-list -1 --first-parent --before="@$(($1 * 86400 - 1))" HEAD)" || return 1
  [[ -n "$sha" ]] || sha="$(git_ro hash-object -t tree /dev/null)" || return 1
  printf '%s\n' "$sha"
}

# Linhas somadas menos apagadas na main nos 7 dias completos antes de hoje.
net_growth() {
  local from to
  from="$(main_before $((today_day - 7)))" && to="$(main_before "$today_day")" || return 1
  git_ro diff --numstat --no-renames --no-ext-diff --no-textconv "$from" "$to" |
    awk -F '\t' '$1 != "-" { n += $1 - $2 } END { print n + 0 }'
}

# O núcleo como o scripts/check-limits.sh o conta: linhas e cabeçalho de gerado
# saem do mesmo programa, o limits/measure.awk.
core_lines() {
  local f out n=0
  git_ro ls-files -z -- 'internal/*.go' > "$work/go" || return 1
  while IFS= read -r -d '' f; do
    [[ "$f" != *_test.go && "$f" != internal/testkit/* && -f "$f" && ! -L "$f" ]] || continue
    out="$(awk -v KIND=go -v MAXF=60 -f "$script_dir/limits/measure.awk" < "$f")" || return 1
    [[ $'\n'"$out"$'\n' != *$'\nG\n'* ]] || continue
    [[ "$out" =~ ^L$'\t'([0-9]+) ]] || return 1
    n=$((n + BASH_REMATCH[1]))
  done < "$work/go"
  printf '%d\n' "$n"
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

# 0 se o commit só mexe em docs ou plano, 1 se não, 2 se não deu para ler.
only_docs() { # <sha>
  local path any=1
  paths_of "$1" > "$work/paths" 2> /dev/null || return 2
  while IFS= read -r -d '' path; do
    case "$path" in
      docs/* | .ai/* | .claude/* | *.md) any=0 ;;
      *) return 1 ;;
    esac
  done < "$work/paths"
  return "$any"
}

signal_docs() {
  local limit='> 50% em 30 dias' sha subject total=0 docs=0 status
  [[ -z "$history" ]] || { unmeasured commits-so-docs "$limit" "$history"; return; }
  while IFS=$'\t' read -r sha _ _ subject; do
    total=$((total + 1))
    status=0
    only_docs "$sha" || status=$?
    [[ "$status" -ne 2 ]] || { unmeasured commits-so-docs "$limit" 'o git diff-tree falhou'; return; }
    [[ "$status" -ne 0 ]] || docs=$((docs + 1))
  done < <(window 30)
  judge commits-so-docs "$docs de $total commit(s) são só de docs" "$limit" $((docs * 100 > total * 50))
}

# Os dias (do committer) com commit que entrou na semana, cada um com todos os
# commits daquele dia: "<commits> <dia>".
week_days() {
  awk -F '\t' -v t="$today_day" '{ n[$2]++ } $3 < t && t - $3 <= 7 { seen[$2] = 1 }
    END { for (d in seen) print n[d], d }' "$work/commits"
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
  done < <(week_days)
  judge commits-num-dia "maior dia com $most commit(s), $bad dia(s) sem e2e verde" "$limit" $((bad > 0))
}

# A data de início do trailer Entrega, do único lugar que a tem.
trailer_since() {
  local line
  while IFS= read -r line; do
    [[ "$line" =~ ^trailer_since=([0-9TZ:-]+)$ ]] || continue
    printf '%s\n' "${BASH_REMATCH[1]}"
    return 0
  done 2> /dev/null < "$script_dir/check-trailer.sh"
  return 1
}

# O id do trailer Entrega da mensagem do stdin, como o check-trailer.sh o
# aceita: um só, na forma certa; senão nada. Sem a configuração de ninguém: trailer.* mudaria o
# que é lido.
delivery_of() {
  local line value="" count=0
  while IFS= read -r line; do
    [[ "${line,,}" == entrega:* ]] || continue
    count=$((count + 1))
    value=$line
  done < <(env -u GIT_CONFIG_COUNT -u GIT_CONFIG_PARAMETERS GIT_CONFIG_NOSYSTEM=1 \
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null \
    git -C / interpret-trailers --parse --no-divider)
  [[ "$count" -eq 1 && "$value" =~ ^Entrega:\ (D[0-9]{2}|M[0-9]-[0-9]{2}|avulso)$ ]] || return 0
  printf '%s\n' "${BASH_REMATCH[1]}"
}

signal_cost() {
  local limit='>= 1 entrega com mais fix que feat em 30 dias' sha subject id body
  local since start total=0 without=0 n=0 names=""
  local -A fix=() feat=()
  [[ -z "$history" ]] || { unmeasured custo-por-entrega "$limit" "$history"; return; }
  if ! since="$(trailer_since)" || ! start="$(date -u -d "$since" +%s 2> /dev/null)"; then
    unmeasured custo-por-entrega "$limit" 'a data do trailer não foi lida'
    return
  fi
  while IFS=$'\t' read -r sha _ _ subject; do
    body="$(git_ro log -1 --format=%ct%n%B "$sha")" ||
      { unmeasured custo-por-entrega "$limit" 'o git log falhou'; return; }
    [[ "${body%%$'\n'*}" -ge "$start" ]] || continue
    total=$((total + 1))
    id="$(delivery_of <<< "${body#*$'\n'}")"
    [[ -n "$id" ]] || { without=$((without + 1)); continue; }
    [[ "$id" != avulso ]] || continue
    ! is_type fix "$subject" || fix[$id]=$((${fix[$id]:-0} + 1))
    ! is_type feat "$subject" || feat[$id]=$((${feat[$id]:-0} + 1))
  done < <(window 30)
  if [[ "$total" -eq 0 ]]; then
    judge custo-por-entrega "nenhum commit depois de ${since%T*}" "$limit" 0
    return
  fi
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
