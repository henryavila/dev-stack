#!/usr/bin/env bash
# Testes do passo "pacotes permitidos" de scripts/gate.sh pelo grafo do go list
# (árvore fechada, D05-28): testdata/ importado, cada GOOS, testes, go list
# que falha, symlink importado e módulo ligado por replace, contra pacotes de
# fora do repositório (biblioteca padrão, cache de módulos, replace para fora),
# realpath que falha, GOROOT e GOMODCACHE sobre arquivo rastreado e pacote sem
# pasta (por um go falso).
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
# não é rastreado.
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

# Módulo em .x/ sob testdata/, ligado por replace: a pasta com ponto fica na
# raiz sem passar pelo realpath e conta.
case_modulo_em_pasta_com_ponto() {
  packages_repo internal/provider/tool
  replaced_module "$REPO/internal/provider/tool/testdata/.x/mod" \
    ./internal/provider/tool/testdata/.x/mod
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/provider/tool/testdata/.x/mod &&
    found 1
}

# realpath falso em <pasta>/realpath: com <marca> no caminho, o modo "falha"
# sai 1 e o modo "vazio" sai 0 sem imprimir; o resto vai ao realpath real.
fake_realpath() { # <pasta> <modo> <marca>
  local code=1
  [[ "$2" == falha ]] || code=0
  cat > "$1/realpath" << EOF
#!/usr/bin/env bash
case "\${!#}" in *$3*) exit $code ;; esac
exec $(printf '%q' "$(command -v realpath)") "\$@"
EOF
  chmod +x "$1/realpath"
}

# realpath que falha (ou não imprime) na pasta de um pacote de fora da raiz:
# o pacote não some calado, o passo dá 2.
case_realpath_do_pacote() { # <modo>
  local d bin
  new_dir d
  new_dir bin
  packages_repo internal/provider/tool
  ln -s "$REPO" "$d/marca-link"
  replaced_module "$REPO/internal/provider/tool/testdata/mod" \
    "$d/marca-link/internal/provider/tool/testdata/mod"
  fake_realpath "$bin" "$1" marca-link
  gate_env PATH="$bin:$PATH"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"realpath não resolveu $d/marca-link/"* ]]
}

# O mesmo no GOMODCACHE: sem a pasta do cache, nada é excluído com certeza.
case_realpath_do_cache() { # <modo>
  local c bin
  new_dir c
  new_dir bin
  packages_repo internal/domain
  mkdir "$c/marca-cache"
  fake_realpath "$bin" "$1" marca-cache
  gate_env PATH="$bin:$PATH" GOMODCACHE="$c/marca-cache"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"realpath não resolveu $c/marca-cache"* ]]
}

# GOMODCACHE na raiz, ou sobre o testdata/ de um módulo importado: cobre
# arquivo rastreado e esconderia o pacote; o passo dá 2.
case_modcache_rastreado() { # <pasta do cache relativa à raiz>
  packages_repo internal/provider/tool
  replaced_module "$REPO/internal/provider/tool/testdata/mod" \
    ./internal/provider/tool/testdata/mod
  git -C "$REPO" add -- internal go.mod
  gate_env GOMODCACHE="$REPO${1:+/$1}"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"GOMODCACHE ($REPO${1:+/$1}) fica no repositório e cobre arquivo rastreado"* ]]
}

# GOROOT físico dentro da raiz (cópia de symlinks em _goroot/, fora do ./...)
# com um arquivo rastreado: o passo dá 2.
case_goroot_rastreado() {
  local goroot
  goroot="$(readlink -f -- "$TOOLS/bin/go")"
  packages_repo internal/domain
  cp -as -- "${goroot%/bin/go}" "$REPO/_goroot" || return 1
  printf 'x\n' > "$REPO/_goroot/marca"
  git -C "$REPO" add -- _goroot/marca
  gate_env GOROOT="$REPO/_goroot"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"GOROOT ($REPO/_goroot) fica no repositório e cobre arquivo rastreado"* ]]
}

