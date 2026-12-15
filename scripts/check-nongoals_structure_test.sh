#!/usr/bin/env bash
# Testes de comportamento de scripts/check-nongoals.sh: estrutura que o
# verificador não analisa (vendor/, go.work, submódulo) vira achado, e o
# que ele não consegue ler sai 2. Mesmo esquema de
# scripts/check-nongoals_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=nongoals/test-helpers.sh
source "$SCRIPT_DIR/nongoals/test-helpers.sh"

VENDOR='dependências vendorizadas não são suportadas (exigem ADR)'
WORK='workspace não suportado (exige ADR)'

# vendor/ rastreado: o Go fixado não lê vendor/ (-mod=readonly), então a
# pasta vira achado; o literal do código vendorizado conta também.
case_vendor() {
  new_module
  printf 'module example.test/x\n\ngo 1.27\n\nrequire github.com/foo/exec v1.0.0\n' | put go.mod
  printf 'package a\n\nimport _ "github.com/foo/exec"\n' | put a/a.go
  printf '# github.com/foo/exec v1.0.0\n## explicit\ngithub.com/foo/exec\n' | put vendor/modules.txt
  put vendor/github.com/foo/exec/exec.go <<'EOF'
package exec

import "os/exec"

func R() { _ = exec.Command("docker").Run() }
EOF
  printf 'x\n' | put tools/vendor/README
  run_check
  expect_hits "tools/vendor/: $VENDOR" "vendor/: $VENDOR" \
    "$(hit vendor/github.com/foo/exec/exec.go:5 NG-container literal docker)"
}

# go.work com use de um módulo de testdata/: o workspace é achado, o
# módulo raiz continua analisado (GOWORK=off) e o módulo de testdata/,
# que nada compila, é lido como fora do build.
case_gowork_use() {
  new_module
  printf 'go 1.27\n\nuse ./testdata/m\n' | put go.work
  printf 'module example.test/m\n\ngo 1.27\n' | put testdata/m/go.mod
  printf 'package m\n\nimport _ "github.com/docker/docker/client"\n' | put testdata/m/m.go
  printf 'package a\n\nimport _ "github.com/moby/moby/client"\n' | put a/a.go
  run_check
  expect_hits "go.work: $WORK" \
    "$(hit a/a.go:3 NG-container import github.com/moby/moby/client)" \
    "$(hit testdata/m/m.go:3 NG-container fora github.com/docker/docker/client)"
}

# go.work com replace, e go.work.sum em qualquer pasta; caractere de
# controle no caminho aparece como ?.
case_gowork_replace() {
  new_module
  printf 'go 1.27\n\nuse .\n\nreplace example.test/z => github.com/docker/docker v1.0.0\n' | put go.work
  printf '\n' | put sub/go.work.sum
  printf '\n' | put $'a\rb/go.work'
  run_check
  expect_hits "a?b/go.work: $WORK" "go.work: $WORK" "sub/go.work.sum: $WORK"
}

# Um GOWORK do ambiente não muda o que o verificador lê.
case_gowork_do_ambiente() {
  local d
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  printf 'go 1.27\n\nuse ./m\n' > "$d/go.work"
  new_module
  printf 'package a\n\nimport _ "github.com/moby/moby/client"\n' | put a/a.go
  export GOWORK="$d/go.work"
  run_check
  unset GOWORK
  expect_hits "$(hit a/a.go:3 NG-container import github.com/moby/moby/client)"
}

# replace local para pasta que não é módulo rastreado: no checkout de quem
# compila, o Go lê código que o índice não tem.
case_replace_fora() {
  new_module
  put go.mod <<'EOF'
module example.test/x

go 1.27

replace github.com/foo/a => ../fora
replace github.com/foo/b => /opt/b
replace github.com/foo/c => ./nao-rastreado
replace github.com/foo/d => ./local
replace github.com/foo/e => ./semmod
EOF
  printf 'module github.com/foo/d\n\ngo 1.27\n' | put local/go.mod
  printf 'package semmod\n' | put semmod/x.go
  run_check
  expect_hits 'go.mod: replace local "../fora" não aponta para módulo rastreado (exige ADR)' \
    'go.mod: replace local "/opt/b" não aponta para módulo rastreado (exige ADR)' \
    'go.mod: replace local "./nao-rastreado" não aponta para módulo rastreado (exige ADR)' \
    'go.mod: replace local "./semmod" não aponta para módulo rastreado (exige ADR)'
}

