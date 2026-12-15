#!/usr/bin/env bash
# Testes do modo --objects de scripts/check-terms.sh (ADR 0016) direto, nos
# registros e nos campos que o passo do PR não exercita: tag anotada,
# cabeçalhos do commit e da tag, mensagem em outra codificação, registro
# malformado e o argv do git.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=check-terms_testlib.sh
source "$SCRIPT_DIR/check-terms_testlib.sh"

cgit() {
  git -C "$REPO" -c user.name=t -c user.email=t@example.invalid \
    -c commit.gpgsign=false -c tag.gpgsign=false -c advice.nestedTag=false "$@"
}

# Repositório com um commit limpo.
base_repo() {
  new_repo
  echo limpo > "$REPO/LEIA"
  cgit add LEIA && cgit commit -q -m base
}

rev() {
  git -C "$REPO" rev-parse "$@"
}

short() {
  git -C "$REPO" rev-parse --short "$1"
}

# Roda o --objects com os registros $1 no stdin e a lista $2 (padrão: T_A).
run_objects() { # <registros> [lista]
  run_check env FORBIDDEN_TERMS="${2:-$T_A}" \
    bash -c 'printf "%s" "$1" | bash "$2" --objects' _ "$1" "$CHECK"
}

no_leak() { # [termo]
  no_term "$OUT" "${1:-$T_A}" && no_term "$ERR" "${1:-$T_A}"
}

found() { # <linha> [termo]
  [ "$STATUS" -eq 1 ] && [ "$OUT" = "$1" ] && no_leak "${2:-}"
}

# D05-05: termo só na mensagem de uma tag anotada, também dentro de uma tag
# de tag; o commit da tag está limpo.
case_tag_mensagem() {
  base_repo || return 1
  cgit tag -a -m "nota $T_A" v1 && cgit tag -a -m limpa v2 v1 || return 1
  run_objects "tag $(rev v2)"$'\n'
  found "tag $(short v1) (mensagem):1: termo proibido" || return 1
  cgit tag -a -m limpa v3 || return 1
  run_objects "tag $(rev v3)"$'\ncommit '"$(rev HEAD)"$'\n'
  [ "$STATUS" -eq 0 ]
}

# HARD GATE: o nome interno da tag e o tagger também contam.
case_tag_cabecalho() {
  base_repo || return 1
  cgit tag -a -m limpa "v-$T_A" || return 1
  run_objects "tag $(rev "v-$T_A")"$'\n'
  found "tag $(short "v-$T_A") (cabeçalho):2: termo proibido" || return 1
  GIT_COMMITTER_EMAIL="x@$T_A.invalid" cgit tag -a -m limpa v1 || return 1
  run_objects "tag $(rev v1)"$'\n'
  found "tag $(short v1) (cabeçalho):3: termo proibido"
}

# F2: mensagem gravada em ISO-8859-1 (cabeçalho encoding) com o termo
# acentuado; a lista é UTF-8.
case_mensagem_latin1() {
  local term="$T_B-se""cret"$'\xc3\xa1'
  base_repo || return 1
  printf 'assunto %s\n' "$T_B-se""cret"$'\xe1' > "$REPO/.git/msg-latin1"
  echo outro >> "$REPO/LEIA"
  cgit -c i18n.commitEncoding=ISO-8859-1 commit -q -a -F "$REPO/.git/msg-latin1" || return 1
  run_objects "commit $(rev HEAD)"$'\n' "$term"
  found "commit $(short HEAD) (mensagem):1: termo proibido" "$term"
}

# HARD GATE: e-mail do autor com o termo; a linha 1 dos cabeçalhos é o autor.
case_autor_email() {
  base_repo || return 1
  echo outro >> "$REPO/LEIA"
  GIT_AUTHOR_EMAIL="x@$T_A.invalid" cgit commit -q -a -m limpo || return 1
  run_objects "commit $(rev HEAD)"$'\n'
  found "commit $(short HEAD) (cabeçalho):1: termo proibido"
}

