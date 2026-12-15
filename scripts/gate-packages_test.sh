#!/usr/bin/env bash
# Testes do passo "pacotes permitidos" de scripts/gate.sh (árvore fechada,
# D05-28): pacote exato pela pasta dos .go rastreados e pelo grafo do go list,
# symlink sob internal/ e cmd/, e o formato de scripts/gate-packages.txt.
# Cada caso monta um repositório git temporário com uma cópia do gate e
# verificadores falsos (gate_testlib.sh).
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

LIST=""

# Pacote em <pasta> (arquivo .go rastreado) tem o resultado dado no passo.
package_is() { # <pasta> <código>
  local pkg="${1##*/}"
  new_repo
  [[ "$1" != "." ]] || pkg=raiz
  go_file "$1/p.go" "${pkg//[^a-z]/}" ""
  git -C "$REPO" add -- "$1/p.go"
  run_gate
  step_is "pacotes permitidos" "$2" || return 1
  [[ "$2" -eq 0 || "$OUT" == *$'\n'"$1: pacote fora de scripts/gate-packages.txt"* ]]
}

# Repositório com um p.go rastreado em cada <pasta>.
packages_repo() { # <pasta...>
  local d
  new_repo
  LIST="$REPO/scripts/gate-packages.txt"
  for d in "$@"; do
    go_file "$d/p.go" p ""
    git -C "$REPO" add -- "$d/p.go"
  done
}

# Rastreia um .go de <pacote> com o <corpo> dado.
add_go() { # <arquivo> <pacote> <corpo>
  go_file "$1" "$2" "$3"
  git -C "$REPO" add -- "$1"
}

# cmd/devstack/<arquivo> no pacote main, importando <pacote do módulo>.
main_imports() { # <arquivo> <pacote relativo ao módulo>
  add_go "cmd/devstack/$1" main "import _ \"$MODULE/$2\"

func main() {}"
}

# Verdadeiro quando o passo achou <pasta> fora da lista.
outside() { # <pasta>
  [[ "$OUT" == *$'\n'"$1: pacote fora de scripts/gate-packages.txt"* ]]
}

found() { # <total>
  [[ "$OUT" == *$'\n'"total: $1 achado(s)"$'\n'* ]]
}

case_pacotes_permitidos() {
  local d
  for d in internal/domain internal/host/real internal/provider/vault \
    internal/platform/wsl internal/ui/cli cmd/devstack; do
    package_is "$d" 0 || return 1
  done
}

# As raízes internal/platform e internal/ui e o e2e não estão na lista.
case_pacotes_fora_da_lista() {
  local d
  for d in internal/domainx internal/ui internal/platform e2e pkg/novo \
    cmd/outro . internal/novo internal/provider/novo internal/provider/vault/sub; do
    package_is "$d" 1 || return 1
  done
}

# Árvore fechada: o núcleo, os dez providers, os três adaptadores e ui/cli
# passam; o pacote de teste externo (domain_test) fica na pasta de domain;
# testdata/ que ninguém importa não é pacote; comentário recuado e linha só
# de brancos na lista são ignorados.
case_arvore_fechada_listada() {
  packages_repo cmd/devstack internal/{domain,config,resolve,plan,state,app} \
    internal/host internal/host/real internal/provider internal/testkit \
    internal/provider/{package,tool,php,service,worker,site,ca,file,vault,step} \
    internal/platform/{linux,wsl,macos} internal/ui/cli \
    internal/provider/tool/testdata
  add_go internal/domain/x_test.go p_test ""
  printf '  # comentário recuado\n \t \n\n' >> "$LIST"
  run_gate
  step_is "pacotes permitidos" 0 && found 0
}

# Pacote exato: subpacote de pacote listado é achado, e e2e/ não está na lista.
case_arvore_fechada_subpacotes() {
  local d
  local -a dirs=(internal/provider/tool/sub internal/domain/sub
    internal/host/real/sub internal/platform/wsl/sub internal/ui/tui
    internal/testkit/sub cmd/devstack/sub e2e/linux)
  packages_repo "${dirs[@]}"
  run_gate
  step_is "pacotes permitidos" 1 || return 1
  for d in "${dirs[@]}"; do
    outside "$d" || return 1
  done
  found "${#dirs[@]}"
}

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

