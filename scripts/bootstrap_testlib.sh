#!/usr/bin/env bash
# Biblioteca dos testes do bootstrap.sh (ADR 0030, item 2). Nada aqui toca na
# máquina: o PATH do script tem só os programas falsos e os reais ligados por
# nome, o ambiente começa vazio e o HOME é temporário.
unset CDPATH

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
BOOTSTRAP="$ROOT/bootstrap.sh"
REAL_TOOLS=(cat chmod cp curl mkdir mktemp mv rm sha256sum true)
W="" COPY="" DEST="" OUT="" ERR="" LOG="" STATUS=0 FAILED=0
TMPDIRS=()
SERVER=""
ENVS=()

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  if [[ -n "$SERVER" ]]; then
    kill "$SERVER" 2> /dev/null
    wait "$SERVER" 2> /dev/null
  fi
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    printf '  status=%s\n  stdout: %s\n  stderr: %s\n  log: %s\n' "$STATUS" "$OUT" "$ERR" "$LOG"
    FAILED=$((FAILED + 1))
  fi
}

# Falsos: cada chamada vai para $FAKE_LOG.
#   FAKE_UNAME, FAKE_UID: o que uname e id respondem.
#   FAKE_SUDO=senha: o "sudo -n" falha, como quem ainda não digitou a senha.
#   FAKE_APT=falha: o apt-get sai 100; =vazio: sai 0 sem instalar nada.
# O apt-get grava em $FAKE_LOG.stdin o que achou na entrada padrão.
make_fakes() { # <pasta>
  cat > "$1/uname" << 'EOF'
#!/bin/sh
printf 'uname %s\n' "$*" >> "$FAKE_LOG"
printf '%s\n' "${FAKE_UNAME:-Linux x86_64}"
EOF
  cat > "$1/id" << 'EOF'
#!/bin/sh
printf 'id %s\n' "$*" >> "$FAKE_LOG"
printf '%s\n' "${FAKE_UID:-1000}"
EOF
  cat > "$1/sudo" << 'EOF'
#!/bin/sh
printf 'sudo %s\n' "$*" >> "$FAKE_LOG"
if [ "$1" = -n ]; then
  [ "${FAKE_SUDO:-}" != senha ] || exit 1
  shift
fi
exec "$@"
EOF
  cat > "$1/apt-get" << 'EOF'
#!/bin/sh
printf 'apt-get %s\n' "$*" >> "$FAKE_LOG"
cat >> "$FAKE_LOG.stdin"
[ "${FAKE_APT:-}" != falha ] || exit 100
[ "$1" = install ] && [ "${FAKE_APT:-}" != vazio ] || exit 0
for p in "$@"; do
  case "$p" in
    git | gh) printf '#!/bin/sh\nexit 0\n' > "$FAKE_BIN/$p"; chmod 755 "$FAKE_BIN/$p" ;;
  esac
