#!/usr/bin/env bash
# Hook pós-edição do Claude Code (ADR 0013), ligado em .claude/settings.json:
# lê o JSON do PostToolUse no stdin e roda o ai-context-lint.sh e o
# adversarial-review.sh com o arquivo editado.
#
# Os códigos são os do Claude Code, não os do gate:
#   2 achado; o texto vai para o stderr, que o Claude Code devolve ao agente;
#   1 não verificado (JSON inválido, jq ausente, verificador que saiu 2): uma
#     linha no stderr por motivo, que só avisa a pessoa;
#   0 limpo, ou arquivo fora do repositório, sem saída.
set -euo pipefail
unset CDPATH

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd -- "$script_dir/.." && pwd -P)"
found=0
skipped=0

warn() { # <motivo>
  printf 'ai-hook: não verificado: %s\n' "${1//$'\n'/; }" >&2
}

# Vale o caminho como está escrito e o resolvido: a pasta do repositório pode
# vir por link, e um link do repositório pode apontar para fora.
in_repo() { # <arquivo>
  local literal real
  literal="$(realpath -ms -- "$1")" && real="$(realpath -m -- "$1")" || return 2
  [[ "$literal" == "$root"/* || "$real" == "$root"/* ]]
}

# Achado é código 1 com uma linha `caminho: [id] linha N: texto`; código 1 sem
# ela é um verificador que quebrou.
run_check() { # <verificador> <arquivo>
  local out status=0 re=': \[[A-Z]+-[0-9]+\] linha [0-9]+: '
  out="$(bash "$script_dir/$1" -- "$2" < /dev/null 2>&1)" || status=$?
  if [[ "$status" -eq 1 && "$out" =~ $re ]]; then
    printf '%s\n' "$out" >&2
    found=1
  elif [[ "$status" -ne 0 ]]; then
    warn "$1 (código $status): $out"
    skipped=1
  fi
}

main() {
  local file status=0
  command -v jq > /dev/null || { warn "jq ausente"; exit 1; }
  file="$(jq -er '.tool_input.file_path // .tool_input.notebook_path | strings | select(. != "")' \
    2> /dev/null)" || { warn "JSON do stdin inválido ou sem o caminho do arquivo"; exit 1; }
  in_repo "$file" || status=$?
  case "$status" in
    0) ;;
    1) exit 0 ;;
    *) warn "caminho ilegível: $file"; exit 1 ;;
  esac
  run_check ai-context-lint.sh "$file"
  run_check adversarial-review.sh "$file"
  [[ "$found" -eq 0 ]] || exit 2
  [[ "$skipped" -eq 0 ]] || exit 1
}

main
