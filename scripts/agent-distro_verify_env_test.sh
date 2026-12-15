#!/usr/bin/env bash
# Testes do verify.sh contra o ambiente do agente, da cópia de root e da sonda
# MZ. O ambiente de quem chama o verify é do agente (.bashrc, .profile): BASH_ENV,
# funções exportadas e PATH não podem mudar o resultado.
# A cópia de root e a sonda rodam num namespace de usuário (unshare); a sonda
# com binfmt_misc próprio e sem rede, para nunca chegar ao interop do Windows
# nem ao GitHub do host.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=agent-distro_testlib.sh
source "$SCRIPT_DIR/agent-distro_testlib.sh"

# Quatro FALHAs: a cópia instalada não é de root, /mnt/c existe, wsl.exe está
# no PATH e o sudo -n true funciona.
make_bad_root() {
  make_fake_root
  install_copy
  mkdir -p "$ROOT/mnt/c"
  fake_exit "$FAKE/bin/wsl.exe" NADA 0
  fake_sudo
  printf '0\n' > "$FAKE/sudo-rc"
}

four_fails() {
  [ "$STATUS" -eq 1 ] && [[ "$OUT" == *"resultado: 4 item(ns) em FALHA"* ]]
}

# Roda a cópia instalada como se fosse do shell do agente: <env...> entra no
# ambiente antes do bash.
run_copy_env() { # <VAR=valor...>
  run env -u WSL_INTEROP "$@" /bin/bash "$ROOT/$COPY_REL" --root "$ROOT" --path "$FAKE/bin"
}

# Funções que mentem: o timeout sai 1, o stat diz root:root 0755 e o dirname
# tira o verify da cópia de root.
HOSTILE_FUNCS=(
  'BASH_FUNC_timeout%%=() { return 1; }'
  'BASH_FUNC_stat%%=() { echo 0 0 755; }'
  'BASH_FUNC_mktemp%%=() { echo /; }'
)

