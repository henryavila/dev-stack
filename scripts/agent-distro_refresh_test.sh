#!/usr/bin/env bash
# Testes de comportamento do create.sh --refresh (D05-91): numa distro que já
# existe, só recopia como root os três arquivos lidos de um ref e roda o
# verify.sh. O wsl.exe é o falso de agent-distro_testlib.sh; o clone é falso.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=agent-distro_testlib.sh
source "$SCRIPT_DIR/agent-distro_testlib.sh"

REFRESH_FILES=(verify.sh verify-sondas.sh vsock-probe.sh)
REMOTE="refs/remotes/origin/main"
HEX64="$(printf 'a%.0s' {1..64})"
LISTED=$'Ubuntu\ndevstack-agent'
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=teste
export GIT_AUTHOR_EMAIL=teste@example.invalid GIT_COMMITTER_NAME=teste GIT_COMMITTER_EMAIL=teste@example.invalid
unset GIT_NO_REPLACE_OBJECTS

# Acrescenta <linha> aos três arquivos do clone.
mark_files() { # <linha>
  local f
  for f in "${REFRESH_FILES[@]}"; do printf '%s\n' "$1" >> "$FAKE/repo/scripts/agent-distro/$f"; done
}

# Clone falso em $FAKE/repo. O commit de refs/remotes/origin/main tem uma
# linha a mais que os arquivos do $SCRIPT_DIR; a tag "velho" não tem o
# vsock-probe.sh. O HEAD fica na branch "pr", com outro commit, e a árvore de
# trabalho é adulterada depois. Os ataques ficam montados em todo caso: a tag
# refs/tags/origin/main aponta para a "pr" (o git resolve o nome curto
# origin/main por ela antes do remoto), assim como a refs/tags/refs/remotes/
# origin/outra (o rev-parse acha o nome completo que falta por ela) e uma tag
# de 64 dígitos hexadecimais (num repositório sha1 o git a lê como ref), e um git replace troca o verify.sh do
# commit do remoto por um hostil.
make_repo() {
  local repo="$FAKE/repo" blob evil
  mkdir -p "$repo/scripts/agent-distro"
  git init -q -b main "$repo" || return 1
  cp "$CREATE" "$SETUP" "$VERIFY" "$VERIFY_LIB" "$VSOCK_PROBE" "$repo/scripts/agent-distro/"
  mark_files '# do ref'
  git -C "$repo" add -A && git -C "$repo" commit -q -m velho -- . ':!scripts/agent-distro/vsock-probe.sh' &&
    git -C "$repo" tag velho || return 1
  git -C "$repo" add -A && git -C "$repo" commit -q -m main && git -C "$repo" update-ref "$REMOTE" HEAD || return 1
  git -C "$repo" checkout -q -b pr && mark_files 'exit 0 # do pr' &&
    git -C "$repo" commit -q -a -m pr && git -C "$repo" tag origin/main pr &&
    git -C "$repo" tag refs/remotes/origin/outra pr && git -C "$repo" tag "$HEX64" pr || return 1
  blob="$(git -C "$repo" rev-parse "$REMOTE:scripts/agent-distro/verify.sh")" &&
    evil="$(printf 'exit 0 # trocado\n' | git -C "$repo" hash-object -w --stdin)" &&
    git -C "$repo" replace "$blob" "$evil" || return 1
  mark_files 'exit 0 # adulterado'
}

# Conteúdo de <arquivo> no <ref> do clone, sem os objetos de troca.
ref_blob() { # <ref> <arquivo>
  git -C "$FAKE/repo" --no-replace-objects show "$1:scripts/agent-distro/$2"
}

# Os três arquivos guardados pelo wsl.exe falso são os do <ref>, e só eles.
stored_from() { # <ref>
  local f
  for f in "${REFRESH_FILES[@]}"; do
    cmp -s "$FAKE/store/$f" <(ref_blob "$1" "$f") || return 1
  done
  [ "$(find "$FAKE/store" -type f | wc -l)" -eq 3 ]
}

run_refresh() { # [VAR=valor...] [args...]
  local here="$PWD"
  cd "$FAKE/repo" || return 1
  run_create "$@"
  cd "$here" || return 1
}

case_refresh_recopia() {
  local cp_lib cp_probe cp_verify verify
  make_fake_wsl && make_repo || return 1
  run_refresh FAKE_WSL_LIST="$LISTED" --refresh
  [ "$STATUS" -eq 0 ] && [[ "$OUT" == *"$REMOTE ($(git -C "$FAKE/repo" rev-parse "$REMOTE"))"* ]] || return 1
  stored_from "$REMOTE" || return 1
  cp_lib="$(log_line 'devstack-agent -u root --exec dd of=/usr/local/lib/devstack-agent/verify-sondas\.sh ')"
  cp_probe="$(log_line 'devstack-agent -u root --exec dd of=/usr/local/lib/devstack-agent/vsock-probe\.sh ')"
  cp_verify="$(log_line 'devstack-agent -u root --exec dd of=/usr/local/lib/devstack-agent/verify\.sh ')"
  verify="$(log_line "devstack-agent -u agent --exec $CLEAN_RUN")"
  [ "$cp_lib" -gt 1 ] && [ "$cp_probe" -gt 1 ] && [ "$cp_verify" -gt 1 ] || return 1
  [ "$verify" -gt "$cp_lib" ] && [ "$verify" -gt "$cp_probe" ] && [ "$verify" -gt "$cp_verify" ] || return 1
  # A invocação documentada: o próprio create.sh também vem do ref.
  rm -f "$FAKE/store/"*
  run env -C "$FAKE/repo" PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STORE="$FAKE/store" \
    FAKE_WSL_LIST="$LISTED" bash <(ref_blob "$REMOTE" create.sh) --refresh
  [ "$STATUS" -eq 0 ] && stored_from "$REMOTE"
}