# go falso no .tools/bin do repositório temporário: o go real, e no go list
# -deps uma linha a mais (<linha>, com tabulação). O resto do .tools é o real.
fake_go() { # <linha>
  local f
  rm -- "$REPO/.tools"
  mkdir -p "$REPO/.tools/bin"
  for f in "$TOOLS"/bin/*; do
    ln -s "$(readlink -f -- "$f")" "$REPO/.tools/bin/${f##*/}"
  done
  rm -- "$REPO/.tools/bin/go"
  printf '%s\n' "$1" > "$REPO/.tools/linha"
  printf '#!/usr/bin/env bash\n%q "$@" || exit\ncase " $* " in *" -deps "*) cat %q ;; esac\n' \
    "$(readlink -f -- "$TOOLS/bin/go")" "$REPO/.tools/linha" > "$REPO/.tools/bin/go"
  chmod +x "$REPO/.tools/bin/go"
}

case_pacote_sem_pasta() {
  packages_repo internal/domain
  fake_go $'example.invalid/semdir\t'
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"go list: o pacote example.invalid/semdir não tem pasta"* ]]
}

# Pasta com componente "..": resolvida, cai num pacote listado e passa; lida
# como texto, seria um pacote novo.
case_pasta_com_ponto_ponto() {
  packages_repo internal/domain cmd/devstack
  fake_go "example.invalid/pp"$'\t'"$REPO/cmd/devstack/../../internal/domain"
  run_gate
  step_is "pacotes permitidos" 0 && found 0
}

# ADR 0025, item 6: o grafo do go list usa -tags=e2e; o pacote que só existe
# com a tag e importa testdata/ vira achado pelo grafo.
case_e2e_tag_no_grafo() {
  new_repo
  go_file internal/domain/d.go domain ""
  go_file internal/domain/testdata/evil/e.go evil ""
  go_file e2e/suite/e_test.go suite_test "import _ \"$MODULE/internal/domain/testdata/evil\""
  sed -i '1i //go:build e2e\n' "$REPO/e2e/suite/e_test.go"
  git -C "$REPO" add internal e2e
  run_gate
  step_is "pacotes permitidos" 1 && outside internal/domain/testdata/evil
}

case_testdata_importado; report "testdata/ importado é achado pelo grafo" $?
case_testdata_importado_so_no_windows; report "grafo de cada GOOS: importado só no windows é achado" $?
case_testdata_importado_por_teste; report "grafo com testes: testdata/ importado por _test.go é achado" $?
case_e2e_tag_no_grafo; report "tag e2e: pacote que só existe com a tag entra no grafo do pacotes permitidos" $?
case_grafo_falha; report "go list do grafo que falha dá 2" $?
case_symlink_para_pacote_listado; report "symlink para pacote listado é achado" $?
case_modulo_aninhado_replace; report "módulo aninhado em testdata/ por replace é achado" $?
case_replace_com_ponto_ponto; report "replace com .. é achado pela pasta limpa" $?
case_replace_por_symlink_de_fora; report "replace por symlink de fora para o repositório é achado" $?
case_replace_fora_do_repositorio; report "replace para fora do repositório fica fora" $?
case_stdlib_dentro_da_raiz; report "biblioteca padrão com GOROOT na raiz fica fora" $?
case_modcache_dentro_da_raiz; report "cache de módulos na raiz fica fora" $?
case_modulo_em_pasta_com_ponto; report "módulo em .x/ sob testdata/ é achado" $?
case_realpath_do_pacote falha; report "realpath que falha na pasta do pacote dá 2" $?
case_realpath_do_pacote vazio; report "realpath vazio na pasta do pacote dá 2" $?
case_realpath_do_cache falha; report "realpath que falha no GOMODCACHE dá 2" $?
case_realpath_do_cache vazio; report "realpath vazio no GOMODCACHE dá 2" $?
case_modcache_rastreado ""; report "GOMODCACHE na raiz dá 2" $?
case_modcache_rastreado internal/provider/tool/testdata; report "GOMODCACHE sobre testdata/ importado dá 2" $?
case_goroot_rastreado; report "GOROOT com arquivo rastreado dá 2" $?
case_pacote_sem_pasta; report "pacote sem pasta no go list dá 2" $?
case_pasta_com_ponto_ponto; report "pasta com .. é resolvida antes da conta" $?
finish
