#!/usr/bin/env bash
# Testes do preflight/fetch.sh (ADR 0030, item 4; A9): argumentos, download,
# conferência do hash, cache e links. A leitura do lock está em
# preflight-fetch-lock_test.sh; processo morto e paralelo, em
# preflight-fetch-concurrency_test.sh.
set -uo pipefail
# shellcheck source=/dev/null # caminho montado em tempo de execução
source "$(dirname -- "${BASH_SOURCE[0]}")/preflight-fetch_testlib.sh"

case_download() {
  new_case
  publish v0.1.0 binario
  run_fetch
  served && [[ "$(listing)" == devstack ]]
}

# Hash diferente do lock: 1, e nada no cache.
case_wrong_hash() {
  new_case
  publish v0.1.0 binario
  printf 'trocado\n' > "$ORIGIN/v0.1.0/devstack-$PLATFORM"
  run_fetch
  refused 1 "SHA-256" && [[ -z "$(listing)" ]]
}

case_cache_offline() {
  new_case
  publish v0.1.0 binario
  run_fetch
  served || return 1
  rm -r "$ORIGIN"
  # O curl nem é chamado: o cache válido basta.
  printf '#!/bin/sh\n: > "%s/chamado"\nexit 7\n' "$WORK" > "$BIN/curl"
  chmod 755 "$BIN/curl"
  run_fetch
  served && [[ ! -e "$WORK/chamado" ]]
}

# O binário certo que perdeu o bit de execução volta a tê-lo.
case_cache_not_executable() {
  new_case
  publish v0.1.0 binario
  run_fetch
  chmod 600 "$CACHE/devstack"
  rm -r "$ORIGIN"
  run_fetch
  served
}

case_tampered() {
  new_case
  publish v0.1.0 binario
  run_fetch
  printf 'mais\n' >> "$CACHE/devstack"
  ln "$CACHE/devstack" "$WORK/antigo"
  run_fetch
  served && [[ "$ERR" == *adulterado* && "$(listing)" == devstack ]] || return 1
  # A troca é por renomeação: o arquivo antigo não foi reescrito no lugar.
  [[ "$(<"$WORK/antigo")" == binario$'\n'mais ]]
}

case_tampered_offline() {
  new_case
  publish v0.1.0 binario
  run_fetch
  printf 'mais\n' >> "$CACHE/devstack"
  rm -r "$ORIGIN"
  run_fetch
  refused 1 "download" && [[ -z "$(listing)" ]]
}

case_new_version() {
  local old
  new_case
  publish v0.1.0 velho
  run_fetch
  served || return 1
  old="$CACHE/devstack"
  publish v0.2.0 novo
  run_fetch
  served && [[ "$CACHE/devstack" != "$old" && "$(<"$old")" == velho ]]
}