done
EOF
  printf '#!/bin/sh\nexit 0\n' > "$1/git"
  printf '#!/bin/sh\nexit 0\n' > "$1/gh"
  chmod 755 "$1"/*
}

# Máquina nova: $W/bin (PATH), $W/home, $W/rel (a "release") e $COPY, a cópia
# do script com as linhas preenchidas e a base em file://.
new_machine() {
  local t sha
  W="$(mktemp -d)" || exit 2
  TMPDIRS+=("$W")
  mkdir -p "$W/bin" "$W/home" "$W/rel/v1.2.3"
  make_fakes "$W/bin"
  for t in "${REAL_TOOLS[@]}"; do
    ln -s -- "$(type -P "$t")" "$W/bin/$t" || exit 2
  done
  printf '#!/bin/sh\necho amd64\n' > "$W/rel/v1.2.3/devstack-linux-amd64"
  printf '#!/bin/sh\necho arm64\n' > "$W/rel/v1.2.3/devstack-linux-arm64"
  COPY="$W/copia.sh" DEST="$W/home/.local/bin/devstack"
  sha="$(sha_of "$W/rel/v1.2.3/devstack-linux-amd64")"
  fill v1.2.3 "$sha" "$(sha_of "$W/rel/v1.2.3/devstack-linux-arm64")" "file://$W/rel"
}

sha_of() { # <arquivo>
  local s
  s="$(sha256sum < "$1")"
  printf '%s' "${s%% *}"
}

# Preenche a cópia como o job da release faz, mais a base do download.
fill() { # <versão> <sha amd64> <sha arm64> <base>
  sed -e "s|^version=.*|version=\"$1\"|" -e "s|^sha256_amd64=.*|sha256_amd64=\"$2\"|" \
    -e "s|^sha256_arm64=.*|sha256_arm64=\"$3\"|" -e "s|^base_url=.*|base_url=\"$4\"|" \
    "$BOOTSTRAP" > "$COPY"
}

# Binário antigo no destino, para provar que a falha não toca nele.
old_binary() {
  mkdir -p "$W/home/.local/bin"
  printf 'antigo\n' > "$DEST"
}

# Troca o programa <nome> do PATH do script pelo texto dado.
fake_program() { # <nome> <texto>
  rm -f -- "$W/bin/$1"
  printf '%s\n' "$2" > "$W/bin/$1"
  chmod 755 "$W/bin/$1"
}

# Começa a cópia em segundo plano, com o SIGINT no padrão (o bash o ignora em
# processo de segundo plano); o PID fica em $!.
start_copy() {
  set_envs
  env --default-signal=INT "${ENVS[@]}" "$BASH" "$COPY" > "$W/out" 2> "$W/err" &
}

# Um pedaço dos cortes: <i>, <i>+<passo>, ... até antes de <fim>. Escreve em
# <pasta>/achado o primeiro corte que chamou um programa ou escreveu algo. O
# command_not_found_handle anota até o nome que não existe no PATH: o começo do
# nome de uma função é programa em alguma máquina.
cut_worker() { # <pasta> <i> <passo> <fim>
  local d=$1 i=$2 handler
  handler="() { echo \"\$1\" >> $d/log; }"
  mkdir -p "$d/home"
  : > "$d/log"
  while [[ "$i" -lt "$4" ]]; do
    head -c "$i" "$COPY" | env -i "HOME=$d/home" "PATH=$W/bin" "FAKE_LOG=$d/log" \
      "BASH_FUNC_command_not_found_handle%%=$handler" "$BASH" >> "$d/log" 2> /dev/null
    if [[ -s "$d/log" || -e "$d/home/.local" ]]; then
      printf 'corte no byte %s: %s\n' "$i" "$(< "$d/log")" > "$d/achado"
      return 0
    fi
    i=$((i + $3))
  done
  : > "$d/fim"
}

# Prepara ENVS, o ambiente inteiro do script.
set_envs() { # [VAR=valor...]
  : > "$W/log"
  : > "$W/log.stdin"
  ENVS=(env -i "HOME=$W/home" "PATH=$W/bin" "FAKE_LOG=$W/log" "FAKE_BIN=$W/bin" "$@")
}

# Roda <script> como arquivo, com argumentos e sem variável a mais.
run_file() { # <script> [argumento...]
  set_envs
  STATUS=0
  OUT="$("${ENVS[@]}" "$BASH" "$@" 2> "$W/err" < /dev/null)" || STATUS=$?
  collect
}

# Roda <script> pela entrada padrão, como `curl | bash`, sem terminal.
run_piped() { # <script> [VAR=valor...]
  local script=$1
  shift
  set_envs "$@"
  STATUS=0
  OUT="$(setsid -w "${ENVS[@]}" "$BASH" < "$script" 2> "$W/err")" || STATUS=$?
  collect
}

collect() {
  ERR="$(< "$W/err")"
  LOG="$(< "$W/log")"
}

# Em ~/.local/bin só há os nomes dados (nada de temporário sobrando).
only_in_bin() { # [nome...]
  local f
  local -a found=()
  for f in "$W/home/.local/bin"/* "$W/home/.local/bin"/.[!.]*; do
    [[ ! -e "$f" ]] || found+=("${f##*/}")
  done
  [[ "${found[*]}" == "$*" ]]
}

old_intact() {
  [[ "$(< "$DEST")" == antigo ]] && only_in_bin devstack
}
