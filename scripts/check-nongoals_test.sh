#!/usr/bin/env bash
# Testes de comportamento de scripts/check-nongoals.sh: contrato e casos
# básicos. Cada caso monta um repositório git temporário (com .tools ligado
# ao .tools real, para o Go fixado) e roda o verificador dentro dele;
# nenhuma fixture que viola um sinal é versionada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=nongoals/test-helpers.sh
source "$SCRIPT_DIR/nongoals/test-helpers.sh"

# Sem go.mod, o Go não é exigido (não há .tools aqui) e nada compila; o
# .go rastreado é lido assim mesmo, como fora do build.
case_sem_go() {
  new_repo
  printf 'nada\n' | put README.md
  run_check
  expect_clean || return 1
  printf 'package x\n\nimport _ "github.com/docker/docker"\n' | put solto/x.go
  run_check
  expect_hits "$(hit solto/x.go:3 NG-container fora github.com/docker/docker)"
}

case_go_ausente() {
  new_repo
  printf 'module example.test/x\n' | put go.mod
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *".tools/bin/go"* ]] && [[ "$ERR" == *"scripts/tools.sh"* ]]
}

case_framework_internal() {
  new_module
  printf 'package x\n\n// modelo do laravel\nfunc F() {}\n' | put internal/app/x.go
  run_check
  expect_hits "$(hit internal/app/x.go:3 NG-framework word laravel)"
}

# wp (WP-CLI) é literal de NG-framework: casa a string que é wp ou que
# tem a palavra wp (exec.Command("wp", ...)), inclusive pelo basename
# ("public/wp"). Identificador, comentário, o caminho do próprio .go e
# vizinhos (wpa, WPA2, awp, wps, wp-cli.phar) não casam.
case_framework_wp() {
  new_module
  put internal/app/x.go <<'EOF'
package x

import "os/exec"

// roda o wp core install
func f() { _ = exec.Command("wp", "core", "install") }
var s = "sh -c 'wp plugin list'"
func runWP() { wp := 1; _ = wp }
var t = []string{"wpa", "wpa_supplicant", "WPA2", "awp", "wps", "wp-cli.phar"}
var u = "public/wp"
EOF
  printf 'package x\n' | put internal/wp/cli.go
  run_check
  expect_hits "$(hit internal/app/x.go:6 NG-framework literal wp)" \
    "$(hit internal/app/x.go:7 NG-framework literal wp "sh -c 'wp plugin list'")" \
    "$(hit internal/app/x.go:10 NG-framework literal wp public/wp)"
}

# O nome de framework não conta em _test.go nem em testdata/.
case_framework_isento() {
  new_module
  printf 'package x\n\nvar s = "wordpress"\n' | put internal/config/testdata/x.go
  printf 'package x\n\n// laravel\n' | put testdata/x.go
  printf 'package x\n\n// laravel\nvar s = "Artisan horizon WordPress"\n' | put internal/app/x_test.go
  run_check
  expect_clean
}

case_import_bloco_e_linha() {
  new_module
  put internal/app/x.go <<'EOF'
package x

import (
	_ "fmt"
	_ "github.com/docker/docker/client" // comentário
	_ "github.com/dockerfoo/bar"
)

import _ "golang.org/x/crypto/ssh"
import _ "golang.org/x/crypto/sha3"

var s = "github.com/moby/moby"
EOF
  run_check
  expect_hits "$(hit internal/app/x.go:5 NG-container import github.com/docker/docker/client)" \
    "$(hit internal/app/x.go:9 NG-fleet import golang.org/x/crypto/ssh)"
}

case_import_alias() {
  new_module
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
  expect_hits "$(hit tool/x.go:3 NG-gui import fyne.io/fyne/v2/app)" \
    "$(hit tool/x.go:5 NG-autoupdate import github.com/minio/selfupdate)" \
    "$(hit tool/x.go:6 NG-sync import github.com/syncthing/syncthing/lib/model)" \
    "$(hit tool/x.go:7 NG-container import k8s.io/client-go/kubernetes)"
}

