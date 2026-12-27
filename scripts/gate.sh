#!/usr/bin/env bash
# Comando único do gate. O hook (scripts/hooks/) e a CI chamam este mesmo
# script. Todos os passos rodam, mesmo que um falhe; no fim sai com:
#   2 se algum passo saiu com código fora de 0 e 1 (ou faltou verificador ou
#     ferramenta): nada garante que o passo verificou;
#   1 se algum passo achou violação;
#   0 se todos passaram.
# Não escreve nada no repositório.
# Uso: gate.sh [--ci]. Com --ci, pula só o check-terms, que na CI roda no job
# terms-verifier (pull_request_target), com o verificador da base. --ci só é
# aceito com GITHUB_ACTIONS=true.
set -euo pipefail
unset CDPATH
# Dentro de um hook o git exporta GIT_DIR e GIT_INDEX_FILE (absolutos numa
# worktree ligada). Repassados, os git dos testes de scripts/ agiriam sobre
# este repositório em vez dos temporários deles.
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY \
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_PREFIX GIT_NAMESPACE
# Índice que o pre-commit vai gravar no commit: vai só para o check-terms; os
# outros passos e os testes não o herdam.
hook_index="${DEVSTACK_HOOK_INDEX:-}"
unset DEVSTACK_HOOK_INDEX

# A raiz sai do caminho do próprio script: os testes copiam o gate.sh para um
# repositório temporário com verificadores falsos ao lado dele.
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd -- "$script_dir/.." && pwd -P)"
tools="$root/.tools/bin"
CHECKS=(check-terms.sh check-limits.sh check-coverage.sh check-nongoals.sh check-shell-lints.sh ai-context-lint.sh adversarial-review.sh)
GOOSES=(linux darwin windows)
PACKAGES="$script_dir/gate-packages.txt"
# ADR 0025, item 6: os passos estáticos enxergam //go:build e2e; o go test
# roda sem a tag. GOFLAGS do gate é fixado aqui, nunca vem do chamador.
ANALYSIS_GOFLAGS='-tags=e2e'

ci=0
go_status=0
tracked_status=0
shebang_status=0
sh_files=()
test_files=()
misplaced_tests=()
go_files=()
step_names=()
step_codes=()

err() {
  printf 'gate: erro: %s\n' "$1" >&2
}

# O passo "pacotes permitidos" mora em scripts/gate/packages.sh, os passos
# "módulos Go" e do gatelint em scripts/gate/gatelint.sh (ADR 0024), os testes
# de scripts/ ao mesmo tempo em scripts/gate/tests.sh, e o reconhecimento do
# shell pelo shebang, comum com o check-limits.sh, em scripts/shell/shebang.sh
# (ADR 0021). Sem eles, nada é verificado.
for lib in gate/packages.sh gate/gatelint.sh gate/tests.sh shell/shebang.sh; do
  if [[ ! -f "$script_dir/$lib" ]]; then
    err "auxiliar ausente: scripts/$lib; nada foi verificado"
    exit 2
  fi
  # shellcheck source=/dev/null # bibliotecas do gate, ao lado dele
  source "$script_dir/$lib"
done

usage() {
  echo "uso: gate.sh [--ci]" >&2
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
  if [[ "$1" == check-terms.sh && -n "$hook_index" ]]; then
    if [[ ! -f "$hook_index" ]]; then
      err "índice do hook ausente: $hook_index"
      return 2
    fi
    GIT_INDEX_FILE="$hook_index" bash "$path"
    return
  fi
  bash "$path"
}

