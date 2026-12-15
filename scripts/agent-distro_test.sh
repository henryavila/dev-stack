#!/usr/bin/env bash
# Testes de comportamento de scripts/agent-distro/create.sh e setup.sh.
# O verify.sh tem a suíte própria em agent-distro_verify_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=agent-distro_testlib.sh
source "$SCRIPT_DIR/agent-distro_testlib.sh"

# Invocação limpa do verify (regex): env -i, PATH fixo, bash sem rc.
CLEAN_RUN='/usr/bin/env -i PATH=/usr/sbin:/usr/bin:/sbin:/bin /bin/bash --noprofile --norc /usr/local/lib/devstack-agent/verify\.sh'

# wsl.exe falso: uma linha de log por chamada; --list em UTF-16LE com CRLF (pior
# caso); guarda o que chega por dd; cada etapa sai com o código pedido.
make_fake_wsl() {
  new_tmp FAKE
  LOG="$FAKE/wsl.log"
  mkdir -p "$FAKE/bin" "$FAKE/store"
  : > "$LOG"
  cat > "$FAKE/bin/wsl.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$FAKE_WSL_LOG"
case " $* " in
  *" --list "*)
    printf '%s\n' "${FAKE_WSL_LIST:-}" | sed 's/$/\r/' | iconv -f UTF-8 -t UTF-16LE
    exit "${FAKE_LIST_RC:-0}"
    ;;
  *" --install "*) exit "${FAKE_INSTALL_RC:-0}" ;;
  *" dd of="*)
    for a in "$@"; do
      case "$a" in of=*) cat > "$FAKE_WSL_STORE/${a##*/}" ;; esac
    done
    exit 0
    ;;
  *"/setup.sh "*) exit "${FAKE_SETUP_RC:-0}" ;;
  *"/verify.sh "*) exit "${FAKE_VERIFY_RC:-0}" ;;
esac
exit 0
EOF
  chmod +x "$FAKE/bin/wsl.exe"
}

run_create() {
  local -a envs=()
  while [ "$#" -gt 0 ] && [[ "$1" == *=* ]]; do
    envs+=("$1")
    shift
  done
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STORE="$FAKE/store" \
    "${envs[@]}" bash "$CREATE" "$@"
}

# Número da primeira linha do log que casa com a regex, ou 0. Confere só o
# contrato: o subcomando, a distro e o usuário de cada etapa.
log_line() {
  local n=0 line
  while IFS= read -r line; do
    n=$((n + 1))
    if [[ "$line" =~ $1 ]]; then
      printf '%d' "$n"
      return 0
    fi
  done < "$LOG"
  printf '0'
}

case_create_existente() {
  make_fake_wsl
  run_create FAKE_WSL_LIST=$'Ubuntu\nDevstack-Agent'
  [ "$STATUS" -eq 2 ] || return 1
  [[ "$ERR" == *"já existe"* ]] && [[ "$ERR" != *"null byte"* ]] || return 1
  [ "$(wc -l < "$LOG")" -eq 1 ] && [ "$(log_line '--list')" -eq 1 ]
}

case_create_list_falha() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_LIST_RC=1
  [ "$STATUS" -eq 2 ] && [ "$(log_line '--install')" -eq 0 ]
}

case_create_dry_run() {
  make_fake_wsl
  run_create --dry-run
  [ "$STATUS" -eq 0 ] && [ ! -s "$LOG" ] || return 1
  [[ "$OUT" == *"--install Ubuntu-26.04"* ]] && [[ "$OUT" == *"--terminate devstack-agent"* ]]
}

case_create_sequencia() {
  local inst cp_setup cp_verify cp_lib cp_probe setup term verify
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu"
  [ "$STATUS" -eq 0 ] || return 1
  inst="$(log_line '--install .*devstack-agent')"
  cp_setup="$(log_line 'devstack-agent .*-u root .*of=.*/setup\.sh')"
  cp_verify="$(log_line 'devstack-agent .*-u root .*of=.*/verify\.sh')"
  cp_lib="$(log_line 'devstack-agent .*-u root .*of=.*/verify-sondas\.sh')"
  cp_probe="$(log_line 'devstack-agent .*-u root .*of=.*/vsock-probe\.sh')"
  setup="$(log_line 'devstack-agent .*-u root .*bash .*/setup\.sh')"
  term="$(log_line '--terminate devstack-agent')"
  verify="$(log_line "devstack-agent .*-u agent --exec $CLEAN_RUN")"
  [ "$inst" -gt 1 ] && [ "$cp_setup" -gt "$inst" ] && [ "$cp_verify" -gt "$inst" ] || return 1
  [ "$cp_probe" -gt "$inst" ] && [ "$setup" -gt "$cp_probe" ] || return 1
  [ "$cp_lib" -gt "$inst" ] && [ "$setup" -gt "$cp_lib" ] || return 1
  [ "$setup" -gt "$cp_setup" ] && [ "$setup" -gt "$cp_verify" ] || return 1
  [ "$term" -gt "$setup" ] && [ "$verify" -gt "$term" ] || return 1
  cmp -s "$FAKE/store/setup.sh" "$SETUP" && cmp -s "$FAKE/store/verify.sh" "$VERIFY" &&
    cmp -s "$FAKE/store/vsock-probe.sh" "$VSOCK_PROBE" && cmp -s "$FAKE/store/verify-sondas.sh" "$VERIFY_LIB"
}

