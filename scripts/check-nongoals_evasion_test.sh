#!/usr/bin/env bash
# Testes de comportamento de scripts/check-nongoals.sh: formas de escapar
# do sinal (imports raros, testdata compilado, symlink, build constraints,
# literais, estados do leitor, go.mod e fronteira de palavra). Mesmo
# esquema de scripts/check-nongoals_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=nongoals/test-helpers.sh
source "$SCRIPT_DIR/nongoals/test-helpers.sh"

case_framework_palavra() {
  new_module
  printf 'package x\n\nvar a = "partisan horizontal PARTISAN HORIZONTAL"\n' | put internal/app/a.go
  run_check
  expect_clean || return 1
  put internal/app/b.go <<'EOF'
package x

func isLaravel()        {}
func runHTTPLaravel()   {}
func NewXMLWordpress()  {}
func LARAVELHttp()      {}
var h = HORIZON_X
var w = wordpressSite
EOF
  run_check
  expect_hits "$(hit internal/app/b.go:3 NG-framework word laravel)" \
    "$(hit internal/app/b.go:4 NG-framework word laravel)" \
    "$(hit internal/app/b.go:5 NG-framework word wordpress)" \
    "$(hit internal/app/b.go:6 NG-framework word laravel)" \
    "$(hit internal/app/b.go:7 NG-framework word horizon)" \
    "$(hit internal/app/b.go:8 NG-framework word wordpress)"
}

# F03: formas válidas de import que um parser de linha não vê.
case_import_formas_raras() {
  new_module
  printf 'package c; import _ "github.com/pkg/sftp"\n' | put c/c1.go
  printf 'package c\n\nimport\n_ "fyne.io/fyne"\n' | put c/c2.go
  printf 'package c\n\nimport // c\n_ "github.com/minio/selfupdate"\n' | put c/c3.go
  printf 'package c\n\nimport /* a\n */ (\n_ "gioui.org/app"\n)\n' | put c/c4.go
  run_check
  expect_hits "$(hit c/c1.go:1 NG-fleet import github.com/pkg/sftp)" \
    "$(hit c/c2.go:4 NG-gui import fyne.io/fyne)" \
    "$(hit c/c3.go:4 NG-autoupdate import github.com/minio/selfupdate)" \
    "$(hit c/c4.go:5 NG-gui import gioui.org/app)"
}

# F01: pacote de testdata/ compilado (importado direto ou por replace).
case_testdata_compilado() {
  new_module
  printf 'package a\n\nimport _ "example.test/x/internal/testdata/k"\n' | put a/a.go
  printf 'package k\n\nimport _ "github.com/moby/moby/client"\n' | put internal/testdata/k/k.go
  printf 'module example.test/x\n\ngo 1.27\n\nreplace github.com/foo/bar => ./testdata/x\n' | put go.mod
  printf 'module github.com/foo/bar\n\ngo 1.27\n' | put testdata/x/go.mod
  printf 'package x\n\nimport _ "github.com/gliderlabs/ssh"\n' | put testdata/x/x.go
  printf 'package a\n\nimport _ "example.test/x/internal/testdata/j"\n' | put a/a_test.go
  printf 'package j\n\nimport _ "github.com/pkg/sftp"\n' | put internal/testdata/j/j.go
  run_check
  expect_hits "$(hit internal/testdata/j/j.go:3 NG-fleet import github.com/pkg/sftp)" \
    "$(hit internal/testdata/k/k.go:3 NG-container import github.com/moby/moby/client)" \
    "$(hit testdata/x/x.go:3 NG-fleet import github.com/gliderlabs/ssh)"
}

# F02: .go rastreado como symlink; o Go compila o alvo.
case_symlink() {
  new_module
  printf 'package k\n\nimport _ "github.com/docker/docker/client"\n' | put notes/k.txt
  mkdir -p "$REPO/k"
  ln -s ../notes/k.txt "$REPO/k/k.go"
  git -C "$REPO" add k/k.go
  run_check
  expect_hits "$(hit k/k.go:3 NG-container import github.com/docker/docker/client)"
}

# Arquivo de outro GOOS também é analisado.
case_build_constraint() {
  new_module
  printf '//go:build darwin\n\npackage d\n\nimport _ "fyne.io/fyne"\n' | put d/d_darwin.go
  printf '//go:build ignore\n\npackage d\n\nfunc f() { run("podman") }\n' | put d/gen.go
  run_check
  expect_hits "$(hit d/d_darwin.go:5 NG-gui import fyne.io/fyne)" \
    "$(hit d/gen.go:5 NG-container literal podman)"
}

# F04 e F06: literal em qualquer lugar fora de comentário, inclusive com
# declaração indentada e por caminho absoluto.
case_literal() {
  new_module
  put internal/app/x.go <<'EOF'
package x

	func f() { run("docker", "ssh") }
func g() { run(`scp`, "rsync", "/usr/bin/docker", "mosh") }
func run(s ...string) {}
EOF
  run_check
  expect_hits "$(hit internal/app/x.go:3 NG-container literal docker)" \
    "$(hit internal/app/x.go:3 NG-fleet literal ssh)" \
    "$(hit internal/app/x.go:4 NG-fleet literal scp)" \
    "$(hit internal/app/x.go:4 NG-fleet literal rsync)" \
    "$(hit internal/app/x.go:4 NG-container literal /usr/bin/docker)" \
    "$(hit internal/app/x.go:4 NG-fleet literal mosh)"
}

