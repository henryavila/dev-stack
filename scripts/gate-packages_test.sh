#!/usr/bin/env bash
# Testes do passo "pacotes permitidos" de scripts/gate.sh (árvore fechada,
# D05-28): pacote exato pela pasta dos .go rastreados, symlink sob internal/ e
# cmd/, o formato de scripts/gate-packages.txt e o auxiliar scripts/gate/.
# Os casos do grafo do go list ficam em gate-packages-grafo_test.sh. Cada caso
# monta um repositório git temporário com uma cópia do gate e verificadores
# falsos (gate_testlib.sh).
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do gate, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/gate_testlib.sh"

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

case_pacotes_permitidos() {
  local d
  for d in internal/domain internal/host/real internal/provider/vault \
    internal/platform/wsl internal/ui/cli cmd/devstack e2e/suite; do
    package_is "$d" 0 || return 1
  done
}

# As raízes internal/platform e internal/ui e o e2e/ (além de e2e/suite) não
# estão na lista.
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
    internal/provider/tool/testdata e2e/suite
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

# Roda o gate com <env...> e confere que a linha <n> com "é" deu erro.
accent_refused() { # <n> <env...>
  local n=$1
  shift
  gate_env "$@"
  run_gate
  step_is "pacotes permitidos" 2 &&
    [[ "$ERR" == *"scripts/gate-packages.txt:$n: linha que não é caminho exato"* ]]
}

# A regex da lista não depende do locale: "é" é erro em todo locale de
# `locale -a` e num pt_BR.UTF-8 gerado com localedef num temporário (LOCPATH),
# onde [A-Za-z] casa "é". Sem nenhum locale que não seja C, o caso sai 2
# (incompleto), nunca verde.
case_lista_locale() {
  local l n loc other=0
  local -a locales=()
  mapfile -t locales < <(locale -a 2>/dev/null)
  packages_repo internal/domain
  n="$(($(wc -l < "$LIST") + 1))"
  printf 'internal/provider/v\xc3\xa9u\n' >> "$LIST"
  for l in "${locales[@]}"; do
    accent_refused "$n" LC_ALL="$l" || return 1
    [[ "$l" =~ ^(C|POSIX)([._].*)?$ ]] || other=$((other + 1))
  done
  new_dir loc
  localedef -i pt_BR -f UTF-8 "$loc/pt_BR.UTF-8" > /dev/null 2>&1 || true
  if [[ -d "$loc/pt_BR.UTF-8" && -z "$(LOCPATH=$loc LC_ALL=pt_BR.UTF-8 bash -c : 2>&1)" ]]; then
    accent_refused "$n" LOCPATH="$loc" LC_ALL=pt_BR.UTF-8 || return 1
    other=$((other + 1))
  fi
  [[ "$other" -gt 0 ]] || return 2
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

case_auxiliar_ausente() {
  new_repo
  rm -r "$REPO/scripts/gate"
  run_gate
  [[ "$STATUS" -eq 2 && "$ERR" == *"auxiliar ausente: scripts/gate/packages.sh"* ]]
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
case_symlink_para_testdata; report "symlink para testdata/ é achado" $?
case_lista_de_pacotes_invalida; report "linha da lista que não é pacote exato dá 2" $?
case_lista_locale
LOCALE_STATUS=$?
if [[ "$LOCALE_STATUS" -eq 2 ]]; then
  echo "INCOMPLETO linha com é: nenhum locale além de C (localedef falhou)"
else
  report "linha com é dá 2 em todo locale, inclusive pt_BR.UTF-8" "$LOCALE_STATUS"
fi
case_lista_com_nul; report "byte NUL na lista dá 2" $?
case_lista_sem_newline_final; report "última linha sem newline vale" $?
case_lista_de_pacotes_ausente; report "lista de pacotes ausente dá 2" $?
case_auxiliar_ausente; report "scripts/gate/packages.sh ausente dá 2" $?
[[ "$LOCALE_STATUS" -ne 2 || "$FAILED" -ne 0 ]] || exit 2
finish
