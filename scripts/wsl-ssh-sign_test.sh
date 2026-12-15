#!/usr/bin/env bash
# Testes de comportamento de scripts/wsl-ssh-sign.sh, com os falsos do
# Windows de wsl-ssh-sign_testlib.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=/dev/null
source "$SCRIPT_DIR/wsl-ssh-sign_testlib.sh"

# Roda a cópia $SIGN_UNDER_TEST com stdin de $2; saída em $1/out e $1/err.
run_sign() { # <dir> <stdin> <args...>
  local dir=$1 input=$2
  shift 2
  STATUS=0
  PATH="$dir/fakebin:$SAFE_PATH" "$SIGN_UNDER_TEST" "$@" \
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
  cmp -s "$dir/exe.pair" "$dir/git tmp/minha chave.pub" || { echo "o .pub não foi junto com a chave"; return 1; }
  [[ "$(cat "$dir/exe.keymode")" == 600 ]] || { echo "chave copiada com modo $(cat "$dir/exe.keymode")"; return 1; }
  [[ ! -s "$dir/out" ]] || { echo "stdout não vazio ao assinar arquivo"; return 1; }
  temp_empty "$dir" && no_marker "$dir"
}

# -f <chave>.pub, como a doc do GitHub sugere: a privada ao lado vai junto.
case_assina_com_pub() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer"
  local -a argv
  setup_fakes "$dir"
  run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave.pub" "$buf"
  expect_status "$dir" 0 || return 1
  cmp -s "$buf.sig" "$dir/expected.sig" || { echo ".sig errado ou ausente"; return 1; }
  check_exe_argv "$dir" || return 1
  mapfile -t argv <"$dir/exe.argv"
  [[ "${argv[-2]}" == *'\key.pub' ]] || { echo "-f perdeu o .pub: ${argv[-2]}"; return 1; }
  cmp -s "$dir/exe.key" "$dir/git tmp/minha chave.pub" || { echo "-f não é a pública"; return 1; }
  cmp -s "$dir/exe.pair" "$dir/git tmp/minha chave" || { echo "a privada não foi junto"; return 1; }
  temp_empty "$dir"
}

# Dentro de um repositório git, o script pode ser o de uma branch de PR: recusa
# assinar e verificar.
case_recusa_dentro_de_repo() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer"
  setup_fakes "$dir"
  git init -q "$dir/clone" || return 1
  mkdir -p "$dir/clone/scripts"
  cp "$SIGN" "$VERSIONS" "$dir/clone/scripts/"
  SIGN_UNDER_TEST="$dir/clone/scripts/wsl-ssh-sign.sh" \
    run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"repositório git"* ]] || { cat "$dir/err"; return 1; }
  SIGN_UNDER_TEST="$dir/clone/scripts/wsl-ssh-sign.sh" \
    run_sign "$dir" /dev/null -Y verify -n git -f "$dir/allowed" -I x -s "$dir/x.sig"
  expect_status "$dir" 2 || return 1
  [[ ! -e "$dir/exe.argv" && ! -e "$dir/linux.argv" && ! -e "$buf.sig" ]] ||
    { echo "rodou de dentro do repositório"; return 1; }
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
  cmp -s "$dir/out" "$dir/expected.sig" || { echo "stdout não é só a assinatura"; return 1; }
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
  grep -v '^openssh_banner=' "$dir/versions.pinned" >"$dir/copia/wsl-ssh-sign.versions"
  SIGN_UNDER_TEST="$dir/copia/wsl-ssh-sign.sh" \
    run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"declaração incompleta"* ]] || { cat "$dir/err"; return 1; }
  { cat "$dir/versions.pinned"; printf 'touch "%s/executou"\n' "$dir"; } >"$dir/copia/wsl-ssh-sign.versions"
  SIGN_UNDER_TEST="$dir/copia/wsl-ssh-sign.sh" \
    run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ ! -e "$dir/executou" ]] || { echo "o arquivo de versões foi executado"; return 1; }
  [[ ! -e "$dir/exe.argv" && ! -e "$buf.sig" ]] || { echo "assinou com versões inválidas"; return 1; }
}

