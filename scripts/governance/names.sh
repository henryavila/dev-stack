#!/usr/bin/env bash
# R4 do check-governance.sh: nome de check obrigatório usado por outro job.
# Biblioteca carregada pelo check-governance.sh (código da main); só define
# funções e usa o estado dele (RAW_*, MERGED, GOV_DIR, GATE_*, VERIFIER_*).

# R4: nenhum workflow fora do governance.yml tem job com o id de um check dos
# verificadores, nem name: de job cujo valor contenha esse nome (sem caixa);
# o nome gate (D05-90) vale em todo workflow, como palavra inteira, salvo no
# job gate do ci.yml. Comentário, comando e o name: do workflow ou de passo
# não contam. O name: de job com ${{ }} vira outro nome na hora de rodar e é
# recusado em todo workflow. Num workflow novo ou alterado, a forma de YAML
# que o name-values.awk não lê (jobs ou job em fluxo, name: em bloco, entre
# outras) é recusada.
rule_homonym() {
  local files f i
  local -A changed=()
  for i in "${!RAW_PATH[@]}"; do
    changed["${RAW_PATH[i]}"]=1
  done
  files="$(workflows_at "$MERGED")"
  while IFS= read -r f; do
    is_workflow "$f" || continue
    homonyms_in "$f" "${changed[$f]:-}"
  done <<< "$files"
}

# O job <id> do <workflow> pode usar o nome reservado <check>.
reserved_ok() { # <workflow> <id> <check>
  [ "$3" = "$GATE_CHECK" ] && [ "$1" = "$GATE_WORKFLOW" ] && [ "$2" = "$GATE_CHECK" ]
}

# O name: <valor> (em minúsculas) usa o <check>: o gate como palavra inteira
# (aggregate e gateway não), os verificadores em qualquer lugar do valor.
uses_check() { # <valor> <check>
  if [ "$2" = "$GATE_CHECK" ]; then
    [[ "$1" =~ (^|[^a-z0-9])gate([^a-z0-9_]|$) ]]
  else
    [[ "$1" == *"$2"* ]]
  fi
}

homonyms_in() { # <workflow> <alterado (vazio se não)>
  local f="$1" c id v line ids out unsupported=""
  local -a reserved=("$GATE_CHECK")
  local -A hit=()
  [ "$f" = "$VERIFIER_WORKFLOW" ] || reserved+=("${VERIFIER_CHECKS[@]}")
  ids="$(job_ids "$MERGED" "$f")"
  while IFS= read -r id; do
    for c in "${reserved[@]}"; do
      [ -z "$id" ] || [ "${id,,}" != "$c" ] || reserved_ok "$f" "$id" "$c" || hit[$c]=1
    done
  done <<< "$ids"
  # Fora de <(...): uma falha do awk cai no trap ERR (sai 2). LC_ALL=C: o
  # awk procura NEL, U+2028 e U+2029 byte a byte.
  out="$(blob_of "$MERGED" "$f" | LC_ALL=C awk -v q="'" -f "$GOV_DIR/name-values.awk")"
  while IFS= read -r line; do
    case "$line" in
      'n '*)
        line="${line#n }" id="${line%% *}" v="${line#* }"
        for c in "${reserved[@]}"; do
          ! uses_check "${v,,}" "$c" || reserved_ok "$f" "$id" "$c" || hit[$c]=1
        done
        [[ "$v" != *"\${{"* ]] ||
          refuse job-homonimo "$(show "$f"): o name: do job '$(show "$id")' é calculado (\${{ }})"
        ;;
      'u '*) unsupported="${unsupported:-${line#u }}" ;;
    esac
  done <<< "$out"
  if [ -n "$unsupported" ] && [ -n "$2" ]; then
    refuse yaml-nao-suportado "$(show "$f"): $unsupported; o R4 não lê essa forma de YAML"
  fi
  for c in "${reserved[@]}"; do
    [ -z "${hit[$c]:-}" ] ||
      refuse job-homonimo "$(show "$f") usa o nome reservado '$c' de um check obrigatório"
  done
}
