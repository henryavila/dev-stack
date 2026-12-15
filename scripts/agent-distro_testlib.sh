#!/usr/bin/env bash
# Apoio comum às suítes de scripts/agent-distro/*.sh (carregado por source).
# Nada chama o WSL: wsl.exe, gh, sudo, useradd, usermod, chown e apt-get são
# falsos, e as raízes de sistema de arquivos são temporárias.
# shellcheck disable=SC2034 # as variáveis são lidas pelas suítes que carregam este arquivo

CREATE="$SCRIPT_DIR/agent-distro/create.sh"
SETUP="$SCRIPT_DIR/agent-distro/setup.sh"
VERIFY="$SCRIPT_DIR/agent-distro/verify.sh"
# PATH do sistema sem nada do Windows: só os falsos entram antes dele.
SYS_PATH="/usr/bin:/bin"

TMPDIRS=()
OUT="" ERR="" STATUS=0 FAILED=0
FAKE="" LOG="" ROOT=""

# shellcheck disable=SC2329
cleanup() {
  [ ${#TMPDIRS[@]} -gt 0 ] || return 0
  # Fixtures sem leitura (chmod 000, só x) voltam a ser apagáveis.
  chmod -R u+rwx "${TMPDIRS[@]}" 2> /dev/null
  rm -rf "${TMPDIRS[@]}"
}
trap cleanup EXIT

# Cria um diretório temporário, apagado no fim, e o põe na variável $1.
new_tmp() {
  local d
  d="$(mktemp -d)"
  TMPDIRS+=("$d")
  printf -v "$1" '%s' "$d"
}

run() {
  local err_file
  err_file="$(mktemp)"
  STATUS=0
  OUT="$("$@" 2> "$err_file")" || STATUS=$?
  ERR="$(<"$err_file")"
  rm -f "$err_file"
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    printf '  status=%s\n  stdout: %s\n  stderr: %s\n' "$STATUS" "$OUT" "$ERR"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  [ "$FAILED" -eq 0 ] || exit 1
  exit 0
}

# Executável falso que sai com o valor da variável <var> (padrão <código>).
fake_exit() { # <caminho> <var> <código>
  printf "#!/bin/sh\nexit \"\${%s:-%s}\"\n" "$2" "$3" > "$1"
  chmod +x "$1"
}

# Executável falso que acrescenta "<nome> <argv>" ao arquivo $FAKE_CALLS e sai 0.
fake_log() { # <caminho>
  cat > "$1" <<'EOF'
#!/bin/sh
printf '%s %s\n' "${0##*/}" "$*" >> "$FAKE_CALLS"
EOF
  chmod +x "$1"
}

# Verdadeiro quando alguma linha do arquivo casa com a regex.
has_line() { # <arquivo> <regex>
  local line
  while IFS= read -r line; do
    [[ "$line" =~ $2 ]] && return 0
  done < "$1"
  return 1
}
