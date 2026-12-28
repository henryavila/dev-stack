#!/usr/bin/env bash
# Testes de comportamento de scripts/tools.sh: instalação, cache, links e
# plataforma. A declaração de tools.versions fica em tools-declaracao_test.sh.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes do tools.sh, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/tools_testlib.sh"

case_hash_errado() { # <dir>
  local dir=$1 wrong obtained rc=0
  wrong="$(printf '0%.0s' {1..64})"
  obtained="$(real_sha shellcheck)"
  write_versions "$dir/versions" shellcheck "shellcheck=$wrong"
  run_tools --versions "$dir/versions" --dest "$dir/dest" \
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
  run_tools --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || { cat "$dir/err"; return 1; }
  out="$("$dir/dest/bin/shellcheck" --version)" || { echo "shellcheck não roda"; return 1; }
  [[ "$out" == *"0.12.0"* ]] || { echo "versão inesperada: $out"; return 1; }
  [[ ! -e "$dir/dest/bin/go" ]] || { echo "instalou Go sem declarar"; return 1; }
}

case_cache_adulterado() { # <dir>
  local dir=$1 cached rc=0
  write_versions "$dir/versions" shellcheck
  run_tools --versions "$dir/versions" --dest "$dir/dest" >/dev/null 2>&1 || return 1
  cached="$(cached_archive "$dir/dest")"
  [[ -n "$cached" ]] || { echo "nada em cache"; return 1; }
  printf 'adulterado\n' >"$cached"
  run_tools --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1"; return 1; }
  [[ ! -e "$cached" ]] || { echo "arquivo adulterado não foi apagado"; return 1; }
}

case_sem_redownload() { # <dir>
  local dir=$1 cached before after
  write_versions "$dir/versions" shellcheck
  run_tools --versions "$dir/versions" --dest "$dir/dest" >/dev/null 2>&1 || return 1
  cached="$(cached_archive "$dir/dest")"
  [[ -n "$cached" ]] || { echo "nada em cache"; return 1; }
  touch -t 200001010000 "$cached"
  before="$(stat -c %Y "$cached")"
  run_tools --versions "$dir/versions" --dest "$dir/dest" >/dev/null 2>&1 || return 1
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
    run_tools --versions "$dir/versions" --dest out >"$dir/out" 2>"$dir/err"
  ) || { cat "$dir/err"; return 1; }
  out="$("$dir/work/out/bin/shellcheck" --version)" ||
    { echo "link de --dest relativo não executa"; return 1; }
  [[ "$out" == *"0.12.0"* ]] || { echo "versão inesperada: $out"; return 1; }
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
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest" \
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
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 1 ]] || { echo "código $rc, esperado 1 ao trocar o hash"; return 1; }
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest" \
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
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest" \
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
    CDPATH="$dir/cdpath" run_tools --versions "$dir/versions" --dest out \
      >"$dir/out" 2>"$dir/err"
  ) || { cat "$dir/err"; return 1; }
  out="$("$dir/work/out/bin/shellcheck" --version)" ||
    { echo "link de --dest relativo com CDPATH não executa"; return 1; }
  [[ "$out" == *"0.12.0"* ]] || { echo "versão inesperada: $out"; return 1; }
}