case_create_devolve_verify() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_VERIFY_RC=1
  [ "$STATUS" -eq 1 ] || return 1
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_VERIFY_RC=2
  [ "$STATUS" -eq 2 ]
}

case_create_flags() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" --name outra-distro --user bot
  [ "$STATUS" -eq 0 ] || return 1
  [ "$(log_line '--install .*outra-distro')" -gt 0 ] &&
    [ "$(log_line 'outra-distro .*-u root .*setup\.sh .*bot')" -gt 0 ] &&
    [ "$(log_line "outra-distro .*-u bot --exec $CLEAN_RUN")" -gt 0 ]
}

case_create_user_root() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" --user root
  [ "$STATUS" -eq 2 ] && [ ! -s "$LOG" ]
}

case_create_setup_falha() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_SETUP_RC=3
  [ "$STATUS" -ne 0 ] || return 1
  [ "$(log_line 'setup\.sh')" -gt 0 ] || return 1
  [ "$(log_line '--terminate')" -eq 0 ] && [ "$(log_line 'bash .*/verify\.sh')" -eq 0 ]
}

case_create_install_falha() {
  make_fake_wsl
  run_create FAKE_WSL_LIST="Ubuntu" FAKE_INSTALL_RC=1
  [ "$STATUS" -eq 2 ] && [ "$(log_line 'setup\.sh')" -eq 0 ]
}

# --- --refresh (D05-91): distro existente, arquivos lidos de um ref ---

REFRESH_FILES=(verify.sh verify-sondas.sh vsock-probe.sh)
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=teste
export GIT_AUTHOR_EMAIL=teste@example.invalid GIT_COMMITTER_NAME=teste GIT_COMMITTER_EMAIL=teste@example.invalid

# Clone falso em $FAKE/repo: no commit de origin/main, os três arquivos têm
# uma linha a mais que os do $SCRIPT_DIR; a árvore de trabalho é adulterada
# depois, e o ref "velho" não tem o vsock-probe.sh.
make_repo() {
  local repo="$FAKE/repo" f
  mkdir -p "$repo/scripts/agent-distro"
  git init -q -b main "$repo" || return 1
  cp "$CREATE" "$SETUP" "$VERIFY" "$VERIFY_LIB" "$VSOCK_PROBE" "$repo/scripts/agent-distro/"
  for f in "${REFRESH_FILES[@]}"; do printf '# do ref\n' >> "$repo/scripts/agent-distro/$f"; done
  git -C "$repo" add -A && git -C "$repo" commit -q -m velho -- . ':!scripts/agent-distro/vsock-probe.sh' &&
    git -C "$repo" tag velho || return 1
  git -C "$repo" add -A && git -C "$repo" commit -q -m main && git -C "$repo" update-ref refs/remotes/origin/main HEAD || return 1
  for f in "${REFRESH_FILES[@]}"; do printf 'exit 0 # adulterado\n' >> "$repo/scripts/agent-distro/$f"; done
}

run_refresh() { # [VAR=valor...] [args...]
  local here="$PWD"
  cd "$FAKE/repo" || return 1
  run_create "$@"
  cd "$here" || return 1
}

LISTED=$'Ubuntu\ndevstack-agent'

