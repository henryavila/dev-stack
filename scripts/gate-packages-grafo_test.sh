#!/usr/bin/env bash
# Testes do passo "pacotes permitidos" de scripts/gate.sh pelo grafo do go list
# (árvore fechada, D05-28): testdata/ importado, cada GOOS, testes, go list
# que falha, symlink importado e módulo ligado por replace, contra pacotes de
# fora do repositório (biblioteca padrão, cache de módulos, replace para fora).
# Os casos da lista e da pasta dos .go ficam em gate-packages_test.sh.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

# testdata/ importado vira pacote do binário: o grafo do go list o acha.
case_testdata_importado() {
  packages_repo internal/provider/tool
  add_go internal/provider/tool/testdata/evil/e.go evil ""
  main_imports main.go internal/provider/tool/testdata/evil
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/provider/tool/testdata/evil &&
    found 1
}

# O grafo vem de cada GOOS do gate: importado só no windows também é achado.
case_testdata_importado_so_no_windows() {
  packages_repo internal/provider/tool
  add_go internal/provider/tool/testdata/evil/e.go evil ""
  add_go cmd/devstack/main.go main "func main() {}"
  add_go cmd/devstack/w_windows.go main \
    "import _ \"$MODULE/internal/provider/tool/testdata/evil\""
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/provider/tool/testdata/evil
}

# O grafo inclui os testes (-test): testdata/ importado só por _test.go é achado.
case_testdata_importado_por_teste() {
  packages_repo internal/domain
  add_go internal/domain/testdata/fx/f.go fx ""
  add_go internal/domain/d_test.go p "import _ \"$MODULE/internal/domain/testdata/fx\""
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/domain/testdata/fx
}

# go list que falha (importação que não existe) deixa o passo incompleto.
case_grafo_falha() {
  packages_repo internal/domain
  main_imports main.go internal/naoexiste
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2
}

# Symlink rastreado para um pacote listado: achado como symlink e, importado,
# como pacote fora da lista pelo grafo.
case_symlink_para_pacote_listado() {
  packages_repo internal/provider/tool
  ln -s tool "$REPO/internal/provider/novo"
  git -C "$REPO" add internal/provider/novo
  main_imports main.go internal/provider/novo
  run_gate
  step_is "pacotes permitidos" 1 &&
    [[ "$OUT" == *$'\n'"internal/provider/novo: symlink rastreado sob internal/ ou cmd/"* ]] &&
    outside internal/provider/novo && found 2
}

# Módulo <caminho> em <pasta> (go.mod e e.go), com require e replace no go.mod
# raiz para <alvo do replace> e importado pelo cmd/devstack.
replaced_module() { # <pasta> <alvo do replace>
  mkdir -p "$1"
  printf 'module example.invalid/evil\n\ngo 1.21\n' > "$1/go.mod"
  printf 'package evil\n' > "$1/e.go"
  printf '\nrequire example.invalid/evil v0.0.0\n\nreplace example.invalid/evil => %s\n' \
    "$2" >> "$REPO/go.mod"
  add_go cmd/devstack/main.go main 'import _ "example.invalid/evil"

func main() {}'
}

# O cenário da revisão: módulo aninhado sob testdata/, ligado por replace
# local e importado pelo cmd. O go list diz Module.Main=false; a pasta fica no
# repositório e conta.
case_modulo_aninhado_replace() {
  packages_repo internal/provider/tool
  replaced_module "$REPO/internal/provider/tool/testdata/mod" \
    ./internal/provider/tool/testdata/mod
  git -C "$REPO" add -- internal go.mod
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/provider/tool/testdata/mod && found 1
}

case_replace_com_ponto_ponto() {
  packages_repo internal/provider/tool
  replaced_module "$REPO/internal/provider/tool/testdata/mod" \
    ./internal/provider/tool/testdata/../testdata/mod
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/provider/tool/testdata/mod && found 1
}

# Replace para um caminho de fora que é symlink para dentro do repositório: a
# pasta resolvida fica na raiz e conta.
case_replace_por_symlink_de_fora() {
  local d
  new_dir d
  packages_repo internal/provider/tool
  ln -s "$REPO" "$d/link"
  replaced_module "$REPO/internal/provider/tool/testdata/mod" \
    "$d/link/internal/provider/tool/testdata/mod"
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/provider/tool/testdata/mod && found 1
}

