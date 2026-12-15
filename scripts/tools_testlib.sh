# shellcheck shell=bash
# Biblioteca dos testes de scripts/tools.sh (tools_test.sh, instalação e
# cache; tools-declaracao_test.sh, a declaração de tools.versions), carregada
# por `source`; não é ponto de entrada (ADR 0021).

# Nenhum git da suíte roda hook de quem a executa (core.hooksPath global ou
# do sistema, hooks do repositório): a configuração por ambiente acrescenta
# core.hooksPath=/dev/null sem apagar a que o chamador já passou assim.
git_cfg_n="${GIT_CONFIG_COUNT:-0}"
export "GIT_CONFIG_KEY_$git_cfg_n=core.hooksPath" "GIT_CONFIG_VALUE_$git_cfg_n=/dev/null"
export GIT_CONFIG_COUNT=$((git_cfg_n + 1))

root="$(git rev-parse --show-toplevel)"
cd "$root" || exit 1
tools_sh="$root/scripts/tools.sh"
real_versions="$root/scripts/tools.versions"
failures=0

# Roda o scripts/tools.sh do checkout; atribuições antes da chamada (PATH,
# chaves no ambiente) valem para ele.
run_tools() { # <argumentos>
  "$tools_sh" "$@"
}

# Escreve um arquivo de versões de fixture a partir do real, com a lista de
# ferramentas pedida e, opcionalmente, o hash de uma delas trocado (tool=hash).
write_versions() { # <arquivo> <ferramentas> [tool=hash]
  local out=$1 tools=$2 override=${3:-}
  (
    # shellcheck source=/dev/null
    source "$real_versions"
    printf 'TOOLS="%s"\n' "$tools"
    local tool prefix var hash
    for tool in $tools; do
      prefix=${tool//-/_}
      var=${prefix}_version
      printf '%s_version="%s"\n' "$prefix" "${!var}"
      var=${prefix}_file
      printf '%s_file="%s"\n' "$prefix" "${!var}"
      var=${prefix}_url
      printf '%s_url="%s"\n' "$prefix" "${!var}"
      var=${prefix}_sha256
      hash="${!var}"
      if [[ -n "$override" && "${override%%=*}" == "$tool" ]]; then
        hash="${override#*=}"
      fi
      printf '%s_sha256="%s"\n' "$prefix" "$hash"
    done
  ) >"$out"
}

real_sha() { # <ferramenta>
  (
    # shellcheck source=/dev/null
    source "$real_versions"
    local var=$1_sha256
    printf '%s' "${!var}"
  )
}

cached_archive() { # <dest>
  find "$1/cache" -maxdepth 1 -type f -name '*.tar.*' -print -quit
}

# Arquivo de versões de fixture com um pacote local, sem rede.
write_fixture_versions() { # <arquivo> <dir da fixture> <sha>
  local out=$1 dir=$2 sha=$3
  {
    printf 'TOOLS="shellcheck"\n'
    printf 'shellcheck_version="1.0.0"\n'
    printf 'shellcheck_file="fixture.tar.gz"\n'
    printf 'shellcheck_url="file://%s/"\n' "$dir"
    printf 'shellcheck_sha256="%s"\n' "$sha"
  } >"$out"
}

# curl falso no PATH do teste: só copia a URL file:// pedida.
fake_curl() { # <fakebin>
  mkdir -p "$1"
  cat >"$1/curl" <<'EOF'
#!/usr/bin/env bash
out=""
url=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    --retry) shift 2 ;;
    -*) shift ;;
    *) url=$1; shift ;;
  esac
done
[[ -n "$out" && -n "$url" ]] || exit 1
cp "${url#file://}" "$out"
EOF
  chmod +x "$1/curl"
}

# uname falso no PATH do teste: responde como um Mac arm64.
fake_uname() { # <fakebin>
  mkdir -p "$1"
  cat >"$1/uname" <<'EOF'
#!/usr/bin/env bash
case "${1:-}" in -m) echo arm64 ;; *) echo Darwin ;; esac
EOF
  chmod +x "$1/uname"
}

sha_of_file() { # <arquivo>
  local out
  out="$(sha256sum "$1")"
  printf '%s' "${out%% *}"
}

run_case() { # <nome> <código>
  local name=$1 rc=$2
  if [[ $rc -eq 0 ]]; then
    echo "ok $name"
  else
    echo "FAIL $name"
    failures=$((failures + 1))
  fi
}

# Sai 1 se algum caso falhou, 0 se não.
finish() {
  exit $((failures > 0))
}