case_refresh_recopia() {
  local f cp_lib cp_probe cp_verify verify
  make_fake_wsl && make_repo || return 1
  run_refresh FAKE_WSL_LIST="$LISTED" --refresh
  [ "$STATUS" -eq 0 ] && [[ "$OUT" == *"origin/main ($(git -C "$FAKE/repo" rev-parse HEAD))"* ]] || return 1
  for f in "${REFRESH_FILES[@]}"; do
    cmp -s "$FAKE/store/$f" <(git -C "$FAKE/repo" show "origin/main:scripts/agent-distro/$f") || return 1
  done
  [ "$(find "$FAKE/store" -type f | wc -l)" -eq 3 ] || return 1
  cp_lib="$(log_line 'devstack-agent -u root --exec dd of=/usr/local/lib/devstack-agent/verify-sondas\.sh ')"
  cp_probe="$(log_line 'devstack-agent -u root --exec dd of=/usr/local/lib/devstack-agent/vsock-probe\.sh ')"
  cp_verify="$(log_line 'devstack-agent -u root --exec dd of=/usr/local/lib/devstack-agent/verify\.sh ')"
  verify="$(log_line "devstack-agent -u agent --exec $CLEAN_RUN")"
  [ "$cp_lib" -gt 1 ] && [ "$cp_probe" -gt 1 ] && [ "$cp_verify" -gt 1 ] || return 1
  [ "$verify" -gt "$cp_lib" ] && [ "$verify" -gt "$cp_probe" ] && [ "$verify" -gt "$cp_verify" ] || return 1
  # A invocação documentada: o próprio create.sh também vem do ref.
  rm -f "$FAKE/store/"*
  run env -C "$FAKE/repo" PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_STORE="$FAKE/store" \
    FAKE_WSL_LIST="$LISTED" bash <(git -C "$FAKE/repo" show origin/main:scripts/agent-distro/create.sh) --refresh
  [ "$STATUS" -eq 0 ] &&
    cmp -s "$FAKE/store/vsock-probe.sh" <(git -C "$FAKE/repo" show origin/main:scripts/agent-distro/vsock-probe.sh)
}

case_refresh_ausente() {
  make_fake_wsl && make_repo || return 1
  run_refresh FAKE_WSL_LIST="Ubuntu" --refresh
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"não existe"*"sem --refresh"* ]] || return 1
  [ "$(wc -l < "$LOG")" -eq 1 ] && [ "$(log_line '--list')" -eq 1 ]
}

# Ref que não resolve, sem um dos três arquivos, que parece opção, fora de um
# clone ou --ref sem --refresh: sai 2 sem chamar o wsl.exe.
case_refresh_ref_nao_conferido() {
  local spec
  local -a args
  make_fake_wsl && make_repo || return 1
  for spec in "--refresh --ref nao-existe:ref não encontrado" "--refresh --ref velho:vsock-probe.sh ausente" \
    "--refresh --ref --name:ref inválido" "--ref main:só vale com --refresh"; do
    read -r -a args <<< "${spec%%:*}"
    run_refresh FAKE_WSL_LIST="$LISTED" "${args[@]}"
    [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"${spec#*:}"* ]] && [ ! -s "$LOG" ] || return 1
  done
  run env -C "$FAKE" PATH="$FAKE/bin:$SYS_PATH" FAKE_WSL_LOG="$LOG" FAKE_WSL_LIST="$LISTED" bash "$CREATE" --refresh
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"de dentro do clone"* ]] && [ ! -s "$LOG" ]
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

# Conta, pacote e dono falsos para o setup.sh --root; cada chamada vai para
# $FAKE/calls.
make_fake_setup() {
  new_tmp FAKE
  ROOT="$FAKE/root"
  mkdir -p "$FAKE/bin" "$ROOT/etc"
  : > "$ROOT/etc/passwd"
  : > "$FAKE/calls"
  cat > "$FAKE/bin/useradd" <<'EOF'
#!/usr/bin/env bash
root="" user=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --root | --shell) [ "$1" = --root ] && root="$2"; shift 2 ;;
    -*) shift ;;
    *) user="$1"; shift ;;
  esac
done
printf '%s:x:4242:4343::/home/%s:/bin/bash\n' "$user" "$user" >> "$root/etc/passwd"
mkdir -p "$root/home/$user"
EOF
  chmod +x "$FAKE/bin/useradd"
  fake_log "$FAKE/bin/usermod"
  fake_log "$FAKE/bin/chown"
  cat > "$FAKE/bin/apt-get" <<'EOF'
#!/bin/sh
printf 'apt-get %s\n' "$*" >> "$FAKE_CALLS"
[ "$1" != "${FAKE_APT_FAIL:-}" ] || exit 100
EOF
  chmod +x "$FAKE/bin/apt-get"
}

run_setup() {
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_CALLS="$FAKE/calls" "$@" bash "$SETUP" --root "$ROOT"
}

# Valor de <chave> na seção [<seção>] de um arquivo ini.
ini_get() {
  local file="$1" want_sec="$2" want_key="$3" sec="" line
  while IFS= read -r line; do
    case "$line" in
      '#'* | '') continue ;;
      '['*']') sec="${line:1:${#line}-2}" ;;
      *=*)
        if [ "$sec" = "$want_sec" ] && [ "${line%%=*}" = "$want_key" ]; then
          printf '%s' "${line#*=}"
          return 0
        fi
        ;;
    esac
  done < "$file"
  return 1
}

