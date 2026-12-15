#!/usr/bin/env bash
# Testes de comportamento de scripts/tools.sh.
set -uo pipefail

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

case_hash_errado() { # <dir>
  local dir=$1 wrong obtained rc=0
  wrong="$(printf '0%.0s' {1..64})"
  obtained="$(real_sha shellcheck)"
  write_versions "$dir/versions" shellcheck "shellcheck=$wrong"
  "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1"; return 1; }
  [[ ! -e "$dir/dest/bin/shellcheck" && ! -L "$dir/dest/bin/shellcheck" ]] ||
    { echo "bin/shellcheck foi criado"; return 1; }
  grep -F -- "$wrong" "$dir/err" >/dev/null ||
    { echo "stderr não cita o hash esperado da fixture"; cat "$dir/err"; return 1; }
  grep -F -- "$obtained" "$dir/err" >/dev/null ||
    { echo "stderr não cita o hash obtido"; cat "$dir/err"; return 1; }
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

case_dest_relativo() { # <dir>
  local dir=$1 out
  mkdir -p "$dir/work"
  git init -q "$dir/work" || return 1
  write_versions "$dir/versions" shellcheck
  (
    cd "$dir/work" || exit 1
    "$tools_sh" --versions "$dir/versions" --dest out >"$dir/out" 2>"$dir/err"
  ) || { cat "$dir/err"; return 1; }
  out="$("$dir/work/out/bin/shellcheck" --version)" ||
    { echo "link de --dest relativo não executa"; return 1; }
  [[ "$out" == *"0.12.0"* ]] || { echo "versão inesperada: $out"; return 1; }
}

case_chave_ausente() { # <dir>
  local dir=$1 sha rc=0
  sha="$(real_sha shellcheck)"
  write_versions "$dir/versions" shellcheck
  grep -v '^shellcheck_sha256=' "$dir/versions" >"$dir/versions_sem_sha"
  shellcheck_sha256="$sha" "$tools_sh" --versions "$dir/versions_sem_sha" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "código $rc, esperado 2"; return 1; }
  grep -F "declaração incompleta" "$dir/err" >/dev/null ||
    { echo "stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
  [[ ! -e "$dir/dest/bin/shellcheck" && ! -L "$dir/dest/bin/shellcheck" ]] ||
    { echo "bin/shellcheck foi criado"; return 1; }
}

case_sha_do_marcador() { # <dir>
  local dir=$1
  local pkg="$dir/pkg" fakebin="$dir/fakebin" sha1 sha2 out rc=0
  fake_curl "$fakebin"
  mkdir -p "$pkg/bin"
  printf '#!/usr/bin/env bash\necho fixture-v1\n' >"$pkg/bin/shellcheck"
  chmod +x "$pkg/bin/shellcheck"
  tar -czf "$dir/fixture.tar.gz" -C "$pkg" .
  sha1="$(sha_of_file "$dir/fixture.tar.gz")"
  write_fixture_versions "$dir/versions" "$dir" "$sha1"
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || { cat "$dir/err"; return 1; }
  out="$("$dir/dest/bin/shellcheck")" || { echo "fixture v1 não executa"; return 1; }
  [[ "$out" == "fixture-v1" ]] || { echo "saída inesperada: $out"; return 1; }

  printf '#!/usr/bin/env bash\necho fixture-v2\n' >"$pkg/bin/shellcheck"
  chmod +x "$pkg/bin/shellcheck"
  tar -czf "$dir/fixture.tar.gz" -C "$pkg" .
  sha2="$(sha_of_file "$dir/fixture.tar.gz")"
  [[ "$sha1" != "$sha2" ]] || { echo "tarball da fixture não mudou"; return 1; }
  write_fixture_versions "$dir/versions" "$dir" "$sha2"
  # O cache antigo é apagado e a execução falha pelo hash; a seguinte baixa
  # o pacote novo e precisa trocar a instalação da mesma versão.
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1 ao trocar o hash"; return 1; }
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || { cat "$dir/err"; return 1; }
  out="$("$dir/dest/bin/shellcheck")" || { echo "fixture v2 não executa"; return 1; }
  [[ "$out" == "fixture-v2" ]] || { echo "binário antigo continua ligado: $out"; return 1; }
  grep -qx -- "$sha2" "$dir/dest/shellcheck-1.0.0/.installed" ||
    { echo "marcador não guarda o SHA novo"; return 1; }
}