case_literal_vizinhos() {
  new_module
  put internal/app/x.go <<'EOF'
package x

// run("docker") só em comentário
/* run("podman")
   run("kubectl") */ func h() { run(/* "nerdctl" */ "x") }
func f() { run("sshd", "docker ps", "dockerd", "/usr/sbin/sshd") } // "podman"
func run(s ...string) {}
EOF
  printf 'package x\n\nvar s = "docker"\n' | put internal/app/x_test.go
  run_check
  expect_clean
}

# F07: estados do leitor (rune, escape, string crua) não escondem literal.
case_estados_do_leitor() {
  new_module
  put s/s.go <<'EOF'
package s

func a() { c := '"'; run("docker", string(c)) }
func b() { run("a\"b", "podman") }
func c() { p := `/*`; run(p, "kubectl") }
func run(s ...string) {}
EOF
  run_check
  expect_hits "$(hit s/s.go:3 NG-container literal docker)" \
    "$(hit s/s.go:4 NG-container literal podman)" \
    "$(hit s/s.go:5 NG-container literal kubectl)"
}

# F05: require entre aspas, replace nos dois lados; replace local e
# exclude não são sinal.
case_gomod() {
  new_module
  put go.mod <<'EOF'
module example.test/x

go 1.27

require "github.com/docker/docker" v1.0.0
require (
	golang.org/x/crypto v0.1.0
	github.com/moby/moby v1.0.0 // indirect
)
replace fyne.io/fyne/v2 v2.0.0 => github.com/webview/webview v0.1.0
replace github.com/foo/bar => ./local
exclude github.com/containerd/containerd v1.0.0
EOF
  run_check
  expect_hits "$(hit go.mod:5 NG-container require github.com/docker/docker)" \
    "$(hit go.mod:8 NG-container require github.com/moby/moby)" \
    "$(hit go.mod:10 NG-gui replace fyne.io/fyne/v2)" \
    "$(hit go.mod:10 NG-gui replace github.com/webview/webview)"
}

# Módulo de testdata/ que nada referencia não compila e não conta.
case_testdata_solto() {
  new_module
  printf 'module example.test/y\n\ngo 1.27\n' | put testdata/y/go.mod
  printf 'package y\n\nimport _ "github.com/docker/docker"\n' | put testdata/y/y.go
  run_check
  expect_clean
}

# Pacote só de outro GOOS importado por arquivo comum: o erro do Go nesse
# GOOS não esconde import (o pacote é lido no GOOS dele) e não sai 2.
case_erro_tolerado() {
  new_module
  printf '//go:build darwin\n\npackage dar\n\nimport _ "fyne.io/fyne"\n' | put dar/d.go
  printf 'package a\n\nimport _ "example.test/x/dar"\n' | put a/a.go
  run_check
  expect_hits "$(hit dar/d.go:5 NG-gui import fyne.io/fyne)"
}

# O mesmo achado na mesma linha sai uma vez; caractere de controle no
# caminho aparece como ?.
case_repeticao_e_controle() {
  new_module
  printf 'package a\n\nfunc f() { run("docker", "docker") }\nfunc run(s ...string) {}\n' | put a/x$'\r'y.go
  run_check
  expect_hits "$(hit 'a/x?y.go:3' NG-container literal docker)"
}

# A saída sai em ordem de caminho, não na ordem de dependência do go list.
case_ordem() {
  new_module
  printf 'package a\n\nimport _ "example.test/x/z"\n\nvar s = "docker"\n' | put a/a.go
  printf 'package z\n\nvar s = "podman"\n' | put z/z.go
  run_check
  expect_hits "$(hit a/a.go:5 NG-container literal docker)" "$(hit z/z.go:3 NG-container literal podman)"
}

# Import com escape no texto: o Go o resolve, a linha não se acha; o
# achado sai na pasta, sem linha.
case_import_sem_linha() {
  new_module
  printf 'package q\n\nimport _ "github.com/docker/docker\\x2fclient"\n' | put q/q.go
  run_check
  expect_hits "$(hit q NG-container import github.com/docker/docker/client)"
}

case_framework_palavra; report "framework como palavra, camelCase e sigla (F08)" $?
case_import_formas_raras; report "F03 formas raras de import" $?
case_testdata_compilado; report "F01 testdata compilado" $?
case_symlink; report "F02 symlink" $?
case_build_constraint; report "arquivo de outro GOOS ou ignorado" $?
case_literal; report "F04/F06 literal, basename e declaração indentada" $?
case_literal_vizinhos; report "literal em comentário, teste ou vizinho passa" $?
case_estados_do_leitor; report "F07 rune, escape e string crua" $?
case_gomod; report "F05 require e replace do go.mod" $?
case_testdata_solto; report "módulo de testdata/ solto não conta" $?
case_erro_tolerado; report "erro de build constraint não sai 2" $?
case_repeticao_e_controle; report "achado repetido sai uma vez; controle vira ?" $?
case_ordem; report "saída em ordem de caminho" $?
case_import_sem_linha; report "import sem linha achável sai na pasta" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