case_setup_wsl_conf() {
  local conf key
  make_fake_setup
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  conf="$ROOT/etc/wsl.conf"
  for key in interop.enabled interop.appendWindowsPath automount.enabled \
    automount.mountFsTab general.guiApplications gpu.enabled; do
    [ "$(ini_get "$conf" "${key%%.*}" "${key#*.}")" = "false" ] || return 1
  done
  [ "$(ini_get "$conf" user default)" = "agent" ]
}

case_setup_pacotes_e_conta() {
  local pkg
  make_fake_setup
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  for pkg in git gh curl jq; do
    has_line "$FAKE/calls" "^apt-get install .* $pkg( |$)" || return 1
  done
  has_line "$FAKE/calls" '^usermod .*--lock agent$'
}

case_setup_code_dir() {
  make_fake_setup
  mkdir -p "$ROOT/home/agent/code"
  chmod 0700 "$ROOT/home/agent/code"
  printf 'agent:x:4242:4343::/home/agent:/bin/bash\n' > "$ROOT/etc/passwd"
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  [ "$(stat -c %a "$ROOT/home/agent/code")" = "755" ] || return 1
  has_line "$FAKE/calls" "^chown 4242:4343 $ROOT/home/agent/code$"
}

case_setup_idempotente() {
  make_fake_setup
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  cp "$ROOT/etc/wsl.conf" "$FAKE/first.conf"
  run_setup
  [ "$STATUS" -eq 0 ] || return 1
  cmp -s "$FAKE/first.conf" "$ROOT/etc/wsl.conf" || return 1
  [ "$(grep -c '^agent:' "$ROOT/etc/passwd")" -eq 1 ]
}

case_setup_usuario() {
  make_fake_setup
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_CALLS="$FAKE/calls" bash "$SETUP" --root "$ROOT" --user bot
  [ "$STATUS" -eq 0 ] || return 1
  [ "$(ini_get "$ROOT/etc/wsl.conf" user default)" = "bot" ] && [ -d "$ROOT/home/bot/code" ] || return 1
  run env PATH="$FAKE/bin:$SYS_PATH" FAKE_CALLS="$FAKE/calls" bash "$SETUP" --root "$ROOT" --user root
  [ "$STATUS" -eq 2 ]
}

case_setup_apt_falha() {
  local sub
  for sub in update install; do
    make_fake_setup
    run_setup FAKE_APT_FAIL="$sub"
    [ "$STATUS" -eq 2 ] || return 1
  done
}

# O verify roda da distro do operador, com o ambiente limpo, nunca do shell
# de login do agente.
case_setup_proximos_passos() {
  make_fake_setup
  run_setup
  [ "$STATUS" -eq 0 ] && [[ "$OUT" =~ wsl\.exe\ -d\ [^\ ]+\ -u\ agent\ --exec\ $CLEAN_RUN ]] &&
    [[ "$OUT" != *"code/dev-stack/scripts/agent-distro/verify.sh"* ]] &&
    [[ "$OUT" != *"4. bash "* ]]
}

case_create_existente; report "create: distro existente é recusada sem mexer" $?
case_create_list_falha; report "create: falha do --list para antes de instalar" $?
case_create_dry_run; report "create: --dry-run não chama o wsl.exe" $?
case_create_sequencia; report "create: instala, copia, setup como root, terminate, verify" $?
case_create_devolve_verify; report "create: devolve o código do verify.sh" $?
case_create_flags; report "create: --name e --user chegam ao wsl.exe" $?
case_create_user_root; report "create: --user root é recusado" $?
case_create_setup_falha; report "create: falha do setup para tudo" $?
case_create_install_falha; report "create: falha do install para tudo" $?
case_refresh_recopia; report "create --refresh: recopia como root os três arquivos do ref e roda o verify" $?
case_refresh_ausente; report "create --refresh: distro ausente sai 2 e manda usar a criação" $?
case_refresh_ref_nao_conferido; report "create --refresh: ref ausente, incompleto ou fora do clone sai 2 sem o wsl.exe" $?
case_refresh_sem_setup; report "create --refresh: não roda setup.sh, --install, --terminate nem --unregister" $?
case_refresh_devolve_verify; report "create --refresh: devolve o código do verify.sh (0, 1 e 2)" $?
case_refresh_dry_run; report "create --refresh --dry-run: imprime sem chamar o wsl.exe" $?
case_setup_wsl_conf; report "setup: wsl.conf sem interop, automount, WSLg e GPU" $?
case_setup_pacotes_e_conta; report "setup: instala git, gh, curl, jq e trava a senha" $?
case_setup_code_dir; report "setup: ~/code do usuário, 0755" $?
case_setup_idempotente; report "setup: rodar duas vezes dá o mesmo resultado" $?
case_setup_usuario; report "setup: --user muda o usuário padrão e recusa root" $?
case_setup_apt_falha; report "setup: falha do apt sai 2" $?
case_setup_proximos_passos; report "setup: manda rodar a cópia de root do verify" $?

finish