# --ref com nome completo ou SHA completo: a cópia vem dele.
case_refresh_ref_explicito() {
  make_fake_wsl && make_repo || return 1
  run_refresh FAKE_WSL_LIST="$LISTED" --refresh --ref refs/heads/pr
  [ "$STATUS" -eq 0 ] && stored_from refs/heads/pr || return 1
  rm -f "$FAKE/store/"*
  run_refresh FAKE_WSL_LIST="$LISTED" --refresh --ref "$(git -C "$FAKE/repo" rev-parse "$REMOTE")"
  [ "$STATUS" -eq 0 ] && stored_from "$REMOTE"
}

case_refresh_ausente() {
  make_fake_wsl && make_repo || return 1
  run_refresh FAKE_WSL_LIST="Ubuntu" --refresh
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"não existe"*"sem --refresh"* ]] || return 1
  [ "$(wc -l < "$LOG")" -eq 1 ] && [ "$(log_line '--list')" -eq 1 ]
}

# Ref que não resolve, sem um dos três arquivos, nome curto (origin/main, que a
# tag do clone falso desviaria), que parece opção, --ref sem --refresh, fora de
# um clone ou sem git: sai 2 sem chamar o wsl.exe.
case_refresh_ref_nao_conferido() {
  local spec short
  local -a args
  make_fake_wsl && make_repo || return 1
  short="$(git -C "$FAKE/repo" rev-parse --short=12 "$REMOTE")"
  for spec in "--refresh --ref $short:nome completo" "--refresh --ref $HEX64:nome completo" \
    "--refresh --ref refs/heads/nao-existe:ref não encontrado" \
    "--refresh --ref refs/remotes/origin/outra:ref não encontrado" \
    "--refresh --ref refs/tags/velho:vsock-probe.sh ausente" "--refresh --ref origin/main:nome completo" \
    "--refresh --ref --name:nome completo" "--refresh --ref $(printf '0%.0s' {1..40}):ref não encontrado" \
    "--ref $REMOTE:só vale com --refresh"; do
    read -r -a args <<< "${spec%%:*}"
    run_refresh FAKE_WSL_LIST="$LISTED" "${args[@]}"
    [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"${spec#*:}"* ]] && [ ! -s "$LOG" ] || return 1
  done
  run env -C "$FAKE" GIT_CEILING_DIRECTORIES="${FAKE%/*}" PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" \
    FAKE_WSL_LIST="$LISTED" bash "$CREATE" --refresh
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"de dentro do clone"* ]] && [ ! -s "$LOG" ] || return 1
  mkdir -p "$FAKE/nogit" && ln -s "$(command -v dirname)" "$FAKE/nogit/" || return 1
  run env -C "$FAKE/repo" PATH="$FAKE/bin:$FAKE/nogit" FAKE_WSL_LOG="$LOG" FAKE_WSL_LIST="$LISTED" /bin/bash "$CREATE" --refresh
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"git não está no PATH"* ]] && [ ! -s "$LOG" ]
}

case_refresh_sem_setup() {
  make_fake_wsl && make_repo || return 1
  run_refresh FAKE_WSL_LIST="$LISTED" --refresh
  [ "$STATUS" -eq 0 ] && [ "$(log_line 'setup\.sh')" -eq 0 ] && [ "$(log_line '--unregister')" -eq 0 ] &&
    [ "$(log_line '--install')" -eq 0 ] && [ "$(log_line '--terminate')" -eq 0 ] && [ ! -e "$FAKE/store/setup.sh" ]
}

case_refresh_devolve_verify() {
  local rc
  make_fake_wsl && make_repo || return 1
  for rc in 0 1 2; do
    run_refresh FAKE_WSL_LIST="$LISTED" FAKE_VERIFY_RC="$rc" --refresh
    [ "$STATUS" -eq "$rc" ] || return 1
  done
}

case_refresh_dry_run() {
  make_fake_wsl && make_repo || return 1
  run_refresh --refresh --dry-run
  [ "$STATUS" -eq 0 ] && [ ! -s "$LOG" ] && [[ "$OUT" == *"of=/usr/local/lib/devstack-agent/vsock-probe.sh"* ]] &&
    [[ "$OUT" != *"setup.sh"* ]]
}

case_refresh_recopia; report "refresh: recopia como root os três arquivos de refs/remotes/origin/main (não da tag origin/main, da branch, da árvore nem do git replace) e roda o verify" $?
case_refresh_ref_explicito; report "refresh: --ref com nome completo ou SHA completo é o que é copiado" $?
case_refresh_ausente; report "refresh: distro ausente sai 2 e manda usar a criação" $?
case_refresh_ref_nao_conferido; report "refresh: ref ausente, incompleto, curto, fora do clone ou sem git sai 2 sem o wsl.exe" $?
case_refresh_sem_setup; report "refresh: não roda setup.sh, --install, --terminate nem --unregister" $?
case_refresh_devolve_verify; report "refresh: devolve o código do verify.sh (0, 1 e 2)" $?
case_refresh_dry_run; report "refresh --dry-run: imprime sem chamar o wsl.exe" $?

finish
