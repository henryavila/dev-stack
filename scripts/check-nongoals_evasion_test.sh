#!/usr/bin/env bash
# Testes de comportamento de scripts/check-nongoals.sh: formas de escapar
# do sinal (imports raros, testdata compilado, symlink, build constraints,
# go.mod e fronteira de palavra). Mesmo esquema de
# scripts/check-nongoals_test.sh.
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

# F05: o nome de framework conta em todo .go fora de testdata/ e de
# _test.go, não só em internal/, também no caminho do arquivo.
case_framework_todo_modulo() {
  new_module
  printf 'package main\n\nfunc main() {}\n' | put cmd/devstack/laravel.go
  printf 'package fw\n\nfunc isWordpress() bool { return true }\n' | put pkg/fw/fw.go
  printf 'package x\n' | put testdata/artisan/x.go
  printf 'package fw\n' | put pkg/fw/horizon_test.go
  run_check
  expect_hits "$(hit cmd/devstack/laravel.go NG-framework path laravel)" \
    "$(hit pkg/fw/fw.go:3 NG-framework word wordpress)"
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

# F03: arquivo de outra arquitetura; o pacote de testdata/ que só ele
# importa só compila em arm64.
case_goarch() {
  new_module
  printf 'package main\n\nfunc main() {}\n' | put cmd/main.go
  put cmd/start_arm64.go <<'EOF'
package main

import _ "example.test/x/internal/testdata/dk"
import _ "github.com/moby/moby/client"
EOF
  printf 'package dk\n\nimport _ "github.com/docker/docker/client"\n' | put internal/testdata/dk/dk.go
  run_check
  expect_hits "$(hit cmd/start_arm64.go:4 NG-container import github.com/moby/moby/client)" \
    "$(hit internal/testdata/dk/dk.go:3 NG-container import github.com/docker/docker/client)"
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
  printf 'module github.com/foo/bar\n\ngo 1.27\n' | put local/go.mod
  run_check
  expect_hits "$(hit go.mod:5 NG-container require github.com/docker/docker)" \
    "$(hit go.mod:8 NG-container require github.com/moby/moby)" \
    "$(hit go.mod:10 NG-gui replace fyne.io/fyne/v2)" \
    "$(hit go.mod:10 NG-gui replace github.com/webview/webview)"
}

# F07: a diretiva ignore é achado (a pasta ignorada é lida mesmo assim) e
# tool conta como require.
case_gomod_ignore_e_tool() {
  new_module
  put go.mod <<'EOF'
module example.test/x

go 1.27

ignore ./skip
tool github.com/docker/docker/cmd/docker
EOF
  printf 'package s\n\nvar s = "podman"\n' | put skip/s.go
  run_check
  # A ordem do go.mod é a das seções do `go mod edit -json`: tool, ignore.
  expect_hits "$(hit go.mod:6 NG-container tool github.com/docker/docker/cmd/docker)" \
    'go.mod:5: diretiva ignore não suportada (exige ADR)' \
    "$(hit skip/s.go:3 NG-container literal podman)"
}

# Módulo de testdata/ que nada referencia não compila: é lido como fora
# do build.
case_testdata_solto() {
  new_module
  printf 'module example.test/y\n\ngo 1.27\n' | put testdata/y/go.mod
  printf 'package y\n\nimport _ "github.com/docker/docker"\n' | put testdata/y/y.go
  run_check
  expect_hits "$(hit testdata/y/y.go:3 NG-container fora github.com/docker/docker)"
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

# O mesmo achado na mesma linha sai uma vez.
case_repeticao() {
  new_module
  printf 'package a\n\nfunc f() { run("docker", "docker") }\nfunc run(s ...string) {}\n' | put a/x.go
  run_check
  expect_hits "$(hit a/x.go:3 NG-container literal docker)"
}

# A saída sai em ordem de caminho, não na ordem de dependência do go list.
case_ordem() {
  new_module
  printf 'package a\n\nimport _ "example.test/x/z"\n\nvar s = "docker"\n' | put a/a.go
  printf 'package z\n\nvar s = "podman"\n' | put z/z.go
  run_check
  expect_hits "$(hit a/a.go:5 NG-container literal docker)" "$(hit z/z.go:3 NG-container literal podman)"
}

# Import com escape no texto: o escape é decodificado e a linha se acha.
case_import_com_escape() {
  new_module
  printf 'package q\n\nimport _ "github.com/docker/docker\\x2fclient"\n' | put q/q.go
  run_check
  expect_hits "$(hit q/q.go:3 NG-container import github.com/docker/docker/client)"
}

# Pasta rastreada como symlink: o Go compila o pacote pelo caminho do
# link, que não tem arquivo no índice; o achado sai na pasta, sem linha,
# em ordem de pasta (o go list põe kb antes de ka, que o importa).
case_import_sem_linha() {
  new_module
  printf 'package x\n\nimport _ "example.test/x/ka"\n' | put x/x.go
  printf 'package a\n\nimport _ "example.test/x/kb"\nimport _ "github.com/docker/docker/client"\n' |
    put testdata/a/a.go
  printf 'package b\n\nimport _ "github.com/moby/moby/client"\n' | put testdata/b/b.go
  ln -s testdata/a "$REPO/ka"
  ln -s testdata/b "$REPO/kb"
  git -C "$REPO" add ka kb
  run_check
  expect_hits "$(hit testdata/a/a.go:4 NG-container fora github.com/docker/docker/client)" \
    "$(hit testdata/b/b.go:3 NG-container fora github.com/moby/moby/client)" \
    "$(hit ka NG-container import github.com/docker/docker/client)" \
    "$(hit kb NG-container import github.com/moby/moby/client)"
}

case_framework_palavra; report "framework como palavra, camelCase e sigla (F08)" $?
case_framework_todo_modulo; report "F05 framework em todo o módulo" $?
case_import_formas_raras; report "F03 formas raras de import" $?
case_testdata_compilado; report "F01 testdata compilado" $?
case_symlink; report "F02 symlink" $?
case_goarch; report "F03 arquivo de outra arquitetura" $?
case_build_constraint; report "arquivo de outro GOOS ou ignorado" $?
case_gomod; report "F05 require e replace do go.mod" $?
case_gomod_ignore_e_tool; report "F07 ignore e tool do go.mod" $?
case_testdata_solto; report "módulo de testdata/ solto é lido fora do build" $?
case_erro_tolerado; report "erro de build constraint não sai 2" $?
case_repeticao; report "achado repetido sai uma vez" $?
case_ordem; report "saída em ordem de caminho" $?
case_import_com_escape; report "import com escape acha a linha" $?
case_import_sem_linha; report "import sem linha achável sai na pasta" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