# Cada máquina lê a sua linha do lock e baixa o seu arquivo.
case_platforms() {
  local pair
  for pair in x86_64:linux-amd64 aarch64:linux-arm64; do
    new_case
    PLATFORM=${pair#*:}
    fake_uname Linux "${pair%%:*}"
    publish v0.1.0 "binario $PLATFORM" "$PLATFORM"
    run_fetch
    served || return 1
  done
  fake_uname Linux riscv64
  run_fetch
  refused 2 plataforma || return 1
  fake_uname Darwin x86_64
  run_fetch
  refused 2 plataforma
}

fake_uname() { # <sistema> <máquina>
  printf '#!/bin/sh\ncase "$*" in -s) echo %s ;; *) echo %s ;; esac\n' "$1" "$2" > "$BIN/uname"
  chmod 755 "$BIN/uname"
}

# Link em cada nível abaixo de devstack/: recusado, sem mexer no link nem no
# alvo, mesmo que o alvo tenha o binário certo.
case_symlinks() {
  local level path target before
  for level in v0.1.0 "v0.1.0/$PLATFORM" "v0.1.0/$PLATFORM/devstack"; do
    new_case
    publish v0.1.0 binario
    run_fetch
    path="$CACHE_HOME/.cache/devstack/$level" target="$WORK/alvo"
    mv "$path" "$target"
    ln -s "$target" "$path"
    before="$(ls -lR "$target")"
    run_fetch
    refused 1 "link simbólico" || return 1
    [[ -L "$path" && "$(ls -lR "$target")" == "$before" ]] || return 1
  done
  # Link solto no lugar do binário: também.
  rm "$target"
  run_fetch
  refused 1 "link simbólico" && [[ -L "$path" && ! -e "$target" ]]
}

# Pasta no lugar do binário: recusa, sem apagar nem baixar para dentro dela.
case_directory() {
  new_case
  publish v0.1.0 binario
  mkdir -p "$CACHE/devstack/dentro"
  run_fetch
  refused 1 "não é arquivo comum" && [[ "$(listing)" == devstack && -d "$CACHE/devstack/dentro" ]]
}

case_xdg() {
  new_case
  publish v0.1.0 binario
  ENVS+=("XDG_CACHE_HOME=$WORK/outro cache")
  set_cache "$WORK/outro cache"
  run_fetch
  served && [[ ! -e "$CACHE_HOME/.cache" ]] || return 1
  ENVS=("XDG_CACHE_HOME=relativo" "HOME=$CACHE_HOME")
  run_fetch
  refused 2 absoluto || return 1
  ENVS=("HOME=$WORK/a"$'\n'"b")
  run_fetch
  refused 2 "quebra de linha" || return 1
  ENVS=("SEM=HOME")
  run_fetch
  refused 2 HOME
}

case_arguments() {
  local url
  new_case
  publish v0.1.0 binario
  run_args; refused 2 uso || return 1
  run_args --base-url "file://$ORIGIN"; refused 2 uso || return 1
  run_args --project; refused 2 uso || return 1
  run_args --project ""; refused 2 uso || return 1
  run_args --help; refused 2 uso || return 1
  run_args --project "$PROJECT" sobra; refused 2 uso || return 1
  run_args --project "$PROJECT" --project "$PROJECT"; refused 2 uso || return 1
  for url in "http://127.0.0.1:9" "ftp://127.0.0.1" "$ORIGIN" "FILE://$ORIGIN" "https://" \
    "https:///x" "file://outro/x" "https://x/a b" "https://x/?a" "https://x/#a" $'https://x/\n'; do
    run_args --project "$PROJECT" --base-url "$url"
    refused 2 "--base-url" && [[ ! -e "$CACHE_HOME/.cache" ]] || return 1
  done
}

# Projeto relativo, também com "=" (que o awk leria como atribuição) ou "-" no
# começo do nome.
case_project_names() {
  local name
  for name in "a=b" "-x"; do
    new_case
    publish v0.1.0 binario
    mv "$PROJECT" "$WORK/$name"
    capture env -i -C "$WORK" PATH="$PATH" "${ENVS[@]}" "$FETCH" --project "$name" \
      --base-url "file://$ORIGIN/"
    served || return 1
  done
}

# Um curl falso que faz o papel do servidor que responde com redirecionamento:
# entrega o arquivo só se a chamada deixaria sair do https. Sem rede, é o que
# dá para provar aqui.
case_https_only() {
  new_case
  publish v0.1.0 binario
  cat > "$BIN/curl" << 'EOF'
#!/bin/sh
printf '%s\n' "$*" > "$FAKE_LOG"
[ "$1" = -q ] || echo "lê o .curlrc" >> "$FAKE_LOG.achado"
proto= redir=
while [ $# -gt 0 ]; do
  case "$1" in
    --proto) proto=$2; shift ;;
    --proto-redir) redir=$2; shift ;;
    -k | --insecure) echo inseguro >> "$FAKE_LOG.achado" ;;
  esac
  shift
