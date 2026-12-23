#!/usr/bin/env bash
# Testes dos passos "módulos Go", "gatelint (compilação)" e "gatelint
# (<goos>)" de scripts/gate.sh (ADR 0024, itens 7 a 10). Cada caso monta um
# módulo temporário (gate_testlib.sh). Sem rede: os módulos vêm do proxy de
# arquivo scripts/gate/testdata/modproxy (o example.com/mini v1.0.0, cujo
# teste importa o example.com/tiny v1.0.0), com GOSUMDB=off e um GOMODCACHE
# próprio em mktemp -d; o gatelint é um main falso do repositório temporário.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

PROXY="$SCRIPT_DIR/gate/testdata/modproxy"
CACHE=""
SCRATCH=""

# O cache de módulos é só leitura; o cleanup da biblioteca não o apagaria.
writable_cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    chmod -R u+w -- "$d" 2> /dev/null || :
  done
  cleanup
}
trap writable_cleanup EXIT

# Repositório com o pacote internal/domain importando o example.com/mini,
# go.mod e go.sum completos, tudo no commit; o gate roda com o proxy de
# arquivo, um cache novo e vazio e um TMPDIR próprio (SCRATCH).
mini_repo() {
  new_repo
  new_dir CACHE
  new_dir SCRATCH
  go_file internal/domain/m.go domain 'import "example.com/mini"

// X vem do módulo de teste.
const X = mini.X'
  (cd "$REPO" && env GOPROXY="file://$PROXY" GOSUMDB=off GOMODCACHE="$CACHE" GOFLAGS= \
    GOWORK=off GOTOOLCHAIN=local "$TOOLS/bin/go" mod tidy 2> /dev/null) || return 1
  # O gate começa com outro cache, vazio: o passo tem de baixar.
  chmod -R u+w -- "$CACHE"
  new_dir CACHE
  gate_env GOPROXY="file://$PROXY" GOSUMDB=off GOMODCACHE="$CACHE" TMPDIR="$SCRATCH"
  commit_all "módulo com o example.com/mini"
}

# A árvore e o TMPDIR do gate ficam como estavam.
untouched() {
  [[ -z "$(git -C "$REPO" status --porcelain -- . ':!.tools')" ]] &&
    [[ -z "$(ls -A -- "$SCRATCH")" ]]
}

case_modulo_com_teste() {
  mini_repo || return 1
  run_gate
  if ! { [[ "$STATUS" -eq 0 ]] && step_is "módulos Go" 0 && untouched; }; then
    echo "  $STATUS: $OUT $ERR"
    return 1
  fi
}

case_sum_sem_h1() {
  mini_repo || return 1
  sed -i '/^example\.com\/mini v1\.0\.0 h1:/d' "$REPO/go.sum"
  commit_all "go.sum sem a soma do módulo" || return 1
  run_gate
  # O go list dos outros passos também falha sem a soma: o gate sai 2.
  if ! { step_is "módulos Go" 1 && untouched; }; then
    echo "  $STATUS: $OUT $ERR"
    return 1
  fi
}

# Sem go.sum: o go mod download na árvore o criaria; o passo baixa numa
# cópia e não grava nada.
case_sem_go_sum() {
  mini_repo || return 1
  git -C "$REPO" rm -q -- go.sum
  commit_all "sem go.sum" || return 1
  run_gate
  if ! { step_is "módulos Go" 1 && untouched; }; then
    echo "  $STATUS: $OUT $ERR"
    return 1
  fi
}

case_require_sobrando() {
  mini_repo || return 1
  git -C "$REPO" rm -q -- internal/domain/m.go
  go_file internal/domain/m.go domain '// X é local.
const X = 1'
  commit_all "sem import do módulo" || return 1
  run_gate
  if ! { [[ "$STATUS" -eq 1 ]] && step_is "módulos Go" 1 && untouched; }; then
    echo "  $STATUS: $OUT $ERR"
    return 1
  fi
}

# Cache vazio e proxy sem nada: o download falha e o passo não sabe dizer.
case_sem_modulos() {
  local empty
  mini_repo || return 1
  new_dir empty
  gate_env GOPROXY="file://$empty" GOSUMDB=off GOMODCACHE="$CACHE" TMPDIR="$SCRATCH"
  run_gate
  if ! { [[ "$STATUS" -eq 2 ]] && step_is "módulos Go" 2 && untouched &&
    [[ "$ERR" == *"go mod download falhou"* ]]; }; then
    echo "  $STATUS: $OUT $ERR"
    return 1
  fi
}

# gatelint falso que escreve o GOOS que recebeu e sai com <código>.
fake_gatelint() { # <código>
  cat > "$REPO/gatelint/main.go" << EOF
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("gatelint falso: GOOS=" + os.Getenv("GOOS") + " bin=" + os.Args[0])
	os.Exit($1)
}
EOF
}

gatelint_steps() { # <código>
  step_is "gatelint (linux)" "$1" && step_is "gatelint (darwin)" "$1" &&
    step_is "gatelint (windows)" "$1"
}

case_gatelint_codigos() {
  local code want
  for code in 0 1 3; do
    want=$code
    [[ "$code" -eq 3 ]] && want=2
    mini_repo || return 1
    fake_gatelint "$code"
    commit_all "gatelint $code" || return 1
    run_gate
    if ! { step_is "gatelint (compilação)" 0 && gatelint_steps "$want" && untouched; }; then
      echo "  gatelint $code: $OUT $ERR"
      return 1
    fi
    if ! { [[ "$OUT" == *"GOOS=linux "* && "$OUT" == *"GOOS=darwin "* && "$OUT" == *"GOOS=windows "* ]]; }; then
      echo "  GOOS não chegou: $OUT"
      return 1
    fi
  done
}

case_gatelint_nao_compila() {
  mini_repo || return 1
  printf 'package main\n\nfunc main() { x }\n' > "$REPO/gatelint/main.go"
  commit_all "gatelint quebrado" || return 1
  run_gate
  if ! { [[ "$STATUS" -eq 2 ]] && step_is "gatelint (compilação)" 2 && gatelint_steps 2 && untouched; }; then
    echo "  $STATUS: $OUT $ERR"
    return 1
  fi
}

case_modulo_com_teste; report "módulos Go: módulo cujo teste importa outro módulo, cache vazio, dá 0 sem mexer na árvore" $?
case_sum_sem_h1; report "módulos Go: go.sum sem a linha h1 do módulo dá 1" $?
case_sem_go_sum; report "módulos Go: sem go.sum dá 1 e o go.sum não nasce na árvore" $?
case_require_sobrando; report "módulos Go: require que nenhum pacote usa dá 1" $?
case_sem_modulos; report "módulos Go: cache vazio e proxy vazio dão 2" $?
case_gatelint_codigos; report "gatelint: 0 e 1 passam, o resto vira 2, um passo por GOOS" $?
case_gatelint_nao_compila; report "gatelint que não compila dá 2 na compilação e em cada GOOS" $?
finish