# Recusa pelo hash do ssh-keygen.exe (D05-13): sai 2 com a mensagem $2, o
# ssh-keygen.exe não é chamado e nada é assinado.
refused_by_hash() { # <dir> <trecho esperado no stderr>
  local dir=$1 buf="$1/git tmp/buffer"
  run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"$2"* ]] || { echo "mensagem sem '$2':"; cat "$dir/err"; return 1; }
  [[ ! -e "$dir/exe.argv" ]] || { echo "ssh-keygen.exe foi chamado"; return 1; }
  [[ ! -e "$buf.sig" ]] || { echo ".sig criado"; return 1; }
  temp_empty "$dir"
}

# O hash como o Get-FileHash o imprime, em maiúsculas, também vale.
case_hash_certo() { # <dir>
  local dir=$1 buf="$1/git tmp/buffer" sum
  setup_fakes "$dir"
  sum="$(sha256sum <"$dir/c/Program Files/OpenSSH/ssh-keygen.exe")" && sum=${sum%% *}
  pin_keygen "$dir" "${sum^^}" || return 1
  run_sign "$dir" /dev/null -Y sign -n git -f "$dir/git tmp/minha chave" "$buf"
  expect_status "$dir" 0 || return 1
  cmp -s "$buf.sig" "$dir/expected.sig" || { echo ".sig errado ou ausente"; return 1; }
  [[ -f "$dir/exe.argv" ]] || { echo "ssh-keygen.exe não foi chamado"; return 1; }
}

# ssh-keygen.exe trocado na pasta, com o mesmo banner no ssh.exe.
case_hash_errado() { # <dir>
  local dir=$1 exe="$1/c/Program Files/OpenSSH/ssh-keygen.exe" sum
  setup_fakes "$dir"
  printf '# trocado\n' >>"$exe"
  sum="$(sha256sum <"$exe")" && sum=${sum%% *}
  refused_by_hash "$dir" "encontrado $sum; nada foi assinado"
}

# O .versions versionado traz o marcador: até o operador preencher, sai 2. Sem
# a linha, também.
case_hash_nao_preenchido() { # <dir>
  local dir=$1
  setup_fakes "$dir"
  cp "$VERSIONS" "$dir/inst/wsl-ssh-sign.versions"
  refused_by_hash "$dir" "openssh_keygen_sha256 não preenchido" || return 1
  grep -v '^openssh_keygen_sha256=' "$dir/versions.pinned" >"$dir/inst/wsl-ssh-sign.versions"
  refused_by_hash "$dir" "declaração incompleta"
}

# Só o ssh-keygen.exe some da pasta; o ssh.exe continua com o banner certo.
case_keygen_ausente() { # <dir>
  setup_fakes "$1"
  rm -f "$1/c/Program Files/OpenSSH/ssh-keygen.exe"
  refused_by_hash "$1" "encontrada nenhum ssh-keygen.exe"
}

# ssh-keygen.exe que passa no -x mas não se lê (uma pasta, que nem o root lê
# como arquivo): sem hash calculado, não assina.
case_hash_incalculavel() { # <dir>
  local exe="$1/c/Program Files/OpenSSH/ssh-keygen.exe"
  setup_fakes "$1"
  rm -f "$exe" && mkdir "$exe" || return 1
  refused_by_hash "$1" "não consegui calcular o SHA-256"
}