# Symlink rastreado que sai da árvore: o alvo não está no índice.
case_symlink_fora() {
  new_module
  printf 'package a\n' | put _a/ok.txt
  ln -s /dev/null "$REPO/_a/x.go"
  ln -s ../../fora "$REPO/ext"
  ln -s ok.txt "$REPO/_a/dentro.go"
  git -C "$REPO" add _a/x.go ext _a/dentro.go
  run_check
  expect_hits '_a/x.go: symlink para fora do repositório não é suportado (exige ADR)' \
    'ext: symlink para fora do repositório não é suportado (exige ADR)'
}

# Symlink rastreado cujo alvo não existe na árvore é achado "quebrado",
# falte a pasta do alvo ou só o arquivo, inclusive por cadeia; o que sai
# da árvore continua "para fora", mesmo quando o alvo não existe.
case_symlink_quebrado() {
  local q='symlink quebrado: o alvo não existe no repositório'
  local f='symlink para fora do repositório não é suportado (exige ADR)'
  new_module
  mkdir -p "$REPO/d"
  ln -s nada/x "$REPO/a"
  ln -s nada.txt "$REPO/b"
  ln -s ../../fora/nada/x "$REPO/c"
  ln -s ../a "$REPO/d/e"
  ln -s /nada-l2b/x "$REPO/f"
  git -C "$REPO" add a b c d/e f
  run_check
  expect_hits "a: $q" "b: $q" "c: $f" "d/e: $q" "f: $f"
}

case_submodulo() {
  new_module
  git -C "$REPO" update-index --add --cacheinfo 160000,1111111111111111111111111111111111111111,lib/sub
  run_check
  expect_hits 'lib/sub/: submódulo não suportado (exige ADR)'
}

# .go com caractere de controle no caminho sai 2 antes do go list, sem
# imprimir o nome cru.
case_controle_no_caminho() {
  local c
  for c in $'\n' $'\t' $'\r' $'\x01' $'\x1f'; do
    new_module
    printf 'package a\n\nvar s = "docker"\n' | put "a/x${c}y.go"
    run_check
    [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] || return 1
    [[ "$ERR" == *"caractere de controle"* ]] && [[ "$ERR" != *"x${c}y"* ]] || return 1
  done
  new_module
  printf 'nada\n' | put $'notas\r.txt'
  run_check
  expect_clean
}

# .go que não se lê (symlink pendente) sai 2, mesmo fora do build.
case_leitura_falha() {
  new_module
  mkdir -p "$REPO/_x"
  ln -s nada.go "$REPO/_x/d.go"
  git -C "$REPO" add _x/d.go
  run_check
  [ "$STATUS" -eq 2 ] && [ -z "$OUT" ] && [[ "$ERR" == *"não foi possível ler _x/d.go"* ]]
}

# Falha ao ler o go.mod para antes do go list. A tabela de regras quebrada
# só existe numa cópia do verificador dentro da fixture.
case_falha_no_gomod() {
  new_module
  mkdir -p "$REPO/scripts"
  cp -R "$SCRIPT_DIR/check-nongoals.sh" "$SCRIPT_DIR/nongoals" "$REPO/scripts/"
  printf 'NG-x bogus y\n' >> "$REPO/scripts/nongoals/rules.txt"
  printf 'package b\n\nimport (\n x y z\n)\n' | put b/b.go
  STATUS=0
  ERR="$(cd "$REPO" && bash scripts/check-nongoals.sh 2>&1 >/dev/null)" || STATUS=$?
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"linha inválida na tabela de regras"* ]] &&
    [[ "$ERR" != *"erro do Go"* ]]
}

# Arquivo cgo de outro GOOS: o Go só o compila com cgo ligado, que o
# cross-compile desliga por padrão.
case_cgo_de_outro_goos() {
  new_module
  printf '//go:build darwin\n\npackage a\n\n// #include <stdio.h>\nimport "C"\nimport _ "fyne.io/fyne"\n' |
    put a/c_darwin.go
  printf 'package a\n' | put a/a.go
  run_check
  expect_hits "$(hit a/c_darwin.go:7 NG-gui import fyne.io/fyne)"
}

case_vendor; report "F01 vendor/ rastreado é achado" $?
case_gowork_use; report "F02 go.work com use de testdata/" $?
case_gowork_replace; report "F02 go.work com replace e go.work.sum" $?
case_gowork_do_ambiente; report "GOWORK do ambiente não muda a leitura" $?
case_replace_fora; report "replace local fora do índice é achado" $?
case_symlink_fora; report "symlink para fora do repositório é achado" $?
case_symlink_quebrado; report "symlink quebrado é achado com mensagem própria" $?
case_submodulo; report "submódulo é achado" $?
case_controle_no_caminho; report "F06 controle no caminho de .go sai 2" $?
case_leitura_falha; report ".go ilegível sai 2" $?
case_falha_no_gomod; report "falha ao ler o go.mod para antes do go list" $?
case_cgo_de_outro_goos; report "cgo de outro GOOS é compilado" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
