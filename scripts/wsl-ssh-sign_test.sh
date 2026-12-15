#!/usr/bin/env bash
# Testes de comportamento de scripts/wsl-ssh-sign.sh.
# Nenhum binário do Windows roda: wslpath, cmd.exe, ssh.exe e ssh-keygen.exe
# são falsos, e o "C:" é uma pasta temporária. O PATH dos casos não tem
# entradas de /mnt, para não alcançar o Windows de verdade.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SIGN="$SCRIPT_DIR/wsl-ssh-sign.sh"
VERSIONS="$SCRIPT_DIR/wsl-ssh-sign.versions"
WIN_TEMP='C:\Users\Fulano de Tal\AppData\Local\Temp'
MARKER="conteudo-assinado-marcador"
REAL_KEYGEN="$(type -P ssh-keygen || true)"
FAILED=0
STATUS=0

SAFE_PATH=""
IFS=: read -ra path_parts <<<"$PATH"
for part in "${path_parts[@]}"; do
  [[ "$part" == /mnt/* ]] || SAFE_PATH+="${SAFE_PATH:+:}$part"
done

# Valor de uma chave do arquivo de versões real (o banner esperado).
versions_value() { # <nome>
  local line
  while IFS= read -r line; do
    if [[ "$line" =~ ^$1=\"([^\"]*)\"$ ]]; then
      printf '%s' "${BASH_REMATCH[1]}"
      return 0
    fi
  done <"$VERSIONS"
  return 1
}
BANNER="$(versions_value openssh_banner)" || { echo "FAIL openssh_banner ausente em $VERSIONS"; exit 1; }

# Monta o C: falso, o %TEMP% com espaço e os falsos no $1/fakebin.
setup_fakes() { # <dir>
  local dir=$1 openssh="$1/c/Program Files/OpenSSH"
  mkdir -p "$dir/fakebin" "$openssh" "$dir/c/Users/Fulano de Tal/AppData/Local/Temp"
  export FAKE_ROOT="$dir" FAKE_WIN_TEMP="$WIN_TEMP" FAKE_SSH_BANNER="$BANNER"
  cat >"$dir/fakebin/wslpath" <<'EOF'
#!/usr/bin/env bash
root="$FAKE_ROOT/c"
case "${1:-}" in
  -u) p=$2; [[ "$p" == [Cc]:\\* ]] || exit 1; rest=${p:3}; printf '%s/%s\n' "$root" "${rest//\\//}" ;;
  -w) p=$2
      if [[ "$p" != "$root"/* ]]; then printf '\\\\wsl.localhost\\Fake%s\n' "${p//\//\\}"; exit 0; fi
      rest=${p#"$root"/}; printf 'C:\\%s\n' "${rest//\//\\}" ;;
  *) exit 1 ;;
esac
EOF
  cat >"$dir/fakebin/cmd.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_ROOT/cmd.log"
[[ "$*" != *'%TEMP%'* ]] || printf '%s\r\n' "$FAKE_WIN_TEMP"
EOF
  cat >"$openssh/ssh.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s, LibreSSL 4.3.3\r\n' "$FAKE_SSH_BANNER" >&2
EOF
  # Grava argv, o que recebeu como conteúdo e chave, e escreve um .sig com CRLF.
  cat >"$openssh/ssh-keygen.exe" <<'EOF'
#!/usr/bin/env bash
to_linux() { local p=${1:3}; printf '%s/c/%s' "$FAKE_ROOT" "${p//\\//}"; }
printf '%s\n' "$@" >"$FAKE_ROOT/exe.argv"
pwd >"$FAKE_ROOT/exe.cwd"
buf="$(to_linux "${*: -1}")"
cp "$buf" "$FAKE_ROOT/exe.buffer"
prev=""
for a in "$@"; do [[ "$prev" != -f ]] || cp "$(to_linux "$a")" "$FAKE_ROOT/exe.key"; prev=$a; done
if [[ "${FAKE_KEYGEN_RC:-0}" -ne 0 ]]; then echo "falha do ssh-keygen.exe falso" >&2; exit "$FAKE_KEYGEN_RC"; fi
[[ -n "${FAKE_KEYGEN_NOSIG:-}" ]] || printf 'ASSINATURA-FALSA\r\nlinha-2\r\n' >"$buf.sig"
EOF
  cat >"$dir/fakebin/ssh-keygen" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$FAKE_ROOT/linux.argv"
cat >"$FAKE_ROOT/linux.stdin"
exit "${FAKE_LINUX_RC:-0}"
EOF
  chmod +x "$dir/fakebin/"* "$openssh/"*.exe
  printf 'ASSINATURA-FALSA\nlinha-2\n' >"$dir/expected.sig"
  mkdir -p "$dir/git tmp"
  printf 'tree 123\n\n%s\n' "$MARKER" >"$dir/git tmp/buffer"
  printf 'chave-falsa\n' >"$dir/git tmp/minha chave"
}

temp_dir() { printf '%s' "$1/c/Users/Fulano de Tal/AppData/Local/Temp"; }

# Roda o script (ou $SIGN_UNDER_TEST) com stdin de $2; saída em $1/out e $1/err.
run_sign() { # <dir> <stdin> <args...>
  local dir=$1 input=$2
  shift 2
  STATUS=0
  PATH="$dir/fakebin:$SAFE_PATH" "${SIGN_UNDER_TEST:-$SIGN}" "$@" \
    <"$input" >"$dir/out" 2>"$dir/err" || STATUS=$?
}

expect_status() { # <dir> <código>
  [[ $STATUS -eq $2 ]] && return 0
  echo "código $STATUS, esperado $2"
  cat "$1/err"
  return 1
}

temp_empty() { # <dir>
  local left
  left="$(find "$(temp_dir "$1")" -mindepth 1 -print -quit)"
  [[ -z "$left" ]] || { echo "sobrou no %TEMP%: $left"; return 1; }
}

no_marker() { # <dir>
  local text
  text="$(cat "$1/out" "$1/err")"
  [[ "$text" != *"$MARKER"* ]] || { echo "o conteúdo assinado foi impresso"; return 1; }
}

# argv do ssh-keygen.exe: -Y sign -n git ... e os caminhos dentro do %TEMP%.
check_exe_argv() { # <dir>
  local -a argv
  mapfile -t argv <"$1/exe.argv"
  [[ "${argv[*]:0:4}" == "-Y sign -n git" ]] || { echo "argv inesperado: ${argv[*]}"; return 1; }
  [[ "${argv[-1]}" == "$WIN_TEMP\\devstack-ssh-sign."* ]] ||
    { echo "conteúdo não está no %TEMP%: ${argv[-1]}"; return 1; }
  [[ "${argv[-2]}" == "$WIN_TEMP\\devstack-ssh-sign."* && "${argv[-3]}" == "-f" ]] ||
    { echo "chave não convertida para o %TEMP%: ${argv[*]}"; return 1; }
  [[ "$(cat "$1/exe.cwd")" == "$(temp_dir "$1")/devstack-ssh-sign."* ]] ||
    { echo "ssh-keygen.exe não rodou na pasta temporária"; return 1; }
}

case_assina_arquivo() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer"
  setup_fakes "$dir"
  run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 0 || return 1
  cmp -s "$buf.sig" "$dir/expected.sig" || { echo ".sig errado ou ausente ao lado do arquivo"; return 1; }
  check_exe_argv "$dir" || return 1
  cmp -s "$dir/exe.buffer" "$buf" || { echo "ssh-keygen.exe não recebeu o conteúdo"; return 1; }
  cmp -s "$dir/exe.key" "$dir/git tmp/minha chave" || { echo "ssh-keygen.exe não recebeu a chave"; return 1; }
  [[ ! -s "$dir/out" ]] || { echo "stdout não vazio ao assinar arquivo"; return 1; }
  temp_empty "$dir" && no_marker "$dir"
}

case_assina_chave_literal() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer" argv
  setup_fakes "$dir"
  run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" -U "$buf"
  expect_status "$dir" 0 || return 1
  cmp -s "$buf.sig" "$dir/expected.sig" || { echo ".sig errado ou ausente"; return 1; }
  argv="$(cat "$dir/exe.argv")"
  [[ $'\n'"$argv"$'\n' == *$'\n-U\n'* ]] || { echo "-U não chegou ao ssh-keygen.exe"; return 1; }
  check_exe_argv "$dir" && temp_empty "$dir"
}

case_assina_stdin() { # <dir>
  local dir=$1
  setup_fakes "$dir"
  run_sign "$dir" "$dir/git tmp/buffer" -Y sign -n git -f "$dir/git tmp/minha chave"
  expect_status "$dir" 0 || return 1
  cmp -s "$dir/out" "$dir/expected.sig" || { echo "stdout não é a assinatura"; return 1; }
  cmp -s "$dir/exe.buffer" "$dir/git tmp/buffer" || { echo "ssh-keygen.exe não recebeu o stdin"; return 1; }
  check_exe_argv "$dir" && temp_empty "$dir"
}

case_falha_repassa_codigo() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer"
  setup_fakes "$dir"
  FAKE_KEYGEN_RC=5 run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 5 || return 1
  [[ -f "$dir/exe.argv" ]] || { echo "ssh-keygen.exe não foi chamado"; return 1; }
  [[ ! -e "$buf.sig" ]] || { echo ".sig criado apesar da falha"; return 1; }
  temp_empty "$dir" && no_marker "$dir"
}

case_sem_sig() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer"
  setup_fakes "$dir"
  FAKE_KEYGEN_NOSIG=1 run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ ! -e "$buf.sig" ]] || { echo ".sig criado sem assinatura"; return 1; }
  temp_empty "$dir"
}

# Versão diferente ou ausente: sai 2, diz a esperada e a encontrada, e o
# ssh-keygen.exe nem é chamado.
refused_by_version() { # <dir> <encontrada esperada na mensagem>
  local dir=$1 buf="$1/git tmp/buffer"
  run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"esperada $BANNER"*"encontrada $2"* ]] ||
    { echo "mensagem sem a esperada e a encontrada:"; cat "$dir/err"; return 1; }
  [[ ! -e "$dir/exe.argv" ]] || { echo "ssh-keygen.exe foi chamado"; return 1; }
  [[ ! -e "$buf.sig" ]] || { echo ".sig criado"; return 1; }
  temp_empty "$dir"
}

case_versao_errada() { # <dir>
  setup_fakes "$1"
  FAKE_SSH_BANNER="OpenSSH_for_Windows_9.5p1" refused_by_version "$1" "OpenSSH_for_Windows_9.5p1"
}

case_versao_ausente() { # <dir>
  setup_fakes "$1"
  rm -f "$1/c/Program Files/OpenSSH/ssh.exe"
  refused_by_version "$1" "nenhum ssh.exe" || return 1
  rm -rf "$1/c/Program Files/OpenSSH"
  refused_by_version "$1" "nenhum ssh-keygen.exe"
}

# Arquivo de versões incompleto ou com código: 2, nada executado do arquivo.
case_versoes_invalidas() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer"
  setup_fakes "$dir"
  mkdir -p "$dir/copia"
  cp "$SIGN" "$dir/copia/wsl-ssh-sign.sh"
  grep -v '^openssh_banner=' "$VERSIONS" >"$dir/copia/wsl-ssh-sign.versions"
  SIGN_UNDER_TEST="$dir/copia/wsl-ssh-sign.sh" \
    run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"declaração incompleta"* ]] || { cat "$dir/err"; return 1; }
  { cat "$VERSIONS"; printf 'touch "%s/executou"\n' "$dir"; } >"$dir/copia/wsl-ssh-sign.versions"
  SIGN_UNDER_TEST="$dir/copia/wsl-ssh-sign.sh" \
    run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ ! -e "$dir/executou" ]] || { echo "o arquivo de versões foi executado"; return 1; }
  [[ ! -e "$dir/exe.argv" && ! -e "$buf.sig" ]] || { echo "assinou com versões inválidas"; return 1; }
}

# Tudo que não é -Y sign vai ao ssh-keygen do Linux com o mesmo argv e stdin.
case_repassa_ao_linux() { # <dir>
  local dir=$1 set
  local -a args got
  setup_fakes "$dir"
  printf 'payload %s\n' "$MARKER" >"$dir/payload"
  for set in verify find-principals; do
    if [[ $set == verify ]]; then
      args=(-Y verify -n git -f "$dir/allowed signers" -I '*' -s "$dir/x y.sig" -Overify-time=20261215080854)
    else
      args=(-Y find-principals -f "$dir/allowed signers" -s "$dir/x y.sig")
    fi
    FAKE_LINUX_RC=3 run_sign "$dir" "$dir/payload" "${args[@]}"
    expect_status "$dir" 3 || return 1
    mapfile -t got <"$dir/linux.argv"
    [[ "${got[*]@Q}" == "${args[*]@Q}" ]] || { echo "argv mudou: ${got[*]@Q}"; return 1; }
    cmp -s "$dir/linux.stdin" "$dir/payload" || { echo "stdin não foi repassado"; return 1; }
  done
  [[ ! -e "$dir/exe.argv" && ! -e "$dir/cmd.log" ]] || { echo "o Windows foi chamado"; return 1; }
}

# Ponta a ponta: o ssh-keygen do Linux de verdade faz o papel do .exe, e o
# git assina e verifica um commit num repositório temporário.
case_ponta_a_ponta() { # <dir>
  local dir=$1 repo="$1/repo com espaço" calls
  [[ -n "$REAL_KEYGEN" ]] || { echo "ssh-keygen do Linux ausente"; return 1; }
  setup_fakes "$dir"
  export REAL_KEYGEN
  cat >"$dir/c/Program Files/OpenSSH/ssh-keygen.exe" <<'EOF'
#!/usr/bin/env bash
args=()
for a in "$@"; do
  if [[ "$a" == C:\\* ]]; then p=${a:3}; a="$FAKE_ROOT/c/${p//\\//}"; fi
  args+=("$a")
done
printf 'sign\n' >>"$FAKE_ROOT/exe.calls"
exec "$REAL_KEYGEN" "${args[@]}"
EOF
  rm -f "$dir/fakebin/ssh-keygen"
  mkdir -p "$dir/home"
  "$REAL_KEYGEN" -q -t ed25519 -N '' -C e2e -f "$dir/home/chave" </dev/null || return 1
  printf 'e2e@example.invalid namespaces="git" %s\n' "$(cat "$dir/home/chave.pub")" >"$dir/allowed"
  (
    export PATH="$dir/fakebin:$SAFE_PATH" HOME="$dir/home" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
    git init -q "$repo" && cd "$repo" || exit 1
    git config user.name e2e && git config user.email e2e@example.invalid
    git config gpg.format ssh && git config user.signingkey "$dir/home/chave"
    git config gpg.ssh.program "${SIGN_UNDER_TEST:-$SIGN}"
    git config gpg.ssh.allowedSignersFile "$dir/allowed"
    git commit -q --allow-empty -m "sem assinatura" || exit 1
    if git verify-commit HEAD 2>/dev/null; then echo "commit sem assinatura passou"; exit 1; fi
    git commit -q -S --allow-empty -m "aprovação" || exit 1
    git verify-commit HEAD 2>"$dir/verify.err" || { echo "verify-commit falhou"; cat "$dir/verify.err"; exit 1; }
  ) || return 1
  calls="$(cat "$dir/exe.calls" 2>/dev/null)"
  [[ "$calls" == "sign" ]] || { echo "a assinatura não passou pelo ssh-keygen.exe: '$calls'"; return 1; }
  temp_empty "$dir"
}

report() { # <nome> <código>
  if [[ $2 -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_assina_arquivo "$tmp" )
report "sign por arquivo devolve o .sig ao lado, com caminhos com espaço" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_assina_chave_literal "$tmp" )
report "sign com -U (chave literal) repassa -U e converte a chave" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_assina_stdin "$tmp" )
report "sign por stdin devolve a assinatura no stdout" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_falha_repassa_codigo "$tmp" )
report "falha do ssh-keygen.exe repassa o código e limpa o %TEMP%" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_sem_sig "$tmp" )
report "ssh-keygen.exe sem .sig sai 2" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_versao_errada "$tmp" )
report "versão errada do OpenSSH sai 2 e não assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_versao_ausente "$tmp" )
report "OpenSSH ausente sai 2 e não assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_versoes_invalidas "$tmp" )
report "arquivo de versões incompleto ou com código sai 2 sem executar" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_repassa_ao_linux "$tmp" )
report "verify e find-principals vão ao ssh-keygen do Linux sem mudança" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_ponta_a_ponta "$tmp" )
report "git commit -S pelo script e git verify-commit saem 0" $?

exit $((FAILED > 0))
