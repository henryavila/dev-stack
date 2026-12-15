#!/usr/bin/env bash
# Falsos do Windows compartilhados por wsl-ssh-sign_test.sh e
# wsl-ssh-sign-install_test.sh; carregado por eles, não roda sozinho.
# Nenhum binário do Windows roda: wslpath, cmd.exe, ssh.exe e ssh-keygen.exe
# são falsos, e o "C:" é uma pasta temporária. O PATH dos casos não tem
# entradas de /mnt, para não alcançar o Windows de verdade.

LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SIGN="$LIB_DIR/wsl-ssh-sign.sh"
VERSIONS="$LIB_DIR/wsl-ssh-sign.versions"
WIN_TEMP='C:\Users\Fulano de Tal\AppData\Local\Temp'
MARKER="conteudo-assinado-marcador"
REAL_KEYGEN="$(type -P ssh-keygen || true)"
FAILED=0
# shellcheck disable=SC2034 # lida pelos testes que carregam este arquivo
STATUS=0
# Um ssh-agent do operador não pode servir chave aos testes.
unset SSH_AUTH_SOCK SSH_AGENT_PID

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

temp_dir() { printf '%s' "$1/c/Users/Fulano de Tal/AppData/Local/Temp"; }

# Grava em $1/versions.pinned o arquivo de versões real com o
# openssh_keygen_sha256 trocado por $2 (por padrão, o SHA-256 do
# ssh-keygen.exe falso) e o copia para a instalação em $1/inst. O real traz
# um marcador no lugar do hash, que o operador preenche.
pin_keygen() { # <dir> [hash]
  local dir=$1 sum=${2:-} line found=0
  if [[ -z "$sum" ]]; then
    sum="$(sha256sum <"$dir/c/Program Files/OpenSSH/ssh-keygen.exe")" || return 1
    sum=${sum%% *}
  fi
  while IFS= read -r line; do
    if [[ "$line" == openssh_keygen_sha256=* ]]; then
      line="openssh_keygen_sha256=\"$sum\"" found=1
    fi
    printf '%s\n' "$line"
  done <"$VERSIONS" >"$dir/versions.pinned"
  [[ $found -eq 1 ]] || { echo "openssh_keygen_sha256 ausente em $VERSIONS"; return 1; }
  cp "$dir/versions.pinned" "$dir/inst/wsl-ssh-sign.versions"
}

# wslpath e cmd.exe falsos em $1/fakebin, mapeando C:\ para $1/c.
fake_interop() { # <dir>
  cat >"$1/fakebin/wslpath" <<'EOF'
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
  cat >"$1/fakebin/cmd.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_ROOT/cmd.log"
[[ "$*" != *'%TEMP%'* ]] || printf '%s\r\n' "$FAKE_WIN_TEMP"
EOF
}

# ssh-keygen.exe falso: grava argv, o conteúdo, a chave, o modo dela e o par
# ao lado (.pub ou privada), escreve no stdout e gera um .sig com CRLF.
fake_exe() { # <arquivo>
  cat >"$1" <<'EOF'
#!/usr/bin/env bash
to_linux() { local p=${1:3}; printf '%s/c/%s' "$FAKE_ROOT" "${p//\\//}"; }
printf '%s\n' "$@" >"$FAKE_ROOT/exe.argv"
pwd >"$FAKE_ROOT/exe.cwd"
echo "saida-do-exe-no-stdout"
buf="$(to_linux "${*: -1}")"
cp "$buf" "$FAKE_ROOT/exe.buffer"
prev=""
for a in "$@"; do
  if [[ "$prev" == -f ]]; then
    key="$(to_linux "$a")"
    cp "$key" "$FAKE_ROOT/exe.key"
    stat -c %a "$key" >"$FAKE_ROOT/exe.keymode"
    if [[ "$key" == *.pub ]]; then pair=${key%.pub}; else pair=$key.pub; fi
    [[ ! -f "$pair" ]] || cp "$pair" "$FAKE_ROOT/exe.pair"
  fi
  prev=$a
done
if [[ "${FAKE_KEYGEN_RC:-0}" -ne 0 ]]; then echo "falha do ssh-keygen.exe falso" >&2; exit "$FAKE_KEYGEN_RC"; fi
[[ -n "${FAKE_KEYGEN_NOSIG:-}" ]] || printf 'ASSINATURA-FALSA\r\nlinha-2\r\n' >"$buf.sig"
EOF
}

