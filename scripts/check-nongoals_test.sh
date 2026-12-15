#!/usr/bin/env bash
# Testes de comportamento de scripts/check-nongoals.sh.
# Cada caso monta um repositório git temporário e roda o verificador dentro
# dele; nenhuma fixture que viola um sinal é versionada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHECK="$SCRIPT_DIR/check-nongoals.sh"

REPO=""
TMPDIRS=()
OUT=""
ERR=""
STATUS=0
FAILED=0

# shellcheck disable=SC2329
cleanup() {
  local d
  if [ ${#TMPDIRS[@]} -gt 0 ]; then
    for d in "${TMPDIRS[@]}"; do
      rm -rf "$d"
    done
  fi
}
trap cleanup EXIT

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
}

# Grava o stdin em $1 (relativo ao repositório) e o põe no índice.
put() {
  mkdir -p "$(dirname "$REPO/$1")"
  cat > "$REPO/$1"
  git -C "$REPO" add -- "$1"
}

run_check_in() {
  local dir="$1" err_file
  err_file="$(mktemp)"
  TMPDIRS+=("$err_file")
  STATUS=0
  OUT="$(cd "$dir" && bash "$CHECK" 2>"$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
}

run_check() {
  run_check_in "$REPO"
}

# Saída esperada exata: as linhas de achado seguidas do total.
expect() {
  local want="$1"
  [ "$OUT" = "$want" ]
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    echo "  status=$STATUS"
    printf '  out: %s\n' "$OUT"
    printf '  err: %s\n' "$ERR"
    FAILED=$((FAILED + 1))
  fi
}

M_CONT='não-objetivo "containers" (docs/SPEC.md)'
M_FLEET='não-objetivo "frota e comandos em várias máquinas" (docs/SPEC.md)'
M_GUI='não-objetivo "GUI" (docs/SPEC.md)'
M_UPD='não-objetivo "auto-update no login" (docs/SPEC.md)'
M_SYNC='não-objetivo "sincronização entre máquinas fora do cofre" (docs/SPEC.md)'
M_FW='não-objetivo "lógica de framework no núcleo" (docs/SPEC.md)'

case_sem_go() {
  new_repo
  printf 'nada\n' | put README.md
  run_check
  [ "$STATUS" -eq 0 ] && expect 'total: 0 achado(s)'
}

case_framework_internal_falha() {
  new_repo
  printf 'package x\n\n// modelo do laravel\nfunc F() {}\n' | put internal/app/x.go
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "internal/app/x.go:3: [NG-framework] nome de framework \"laravel\" em internal/: $M_FW
total: 1 achado(s)"
}

case_framework_fora_do_nucleo_passa() {
  new_repo
  printf 'package x\n\n// modelo do laravel\nfunc F() {}\n' | put packs/laravel/x.go
  printf 'package main\n\nvar s = "laravel"\n' | put cmd/devstack/main.go
  printf 'package x\n\nvar s = "wordpress"\n' | put internal/config/testdata/x.go
  run_check
  [ "$STATUS" -eq 0 ] && expect 'total: 0 achado(s)'
}

case_framework_em_teste_passa() {
  new_repo
  printf 'package x\n\n// laravel\nvar s = "Artisan horizon WordPress"\n' | put internal/app/x_test.go
  run_check
  [ "$STATUS" -eq 0 ]
}

case_framework_palavra() {
  new_repo
  printf 'package x\n\nvar a = "partisan horizontal"\n' | put internal/app/a.go
  run_check
  [ "$STATUS" -eq 0 ] || return 1
  new_repo
  printf 'package x\n\nfunc isLaravel() {}\nvar h = HORIZON_X\nvar w = wordpressSite\n' | put internal/app/a.go
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "internal/app/a.go:3: [NG-framework] nome de framework \"laravel\" em internal/: $M_FW
internal/app/a.go:4: [NG-framework] nome de framework \"horizon\" em internal/: $M_FW
internal/app/a.go:5: [NG-framework] nome de framework \"wordpress\" em internal/: $M_FW
total: 3 achado(s)"
}

case_import_bloco() {
  new_repo
  put internal/app/x.go <<'EOF'
package x

import (
	"fmt"
	"github.com/docker/docker/client" // comentário
	"github.com/dockerfoo/bar"
)

var s = "github.com/moby/moby"
EOF
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "internal/app/x.go:5: [NG-container] import \"github.com/docker/docker/client\": $M_CONT
total: 1 achado(s)"
}

case_import_linha_unica() {
  new_repo
  printf 'package x\n\nimport "golang.org/x/crypto/ssh"\nimport "golang.org/x/crypto/sha3"\n' | put x.go
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "x.go:3: [NG-fleet] import \"golang.org/x/crypto/ssh\": $M_FLEET
total: 1 achado(s)"
}

case_import_alias() {
  new_repo
  put tool/x.go <<'EOF'
package x

import gui "fyne.io/fyne/v2/app"
import (
	upd "github.com/minio/selfupdate"
	_ "github.com/syncthing/syncthing/lib/model"
	. `k8s.io/client-go/kubernetes`
)
EOF
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "tool/x.go:3: [NG-gui] import \"fyne.io/fyne/v2/app\": $M_GUI
tool/x.go:5: [NG-autoupdate] import \"github.com/minio/selfupdate\": $M_UPD
tool/x.go:6: [NG-sync] import \"github.com/syncthing/syncthing/lib/model\": $M_SYNC
tool/x.go:7: [NG-container] import \"k8s.io/client-go/kubernetes\": $M_CONT
total: 4 achado(s)"
}

case_import_em_teste_conta() {
  new_repo
  printf 'package x\n\nimport "github.com/testcontainers/testcontainers-go"\n' | put e2e/x_test.go
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "e2e/x_test.go:3: [NG-container] import \"github.com/testcontainers/testcontainers-go\": $M_CONT
total: 1 achado(s)"
}

# Texto parecido com import em comentário ou string do corpo não é import.
case_nao_import_passa() {
  new_repo
  put internal/app/x.go <<'EOF'
package x

/* import "github.com/moby/moby/client"
import ( "fyne.io/fyne" ) */
// import "github.com/docker/docker"
import "fmt"

var s = "github.com/docker/docker/client"

func f() {
	fmt.Println(`
import "fyne.io/fyne"
`)
}
EOF
  run_check
  [ "$STATUS" -eq 0 ] && expect 'total: 0 achado(s)'
}

case_literal() {
  new_repo
  printf 'package x\n\nfunc f() { run("docker", "ps") }\n' | put internal/app/x.go
  put internal/app/y.go <<'EOF'
package x

func g() { run(`scp`) }
EOF
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "internal/app/x.go:3: [NG-container] literal \"docker\" em código que não é teste: $M_CONT
internal/app/y.go:3: [NG-fleet] literal \"scp\" em código que não é teste: $M_FLEET
total: 2 achado(s)"
}

case_literal_vizinhos_passam() {
  new_repo
  put internal/app/x.go <<'EOF'
package x

// run("docker") só em comentário
func f() { run("ssh", "docker ps", "dockerd") } // "podman"
EOF
  printf 'package x\n\nvar s = "docker"\n' | put internal/app/x_test.go
  run_check
  [ "$STATUS" -eq 0 ]
}

case_gomod() {
  new_repo
  put go.mod <<'EOF'
module example.test/x

require fyne.io/fyne/v2 v2.0.0
require (
	golang.org/x/crypto v0.1.0
	github.com/docker/docker v1.0.0 // indirect
)
EOF
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "go.mod:3: [NG-gui] require \"fyne.io/fyne/v2\": $M_GUI
go.mod:6: [NG-container] require \"github.com/docker/docker\": $M_CONT
total: 2 achado(s)"
}

case_gomod_limpo_passa() {
  new_repo
  printf 'module example.test/x\n\ngo 1.27\n\nrequire golang.org/x/crypto v0.1.0\n' | put go.mod
  run_check
  [ "$STATUS" -eq 0 ]
}

case_nao_rastreado() {
  new_repo
  printf 'package x\n' | put internal/app/ok.go
  mkdir -p "$REPO/internal/app"
  printf 'package x\n\nimport "github.com/docker/docker"\n' > "$REPO/internal/app/solto.go"
  run_check
  [ "$STATUS" -eq 0 ] && expect 'total: 0 achado(s)'
}

# Vale o conteúdo do índice, como no check-terms.sh.
case_conteudo_do_indice() {
  new_repo
  printf 'package x\n\nimport "github.com/docker/docker"\n' | put x.go
  printf 'package x\n' > "$REPO/x.go"
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  new_repo
  printf 'package x\n' | put x.go
  rm "$REPO/x.go"
  run_check
  [ "$STATUS" -eq 0 ]
}

case_nome_com_espaco() {
  new_repo
  printf 'package x\n\nimport "gioui.org/app"\n' | put 'internal/a b/x y.go'
  run_check
  [ "$STATUS" -eq 1 ] || return 1
  expect "internal/a b/x y.go:3: [NG-gui] import \"gioui.org/app\": $M_GUI
total: 1 achado(s)"
}

case_fora_de_repo() {
  local d
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  run_check_in "$d"
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"não é um repositório git"* ]]
}