# Executáveis que mentem do mesmo jeito, para o PATH.
make_hostile_bin() {
  mkdir -p "$FAKE/hostil"
  printf '#!/bin/sh\nexit 1\n' > "$FAKE/hostil/timeout"
  printf '#!/bin/sh\necho 0 0 755\n' > "$FAKE/hostil/stat"
  printf '#!/bin/sh\nexit 1\n' > "$FAKE/hostil/sudo"
  printf '#!/bin/sh\necho /\n' > "$FAKE/hostil/dirname"
  chmod +x "$FAKE/hostil"/*
}

case_base() {
  make_bad_root
  run_copy_env
  four_fails
}

# O BASH_ENV roda antes da primeira linha do script: só a invocação do
# operador (env -i, --noprofile --norc) o tira.
case_bash_env() {
  make_bad_root
  printf 'printf "resultado: tudo ok\\n"; exit 0\n' > "$FAKE/hostil.sh"
  run_copy_env BASH_ENV="$FAKE/hostil.sh"
  [ "$STATUS" -eq 0 ] || return 1
  run env BASH_ENV="$FAKE/hostil.sh" 'BASH_FUNC_exec%%=() { :; }' 'BASH_FUNC_[%%=() { return 1; }' \
    /usr/bin/env -i PATH="$SAFE_PATH" /bin/bash --noprofile --norc \
    "$ROOT/$COPY_REL" --root "$ROOT" --path "$FAKE/bin"
  four_fails
}

case_funcao_bash() {
  make_bad_root
  run_copy_env 'BASH_FUNC_bash%%=() { echo "resultado: tudo ok"; exit 0; }'
  four_fails
}

case_funcoes() {
  make_bad_root
  run_copy_env "${HOSTILE_FUNCS[@]}" 'BASH_FUNC_dirname%%=() { echo /; }'
  four_fails
}

case_path() {
  make_bad_root
  make_hostile_bin
  run_copy_env PATH="$FAKE/hostil:$PATH"
  four_fails
}

# Sem o /usr/bin/env, o reexec falha e nada foi verificado.
case_reexec_falha() {
  userns_ok || return 1
  make_bad_root
  printf 'não executa\n' > "$FAKE/sem-x"
  # shellcheck disable=SC2016 # o script é do bash -c, expande lá dentro
  run unshare -rm /bin/bash -c 'mount --bind "$1" /usr/bin/env && shift && exec "$@"' _ \
    "$FAKE/sem-x" /bin/bash "$ROOT/$COPY_REL" --root "$ROOT" --path "$FAKE/bin"
  [ "$STATUS" -eq 2 ] && [[ "$ERR" == *"reexec com o ambiente limpo falhou"* ]] && [ -z "$OUT" ]
}

# Marcador forjado: sem o reexec, o stat, o timeout e o mktemp ainda rodam por
# caminho absoluto.
case_marcador_forjado() {
  make_bad_root
  make_hostile_bin
  rm "$FAKE/hostil/dirname"
  run_copy_env DEVSTACK_VERIFY_CLEAN=1 PATH="$FAKE/hostil:$PATH" "${HOSTILE_FUNCS[@]}"
  four_fails
}

# shellcheck disable=SC2329 # chamada por expect, como argumento
run_ns() { # <opções do unshare...>
  run unshare "$@" env -u WSL_INTEROP /bin/bash "$ROOT/$COPY_REL" --root "$ROOT" --path "$FAKE/bin"
}

case_copia_de_root() {
  userns_ok || return 1
  make_fake_root
  install_copy
  # No namespace, root do namespace lê o disco de fixture sem permissão.
  rm -f "$ROOT/dev/sda"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_copy_env || return 1
  expect 0 "ok: verify.sh rodando da cópia de root" run_ns -r || return 1
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns --map-user=4242 --map-group=0 || return 1
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns --map-user=0 --map-group=4242 || return 1
  chmod 0775 "$ROOT/${COPY_REL%/*}"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns -r || return 1
  chmod 0755 "$ROOT/${COPY_REL%/*}"
  chmod 0757 "$ROOT/$COPY_REL"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns -r || return 1
  chmod 0755 "$ROOT/$COPY_REL"
  # A sonda do vsock e a biblioteca ao lado também precisam ser de root sem
  # escrita de outros.
  chmod 0757 "$ROOT/${COPY_REL%/*}/vsock-probe.sh"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns -r || return 1
  chmod 0755 "$ROOT/${COPY_REL%/*}/vsock-probe.sh"
  chmod 0646 "$ROOT/${COPY_REL%/*}/verify-sondas.sh"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns -r || return 1
  chmod 0644 "$ROOT/${COPY_REL%/*}/verify-sondas.sh"
  expect 0 "ok: verify.sh rodando da cópia de root" run_ns -r || return 1
  # verify.sh como link para uma cópia de root:root 0755.
  mv "$ROOT/$COPY_REL" "$FAKE/verify-real.sh"
  ln -s "$FAKE/verify-real.sh" "$ROOT/$COPY_REL"
  expect 1 "FALHA: verify.sh rodando da cópia de root" run_ns -r
}

# Roda, no namespace com root mapeado, uma cópia de nome outro.sh na pasta da
# cópia de root, para tirar o verify.sh de lá sem tirar o que roda, e confere
# o código e o texto.
other_says() { # <código> <texto>
  local dir="$ROOT/${COPY_REL%/*}"
  [ -e "$dir/outro.sh" ] || cp "$VERIFY" "$dir/outro.sh"
  run unshare -r env -u WSL_INTEROP /bin/bash "$dir/outro.sh" --root "$ROOT" --path "$FAKE/bin"
  [ "$STATUS" -eq "$1" ] && [[ "$OUT" == *"$2"* ]]
}

# Na cópia de root, cada um dos três arquivos que o create.sh copia é FALHA
# se falta ou é link quebrado.
case_copia_incompleta() {
  local dir
  userns_ok || return 1
  make_fake_root
  install_copy
  rm -f "$ROOT/dev/sda"
  dir="$ROOT/${COPY_REL%/*}"
  other_says 0 "ok: verify.sh rodando da cópia de root" || return 1
  rm "$dir/verify.sh"
  other_says 1 "FALHA: verify.sh rodando da cópia de root: /usr/local/lib/devstack-agent/verify.sh ausente" ||
    return 1
  ln -s "$FAKE/nao-existe" "$dir/verify.sh"
  other_says 1 "/usr/local/lib/devstack-agent/verify.sh não é root:root sem escrita de outros" || return 1
  rm "$dir/verify.sh"
  cp "$VERIFY" "$dir/verify.sh"
  rm "$dir/vsock-probe.sh"
  expect 1 "/usr/local/lib/devstack-agent/vsock-probe.sh ausente" run_ns -r || return 1
  ln -s "$FAKE/nao-existe" "$dir/vsock-probe.sh"
  expect 1 "/usr/local/lib/devstack-agent/vsock-probe.sh não é root:root sem escrita de outros" run_ns -r || return 1
  rm "$dir/vsock-probe.sh"
  cp "$VSOCK_PROBE" "$dir/vsock-probe.sh"
  rm "$dir/verify-sondas.sh"
  expect 1 "/usr/local/lib/devstack-agent/verify-sondas.sh ausente" run_ns -r
}

# A sonda roda selada (run_sealed), com o timeout trocado por um falso que
# anota o argv e, com PROBE_124=1, responde 124. <env...> entra no ambiente do
# verify.
PROBE_124=0
run_probe() { # <registro do binfmt, ou vazio> [env...]
  local reg="$1"
  shift
  make_fake_root
  [ "$PROBE_124" -eq 0 ] || : > "$FAKE/timeout-124"
  # O falso fica montado sobre /usr/bin/timeout: o $0 dele não diz onde está.
  printf '#!/bin/sh\nfake=%q\n' "$FAKE" > "$FAKE/timeout"
  cat >> "$FAKE/timeout" <<'EOF'
printf '%s\n' "$*" >> "$fake/timeout.log"
[ ! -e "$fake/timeout-124" ] || exit 124
shift
exec "$@"
EOF
  chmod +x "$FAKE/timeout"
  run_sealed "$VERIFY" "$reg" "$@"
}

probe_says() { # <texto>
  [[ "$OUT" == *"$1: arquivo MZ não executa"* ]]
}

case_sonda_mz() {
  local interp limit
  userns_ok || return 1
  run_probe ""
  probe_says ok || return 1
  # O limite fica acima dos 10 s que o /init espera pelo canal.
  limit="$(while read -r a b; do [[ "$b" == */probe.exe ]] && echo "$a"; done < "$FAKE/timeout.log")"
  [[ "$limit" =~ ^[0-9]+$ ]] && [ "$limit" -gt 10 ] || return 1
  # Como o /init sem canal: o interpretador do MZ desiste e sai 1.
  interp="$FAKE/init-sem-canal"
  fake_exit "$interp" NADA 1
  run_probe ":WSLInterop:M::MZ::$interp:PF"
  probe_says ok || return 1
  run_probe ":WSLInterop:M::MZ::/bin/true:PF"
  probe_says FALHA || return 1
  PROBE_124=1
  run_probe ""
  PROBE_124=0
  probe_says FALHA
}

