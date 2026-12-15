#!/usr/bin/env bash
# Passo "pacotes permitidos" do scripts/gate.sh (árvore fechada, ADR 0002,
# D05-28). Biblioteca carregada pelo gate.sh por `source`; só define funções e
# variáveis. Do gate usa GOOSES, err e go_list; o resto entra por argumento.
#
# Pacote com pasta no repositório que não é exatamente uma linha de
# scripts/gate-packages.txt é achado. Os pacotes vêm de duas fontes:
#   - a pasta de cada .go rastreado, fora de testdata/;
#   - o grafo real: `go list -deps -test ./...` de cada GOOS do gate. Conta
#     todo pacote cuja pasta fica dentro da raiz do repositório, venha do
#     módulo principal, de um módulo aninhado ligado por replace local ou de
#     um symlink; ficam fora a biblioteca padrão e o cache de módulos.
# Symlink rastreado sob internal/ ou cmd/ também é achado. go list que falha
# dá 2.

PACKAGES_FILE="scripts/gate-packages.txt"
package_errors=()
package_links=()
declare -A allowed_packages=()

# Lê a lista em allowed_packages (pacote → linha): pacote exato, sem glob nem
# prefixo; comentário (# depois de brancos) e linha só de brancos ficam de
# fora. Linha fora da regex, repetida, ou byte NUL no arquivo vão para
# package_errors (o passo sai 2), só com o número da linha, nunca o conteúdo.
# LC_ALL=C: em outro locale, [A-Za-z] casaria letra acentuada.
load_packages() { # <arquivo da lista>
  local LC_ALL=C line n=0 f=$PACKAGES_FILE
  local re='^[A-Za-z0-9_-]+(/[A-Za-z0-9_-]+)*$'
  if [[ ! -f "$1" ]]; then
    package_errors+=("lista de pacotes ausente: $f")
    return 0
  fi
  if [[ "$(tr -d '\000' < "$1" | wc -c)" != "$(wc -c < "$1")" ]]; then
    package_errors+=("$f: byte NUL na lista")
    return 0
  fi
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
  done < "$1"
}

# Symlink rastreado sob internal/ ou cmd/ vai para package_links: ele cria um
# caminho de pacote novo sem pasta nova (internal/provider/novo -> tool).
# Devolve 2 se o git falhou.
load_links() {
  local rec out
  if ! out="$(git ls-files -s -- internal cmd)"; then
    err "git ls-files -s falhou; os symlinks rastreados não são confiáveis"
    return 2
  fi
  while IFS= read -r rec; do
    [[ "$rec" != "120000 "* ]] || package_links+=("${rec#*$'\t'}")
  done <<< "$out"
}

# Põe em dirs (do chamador) a pasta, relativa à raiz, de cada pacote do grafo
# que fica dentro do repositório. A pasta que sai da raiz pelo caminho dado
# (ou que tem "/." no caminho) é resolvida com realpath: um caminho de fora
# que é symlink para dentro do repositório conta. Pacote no cache de módulos
# fica fora. Pacote sem pasta ou go list que falha: devolve 2.
graph_dirs() { # <raiz>
  local root=$1 goos out ip d cache
  local t='{{if not .Standard}}{{.ImportPath}}{{"\t"}}{{.Dir}}{{"\n"}}{{end}}'
  cache="$(go env GOMODCACHE)" || return 2
  [[ -z "$cache" ]] || cache="$(realpath -m -- "$cache")"
  for goos in "${GOOSES[@]}"; do
    out="$(go_list "$goos" -mod=readonly -deps -test -f "$t" ./...)" || return 2
    while IFS=$'\t' read -r ip d; do
      [[ -n "$ip" ]] || continue
      if [[ -z "$d" ]]; then
        err "go list: o pacote $ip não tem pasta"
        return 2
      fi
      if [[ "$d" == *"/."* || ("$d" != "$root" && "$d" != "$root"/*) ]]; then
        d="$(realpath -m -- "$d")"
      fi
      [[ -z "$cache" || ("$d" != "$cache" && "$d" != "$cache"/*) ]] || continue
      if [[ "$d" == "$root" ]]; then
        dirs["."]=1
      elif [[ "$d" == "$root"/* ]]; then
        dirs["${d#"$root"/}"]=1
      fi
    done <<< "$out"
  done
}

packages_step() { # <raiz> <status do git> <status do Go> <.go rastreados...>
  local root=$1 tracked=$2 incomplete=$3 f d n=0
  local -A dirs=()
  shift 3
  [[ "$tracked" -eq 0 ]] || return "$tracked"
  if [[ ${#package_errors[@]} -gt 0 ]]; then
    for f in "${package_errors[@]}"; do err "$f"; done
    return 2
  fi
  for f in "${package_links[@]}"; do
    printf '%s: symlink rastreado sob internal/ ou cmd/ (cria caminho de pacote)\n' "$f"
    n=$((n + 1))
  done
  for f in "$@"; do
    d="${f%/*}"
    [[ "$d" != "$f" ]] || d="."
    dirs["$d"]=1
  done
  [[ "$incomplete" -ne 0 ]] || graph_dirs "$root" || incomplete=2
  for d in "${!dirs[@]}"; do
    [[ -z "${allowed_packages[$d]:-}" ]] || continue
    printf '%s: pacote fora de scripts/gate-packages.txt (pacote novo exige ADR)\n' "$d"
    n=$((n + 1))
  done
  printf 'total: %d achado(s)\n' "$n"
  [[ "$incomplete" -eq 0 ]] || return "$incomplete"
  [[ "$n" -eq 0 ]] || return 1
}