case_plataforma_antes_de_efeito() { # <dir>
  local dir=$1
  local fakebin="$dir/fakebin" rc=0
  fake_uname "$fakebin"
  write_versions "$dir/versions" shellcheck
  # --dest num pai que ainda não existe e que o mkdir -p criaria sem erro: se
  # o mkdir rodar antes da checagem de plataforma, o pai aparece no disco.
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/novo/x" \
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
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || { cat "$dir/err"; return 1; }
  ln -s "$dir/nao_existe" "$dir/dest/bin/quebrado"
  PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest" \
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
    PATH="$fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/dest-$name" \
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


# curl, sleep e date falsos para a queda passageira. O curl falha FAKE_FAILS
# vezes com FAKE_CODE (e o status FAKE_HTTP) e depois copia a URL file://; cada
# chamada dele avança o relógio falso em FAKE_TAKES segundos.
flaky_net() { # <fakebin> <estado>
  mkdir -p "$1" "$2"
  : >"$2/calls"
  : >"$2/sleeps"
  echo 0 >"$2/clock"
  cat >"$1/curl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$FAKE_STATE/calls"
echo $(($(<"$FAKE_STATE/clock") + ${FAKE_TAKES:-0})) >"$FAKE_STATE/clock"
out="" url="${!#}"
while [[ $# -gt 0 ]]; do
  [[ $1 != -o ]] || out=$2
  shift
done
if [[ $(wc -l <"$FAKE_STATE/calls") -le ${FAKE_FAILS:-0} ]]; then
  printf '%s' "${FAKE_HTTP:-000}"
  printf 'parcial' >"$out"
  exit "$FAKE_CODE"
fi
cp "${url#file://}" "$out"
EOF
  cat >"$1/sleep" <<'EOF'
#!/usr/bin/env bash
echo "$1" >>"$FAKE_STATE/sleeps"
EOF
  cat >"$1/date" <<'EOF'
#!/usr/bin/env bash
cat "$FAKE_STATE/clock"
EOF
  chmod +x "$1/curl" "$1/sleep" "$1/date"
}

# Roda o tools.sh sobre um pacote local com a rede falsa; o código fica em
# FLAKY_RC e o número de chamadas do curl em FLAKY_CALLS. As variáveis FAKE_*
# vêm do chamador.
flaky_run() { # <dir> [sha]
  local dir=$1 sha
  mkdir -p "$dir/pkg/bin"
  printf '#!/usr/bin/env bash\necho fixture\n' >"$dir/pkg/bin/shellcheck"
  chmod +x "$dir/pkg/bin/shellcheck"
  tar -czf "$dir/fixture.tar.gz" -C "$dir/pkg" .
  sha="${2:-$(sha_of_file "$dir/fixture.tar.gz")}"
  write_fixture_versions "$dir/versions" "$dir" "$sha"
  flaky_net "$dir/fakebin" "$dir/estado"
  FLAKY_RC=0
  FAKE_STATE="$dir/estado" PATH="$dir/fakebin:$PATH" run_tools --versions "$dir/versions" \
    --dest "$dir/dest" >"$dir/out" 2>"$dir/err" || FLAKY_RC=$?
  FLAKY_CALLS=$(wc -l <"$dir/estado/calls")
}

# <código esperado> <chamadas esperadas>
flaky_is() { # <dir> <código> <chamadas>
  [[ $FLAKY_RC -eq $2 && $FLAKY_CALLS -eq $3 ]] && return 0
  echo "  código $FLAKY_RC (quero $2), $FLAKY_CALLS chamadas (quero $3)"
  cat "$1/err"
  return 1
}

case_queda_passageira() { # <dir>
  local code
  for code in 35 52 56; do
    FAKE_CODE=$code FAKE_FAILS=2 flaky_run "$1/$code"
    flaky_is "$1/$code" 0 3 || return 1
    [[ "$("$1/$code/dest/bin/shellcheck")" == fixture ]] || { echo "  $code: não instalou"; return 1; }
  done
  FAKE_CODE=22 FAKE_HTTP=503 FAKE_FAILS=1 flaky_run "$1/503"
  flaky_is "$1/503" 0 2
}

# Sem rede: tentativas limitadas, o pior caso (cada uma até o
# --connect-timeout, mais as esperas) abaixo de 2 minutos e a mensagem diz o
# que faltou. Nada fica em cache.
case_queda_permanente() { # <dir>
  local worst=0 line n
  FAKE_CODE=35 FAKE_FAILS=99 flaky_run "$1"
  flaky_is "$1" 2 4 || return 1
  while read -r line; do
    [[ $line =~ --connect-timeout\ ([0-9]+) ]] || { echo "  sem --connect-timeout: $line"; return 1; }
    worst=$((worst + BASH_REMATCH[1]))
  done <"$1/estado/calls"
  while read -r n; do worst=$((worst + n)); done <"$1/estado/sleeps"
  [[ $worst -le 120 ]] || { echo "  pior caso: ${worst}s"; return 1; }
  [[ "$(<"$1/err")" == *"não foi possível baixar shellcheck de file://$1/fixture.tar.gz (curl 35, 4 tentativa"* ]] ||
    { cat "$1/err"; return 1; }
  [[ -z "$(ls -A "$1/dest/cache")" ]] || { echo "  sobrou arquivo em cache"; return 1; }
}

# Tempo total: com tentativas lentas, para antes do limite de tentativas.
case_queda_lenta() { # <dir>
  FAKE_CODE=56 FAKE_FAILS=99 FAKE_TAKES=60 flaky_run "$1"
  flaky_is "$1" 2 2
}

case_sem_nova_tentativa() { # <dir>
  local wrong
  wrong="$(printf '0%.0s' {1..64})"
  FAKE_CODE=0 FAKE_FAILS=0 flaky_run "$1/hash" "$wrong"
  flaky_is "$1/hash" 1 1 || return 1
  FAKE_CODE=22 FAKE_HTTP=404 FAKE_FAILS=99 flaky_run "$1/404"
  flaky_is "$1/404" 2 1 || return 1
  FAKE_CODE=23 FAKE_FAILS=99 flaky_run "$1/disco"
  flaky_is "$1/disco" 2 1
}


# Cada código da lista e cada status de servidor tenta de novo; os outros não.
# Toda transferência leva os três limites.
case_codigos_de_rede() { # <dir>
  local code n=0 line
  for code in 5 6 7 18 28 35 52 55 56 92 22:408 22:429 22:500 22:502 22:504 22:599; do
    n=$((n + 1))
    FAKE_CODE=${code%:*} FAKE_HTTP=${code#*:} FAKE_FAILS=1 flaky_run "$1/$n"
    flaky_is "$1/$n" 0 2 || { echo "  devia tentar de novo: $code"; return 1; }
  done
  for code in 1 3 23 60 22:400 22:403 22:600; do
    n=$((n + 1))
    FAKE_CODE=${code%:*} FAKE_HTTP=${code#*:} FAKE_FAILS=1 flaky_run "$1/$n"
    flaky_is "$1/$n" 2 1 || { echo "  não devia tentar de novo: $code"; return 1; }
  done
  line="$(head -n 1 "$1/1/estado/calls")"
  [[ $line =~ --speed-limit\ [1-9] && $line =~ --speed-time\ 30\  && $line =~ --max-time\ 300\  ]] ||
    { echo "  faltam os limites da transferência: $line"; return 1; }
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
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_dest_relativo "$tmp" )
run_case "instala com --dest relativo e o link executa" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_sha_do_marcador "$tmp" )
run_case "SHA novo na mesma versão reextrai e religa" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_plataforma "$tmp" )
run_case "recusa fora de Linux x86_64" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_dest_relativo_cdpath "$tmp" )
run_case "instala com --dest relativo mesmo com CDPATH" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_plataforma_antes_de_efeito "$tmp" )
run_case "plataforma é checada antes de criar --dest" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_link_quebrado "$tmp" )
run_case "link quebrado em bin/ falha no fim" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_binario_solto "$tmp" )
run_case "binário solto instala; texto é formato desconhecido" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_queda_passageira "$tmp" )
run_case "queda passageira do curl tenta de novo e instala" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_queda_permanente "$tmp" )
run_case "queda que não passa falha em tempo limitado e diz o que faltou" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_queda_lenta "$tmp" )
run_case "tentativas lentas param pelo tempo total" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_sem_nova_tentativa "$tmp" )
run_case "hash errado, 404 e erro de disco não tentam de novo" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_codigos_de_rede "$tmp" )
run_case "cada código e status de rede tenta de novo, com limites na transferência" $?

finish