done
[ "$proto" = "=https" ] && [ "$redir" = "=https" ] || echo "aceita $proto e $redir" >> "$FAKE_LOG.achado"
exit 22
EOF
  chmod 755 "$BIN/curl"
  ENVS+=("FAKE_LOG=$WORK/log")
  run_args --project "$PROJECT"
  refused 1 download && [[ ! -e "$WORK/log.achado" ]] || return 1
  [[ "$(<"$WORK/log")" == *"https://github.com/henryavila/dev-stack/releases/download/v0.1.0/devstack-$PLATFORM"* ]] || return 1
  run_args --project "$PROJECT" --base-url https://espelho.example.invalid/x/
  refused 1 download && [[ ! -e "$WORK/log.achado" &&
    "$(<"$WORK/log")" == *"https://espelho.example.invalid/x/v0.1.0/devstack-$PLATFORM"* ]]
}

# O ~/.curlrc de quem roda não muda o download.
case_curlrc() {
  new_case
  publish v0.1.0 binario
  printf 'output = "%s/desviado"\n' "$WORK" > "$CACHE_HOME/.curlrc"
  run_fetch
  served && [[ ! -e "$WORK/desviado" ]]
}

# O arquivo só ganha o bit de execução depois de conferido.
case_not_executable_before_check() {
  new_case
  publish v0.1.0 binario
  printf 'trocado\n' > "$ORIGIN/v0.1.0/devstack-$PLATFORM"
  printf '#!/bin/sh\necho "$*" >> "%s/chmod"\nexec "%s" "$@"\n' "$WORK" "$(type -P chmod)" > "$BIN/chmod"
  chmod 755 "$BIN/chmod"
  run_fetch
  refused 1 "SHA-256" && [[ ! -e "$WORK/chmod" ]] || return 1
  publish v0.1.0 binario
  run_fetch
  served && [[ -e "$WORK/chmod" ]]
}

# Falta de ferramenta é 2, "não deu para conferir", e o cache fica como está.
case_missing_tool() {
  local tool t path
  new_case
  publish v0.1.0 binario
  run_fetch
  path="$WORK/so"
  for tool in sha256sum awk; do
    mkdir "$path"
    for t in bash awk curl mktemp mv rm mkdir chmod stat uname sha256sum env; do
      [[ "$t" == "$tool" ]] || ln -s "$(type -P "$t")" "$path/$t"
    done
    capture env -i PATH="$path" "${ENVS[@]}" "$BASH" "$FETCH" --project "$PROJECT"
    refused 2 "$tool" && [[ "$(listing)" == devstack ]] || return 1
    rm -r "$path"
  done
}

case_download; report "baixa, confere e imprime só o caminho" $?
case_wrong_hash; report "hash trocado: 1 e nada no cache" $?
case_cache_offline; report "cache válido funciona sem a origem" $?
case_cache_not_executable; report "cache certo sem bit de execução é consertado" $?
case_tampered; report "cache adulterado com a origem: baixa de novo" $?
case_tampered_offline; report "cache adulterado sem a origem: 1 e some do cache" $?
case_new_version; report "versão nova entra ao lado da velha" $?
platform_before=$PLATFORM
case_platforms; report "cada plataforma usa a sua linha; outra sai 2" $?
PLATFORM=$platform_before
case_symlinks; report "link em qualquer nível do cache é recusado" $?
case_directory; report "pasta no lugar do binário é recusada" $?
case_xdg; report "XDG_CACHE_HOME e HOME" $?
case_arguments; report "argumento e --base-url inválidos saem 2" $?
case_project_names; report "projeto relativo com = ou - no nome" $?
case_https_only; report "https sem sair do https; URL da release" $?
case_curlrc; report "o .curlrc não muda o download" $?
case_not_executable_before_check; report "executável só depois de conferido" $?
case_missing_tool; report "ferramenta ausente: 2, sem tocar no cache" $?
finish
