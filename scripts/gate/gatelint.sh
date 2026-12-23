#!/usr/bin/env bash
# Passos "módulos Go", "gatelint (compilação)" e "gatelint (<goos>)" do
# scripts/gate.sh (ADR 0024, itens 7 a 10). Biblioteca carregada pelo
# gate.sh por `source`; só define funções e variáveis. Do gate usa root,
# tools, go_status, err e go_list (com ${x:?}: sem eles, o passo para).
#
# Nenhum passo escreve no repositório (ADR 0014): a cópia do go.mod e o
# binário do gatelint vão para pastas de mktemp -d, apagadas no fim pelo
# gatelint_cleanup.

gatelint_tmp=""
gatelint_bin=""

# Apaga a pasta do binário; o gate.sh a chama no EXIT.
gatelint_cleanup() {
  if [[ -n "$gatelint_tmp" ]]; then
    rm -rf -- "$gatelint_tmp"
  fi
}

# Baixa os módulos do go.mod e os dos testes das dependências (`all`) para o
# cache, numa cópia fora da árvore: o go mod download sem -modfile gravaria no
# go.sum da árvore. Falha aqui é rede, proxy ou banco de somas: 2.
modules_download() {
  local tmp status=0
  tmp="$(mktemp -d)" || return 2
  cp -- "${root:?}/go.mod" "$tmp/go.mod" || status=$?
  if [[ "$status" -eq 0 && -f "${root:?}/go.sum" ]]; then
    cp -- "${root:?}/go.sum" "$tmp/go.sum" || status=$?
  fi
  if [[ "$status" -ne 0 ]]; then
    rm -rf -- "$tmp"
    err "não foi possível copiar o go.mod e o go.sum para $tmp"
    return 2
  fi
  "${tools:?}/go" mod download -modfile="$tmp/go.mod" all || status=$?
  rm -rf -- "$tmp"
  if [[ "$status" -ne 0 ]]; then
    err "go mod download falhou (código $status): sem rede, proxy ou banco de somas; nada foi verificado"
    return 2
  fi
}

# Passo "módulos Go": o go.mod e o go.sum da árvore estão completos e sem
# sobra. go mod tidy -diff com GOPROXY=off não grava nada: 0 → 0; 1 com a
# diferença no stdout (começando por "diff ") → 1; o resto → 2.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
modules_step() {
  local out errfile status=0
  [[ "${go_status:?}" -eq 0 ]] || return "$go_status"
  modules_download || return 2
  errfile="$(mktemp)" || return 2
  out="$(GOPROXY=off "${tools:?}/go" mod tidy -diff 2> "$errfile")" || status=$?
  if [[ "$status" -eq 0 ]]; then
    rm -f -- "$errfile"
    echo "go.mod e go.sum completos"
    return 0
  fi
  if [[ "$status" -eq 1 && "$out" == "diff "* ]]; then
    rm -f -- "$errfile"
    printf '%s\n' "$out"
    echo "go.mod ou go.sum incompleto ou sobrando: rode 'go mod tidy' e faça commit do resultado"
    return 1
  fi
  cat -- "$errfile" >&2
  rm -f -- "$errfile"
  err "go mod tidy -diff saiu $status sem diferença; nada foi verificado"
  return 2
}

# Passo "gatelint (compilação)": compila o gatelint com o GOOS nativo numa
# pasta de mktemp -d. Sem pacote Go no módulo, não há o que analisar.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
gatelint_build_step() {
  local pkgs
  [[ "${go_status:?}" -eq 0 ]] || return "$go_status"
  pkgs="$(go_list "" "$ANALYSIS_GOFLAGS" ./...)" || return 2
  if [[ -z "$pkgs" ]]; then
    echo "sem pacotes Go"
    return 0
  fi
  gatelint_tmp="$(mktemp -d)" || return 2
  if ! GOOS='' "${tools:?}/go" build -o "$gatelint_tmp/gatelint" ./gatelint; then
    err "o gatelint não compilou; nada foi verificado"
    return 2
  fi
  gatelint_bin="$gatelint_tmp/gatelint"
}

# Passo "gatelint (<goos>)": repassa o 0 e o 1 do gatelint; o resto, e o
# gatelint que não compilou, é 2.
# shellcheck disable=SC2329 # chamada por run_step, pelo nome
gatelint_step() { # <goos>
  local goos=$1 pkgs status=0
  [[ "${go_status:?}" -eq 0 ]] || return "$go_status"
  pkgs="$(go_list "$goos" "$ANALYSIS_GOFLAGS" ./...)" || return 2
  if [[ -z "$pkgs" ]]; then
    echo "sem pacotes Go"
    return 0
  fi
  if [[ -z "$gatelint_bin" ]]; then
    err "gatelint ausente (a compilação falhou); nada foi verificado"
    return 2
  fi
  GOOS="$goos" GOFLAGS="$ANALYSIS_GOFLAGS" "$gatelint_bin" ./... || status=$?
  if [[ "$status" -ne 0 && "$status" -ne 1 ]]; then
    err "gatelint saiu $status para GOOS=$goos; nada garante que verificou"
    return 2
  fi
  return "$status"
}