# Um sha256sum falso antes no PATH, que imprime o hash fixado, não faz um
# ssh-keygen.exe trocado assinar: o script não procura o sha256sum no PATH.
case_sha256sum_falso_no_path() { # <dir>
  local dir=$1 exe="$1/c/Program Files/OpenSSH/ssh-keygen.exe" pinned sum
  setup_fakes "$dir"
  pinned="$(sha256sum <"$exe")" && pinned=${pinned%% *}
  printf '#!/usr/bin/env bash\ncat >/dev/null\nprintf "%%s  -\\n" %s\n' "$pinned" >"$dir/fakebin/sha256sum"
  chmod +x "$dir/fakebin/sha256sum"
  printf '# trocado\n' >>"$exe"
  sum="$(sha256sum <"$exe")" && sum=${sum%% *}
  refused_by_hash "$dir" "encontrado $sum; nada foi assinado"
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
# git assina e verifica commits num repositório temporário, com a chave pelo
# caminho da privada e pelo da pública.
case_ponta_a_ponta() { # <dir>
  local dir=$1 repo="$1/repo com espaço" calls
  setup_fakes "$dir"
  use_real_exe "$dir" || return 1
  make_key "$dir" || return 1
  printf 'e2e@example.invalid namespaces="git" %s\n' "$(cat "$dir/home/chave.pub")" >"$dir/allowed"
  (
    export PATH="$dir/fakebin:$SAFE_PATH" HOME="$dir/home" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
    git init -q "$repo" && cd "$repo" || exit 1
    git config user.name e2e && git config user.email e2e@example.invalid
    git config gpg.format ssh && git config user.signingkey "$dir/home/chave"
    git config gpg.ssh.program "$SIGN_UNDER_TEST"
    git config gpg.ssh.allowedSignersFile "$dir/allowed"
    git commit -q --allow-empty -m "sem assinatura" || exit 1
    if git verify-commit HEAD 2>/dev/null; then echo "commit sem assinatura passou"; exit 1; fi
    git commit -q -S --allow-empty -m "aprovação" || exit 1
    git verify-commit HEAD 2>"$dir/verify.err" || { echo "verify-commit falhou"; cat "$dir/verify.err"; exit 1; }
    git config user.signingkey "$dir/home/chave.pub"
    git commit -q -S --allow-empty -m "aprovação pela .pub" || exit 1
    git verify-commit HEAD 2>"$dir/verify.err" || { echo "verify-commit (.pub) falhou"; cat "$dir/verify.err"; exit 1; }
  ) || return 1
  calls="$(cat "$dir/exe.calls" 2>/dev/null)"
  [[ "$calls" == $'sign\nsign' ]] || { echo "a assinatura não passou pelo ssh-keygen.exe: '$calls'"; return 1; }
  temp_empty "$dir"
}

tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_assina_arquivo "$tmp" )
report "sign por arquivo devolve o .sig ao lado, com caminhos com espaço" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_assina_com_pub "$tmp" )
report "sign com -f <chave>.pub leva a privada ao lado" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_recusa_dentro_de_repo "$tmp" )
report "recusa rodar de dentro de um repositório git" $?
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
( trap 'rm -rf "$tmp"' EXIT; case_hash_certo "$tmp" )
report "ssh-keygen.exe com o SHA-256 fixado (em maiúsculas) assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_hash_errado "$tmp" )
report "ssh-keygen.exe com outro SHA-256 sai 2 e não assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_hash_nao_preenchido "$tmp" )
report "SHA-256 não preenchido ou ausente no .versions sai 2 e não assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_keygen_ausente "$tmp" )
report "ssh-keygen.exe ausente, com ssh.exe presente, sai 2 e não assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_hash_incalculavel "$tmp" )
report "SHA-256 impossível de calcular sai 2 e não assina" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_sha256sum_falso_no_path "$tmp" )
report "sha256sum falso no PATH não faz um ssh-keygen.exe trocado assinar" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_repassa_ao_linux "$tmp" )
report "verify e find-principals vão ao ssh-keygen do Linux sem mudança" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_ponta_a_ponta "$tmp" )
report "git commit -S pelo script e git verify-commit saem 0" $?

exit $((FAILED > 0))