# Monta o C: falso, o %TEMP% com espaço, os falsos e uma cópia do script fora
# de qualquer repositório git, em $1/inst (o script recusa rodar dentro de um).
setup_fakes() { # <dir>
  local dir=$1 openssh="$1/c/Program Files/OpenSSH"
  mkdir -p "$dir/fakebin" "$openssh" "$(temp_dir "$dir")" "$dir/inst" "$dir/git tmp"
  export FAKE_ROOT="$dir" FAKE_WIN_TEMP="$WIN_TEMP" FAKE_SSH_BANNER="$BANNER"
  fake_interop "$dir"
  cat >"$openssh/ssh.exe" <<'EOF'
#!/usr/bin/env bash
printf '%s, LibreSSL 4.3.3\r\n' "$FAKE_SSH_BANNER" >&2
EOF
  fake_exe "$openssh/ssh-keygen.exe"
  cat >"$dir/fakebin/ssh-keygen" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$FAKE_ROOT/linux.argv"
cat >"$FAKE_ROOT/linux.stdin"
exit "${FAKE_LINUX_RC:-0}"
EOF
  chmod +x "$dir/fakebin/"* "$openssh/"*.exe
  cp "$SIGN" "$VERSIONS" "$dir/inst/"
  # shellcheck disable=SC2034 # lida pelos testes que carregam este arquivo
  SIGN_UNDER_TEST="$dir/inst/wsl-ssh-sign.sh"
  printf 'ASSINATURA-FALSA\nlinha-2\n' >"$dir/expected.sig"
  printf 'tree 123\n\n%s\n' "$MARKER" >"$dir/git tmp/buffer"
  printf 'chave-falsa\n' >"$dir/git tmp/minha chave"
  printf 'publica-falsa\n' >"$dir/git tmp/minha chave.pub"
  chmod 644 "$dir/git tmp/minha chave" "$dir/git tmp/minha chave.pub"
  pin_keygen "$dir"
}

# Troca o ssh-keygen.exe falso por um que chama o ssh-keygen do Linux de
# verdade com os caminhos convertidos, e tira o ssh-keygen falso do Linux.
use_real_exe() { # <dir>
  [[ -n "$REAL_KEYGEN" ]] || { echo "ssh-keygen do Linux ausente"; return 1; }
  export REAL_KEYGEN
  cat >"$1/c/Program Files/OpenSSH/ssh-keygen.exe" <<'EOF'
#!/usr/bin/env bash
args=()
for a in "$@"; do
  if [[ "$a" == C:\\* ]]; then p=${a:3}; a="$FAKE_ROOT/c/${p//\\//}"; fi
  args+=("$a")
done
printf 'sign\n' >>"$FAKE_ROOT/exe.calls"
exec "$REAL_KEYGEN" "${args[@]}"
EOF
  rm -f "$1/fakebin/ssh-keygen"
  pin_keygen "$1"
}

# Chave ed25519 sem senha em $1/home/chave, com modo 644 como vem de uma cópia
# descuidada: a cópia do script precisa voltar a 600 para o ssh-keygen aceitar.
make_key() { # <dir> [nome]
  local name=${2:-chave}
  mkdir -p "$1/home"
  "$REAL_KEYGEN" -q -t ed25519 -N '' -C "$name" -f "$1/home/$name" </dev/null || return 1
  chmod 644 "$1/home/$name"
}

report() { # <nome> <código>
  if [[ $2 -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}
