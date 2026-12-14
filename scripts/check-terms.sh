#!/usr/bin/env bash
# Verifica termos proibidos em todo arquivo rastreado pelo git.
# Nunca imprime um termo: só caminho, linha e o total.
set -euo pipefail

terms_tmp=""

cleanup() {
  if [ -n "$terms_tmp" ]; then
    rm -f "$terms_tmp"
  fi
}
trap cleanup EXIT

fail_closed() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  exit 2
}

# Lê termos do stdin, tira espaços das pontas, ignora vazios e comentários,
# e grava um por linha no arquivo $1.
load_terms() {
  local dest="$1" line
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    case "$line" in
      '' | '#'*) continue ;;
    esac
    printf '%s\n' "$line" >> "$dest"
  done
}

main() {
  local terms_file source root path display term line_match
  local out status count=0
  local -a terms=() tracked=()

  terms_tmp="$(umask 077 && mktemp "${TMPDIR:-/tmp}/check-terms.XXXXXX")"

  if [ -n "${FORBIDDEN_TERMS:-}" ]; then
    source="FORBIDDEN_TERMS"
    load_terms "$terms_tmp" <<< "$FORBIDDEN_TERMS"
  else
    terms_file="${DEVSTACK_FORBIDDEN_TERMS:-${HOME:-}/.config/devstack-dev/forbidden-terms.txt}"
    source="$terms_file"
    if [ ! -f "$terms_file" ] || [ ! -r "$terms_file" ]; then
      fail_closed "lista de termos proibidos ilegível em '$source' (defina FORBIDDEN_TERMS ou DEVSTACK_FORBIDDEN_TERMS)"
    fi
    load_terms "$terms_tmp" < "$terms_file"
  fi

  if [ ! -s "$terms_tmp" ]; then
    fail_closed "nenhum termo válido em '$source'"
  fi
  mapfile -t terms < "$terms_tmp"

  if ! git rev-parse --is-inside-work-tree > /dev/null 2>&1; then
    fail_closed "não é um repositório git; não há arquivos rastreados para verificar"
  fi
  root="$(git rev-parse --show-toplevel)"
  mapfile -d '' -t tracked < <(git -C "$root" ls-files -z)

  for path in "${tracked[@]}"; do
    display="$path"
    if grep -F -i -q -f "$terms_tmp" <<< "$path"; then
      # O caminho exibido nunca carrega o termo: cada termo vira ***.
      shopt -s nocasematch
      for term in "${terms[@]}"; do
        display="${display//"$term"/***}"
      done
      shopt -u nocasematch
      if grep -F -i -q -f "$terms_tmp" <<< "$display"; then
        display="***"
      fi
      printf '%s: caminho contém termo proibido\n' "$display"
      count=$((count + 1))
    fi

    out=""
    status=0
    out="$(grep -a -F -i -n -o -f "$terms_tmp" -- "$root/$path" 2> /dev/null)" || status=$?
    if [ "$status" -eq 2 ]; then
      fail_closed "não foi possível ler '$display'"
    fi
    if [ -n "$out" ]; then
      while IFS= read -r line_match; do
        printf '%s:%s: termo proibido\n' "$display" "${line_match%%:*}"
        count=$((count + 1))
      done <<< "$out"
    fi
  done

  printf 'total: %d ocorrência(s)\n' "$count" >&2
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
