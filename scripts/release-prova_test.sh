#!/usr/bin/env bash
# Testes do release-prova.sh (ADR 0030, item 5): o bootstrap.sh de verdade,
# preenchido e com um binário falso, em file://; e cada defeito que a prova tem
# de acusar. A prova sobre a release compilada está em release-build_test.sh.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/release-build_testlib.sh"

TAG=v1.2.3
PUBLISHED="$RELEASES/$TAG"

# Release falsa cujo binário diz <versão>.
publish() { # <versão>
  local arch
  rm -rf -- "$PUBLISHED"
  mkdir -p "$PUBLISHED"
  cp -- "$ROOT/bootstrap.sh" "$PUBLISHED/bootstrap.sh"
  local_base "$PUBLISHED/bootstrap.sh"
  edit "$PUBLISHED/bootstrap.sh" "s|^version=\"\"|version=\"$TAG\"|"
  for arch in amd64 arm64; do
    printf '#!/bin/sh\necho '\''{"data":{"version":"%s"}}'\''\n' "$1" > "$PUBLISHED/devstack-linux-$arch"
    edit "$PUBLISHED/bootstrap.sh" "s|^sha256_$arch=\"\"|sha256_$arch=\"$(sha_of "$PUBLISHED/devstack-linux-$arch")\"|"
  done
}

# Saiu <código>, e o stderr traz <trecho>.
failed() { # <código> <trecho>
  [[ "$STATUS" -eq "$1" && "$ERR" == *"$2"* && -z "$OUT" ]]
}

# Roda a prova com o bootstrap.sh publicado mudado pelo programa.
prova_with() { # <programa sed>
  publish "$TAG"
  edit "$PUBLISHED/bootstrap.sh" "$1"
  prova "$TAG"
}

case_boa() {
  publish "$TAG"
  prova "$TAG"
  [[ "$STATUS" -eq 0 && "$OUT" == *"release-prova: $TAG instala"* ]]
}

# As variáveis do binário local de quem chama não valem: elas dariam um falso ok.
case_ambiente() {
  publish "$TAG"
  DEVSTACK_BINARY=/nao-existe DEVSTACK_SHA256=x prova "$TAG"
  [[ "$STATUS" -eq 0 ]]
}

case_sem_conferir_hash() {
  prova_with 's/^  \[\[ .*got%% .* == .*want" \]\] \|\|$/  true ||/'
  [[ "$STATUS" -eq 1 && "$ERR" == *"saiu 0; o esperado era 1"* && "$OUT" != *release-prova:* ]]
}

# Confere, mas sai com outro código.
case_codigo_errado() {
  prova_with 's/die 1 "o SHA-256 do arquivo/die 3 "o SHA-256 do arquivo/'
  [[ "$STATUS" -eq 1 && "$ERR" == *"saiu 3; o esperado era 1"* ]]
}

# Sai 1 pelo hash, mas depois de ter instalado o binário.
case_instala_e_recusa() {
  prova_with "s/^  got=.*sha256sum.*/  cp -- \"\$tmp\" \"\$bin_dir\/devstack\"\n&/"
  [[ "$STATUS" -eq 1 && "$ERR" == *"sobrou arquivo"*/devstack* ]]
}

# Sai 1 por outro motivo na segunda execução: não prova a conferência.
case_outro_motivo() {
  prova_with "s/^  check_request\$/&\n  [[ \"\$want\" != 0000* ]] || die 1 \"sem internet\"/"
  [[ "$STATUS" -eq 1 && "$ERR" == *"pelo SHA-256"* ]]
}

case_versao_errada() {
  publish v1.2.30
  prova "$TAG"
  [[ "$STATUS" -eq 1 && "$ERR" == *"não diz a versão $TAG"* ]]
}

# O bootstrap.sh sem preencher, e o binário que falta na release.
case_nao_instala() {
  publish "$TAG"
  cp -- "$ROOT/bootstrap.sh" "$PUBLISHED/bootstrap.sh"
  prova "$TAG"
  [[ "$STATUS" -eq 1 && "$ERR" == *"saiu 2; o esperado era 0"* ]] || return 1
  publish "$TAG"
  rm -- "$PUBLISHED"/devstack-linux-*
  prova "$TAG"
  [[ "$STATUS" -eq 1 && "$ERR" == *"saiu 1; o esperado era 0"* ]]
}

case_uso() {
  local base
  publish "$TAG"
  prova v9.9.9
  failed 2 "não deu para baixar" || return 1
  prova v1
  failed 2 "forma v1.2.3" || return 1
  for base in "" "$RELEASES" http://127.0.0.1 "file://$RELEASES?x" "https://"; do
    capture bash "$ROOT/scripts/release-prova.sh" "$base" "$TAG"
    failed 2 "url base" || return 1
  done
  capture bash "$ROOT/scripts/release-prova.sh" "file://$RELEASES"
  failed 2 uso
}

case_boa; report "release boa: 0" $?
case_ambiente; report "DEVSTACK_BINARY do ambiente não vale" $?
case_sem_conferir_hash; report "bootstrap.sh que não confere o hash: 1" $?
case_codigo_errado; report "hash trocado com outro código: 1" $?
case_instala_e_recusa; report "hash trocado que deixa o binário: 1" $?
case_outro_motivo; report "recusa por outro motivo: 1" $?
case_versao_errada; report "binário com outra versão: 1" $?
case_nao_instala; report "bootstrap.sh que não instala: 1" $?
case_uso; report "uso errado ou bootstrap.sh que não baixa: 2" $?
finish