# Symlink rastreado para testdata/, que ninguém importa: só o symlink o acha
# (o ./... do go não segue symlink).
case_symlink_para_testdata() {
  packages_repo internal/provider/tool
  add_go internal/provider/tool/testdata/evil/e.go evil ""
  ln -s tool/testdata/evil "$REPO/internal/provider/evil"
  git -C "$REPO" add internal/provider/evil
  run_gate
  step_is "pacotes permitidos" 1 &&
    [[ "$OUT" == *$'\n'"internal/provider/evil: symlink rastreado sob internal/ ou cmd/"* ]] &&
    found 1
}

# Linha que não é caminho exato de pacote é erro, nunca normalizada (os nomes
# não estão na lista; normalizados, passariam); a repetida também. O passo
# dá 2 e diz o número e o motivo de cada linha ruim.
case_lista_de_pacotes_invalida() {
  local i n
  local -a bad=('internal/novo/' './internal/novo1' 'internal/novo2 '
    ' internal/novo3' $'internal/novo4\t' 'internal/novo5 # x' $'internal/novo6\r'
    'internal/novo7/*' 'internal/n?vo8' 'internal//novo9' '/internal/novo10'
    'internal/../novo11' 'internal/./novo12')
  packages_repo internal/domain
  n="$(wc -l < "$LIST")"
  printf '%s\n' "${bad[@]}" internal/domain >> "$LIST"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 || return 1
  for ((i = 1; i <= ${#bad[@]}; i++)); do
    [[ "$ERR" == *"scripts/gate-packages.txt:$((n + i)): linha que não é caminho exato"* ]] ||
      return 1
  done
  [[ "$ERR" == *"scripts/gate-packages.txt:$((n + i)): pacote repetido"* ]]
}

# A regex da lista não depende do locale: "é" é erro em todo locale que
# existe aqui (os de `locale -a` e, se instalados, pt_BR e en_US UTF-8).
case_lista_locale() {
  local l n tried=0
  local -a locales=()
  mapfile -t locales < <(locale -a 2>/dev/null)
  packages_repo internal/domain
  n="$(($(wc -l < "$LIST") + 1))"
  printf 'internal/provider/v\xc3\xa9u\n' >> "$LIST"
  for l in "${locales[@]}" pt_BR.UTF-8 en_US.UTF-8; do
    [[ -z "$(LC_ALL=$l bash -c : 2>&1)" ]] || continue
    tried=$((tried + 1))
    gate_env LC_ALL="$l"
    run_gate
    step_is "pacotes permitidos" 2 || return 1
    [[ "$ERR" == *"scripts/gate-packages.txt:$n: linha que não é caminho exato"* ]] || return 1
  done
  [[ "$tried" -gt 0 ]]
}

# Byte NUL na lista é erro: o read do bash o descartaria e "internal/no<NUL>vo"
# viraria internal/novo.
case_lista_com_nul() {
  packages_repo internal/novo
  printf 'internal/no\0vo\n' >> "$LIST"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"scripts/gate-packages.txt: byte NUL"* ]]
}

# A última linha sem \n continua valendo.
case_lista_sem_newline_final() {
  local body
  packages_repo internal/testkit
  body="$(grep -v -x internal/testkit "$LIST")"
  printf '%s\ninternal/testkit' "$body" > "$LIST"
  run_gate
  step_is "pacotes permitidos" 0 && found 0
}

case_lista_de_pacotes_ausente() {
  new_repo
  rm "$REPO/scripts/gate-packages.txt"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is "pacotes permitidos" 2
}

case_pacotes_permitidos; report "pacotes da lista passam" $?
case_pacotes_fora_da_lista; report "pacote fora da lista é achado" $?
case_arvore_fechada_listada; report "árvore fechada: pacotes da lista passam" $?
case_arvore_fechada_subpacotes; report "árvore fechada: subpacote fora da lista é achado" $?
case_testdata_importado; report "testdata/ importado é achado pelo grafo" $?
case_testdata_importado_so_no_windows; report "grafo de cada GOOS: importado só no windows é achado" $?
case_testdata_importado_por_teste; report "grafo com testes: testdata/ importado por _test.go é achado" $?
case_grafo_falha; report "go list do grafo que falha dá 2" $?
case_symlink_para_pacote_listado; report "symlink para pacote listado é achado" $?
case_symlink_para_testdata; report "symlink para testdata/ é achado" $?
case_lista_de_pacotes_invalida; report "linha da lista que não é pacote exato dá 2" $?
case_lista_locale; report "linha com é dá 2 em todo locale" $?
case_lista_com_nul; report "byte NUL na lista dá 2" $?
case_lista_sem_newline_final; report "última linha sem newline vale" $?
case_lista_de_pacotes_ausente; report "lista de pacotes ausente dá 2" $?
finish
