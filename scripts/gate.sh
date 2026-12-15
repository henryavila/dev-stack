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
CHECKS=(check-terms.sh check-limits.sh check-coverage.sh check-nongoals.sh)
GOOSES=(linux darwin windows)
PACKAGES="$script_dir/gate-packages.txt"

ci=0
go_status=0
tracked_status=0
sh_files=()
test_files=()
go_files=()
step_names=()
step_codes=()
package_errors=()
package_links=()
declare -A allowed_packages=()

err() {
  printf 'gate: erro: %s\n' "$1" >&2
}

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

# Verdadeiro quando a primeira linha é um shebang de sh, bash, dash ou ksh
# (os shells que o shellcheck suporta), direto ou por env [-S]. zsh fica fora.
shell_shebang() { # <arquivo>
  local first
  local re='^#![[:space:]]*(/usr(/local)?)?/bin/(env[[:space:]]+(-S[[:space:]]+)?)?(sh|bash|dash|ksh)([[:space:]]|$)'
  [[ -f "$1" && ! -L "$1" ]] || return 1
  first="$(head -c 64 -- "$1" 2>/dev/null | head -n 1)" || return 1
  [[ "$first" =~ $re ]]
}

# Lê uma vez os arquivos rastreados e separa shell, testes e Go.
load_tracked() {
  local list f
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
      *) ! shell_shebang "$f" || sh_files+=("$f") ;;
    esac
    if [[ "$f" == scripts/*_test.sh && "$f" != scripts/*/* ]]; then
      test_files+=("$f")
    fi
  done
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
shellcheck_step() {
  [[ "$tracked_status" -eq 0 ]] || return "$tracked_status"
  need_tool shellcheck || return 2
  if [[ ${#sh_files[@]} -eq 0 ]]; then
    echo "nenhum arquivo shell rastreado"
    return 0
  fi
  # --norc: um .shellcheckrc do repositório ou do usuário não muda o gate.
  "$tools/shellcheck" --norc -- "${sh_files[@]}"
}

test_steps() {
  local f
  if [[ "$tracked_status" -ne 0 ]]; then
    run_step "testes de scripts" failed "$tracked_status"
    return 0
  fi
  for f in "${test_files[@]}"; do
    run_step "teste $f" bash "$f"
  done
}

# Lê scripts/gate-packages.txt em allowed_packages (pacote → linha): pacote
# exato, sem glob nem prefixo; comentário e linha só de brancos ficam de fora.
# Linha fora da regex, repetida, ou byte NUL vão para package_errors (o passo
# sai 2), só com o número da linha. LC_ALL=C: em outro locale, [A-Za-z] casa é.
load_packages() {
  local LC_ALL=C line n=0
  local re='^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$' f=scripts/gate-packages.txt
  [[ -f "$PACKAGES" ]] || { package_errors+=("lista de pacotes ausente: $f"); return 0; }
  [[ "$(tr -d '\000' < "$PACKAGES" | wc -c)" == "$(wc -c < "$PACKAGES")" ]] ||
    { package_errors+=("$f: byte NUL na lista"); return 0; }
  while IFS= read -r line || [[ -n "$line" ]]; do
    n=$((n + 1))
    if [[ "$line" =~ ^[[:space:]]*(#|$) ]]; then
      continue
    elif [[ ! "$line" =~ $re ]]; then
      package_errors+=("$f:$n: linha que não é caminho exato de pacote (sem espaço, '.', '..', glob, acento, comentário no fim nem barra no começo, no fim ou dobrada)")
    elif [[ -n "${allowed_packages[$line]:-}" ]]; then
      package_errors+=("$f:$n: pacote repetido (já na linha ${allowed_packages[$line]})")
    else
      allowed_packages["$line"]=$n
    fi
  done < "$PACKAGES"
}

# Symlink rastreado sob internal/ ou cmd/ vai para package_links: ele cria um
# caminho de pacote novo sem pasta nova (internal/provider/novo -> tool).
load_links() {
  local rec out
  out="$(git ls-files -s -- internal cmd)" || {
    err "git ls-files -s falhou; os symlinks rastreados não são confiáveis"
    tracked_status=2
    return 0
  }
  while IFS= read -r rec; do
    [[ "$rec" != "120000 "* ]] || package_links+=("${rec#*$'\t'}")
  done <<< "$out"
}

# Pacote do módulo fora de scripts/gate-packages.txt é achado (D05-28). Vem
# da pasta de cada .go rastreado (fora de testdata/) e do grafo real, o
# `go list -deps -test ./...` de cada GOOS no módulo principal, que pega o
# importado de testdata/ ou por symlink; go list que falha dá 2.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
packages_step() {
  local f d ip goos out n=0 incomplete=0
  local t='{{if .Module}}{{if .Module.Main}}{{.ImportPath}}{{"\t"}}{{.Dir}}{{"\n"}}{{end}}{{end}}'
  local -A dirs=()
  [[ "$tracked_status" -eq 0 ]] || return "$tracked_status"
  if [[ ${#package_errors[@]} -gt 0 ]]; then
    for f in "${package_errors[@]}"; do err "$f"; done
    return 2
  fi
  for f in "${package_links[@]}"; do
    printf '%s: symlink rastreado sob internal/ ou cmd/ (cria caminho de pacote)\n' "$f"
    n=$((n + 1))
  done
  for f in "${go_files[@]}"; do
    d="${f%/*}"
    [[ "$d" != "$f" ]] || d="."
    dirs["$d"]=1
  done
  incomplete=$go_status
  for goos in "${GOOSES[@]}"; do
    [[ "$incomplete" -eq 0 ]] || break
    out="$(go_list "$goos" -mod=readonly -deps -test -f "$t" ./...)" || incomplete=2
    while IFS=$'\t' read -r ip d; do
      [[ -n "$ip" ]] || continue
      [[ "$d" != "$root" ]] || d="."
      dirs["${d#"$root"/}"]=1
    done <<< "$out"
  done
  for d in "${!dirs[@]}"; do
    [[ -z "${allowed_packages[$d]:-}" ]] || continue
    printf '%s: pacote fora de scripts/gate-packages.txt (pacote novo exige ADR)\n' "$d"
    n=$((n + 1))
  done
  printf 'total: %d achado(s)\n' "$n"
  [[ "$incomplete" -eq 0 ]] || return "$incomplete"
  [[ "$n" -eq 0 ]] || return 1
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

# go list para um GOOS; falha do go list é passo incompleto, nunca "vazio".
# shellcheck disable=SC2329 # chamada pelos passos Go, que run_step chama
go_list() { # <goos> <argumentos de go list...>
  local goos=$1 out status=0 errfile
  shift
  errfile="$(mktemp)" || return 2
  out="$(GOOS="$goos" "$tools/go" list "$@" 2> "$errfile")" || status=$?
  if [[ "$status" -ne 0 ]]; then
    cat "$errfile" >&2
    err "go list falhou para GOOS=$goos (código $status)"
  fi
  rm -f "$errfile"
  [[ "$status" -eq 0 ]] || return 2
  printf '%s' "$out"
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
go_step() { # <goos> <ferramenta> <argumentos...>
  local goos=$1 tool=$2 pkgs
  shift 2
  [[ "$go_status" -eq 0 ]] || return "$go_status"
  pkgs="$(go_list "$goos" ./...)" || return 2
  if [[ -z "$pkgs" ]]; then
    echo "sem pacotes Go"
    return 0
  fi
  need_tool "$tool" || return 2
  GOOS="$goos" "$tools/$tool" "$@"
}

# shellcheck disable=SC2329 # chamada por run_step, pelo nome
lint_step() { # <goos>
  if [[ ! -f "$root/.golangci.yml" ]]; then
    err ".golangci.yml ausente na raiz do repositório"
    return 2
  fi
  go_step "$1" golangci-lint run --config "$root/.golangci.yml" ./...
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
    out="$(go_list "$goos" -e -f "$t" ./...)" || return 2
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

  checks
  load_tracked
  load_links
  load_packages
  run_step shellcheck shellcheck_step
  test_steps
  prepare_go
  run_step "pacotes permitidos" packages_step
  run_step "arquivos Go fora do build" orphans_step
  for goos in "${GOOSES[@]}"; do
    run_step "go vet ($goos)" go_step "$goos" go vet ./...
  done
  # GOOS vazio: o go test roda só no sistema nativo.
  run_step "go test" go_step "" go test ./...
  for goos in "${GOOSES[@]}"; do
    run_step "golangci-lint ($goos)" lint_step "$goos"
  done
  summary || final=$?
  exit "$final"
}

main "$@"