case_replace_fora_do_repositorio() {
  local d
  new_dir d
  packages_repo internal/provider/tool
  replaced_module "$d/evil" "$d/evil"
  run_gate
  step_is "pacotes permitidos" 0 && found 0
}

# GOROOT dado por um caminho dentro da raiz, como o .tools/ do repositório
# real: a biblioteca padrão fica dentro dela e continua fora da conta. O link
# não tem "/." no caminho, para a pasta não ser resolvida para fora.
case_stdlib_dentro_da_raiz() {
  local goroot
  goroot="$(readlink -f -- "$TOOLS/bin/go")"
  packages_repo internal/domain
  ln -s "${goroot%/bin/go}" "$REPO/goroot"
  add_go internal/domain/d_test.go p 'import "fmt"

var _ = fmt.Sprint'
  gate_env GOROOT="$REPO/goroot"
  run_gate
  step_is "pacotes permitidos" 0 && found 0
}

# Zip de módulo example.invalid/dep v0.1.0 em <arquivo>, pelo go fixado.
dep_zip() { # <arquivo>
  local src
  new_dir src
  cat > "$src/zip.go" << 'GO'
package main

import (
	"archive/zip"
	"os"
)

func main() {
	f, _ := os.Create(os.Args[1])
	w := zip.NewWriter(f)
	for name, body := range map[string]string{"go.mod": "module example.invalid/dep\n", "d.go": "package dep\n"} {
		x, _ := w.Create("example.invalid/dep@v0.1.0/" + name)
		_, _ = x.Write([]byte(body))
	}
	_ = w.Close()
	_ = f.Close()
}
GO
  (cd "$src" && GOFLAGS='' GOENV=off GOWORK=off "$TOOLS/bin/go" run zip.go "$1")
}

# GOMODCACHE dentro da raiz: a dependência baixada (de um proxy file://) fica
# dentro dela e continua fora da conta.
case_modcache_dentro_da_raiz() {
  local proxy
  packages_repo internal/domain
  proxy="$REPO/.proxy/example.invalid/dep/@v"
  mkdir -p "$proxy"
  printf 'module example.invalid/dep\n' > "$proxy/v0.1.0.mod"
  printf '{"Version":"v0.1.0"}\n' > "$proxy/v0.1.0.info"
  printf 'v0.1.0\n' > "$proxy/list"
  dep_zip "$proxy/v0.1.0.zip" || return 1
  (cd "$REPO" && GOFLAGS=-modcacherw GOENV=off GOWORK=off GOSUMDB=off \
    GOPROXY="file://$REPO/.proxy" GOMODCACHE="$REPO/.modcache" \
    "$TOOLS/bin/go" get example.invalid/dep@v0.1.0 > /dev/null 2>&1) || return 1
  add_go cmd/devstack/main.go main 'import _ "example.invalid/dep"

func main() {}'
  gate_env GOMODCACHE="$REPO/.modcache" GOPROXY=off
  run_gate
  step_is "pacotes permitidos" 0 && found 0
}

case_testdata_importado; report "testdata/ importado é achado pelo grafo" $?
case_testdata_importado_so_no_windows; report "grafo de cada GOOS: importado só no windows é achado" $?
case_testdata_importado_por_teste; report "grafo com testes: testdata/ importado por _test.go é achado" $?
case_grafo_falha; report "go list do grafo que falha dá 2" $?
case_symlink_para_pacote_listado; report "symlink para pacote listado é achado" $?
case_modulo_aninhado_replace; report "módulo aninhado em testdata/ por replace é achado" $?
case_replace_com_ponto_ponto; report "replace com .. é achado pela pasta limpa" $?
case_replace_por_symlink_de_fora; report "replace por symlink de fora para o repositório é achado" $?
case_replace_fora_do_repositorio; report "replace para fora do repositório fica fora" $?
case_stdlib_dentro_da_raiz; report "biblioteca padrão com GOROOT na raiz fica fora" $?
case_modcache_dentro_da_raiz; report "cache de módulos na raiz fica fora" $?
finish
