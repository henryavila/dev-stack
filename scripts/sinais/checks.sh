#!/usr/bin/env bash
# Os sinais do scripts/sinais.sh que chamam os verificadores do gate.
# Biblioteca carregada por `source`; usa judge, unmeasured, script_dir, root,
# work, today_day, history e git_ro.

# Do sinais.sh; o declare não muda o valor.
declare -g script_dir root work today_day history

# Cada entrada na main (first-parent) contra o pai dela: um ADR de outra
# entrada não vale. As outras recusas do verificador são ignoradas.
signal_structure() {
  local limit='qualquer ocorrência, entradas de 30 dias' sha parent ct out status n=0 total=0
  [[ -z "$history" ]] || { unmeasured estrutura-sem-adr "$limit" "$history"; return; }
  git_ro log --first-parent --format='%H %ct %P' HEAD > "$work/first" ||
    { unmeasured estrutura-sem-adr "$limit" 'o git log falhou'; return; }
  while read -r sha ct parent _; do
    [[ -n "$parent" && $((ct / 86400)) -le "$today_day" && $((today_day - ct / 86400)) -lt 30 ]] ||
      continue
    total=$((total + 1))
    status=0
    out="$(bash "$script_dir/check-governance.sh" --repo "$root" --base "$parent" --head "$sha" \
      2> /dev/null)" || status=$?
    if [[ "$status" -gt 1 ]]; then
      unmeasured estrutura-sem-adr "$limit" "o check-governance.sh saiu $status"
      return
    fi
    [[ $'\n'"$out" != *$'\nestrutura-sem-adr:'* ]] || n=$((n + 1))
  done < "$work/first"
  judge estrutura-sem-adr "$n de $total entrada(s) na main" "$limit" $((n > 0))
}

# O L-TXT do check-shell-lints.sh só lê teste de shell: a medida é só deles, e
# o teste em Go fica fora.
signal_static() {
  local name=testes-estaticos-shell limit='> 5% dos arquivos de teste de shell'
  local out status=0 line bad total
  local -A seen=()
  out="$(bash "$script_dir/check-shell-lints.sh" 2> /dev/null)" || status=$?
  if [[ "$status" -gt 1 ]]; then
    unmeasured "$name" "$limit" "o check-shell-lints.sh saiu $status"
    return
  fi
  while IFS= read -r line; do
    [[ "$line" =~ ^(scripts/[^/:]*_test\.sh):[0-9]+:\ \[L-TXT\] ]] || continue
    seen["${BASH_REMATCH[1]}"]=1
  done <<< "$out"
  bad=${#seen[@]}
  total="$(git_ro ls-files -- ':(glob)scripts/*_test.sh' | grep -c .)"
  if [[ "$total" -eq 0 ]]; then
    unmeasured "$name" "$limit" 'nenhum arquivo de teste de shell'
    return
  fi
  judge "$name" "$bad de $total arquivo(s) de teste de shell" "$limit" $((bad * 100 > total * 5))
}
