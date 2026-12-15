#!/usr/bin/env bash
# Testes de comportamento de scripts/check-terms.sh: lista de termos e detecção.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=check-terms_testlib.sh
source "$SCRIPT_DIR/check-terms_testlib.sh"

case_sem_lista() {
  new_repo
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"arquivo de DEVSTACK_FORBIDDEN_TERMS"* ]] && [[ "$ERR" == *ausente* ]] &&
    [[ "$ERR" != *"$REPO"* ]]
}

case_lista_sem_termo() {
  new_repo
  printf '# só comentário\n\n   \n# outro\n' > "$REPO/terms.txt"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"arquivo de DEVSTACK_FORBIDDEN_TERMS"* ]] || return 1
  [[ "$ERR" != *"$REPO"* ]] || return 1
  [[ "$ERR" == *"nenhum termo válido"* ]] || return 1
  run_check env FORBIDDEN_TERMS=$'\n  \n# x\n' bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"variável FORBIDDEN_TERMS"* ]] && [[ "$ERR" == *"nenhum termo válido"* ]]
}

# F21: a mensagem de falha fechada diz a fonte da lista, nunca o valor de
# DEVSTACK_FORBIDDEN_TERMS, que pode conter o termo ou ser o próprio termo.
case_fonte_sem_valor() {
  local home
  new_repo
  mkdir "$REPO/$T_A-dir"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/$T_A-dir/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A" || return 1
  [[ "$ERR" == *"arquivo de DEVSTACK_FORBIDDEN_TERMS"* ]] && [[ "$ERR" == *ausente* ]] || return 1

  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A" || return 1

  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/$T_A-dir" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A" || return 1
  [[ "$ERR" == *ilegível* ]] || return 1

  # Sem a variável, vale o caminho padrão: ele aparece com ~, nunca o HOME.
  home="$REPO/$T_A-home"
  mkdir "$home"
  run_check env -u FORBIDDEN_TERMS -u DEVSTACK_FORBIDDEN_TERMS HOME="$home" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A" || return 1
  [[ "$ERR" == *"arquivo padrão ~/.config/devstack-dev/forbidden-terms.txt"* ]]
}

case_termo_em_arquivo() {
  new_repo
  printf 'primeira\ntermo %s aqui\nterceira\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "arquivo.txt:2: termo proibido" ] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_caixa_diferente() {
  new_repo
  printf '%s no meio\n' "${T_A^^}" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "arquivo.txt:1: termo proibido" ] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_nao_rastreado() {
  new_repo
  printf 'limpo\n' > "$REPO/rastreado.txt"
  git -C "$REPO" add rastreado.txt
  printf '%s\n' "$T_A" > "$REPO/solto.txt"
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

case_termo_binario() {
  new_repo
  printf 'a\0b\n%s\0x\n' "$T_A" > "$REPO/bin.dat"
  git -C "$REPO" add bin.dat
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ "$OUT" = "bin.dat:2: termo proibido" ] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_espacos_na_lista() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="   $T_A   " bash "$CHECK"
  [ "$STATUS" -eq 1 ]
}

case_termo_no_nome() {
  new_repo
  printf 'conteudo limpo\n' > "$REPO/$T_A.txt"
  git -C "$REPO" add "$T_A.txt"
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [[ "$OUT" == *"caminho contém termo proibido"* ]] || return 1
  no_term "$OUT" "$T_A" && no_term "$ERR" "$T_A"
}

case_variavel_vence_arquivo() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf '%s\n' "$T_A" > "$REPO/terms.txt"
  run_check env FORBIDDEN_TERMS="$T_D" DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