case_indice_corrompido() {
  new_repo
  printf 'package x\n' | put x.go
  printf 'isto nao e um indice\n' > "$REPO/.git/index"
  run_check
  [ "$STATUS" -eq 2 ]
}

# Achado com stdout sem espaço é falha operacional (2), nunca 1.
case_falha_de_escrita() {
  new_repo
  printf 'package x\n\nimport "github.com/docker/docker"\n' | put x.go
  STATUS=0
  (cd "$REPO" && bash "$CHECK" >/dev/full 2>/dev/null) || STATUS=$?
  [ "$STATUS" -eq 2 ]
}

case_repositorio_real() {
  run_check_in "$SCRIPT_DIR/.."
  [ "$STATUS" -eq 0 ]
}

case_sem_go; report "repositório sem .go passa" $?
case_framework_internal_falha; report "framework em internal/ falha" $?
case_framework_fora_do_nucleo_passa; report "framework em packs/, cmd/ e testdata/ passa" $?
case_framework_em_teste_passa; report "framework em _test.go passa" $?
case_framework_palavra; report "framework casa como palavra (camelCase)" $?
case_import_bloco; report "import em bloco" $?
case_import_linha_unica; report "import em linha única" $?
case_import_alias; report "import com alias, _, . e crase" $?
case_import_em_teste_conta; report "import em _test.go conta" $?
case_nao_import_passa; report "comentário e string não são import" $?
case_literal; report "literal de binário em código" $?
case_literal_vizinhos_passam; report "literal em comentário, teste ou vizinho passa" $?
case_gomod; report "require do go.mod" $?
case_gomod_limpo_passa; report "go.mod limpo passa" $?
case_nao_rastreado; report "arquivo não rastreado é ignorado" $?
case_conteudo_do_indice; report "vale o conteúdo do índice" $?
case_nome_com_espaco; report "nome com espaço" $?
case_fora_de_repo; report "fora de repositório sai 2" $?
case_indice_corrompido; report "índice corrompido sai 2" $?
case_falha_de_escrita; report "falha de escrita sai 2" $?
case_repositorio_real; report "repositório real passa" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