# HARD GATE: cabeçalho extra do objeto do commit; tree e parent não contam
# como linha.
case_cabecalho_extra() {
  local c
  base_repo || return 1
  c="$(printf 'tree %s\nparent %s\nauthor a <a@x.invalid> 1 +0000\ncommitter a <a@x.invalid> 1 +0000\nextra valor-%s\n\nlimpo\n' \
    "$(rev 'HEAD^{tree}')" "$(rev HEAD)" "$T_A" |
    git -C "$REPO" hash-object -t commit -w --literally --stdin)" || return 1
  run_objects "commit $c"$'\n'
  found "commit $(short "$c") (cabeçalho):3: termo proibido"
}

# F9: um arquivo chamado "(mensagem)" não se confunde com a mensagem: com o
# termo na linha 1 dos dois, saem duas linhas diferentes.
case_rotulo_mensagem() {
  local c
  base_repo || return 1
  printf '%s\n' "$T_A" > "$REPO/(mensagem)"
  cgit add . && cgit commit -q -m "$T_A" || return 1
  c="$(short HEAD)"
  run_objects "commit $(rev HEAD)"$'\n'
  [ "$STATUS" -eq 1 ] && no_leak &&
    [ "$OUT" = "commit $c: (mensagem):1: termo proibido"$'\n'"commit $c (mensagem):1: termo proibido" ]
}

# Registro malformado sai 2 sem repetir o valor.
case_registro_invalido() {
  local blob rec
  base_repo || return 1
  blob="$(rev HEAD:LEIA)"
  for rec in "commit $T_A" "$T_A" "outro $T_A" "commit $blob" "tag $blob" "range $blob"; do
    run_objects "$rec"$'\n'
    [ "$STATUS" -eq 2 ] && no_leak || return 1
  done
  run_check env FORBIDDEN_TERMS="$T_A" bash "$CHECK" "--$T_A"
  [ "$STATUS" -eq 2 ] && no_leak
}

# F6: só sha em hexadecimal vai ao argv do git (e dos outros comandos): nem
# o valor de um registro malformado, nem o nome da ref.
case_argv_so_sha() {
  local repo wrap log cmd real rec
  base_repo || return 1
  repo="$REPO"
  wrap="$(mktemp -d)"
  TMPDIRS+=("$wrap")
  log="$wrap/argv.log"
  : > "$log"
  for cmd in git grep cat sed awk tail; do
    real="$(type -P "$cmd")"
    cat > "$wrap/$cmd" << EOF
#!/usr/bin/env bash
printf '%s\n' "$cmd \$*" >> "\$ARGV_LOG"
exec "$real" "\$@"
EOF
    chmod +x "$wrap/$cmd"
  done
  for rec in "commit $T_A" "tag $T_A" "range $T_A $T_A" "range $(rev HEAD) $T_A" "ref x-$T_A"; do
    run_check_in "$repo" env PATH="$wrap:$PATH" ARGV_LOG="$log" FORBIDDEN_TERMS="$T_A" \
      bash -c 'printf "%s\n" "$1" | bash "$2" --objects' _ "$rec" "$CHECK"
    [ "$STATUS" -ne 0 ] || return 1
  done
  [ -s "$log" ] && no_term "$(<"$log")" "$T_A"
}

# Sem a biblioteca terms/objects.sh ao lado, o --objects sai 2.
case_sem_biblioteca() {
  local d
  base_repo || return 1
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  cp "$CHECK" "$d/"
  run_check env FORBIDDEN_TERMS="$T_A" \
    bash -c 'printf "%s" "$1" | bash "$2" --objects' _ "ref x"$'\n' "$d/check-terms.sh"
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"biblioteca ausente"* ]]
}

case_tag_mensagem; report "--objects: termo só na mensagem de tag anotada" $?
case_tag_cabecalho; report "--objects: termo no nome interno e no tagger da tag" $?
case_mensagem_latin1; report "--objects: mensagem em ISO-8859-1 é lida em UTF-8" $?
case_autor_email; report "--objects: termo no e-mail do autor" $?
case_cabecalho_extra; report "--objects: termo em cabeçalho extra do commit" $?
case_rotulo_mensagem; report "--objects: arquivo (mensagem) não se confunde com a mensagem" $?
case_registro_invalido; report "--objects: registro malformado sai 2 sem o valor" $?
case_argv_so_sha; report "--objects: só sha vai ao argv do git" $?
case_sem_biblioteca; report "--objects: sem a biblioteca sai 2" $?
finish