case_plataforma() { # <dir>
  local dir=$1
  local fakebin="$dir/fakebin" rc=0
  fake_uname "$fakebin"
  write_versions "$dir/versions" shellcheck
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "código $rc, esperado 2"; return 1; }
  [[ -z "$(find "$dir/dest/bin" -mindepth 1 -maxdepth 1 -print -quit 2>/dev/null)" ]] ||
    { echo "algo foi instalado em bin/"; return 1; }
}

case_dest_relativo_cdpath() { # <dir>
  local dir=$1 out
  mkdir -p "$dir/work" "$dir/cdpath/out"
  git init -q "$dir/work" || return 1
  write_versions "$dir/versions" shellcheck
  (
    cd "$dir/work" || exit 1
    CDPATH="$dir/cdpath" "$tools_sh" --versions "$dir/versions" --dest out \
      >"$dir/out" 2>"$dir/err"
  ) || { cat "$dir/err"; return 1; }
  out="$("$dir/work/out/bin/shellcheck" --version)" ||
    { echo "link de --dest relativo com CDPATH não executa"; return 1; }
  [[ "$out" == *"0.12.0"* ]] || { echo "versão inesperada: $out"; return 1; }
}

case_tools_ausente() { # <dir>
  local dir=$1 rc=0
  write_versions "$dir/versions" shellcheck
  grep -v '^TOOLS=' "$dir/versions" >"$dir/versions_sem_tools"
  "$tools_sh" --versions "$dir/versions_sem_tools" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "sem TOOLS: código $rc, esperado 2"; return 1; }
  grep -F "declaração incompleta" "$dir/err" >/dev/null ||
    { echo "sem TOOLS: stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
  rc=0
  TOOLS="shellcheck" "$tools_sh" --versions "$dir/versions_sem_tools" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "TOOLS no ambiente: código $rc, esperado 2"; return 1; }
  grep -F "declaração incompleta" "$dir/err" >/dev/null ||
    { echo "TOOLS no ambiente: stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
}

case_plataforma_antes_de_efeito() { # <dir>
  local dir=$1
  local fakebin="$dir/fakebin" rc=0
  fake_uname "$fakebin"
  write_versions "$dir/versions" shellcheck
  # --dest num pai que ainda não existe e que o mkdir -p criaria sem erro: se
  # o mkdir rodar antes da checagem de plataforma, o pai aparece no disco.
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/novo/x" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "código $rc, esperado 2"; return 1; }
  grep -F "plataforma não suportada" "$dir/err" >/dev/null ||
    { echo "stderr não fala de plataforma"; cat "$dir/err"; return 1; }
  [[ ! -e "$dir/novo" ]] || { echo "mkdir rodou antes da checagem"; return 1; }
}

case_link_quebrado() { # <dir>
  local dir=$1
  local pkg="$dir/pkg" fakebin="$dir/fakebin" sha bin_real rc=0
  fake_curl "$fakebin"
  mkdir -p "$pkg/bin"
  printf '#!/usr/bin/env bash\necho fixture-v1\n' >"$pkg/bin/shellcheck"
  chmod +x "$pkg/bin/shellcheck"
  tar -czf "$dir/fixture.tar.gz" -C "$pkg" .
  sha="$(sha_of_file "$dir/fixture.tar.gz")"
  write_fixture_versions "$dir/versions" "$dir" "$sha"
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || { cat "$dir/err"; return 1; }
  ln -s "$dir/nao_existe" "$dir/dest/bin/quebrado"
  PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1"; return 1; }
  # O texto fixo da mensagem já diz "quebrado"; o que prova é o caminho do link.
  bin_real="$(cd "$dir/dest/bin" && pwd -P)" || return 1
  grep -F -- "$bin_real/quebrado" "$dir/err" >/dev/null ||
    { echo "stderr não cita o caminho do link quebrado"; cat "$dir/err"; return 1; }
}

