#!/usr/bin/env bash
# Comando único do gate. O hook (scripts/hooks/) e a CI chamam este mesmo
# script. Todos os passos rodam, mesmo que um falhe; no fim sai com:
#   2 se algum passo saiu com código fora de 0 e 1 (ou faltou verificador ou
#     ferramenta): nada garante que o passo verificou;
#   1 se algum passo achou violação;
#   0 se todos passaram.
# Não escreve nada no repositório.
set -euo pipefail
unset CDPATH
# Dentro de um hook o git exporta GIT_DIR e GIT_INDEX_FILE (absolutos numa
# worktree ligada). Repassados, os git dos testes de scripts/ agiriam sobre
# este repositório em vez dos temporários deles.
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY \
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_PREFIX GIT_NAMESPACE

# Os verificadores ficam ao lado deste script: os testes copiam o gate.sh
# para um repositório temporário com verificadores falsos.
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
CHECKS=(check-terms.sh check-limits.sh check-coverage.sh check-nongoals.sh)

root=""
tools=""
go_pkgs=""
go_status=0
step_names=()
step_codes=()

err() {
  printf 'gate: erro: %s\n' "$1" >&2
}

# Passo que já se sabe incompleto: só devolve o código.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
failed() { # <código>
  return "$1"
}

# Roda um passo: imprime "== nome", roda o comando e imprime o resultado.
# O comando nunca derruba o gate: o código dele só é registrado.
run_step() { # <nome> <comando...>
  local name=$1 status=0
  shift
  printf '== %s\n' "$name"
  "$@" || status=$?
  printf -- '-- %s: código %d\n' "$name" "$status"
  step_names+=("$name")
  step_codes+=("$status")
}

# Ferramenta fixada em <raiz>/.tools/bin; ausente é passo incompleto (2).
need_tool() { # <nome>
  if [[ ! -x "$tools/$1" ]]; then
    err "ferramenta ausente: .tools/bin/$1; 'bash scripts/tools.sh' a instala"
    return 2
  fi
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
check_step() { # <verificador>
  local path="$script_dir/$1"
  if [[ ! -f "$path" ]]; then
    err "verificador ausente: scripts/$1"
    return 2
  fi
  bash "$path"
}

# Lista, separada por NUL, os arquivos rastreados que casam com os pathspecs.
tracked() { # <arquivo de saída> <pathspec...>
  local out=$1
  shift
  if ! git ls-files -z -- "$@" > "$out"; then
    err "git ls-files falhou; a lista de arquivos rastreados não é confiável"
    return 2
  fi
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
shellcheck_step() {
  local list status=0
  local -a files=()
  need_tool shellcheck || return 2
  list="$(mktemp)"
  tracked "$list" ':(glob)**/*.sh' ':(glob)scripts/hooks/*' || status=$?
  if [[ "$status" -eq 0 ]]; then
    mapfile -d '' -t files < <(sort -zu "$list")
  fi
  rm -f "$list"
  [[ "$status" -eq 0 ]] || return "$status"
  if [[ ${#files[@]} -eq 0 ]]; then
    echo "nenhum arquivo shell rastreado"
    return 0
  fi
  "$tools/shellcheck" -- "${files[@]}"
}

test_steps() {
  local list f status=0
  local -a files=()
  list="$(mktemp)"
  tracked "$list" ':(glob)scripts/*_test.sh' || status=$?
  if [[ "$status" -eq 0 ]]; then
    mapfile -d '' -t files < "$list"
  fi
  rm -f "$list"
  if [[ "$status" -ne 0 ]]; then
    run_step "testes de scripts" failed "$status"
    return 0
  fi
  for f in "${files[@]}"; do
    run_step "teste $f" bash "$f"
  done
}

# Descobre uma vez os pacotes Go do módulo; os três passos Go usam o resultado.
list_go_packages() {
  local errfile
  if ! need_tool go; then
    go_status=2
    return 0
  fi
  if [[ ! -f "$root/go.mod" ]]; then
    err "go.mod ausente na raiz do repositório"
    go_status=2
    return 0
  fi
  errfile="$(mktemp)"
  go_pkgs="$("$tools/go" list ./... 2> "$errfile")" || go_status=$?
  if [[ "$go_status" -ne 0 ]]; then
    cat "$errfile" >&2
    err "go list falhou (código $go_status)"
    go_status=2
  fi
  rm -f "$errfile"
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
go_step() { # <ferramenta> <argumentos...>
  local tool=$1
  shift
  [[ "$go_status" -eq 0 ]] || return "$go_status"
  if [[ -z "$go_pkgs" ]]; then
    echo "sem pacotes Go"
    return 0
  fi
  need_tool "$tool" || return 2
  "$tools/$tool" "$@"
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
lint_step() {
  if [[ ! -f "$root/.golangci.yml" ]]; then
    err ".golangci.yml ausente na raiz do repositório"
    return 2
  fi
  go_step golangci-lint run --config "$root/.golangci.yml" ./...
}

summary() {
  local i final=0 code
  echo "== resumo"
  for i in "${!step_names[@]}"; do
    code=${step_codes[$i]}
    printf 'resumo: %s: %d\n' "${step_names[$i]}" "$code"
    if [[ "$code" -ne 0 && "$code" -ne 1 ]]; then
      final=2
    elif [[ "$code" -eq 1 && "$final" -eq 0 ]]; then
      final=1
    fi
  done
  printf 'gate: código %d\n' "$final"
  return "$final"
}

main() {
  local c final=0
  if ! root="$(git rev-parse --show-toplevel 2>/dev/null)"; then
    err "não é um repositório git; nada foi verificado"
    exit 2
  fi
  cd -- "$root"
  tools="$root/.tools/bin"
  # Go e golangci-lint usam só o toolchain fixado, sem baixar outro.
  export PATH="$tools:$PATH" GOTOOLCHAIN=local

  for c in "${CHECKS[@]}"; do
    run_step "$c" check_step "$c"
  done
  run_step shellcheck shellcheck_step
  test_steps
  list_go_packages
  run_step "go vet" go_step go vet ./...
  run_step "go test" go_step go test ./...
  run_step golangci-lint lint_step
  summary || final=$?
  exit "$final"
}

main "$@"
