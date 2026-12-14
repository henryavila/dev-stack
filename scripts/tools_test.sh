#!/usr/bin/env bash
# Testes de comportamento de scripts/tools.sh.
set -uo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root" || exit 1
tools_sh="$root/scripts/tools.sh"
real_versions="$root/scripts/tools.versions"
failures=0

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

case_hash_errado() { # <dir>
  local dir=$1 expected rc=0
  expected="$(real_sha shellcheck)"
  write_versions "$dir/versions" shellcheck "shellcheck=$(printf '0%.0s' {1..64})"
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1"; return 1; }
  [[ ! -e "$dir/dest/bin/shellcheck" && ! -L "$dir/dest/bin/shellcheck" ]] ||
    { echo "bin/shellcheck foi criado"; return 1; }
  grep -F -- "$expected" "$dir/err" >/dev/null ||
    { echo "stderr não cita o hash esperado"; cat "$dir/err"; return 1; }
}

case_instala() { # <dir>
  local dir=$1 out
  write_versions "$dir/versions" shellcheck
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || { cat "$dir/err"; return 1; }
  out="$("$dir/dest/bin/shellcheck" --version)" || { echo "shellcheck não roda"; return 1; }
  [[ "$out" == *"0.12.0"* ]] || { echo "versão inesperada: $out"; return 1; }
  [[ ! -e "$dir/dest/bin/go" ]] || { echo "instalou Go sem declarar"; return 1; }
}

case_cache_adulterado() { # <dir>
  local dir=$1 cached rc=0
  write_versions "$dir/versions" shellcheck
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" >/dev/null 2>&1 || return 1
  cached="$(cached_archive "$dir/dest")"
  [[ -n "$cached" ]] || { echo "nada em cache"; return 1; }
  printf 'adulterado\n' >"$cached"
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1"; return 1; }
  [[ ! -e "$cached" ]] || { echo "arquivo adulterado não foi apagado"; return 1; }
}

case_sem_redownload() { # <dir>
  local dir=$1 cached before after
  write_versions "$dir/versions" shellcheck
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" >/dev/null 2>&1 || return 1
  cached="$(cached_archive "$dir/dest")"
  [[ -n "$cached" ]] || { echo "nada em cache"; return 1; }
  touch -t 200001010000 "$cached"
  before="$(stat -c %Y "$cached")"
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" >/dev/null 2>&1 || return 1
  after="$(stat -c %Y "$cached")"
  [[ "$before" == "$after" ]] || { echo "mtime mudou: $before -> $after"; return 1; }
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

tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_hash_errado "$tmp" )
run_case "hash errado do shellcheck falha fechado" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_instala "$tmp" )
run_case "instala o shellcheck e roda" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_cache_adulterado "$tmp" )
run_case "cache adulterado é apagado e falha" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_sem_redownload "$tmp" )
run_case "segunda execução não baixa de novo" $?

exit $((failures > 0))