# Binário solto (ELF, sem pacote): instala como a própria ferramenta; arquivo
# que não é ELF nem pacote conhecido é formato desconhecido.
case_binario_solto() { # <dir>
  local dir=$1
  local fakebin="$dir/fakebin" name sha rc
  fake_curl "$fakebin"
  for name in elf_linux_amd64 texto_linux_amd64; do
    if [[ $name == elf_* ]]; then printf '\177ELF fixture\n' >"$dir/$name"; else printf 'texto\n' >"$dir/$name"; fi
    sha="$(sha_of_file "$dir/$name")"
    printf '%s\n' 'TOOLS="shellcheck"' 'shellcheck_version="1.0.0"' "shellcheck_file=\"$name\"" \
      "shellcheck_url=\"file://$dir/\"" "shellcheck_sha256=\"$sha\"" >"$dir/versions"
    rc=0
    PATH="$fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/dest-$name" \
      >"$dir/out" 2>"$dir/err" || rc=$?
    if [[ $name == elf_* ]]; then
      [[ $rc -eq 0 ]] || { cat "$dir/err"; return 1; }
      [[ -x "$dir/dest-$name/bin/shellcheck" ]] || { echo "binário solto não ligado"; return 1; }
      cmp -s "$dir/dest-$name/bin/shellcheck" "$dir/$name" || { echo "conteúdo diferente"; return 1; }
    else
      [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1"; return 1; }
      grep -F "formato desconhecido" "$dir/err" >/dev/null || { cat "$dir/err"; return 1; }
    fi
  done
}

# D05-20: a declaração inteira é validada antes de qualquer efeito. A primeira
# ferramenta está completa e a linha inválida vem no fim; o curl falso só
# registra a chamada. Nada é baixado nem criado, nem o pai do --dest.
case_declaracao_antes_de_efeito() { # <dir>
  local dir=$1 variant rc
  mkdir -p "$dir/fakebin"
  printf '#!/usr/bin/env bash\necho chamado >> %q\nexit 1\n' "$dir/curl.log" >"$dir/fakebin/curl"
  chmod +x "$dir/fakebin/curl"
  for variant in vazia ausente sem-chaves nome; do
    {
      printf 'TOOLS="shellcheck %s"\n' "$([[ $variant == nome ]] && echo x.y || echo shfmt)"
      printf 'shellcheck_%s="x"\n' version file url sha256
      [[ $variant != vazia && $variant != ausente ]] || printf 'shfmt_%s="x"\n' version file url
      [[ $variant != vazia ]] || printf 'shfmt_sha256=""\n'
    } >"$dir/versions"
    rc=0
    PATH="$dir/fakebin:$PATH" "$tools_sh" --versions "$dir/versions" --dest "$dir/novo/x" \
      >"$dir/out" 2>"$dir/err" || rc=$?
    [[ $rc -eq 2 ]] || { echo "$variant: código $rc, esperado 2"; cat "$dir/err"; return 1; }
    grep -F "declaração incompleta" "$dir/err" >/dev/null ||
      { echo "$variant: stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
    [[ ! -e "$dir/novo" ]] || { echo "$variant: --dest criado antes de validar"; return 1; }
    [[ ! -e "$dir/curl.log" ]] || { echo "$variant: download antes de validar"; return 1; }
  done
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

tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_hash_errado "$tmp" )
run_case "hash errado do shellcheck falha fechado" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_instala "$tmp" )
run_case "instala o shellcheck e roda" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_cache_adulterado "$tmp" )
run_case "cache adulterado é apagado e falha" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_sem_redownload "$tmp" )
run_case "segunda execução não baixa de novo" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_dest_relativo "$tmp" )
run_case "instala com --dest relativo e o link executa" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_chave_ausente "$tmp" )
run_case "chave ausente no arquivo não vem do ambiente" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_sha_do_marcador "$tmp" )
run_case "SHA novo na mesma versão reextrai e religa" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_plataforma "$tmp" )
run_case "recusa fora de Linux x86_64" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_dest_relativo_cdpath "$tmp" )
run_case "instala com --dest relativo mesmo com CDPATH" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_tools_ausente "$tmp" )
run_case "TOOLS ausente do arquivo é declaração incompleta" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_plataforma_antes_de_efeito "$tmp" )
run_case "plataforma é checada antes de criar --dest" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_link_quebrado "$tmp" )
run_case "link quebrado em bin/ falha no fim" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_binario_solto "$tmp" )
run_case "binário solto instala; texto é formato desconhecido" $?
tmp="$(mktemp -d)"; ( trap 'rm -rf "$tmp"' EXIT; case_declaracao_antes_de_efeito "$tmp" )
run_case "declaração inválida no fim não baixa nem cria nada" $?

exit $((failures > 0))