case_import_em_teste() {
  new_module
  printf 'package e\n\nimport _ "github.com/testcontainers/testcontainers-go"\n' | put e2e/a_test.go
  printf 'package e_test\n\nimport _ "github.com/pkg/sftp"\n' | put e2e/b_test.go
  run_check
  expect_hits "$(hit e2e/a_test.go:3 NG-container import github.com/testcontainers/testcontainers-go)" \
    "$(hit e2e/b_test.go:3 NG-fleet import github.com/pkg/sftp)"
}

# Texto parecido com import em comentário ou string não é import.
case_nao_import() {
  new_module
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
`, s)
}
EOF
  run_check
  expect_clean
}

case_nao_rastreado() {
  new_module
  printf 'package x\n' | put internal/app/ok.go
  printf 'package x\n\nimport _ "github.com/docker/docker"\n' > "$REPO/internal/app/solto.go"
  run_check
  expect_clean
}

# Vale o conteúdo do índice, como no check-terms.sh.
case_conteudo_do_indice() {
  new_module
  printf 'package x\n\nimport _ "github.com/docker/docker"\n' | put x.go
  printf 'package x\n' > "$REPO/x.go"
  run_check
  expect_hits "$(hit x.go:3 NG-container import github.com/docker/docker)"
}

case_nome_com_espaco() {
  new_module
  printf 'package x\n\nimport _ "gioui.org/app"\n' | put 'internal/ab/x y.go'
  run_check
  expect_hits "$(hit 'internal/ab/x y.go:3' NG-gui import gioui.org/app)"
}

case_falhas_saem_2() {
  local d
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  run_check_in "$d"
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"não é um repositório git"* ]] || return 1
  new_module
  printf 'isto nao e um indice\n' > "$REPO/.git/index"
  run_check
  [ "$STATUS" -eq 2 ] || return 1
  # Import mal escrito: o Go não diz os imports; nada foi verificado.
  new_module
  printf 'package b\n\nimport (\n x y z\n)\n' | put b/b.go
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"erro do Go num pacote"* ]] || return 1
  # go.mod que pede Go mais novo que o fixado: sem download de toolchain.
  new_module
  printf 'module example.test/x\n\ngo 1.99\n' | put go.mod
  run_check
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"go "*"falhou"* ]]
}

# Achado com stdout sem espaço é falha operacional (2), nunca 1.
case_falha_de_escrita() {
  new_module
  printf 'package x\n\nimport _ "github.com/docker/docker"\n' | put x.go
  STATUS=0
  (cd "$REPO" && bash "$CHECK" >/dev/full 2>/dev/null) || STATUS=$?
  [ "$STATUS" -eq 2 ]
}

case_repositorio_real() {
  run_check_in "$SCRIPT_DIR/.."
  [ "$STATUS" -eq 0 ]
}

case_sem_go; report "sem go.mod: Go não é exigido, .go é lido" $?
case_go_ausente; report "go.mod sem .tools/bin/go sai 2" $?
case_framework_internal; report "framework em internal/ falha" $?
case_framework_wp; report "wp (WP-CLI) é literal de framework" $?
case_framework_isento; report "framework em testdata/ e _test.go passa" $?
case_import_bloco_e_linha; report "import em bloco e em linha única" $?
case_import_alias; report "import com alias, _, . e crase" $?
case_import_em_teste; report "import em _test.go conta" $?
case_nao_import; report "comentário e string não são import" $?
case_nao_rastreado; report "arquivo não rastreado é ignorado" $?
case_conteudo_do_indice; report "vale o conteúdo do índice" $?
case_nome_com_espaco; report "nome com espaço" $?
case_falhas_saem_2; report "falhas operacionais saem 2" $?
case_falha_de_escrita; report "falha de escrita sai 2" $?
case_repositorio_real; report "repositório real passa" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
