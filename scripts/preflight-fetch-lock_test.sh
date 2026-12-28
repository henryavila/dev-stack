#!/usr/bin/env bash
# Testes da leitura do devstack.lock pelo preflight/fetch.sh (ADR 0030, itens 3
# e 4): só a forma do ADR passa, com mawk e com gawk. Todo o resto sai 2, sem
# criar nada no cache.
set -uo pipefail
# shellcheck source=/dev/null # caminho montado em tempo de execução
source "$(dirname -- "${BASH_SOURCE[0]}")/preflight-fetch_testlib.sh"

H="" # hash válido, preenchido por rows

# Uma linha por caso: nome|trecho do erro|lock em formato do printf. O %H é o
# hash certo.
rows() {
  local head='schema = 1\n\n[devstack]\nversion = "v0.1.0"\n\n'
  local sums='[devstack.sha256]\nlinux-amd64 = "%H"\nlinux-arm64 = "%H"\n'
  local v='schema = 1\n[devstack]\nversion = "%V"\n'"$sums"
  cat << EOF
vazio|incompleto|
só o schema|incompleto|schema = 1\n
schema = 2|linha 1|${head/1/2}$sums
schema ausente|linha 3|${head#schema = 1}$sums
schema repetido|linha 2|schema = 1\n$head$sums
CRLF|linha 1|schema = 1\r\n\r\n[devstack]\r\nversion = "v0.1.0"\r\n
CR só no hash|linha 7|${head}[devstack.sha256]\nlinux-amd64 = "%H"\r\nlinux-arm64 = "%H"\n
BOM|linha 1|\xef\xbb\xbf$head$sums
comentário em linha própria|linha 1|# feito à mão\n$head$sums
comentário no fim da linha|linha 1|schema = 1 # v1\n$sums
linha só com espaço|linha 2|schema = 1\n \n[devstack]\n
sem espaço no igual|linha 1|schema=1\n
espaço no começo|linha 4|schema = 1\n\n[devstack]\n  version = "v0.1.0"\n$sums
espaço no fim|linha 4|schema = 1\n\n[devstack]\nversion = "v0.1.0" \n$sums
aspas simples|linha 4|schema = 1\n\n[devstack]\nversion = 'v0.1.0'\n$sums
sem aspas|linha 4|schema = 1\n\n[devstack]\nversion = v0.1.0\n$sums
aspa sem fechar|linha 4|schema = 1\n\n[devstack]\nversion = "\n$sums
chave estranha em devstack|linha 5|schema = 1\n\n[devstack]\nversion = "v0.1.0"\ncanal = "x"\n$sums
chave estranha em sha256|linha 9|$head${sums}darwin-arm64 = "%H"\n
versão repetida|linha 5|schema = 1\n\n[devstack]\nversion = "v0.1.0"\nversion = "v0.2.0"\n$sums
hash repetido|linha 8|${head}[devstack.sha256]\nlinux-amd64 = "%H"\nlinux-amd64 = "%H"\nlinux-arm64 = "%H"\n
seção devstack repetida|linha 9|$head${sums}[devstack]\nversion = "v0.2.0"\n
seção sha256 repetida|linha 9|$head$sums$sums
seção desconhecida|linha 9|$head${sums}[runtimes]\nnode = "24"\n
versão ausente|linha 4|schema = 1\n\n[devstack]\n$sums
sem a outra plataforma|incompleto|${head}[devstack.sha256]\nlinux-amd64 = "%H"\n
cortado no meio do hash|linha 8|${head}[devstack.sha256]\nlinux-amd64 = "%H"\nlinux-arm64 = "0123
hash curto|linha 7|${head}[devstack.sha256]\nlinux-amd64 = "${H#?}"\nlinux-arm64 = "%H"\n
hash longo|linha 8|${head}[devstack.sha256]\nlinux-amd64 = "%H"\nlinux-arm64 = "%Ha"\n
hash em maiúsculas|linha 7|${head}[devstack.sha256]\nlinux-amd64 = "A${H#?}"\nlinux-arm64 = "%H"\n
hash vazio|linha 7|${head}[devstack.sha256]\nlinux-amd64 = ""\nlinux-arm64 = "%H"\n
versão sem v|linha 3|${v/\%V/0.1.0}
versão com pré-release|linha 3|${v/\%V/v0.1.0-rc1}
versão com duas partes|linha 3|${v/\%V/v0.1}
versão com zero à esquerda|linha 3|${v/\%V/v0.01.0}
versão que sobe de pasta|linha 3|${v/\%V/../../../fora}
versão com barra depois|linha 3|${v/\%V/v0.1.0/../../x}
versão vazia|linha 3|${v/\%V/}
versão enorme|linha 3|${v/\%V/v1.0.11111111111111111111111111111111}
nulo depois da versão|linha 3|schema = 1\n[devstack]\nversion = "v0.1.0"\0lixo\n$sums
EOF
}

case_table() {
  local name want text n=0 bad=0
  new_case
  publish v0.1.0 binario
  H=$HASH
  use_awk "$1"
  while IFS='|' read -r name want text; do
    n=$((n + 1))
    printf '%b' "${text//%H/$H}" > "$LOCK"
    run_fetch
    refused 2 "$want" && [[ ! -e "$CACHE_HOME/.cache" ]] && continue
    printf '  %s: código %s, stdout %q, stderr %q\n' "$name" "$STATUS" "$OUT" "$ERR"
    bad=1
  done < <(rows)
  [[ "$n" -eq 40 && "$bad" -eq 0 ]]
}

use_awk() { # <programa>
  ln -sf "$(type -P "$1")" "$BIN/awk"
}

# A forma do ADR; e o que não muda uma linha: sem linhas vazias, sem a quebra
# final.
case_accepted() {
  local form sums
  new_case
  publish v0.1.0 binario
  use_awk "$1"
  run_fetch
  served || return 1
  sums="[devstack.sha256]\nlinux-amd64 = \"$HASH\"\nlinux-arm64 = \"$HASH\""
  for form in "schema = 1\n[devstack]\nversion = \"v0.1.0\"\n$sums\n" \
    "schema = 1\n\n[devstack]\nversion = \"v0.1.0\"\n\n$sums"; do
    printf '%b' "$form" > "$LOCK"
    run_fetch
    served || return 1
  done
}

# Sem lock, com uma pasta no lugar e com um FIFO (que travaria a leitura).
case_not_a_file() {
  new_case
  run_fetch
  refused 2 "devstack.lock" || return 1
  mkdir "$LOCK"
  run_fetch
  refused 2 "devstack.lock" || return 1
  rmdir "$LOCK"
  mkfifo "$LOCK"
  run_fetch
  refused 2 "devstack.lock"
}

# O caractere de controle do lock não chega ao terminal de quem lê o log.
case_no_echo() {
  new_case
  printf 'schema = 1\n\033[31mvermelho\n' > "$LOCK"
  run_fetch
  refused 2 "linha 2" && [[ "$ERR" != *$'\033'* && "$ERR" != *vermelho* ]]
}

tested=0
for program in mawk gawk; do
  if ! type -P "$program" > /dev/null; then
    echo "aviso: $program ausente; a leitura do lock não foi testada com ele"
    continue
  fi
  tested=1
  case_accepted "$program"; report "$program: a forma do ADR passa" $?
  case_table "$program"; report "$program: qualquer outra forma sai 2" $?
done
[[ "$tested" -eq 1 ]]; report "há mawk ou gawk para testar" $?
case_not_a_file; report "lock ausente, pasta ou FIFO: sai 2" $?
case_no_echo; report "o erro diz a linha sem repetir o conteúdo" $?
finish