# Lê uma vez os arquivos rastreados e separa shell, testes e Go. O shell sem
# .sh vem do shell_shebang (scripts/shell/shebang.sh), depois da extensão
# (PowerShell nunca vai ao shellcheck); arquivo ilegível ou shebang que não
# dá para classificar deixa o shellcheck incompleto (2).
load_tracked() {
  local list f status
  local -a all=()
  list="$(mktemp)" || { tracked_status=2; return 0; }
  if ! git ls-files -z > "$list"; then
    err "git ls-files falhou; a lista de arquivos rastreados não é confiável"
    rm -f "$list"
    tracked_status=2
    return 0
  fi
  mapfile -d '' -t all < "$list"
  rm -f "$list"
  for f in "${all[@]}"; do
    case "$f" in
      *.sh | scripts/hooks/*) sh_files+=("$f") ;;
      *.go) [[ "/$f" == */testdata/* ]] || go_files+=("$f") ;;
      *.[pP][sS]1 | *.[pP][sS][mM]1 | *.[pP][sS][dD]1) ;; # PowerShell pela extensão, como no check-limits
      *)
        status=0
        shell_shebang "$f" || status=$?
        if [[ "$status" -eq 0 ]]; then
          sh_files+=("$f")
        elif [[ "$status" -eq 2 ]]; then
          err "não foi possível classificar o shebang de $f (arquivo ilegível ou opção do env desconhecida)"
          shebang_status=2
        fi
        ;;
    esac
    if [[ "$f" == scripts/*/*_test.sh ]]; then
      misplaced_tests+=("$f")
    elif [[ "$f" == scripts/*_test.sh ]]; then
      test_files+=("$f")
    fi
  done
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
shellcheck_step() {
  [[ "$tracked_status" -eq 0 ]] || return "$tracked_status"
  [[ "$shebang_status" -eq 0 ]] || return "$shebang_status"
  need_tool shellcheck || return 2
  if [[ ${#sh_files[@]} -eq 0 ]]; then
    echo "nenhum arquivo shell rastreado"
    return 0
  fi
  # --norc: um .shellcheckrc do repositório ou do usuário não muda o gate.
  "$tools/shellcheck" --norc -- "${sh_files[@]}"
}

# Teste em subpasta de scripts/ nunca roda (só os da raiz rodam): é achado,
# não passa calado (ADR 0021, D05-24).
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
misplaced_tests_step() {
  local f
  for f in "${misplaced_tests[@]}"; do
    printf '%s: teste em subpasta de scripts/ não roda; mova para a raiz de scripts/\n' "$f"
  done
  printf 'total: %d achado(s)\n' "${#misplaced_tests[@]}"
  [[ ${#misplaced_tests[@]} -eq 0 ]]
}

# Os testes rodam ao mesmo tempo, com teto; os passos saem na ordem dos nomes.
test_steps() {
  local f i=0
  if [[ "$tracked_status" -ne 0 ]]; then
    run_step "testes de scripts" failed "$tracked_status"
    return 0
  fi
  run_step "testes fora da raiz de scripts/" misplaced_tests_step
  tests_start "${test_files[@]}"
  for f in "${test_files[@]}"; do
    run_step "teste $f" tests_result "$i"
    i=$((i + 1))
  done
  tests_cleanup
}

# shellcheck disable=SC2329 # chamada pelo trap do main
cleanup() {
  tests_cleanup || true
  gatelint_cleanup
}

# Confere uma vez o ambiente Go; os passos Go usam o resultado.
prepare_go() {
  if ! need_tool go; then
    go_status=2
  elif [[ ! -f "$root/go.mod" ]]; then
    err "go.mod ausente na raiz do repositório"
    go_status=2
  fi
}

# go list para um GOOS e um GOFLAGS fixados pelo gate; falha do go list é
# passo incompleto, nunca "vazio".
# shellcheck disable=SC2329 # chamada pelos passos Go, que run_step chama
go_list() { # <goos> <goflags> <argumentos de go list...>
  local goos=$1 goflags=$2 out status=0 errfile
  shift 2
  errfile="$(mktemp)" || return 2
  out="$(GOOS="$goos" GOFLAGS="$goflags" "$tools/go" list "$@" 2> "$errfile")" || status=$?
  if [[ "$status" -ne 0 ]]; then
    cat "$errfile" >&2
    err "go list falhou para GOOS=$goos (código $status)"
  fi
  rm -f "$errfile"
  [[ "$status" -eq 0 ]] || return 2
  printf '%s' "$out"
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
go_step() { # <goos> <goflags> <ferramenta> <argumentos...>
  local goos=$1 goflags=$2 tool=$3 pkgs
  shift 3
  [[ "$go_status" -eq 0 ]] || return "$go_status"
  pkgs="$(go_list "$goos" "$goflags" ./...)" || return 2
  if [[ -z "$pkgs" ]]; then
    echo "sem pacotes Go"
    return 0
  fi
  need_tool "$tool" || return 2
  GOOS="$goos" GOFLAGS="$goflags" "$tools/$tool" "$@"
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
lint_step() { # <goos>
  if [[ ! -f "$root/.golangci.yml" ]]; then
    err ".golangci.yml ausente na raiz do repositório"
    return 2
  fi
  go_step "$1" "$ANALYSIS_GOFLAGS" golangci-lint run --config "$root/.golangci.yml" ./...
}

# Arquivo .go rastreado (fora de testdata/) que não entra no build de nenhum
# GOOS é código que nunca é compilado, testado nem analisado.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
orphans_step() {
  local goos out line f n=0 t="" field
  local -A built=()
  # Uma linha por arquivo que entra no build: <Dir>/<arquivo>.
  for field in GoFiles CgoFiles TestGoFiles XTestGoFiles; do
    t+="{{range .$field}}{{\$.Dir}}/{{.}}{{\"\\n\"}}{{end}}"
  done
  [[ "$tracked_status" -eq 0 ]] || return "$tracked_status"
  if [[ ${#go_files[@]} -eq 0 ]]; then
    echo "nenhum arquivo .go rastreado"
    return 0
  fi
  [[ "$go_status" -eq 0 ]] || return "$go_status"
  for goos in "${GOOSES[@]}"; do
    out="$(go_list "$goos" "$ANALYSIS_GOFLAGS" -e -f "$t" ./...)" || return 2
    while IFS= read -r line; do
      [[ -z "$line" ]] || built["$line"]=1
    done <<< "$out"
  done
  for f in "${go_files[@]}"; do
    [[ -z "${built["$root/$f"]:-}" ]] || continue
    printf '%s:1: arquivo .go fora de todo build (tag ou GOOS)\n' "$f"
    n=$((n + 1))
  done
  printf 'total: %d achado(s)\n' "$n"
  [[ "$n" -eq 0 ]] || return 1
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

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --ci)
        if [[ "${GITHUB_ACTIONS:-}" != true ]]; then
          err "--ci só roda na CI (GITHUB_ACTIONS=true)"
          exit 2
        fi
        ci=1
        ;;
      -h | --help) usage; exit 0 ;;
      *) usage; exit 2 ;;
    esac
    shift
  done
}

checks() {
  local c
  for c in "${CHECKS[@]}"; do
    if [[ "$ci" -eq 1 && "$c" == check-terms.sh ]]; then
      printf '== %s\n' "$c"
      echo "check-terms: SKIP (roda no job terms-verifier, pull_request_target)"
      step_names+=("$c (SKIP, --ci)")
      step_codes+=(0)
      continue
    fi
    run_step "$c" check_step "$c"
  done
}

main() {
  local goos final=0 top=""
  parse_args "$@"
  top="$(git -C "$root" rev-parse --show-toplevel 2>/dev/null)" || true
  if [[ "$top" != "$root" ]]; then
    err "$root não é a raiz de um repositório git; nada foi verificado"
    exit 2
  fi
  cd -- "$root"
  # Só o toolchain fixado, sem configuração herdada do usuário: GOFLAGS,
  # go env, go.work ou GOOS do chamador mudariam o que é verificado.
  unset GOOS GOARCH
  export PATH="$tools:$PATH" GOTOOLCHAIN=local GOFLAGS='' GOENV=off GOWORK=off
  trap cleanup EXIT

  prepare_go
  # Antes dos verificadores: o check-nongoals roda o go list com GOPROXY=off
  # e precisa dos módulos no cache (ADR 0024, item 7).
  run_step "módulos Go" modules_step
  checks
  load_tracked
  load_links || tracked_status=2
  load_packages "$PACKAGES"
  run_step shellcheck shellcheck_step
  test_steps
  run_step "pacotes permitidos" packages_step "$root" "$tracked_status" "$go_status" \
    "${go_files[@]}"
  run_step "arquivos Go fora do build" orphans_step
  for goos in "${GOOSES[@]}"; do
    run_step "go vet ($goos)" go_step "$goos" "$ANALYSIS_GOFLAGS" go vet ./...
  done
  # GOOS e GOFLAGS vazios: o go test roda só no sistema nativo, sem a tag e2e.
  run_step "go test" go_step "" "" go test ./...
  for goos in "${GOOSES[@]}"; do
    run_step "golangci-lint ($goos)" lint_step "$goos"
  done
  run_step "gatelint (compilação)" gatelint_build_step
  for goos in "${GOOSES[@]}"; do
    run_step "gatelint ($goos)" gatelint_step "$goos"
  done
  summary || final=$?
  exit "$final"
}

main "$@"