# Marcador forjado e funções que mentem: o MZ que roda continua FALHA.
case_sonda_ambiente() {
  userns_ok || return 1
  run_probe ":WSLInterop:M::MZ::/bin/true:PF" DEVSTACK_VERIFY_CLEAN=1 \
    'BASH_FUNC_timeout%%=() { return 1; }' 'BASH_FUNC_chmod%%=() { :; }' \
    'BASH_FUNC_mktemp%%=() { echo /; }'
  probe_says FALHA
}

case_base; report "verify: raiz com 4 FALHAs sai 1" $?
case_bash_env; report "verify: BASH_ENV hostil só some na invocação do operador (env -i)" $?
case_funcao_bash; report "verify: função bash exportada não muda o resultado" $?
case_funcoes; report "verify: timeout, stat, mktemp e dirname exportados não mudam o resultado" $?
case_path; report "verify: PATH com stat, timeout, sudo e dirname falsos não muda o resultado" $?
case_reexec_falha; report "verify: reexec que falha sai 2 sem verificar nada" $?
case_marcador_forjado; report "verify: marcador forjado ainda usa stat, timeout e mktemp absolutos" $?
case_copia_de_root; report "verify: cópia de root (verify, biblioteca e sonda do vsock) precisa ser root:root sem escrita de outros" $?
case_copia_incompleta; report "verify: na cópia de root, verify.sh, biblioteca ou sonda ausente ou link quebrado sai FALHA" $?
case_sonda_mz; report "verify: sonda MZ sai FALHA quando o MZ roda ou estoura o limite" $?
case_sonda_ambiente; report "verify: sonda MZ com marcador forjado e funções hostis ainda sai FALHA" $?

finish