case_repo_limpo() {
  new_repo
  printf 'nada aqui\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F03: índice corrompido é falha operacional (2), não "repositório limpo".
case_indice_corrompido() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf 'isto nao e um indice\n' > "$REPO/.git/index"
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

# F04: symlink é verificado pelo texto do link, sem seguir alvo no disco.
case_symlink() {
  new_repo
  ln -s "$T_A-alvo" "$REPO/link"
  git -C "$REPO" add link
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1

  new_repo
  ln -s 'alvo-ausente' "$REPO/pendente"
  git -C "$REPO" add pendente
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F05: submódulo só tem o caminho verificado.
case_submodulo() {
  new_repo
  git -C "$REPO" update-index --add \
    --cacheinfo 160000,1111111111111111111111111111111111111111,sub
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ]
}

# F07: locale fixo; termo acentuado casa em caixa diferente mesmo com LC_ALL=C.
case_locale_fixo() {
  new_repo
  printf 'TATU-AÇ%s no meio\n' 'ÃO' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env LC_ALL=C FORBIDDEN_TERMS="$T_E" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$OUT" "$T_E" && no_term "$ERR" "$T_E"
}

# F08: BOM e CR na lista de termos são limpos. O CR no nome vindo do git não
# é removido (F17): o nome segue intacto e só a impressão mostra o CR como ?.
case_bom_cr() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  printf '\xef\xbb\xbf   %s   \r\n' "$T_A" > "$REPO/terms.txt"
  run_check env -u FORBIDDEN_TERMS DEVSTACK_FORBIDDEN_TERMS="$REPO/terms.txt" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1

  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  printf '%s\n' "$T_A" > "$REPO/arquivo"$'\r'".txt"
  git -C "$REPO" add .
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  # F17: o CR do nome não é removido; a impressão mostra controle como ?.
  [ "$OUT" = "arquivo?.txt:1: termo proibido" ]
}

# F09: TMPDIR inutilizável é falha operacional (2), nunca 0 nem 1.
case_tmpdir_invalido() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env TMPDIR=/nao/existe FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

# F10: TMPDIR termina vazio nas saídas 0, 1 e 2.
case_tmpdir_limpo() {
  local td
  td="$(mktemp -d)"
  TMPDIRS+=("$td")
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env TMPDIR="$td" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 0 ] || return 1
  [ -z "$(ls -A "$td")" ] || return 1

  printf '%s\n' "$T_A" > "$REPO/arquivo2.txt"
  git -C "$REPO" add arquivo2.txt
  run_check env TMPDIR="$td" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  [ -z "$(ls -A "$td")" ] || return 1

  run_check env -u FORBIDDEN_TERMS TMPDIR="$td" \
    DEVSTACK_FORBIDDEN_TERMS="$REPO/ausente.txt" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  [ -z "$(ls -A "$td")" ]
}

# F11: nenhum termo da suíte aparece literal em arquivo versionado.
case_termos_fora_do_repo() {
  local t
  for t in "$T_A" "$T_B" "$T_C" "$T_D" "$T_E"; do
    run_check_in "$SCRIPT_DIR/.." env FORBIDDEN_TERMS="$t" bash "$CHECK"
    [ "$STATUS" -eq 0 ] || return 1
  done
}

# Um objeto de refs/replace/ não troca o blob que o índice aponta.
case_replace_blob() {
  local limpo
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  limpo="$(echo limpo | git -C "$REPO" hash-object -w --stdin)" || return 1
  git -C "$REPO" replace "$(git -C "$REPO" rev-parse :arquivo.txt)" "$limpo" || return 1
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "arquivo.txt:1: termo proibido" ]
}

case_sem_lista; report "sem lista falha fechado" $?
case_lista_sem_termo; report "lista só com comentários falha fechado" $?
case_fonte_sem_valor; report "F21 falha fechada sem o valor da variável" $?
case_termo_em_arquivo; report "termo em arquivo rastreado" $?
case_caixa_diferente; report "caixa diferente da lista" $?
case_nao_rastreado; report "termo só em arquivo não rastreado" $?
case_termo_binario; report "termo em arquivo binário" $?
case_espacos_na_lista; report "espaços nas pontas da lista" $?
case_termo_no_nome; report "termo no nome de arquivo rastreado" $?
case_variavel_vence_arquivo; report "FORBIDDEN_TERMS vence o arquivo" $?
case_repo_limpo; report "repositório limpo" $?
case_indice_corrompido; report "F03 índice corrompido sai 2" $?
case_symlink; report "F04 symlink pelo texto do link" $?
case_submodulo; report "F05 submódulo só confere caminho" $?
case_locale_fixo; report "F07 locale fixo" $?
case_bom_cr; report "F08 BOM e CR na lista" $?
case_tmpdir_invalido; report "F09 TMPDIR inválido sai 2" $?
case_tmpdir_limpo; report "F10 TMPDIR termina limpo" $?
case_termos_fora_do_repo; report "F11 termos da suíte fora do repositório" $?
case_replace_blob; report "git replace não troca o blob lido" $?

finish
