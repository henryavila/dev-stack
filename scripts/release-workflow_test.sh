#!/usr/bin/env bash
# Testes do .github/workflows/release.yml (ADR 0030, item 1): a forma do arquivo,
# lida por job e passo, com as mutações que ela tem de acusar; e o passo que cria
# a release, tirado do arquivo e rodado com um gh falso. Nada fala com o GitHub.
set -uo pipefail

# shellcheck source=/dev/null # bibliotecas dos testes, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/release-build_testlib.sh"
# shellcheck source=/dev/null # leitor do YAML, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/release-workflow_testlib.sh"

WORKFLOWS="$ROOT/.github/workflows"
RELEASE="$WORKFLOWS/release.yml"
TAG=v1.2.3
COMMIT=0123456789abcdef0123456789abcdef01234567

# O job que escreve, inteiro: passo a mais, ou texto diferente, é achado. Mudar o
# job é mudar aqui, à vista de quem revisa.
expected_publicar() {
  cat << 'EOF'
name=publicar
needs=build
runs-on=ubuntu-26.04
timeout-minutes=10
permissions.contents=write
steps[0].uses=actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333
steps[0].with.name=release-${{ github.run_id }}
steps[0].with.path=release
steps[1].name=criar a release
steps[1].env.GH_TOKEN=${{ github.token }}
steps[1].env.TAG=${{ github.ref_name }}
steps[1].env.COMMIT=${{ needs.build.outputs.commit }}
steps[1].run|set -euo pipefail
steps[1].run|form='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
steps[1].run|[[ "$TAG" =~ $form ]] || { echo "tag fora da forma v1.2.3" >&2; exit 2; }
steps[1].run|[[ "$COMMIT" =~ ^[0-9a-f]{40}$ ]] || { echo "commit do build ausente" >&2; exit 2; }
steps[1].run|cd release
steps[1].run|files=(devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh)
steps[1].run|[[ ! -f install-wsl.ps1 ]] || files+=(install-wsl.ps1)
steps[1].run|listed="$(cut -c 67- SHA256SUMS)"
steps[1].run|[[ "$listed" == "$(printf '%s\n' "${files[@]}")" ]] || { echo "o SHA256SUMS não cita exatamente os arquivos da release" >&2; exit 1; }
steps[1].run|sha256sum --check --strict SHA256SUMS
steps[1].run|now="$(gh api "repos/$GITHUB_REPOSITORY/commits/refs/tags/$TAG" --jq .sha)"
steps[1].run|[[ "$now" == "$COMMIT" ]] || { echo "a tag $TAG mudou de commit durante o build" >&2; exit 1; }
steps[1].run|published="$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases?per_page=100" --jq '.[] | select((.draft or .prerelease) | not) | .tag_name')"
steps[1].run|latest=true
steps[1].run|while IFS= read -r other; do
steps[1].run|  [[ -n "$other" ]] || continue
steps[1].run|  [[ "$other" =~ $form ]] || { echo "release com tag fora da forma v1.2.3; não sei comparar: $other" >&2; exit 1; }
steps[1].run|  [[ "$other" != "$TAG" ]] || { echo "a release $TAG já existe" >&2; exit 1; }
steps[1].run|  highest="$(printf '%s\n' "$TAG" "$other" | LC_ALL=C sort -V | tail -n 1)"
steps[1].run|  [[ "$highest" == "$TAG" ]] || latest=false
steps[1].run|done <<< "$published"
steps[1].run|gh release create "$TAG" --repo "$GITHUB_REPOSITORY" --verify-tag "--latest=$latest" --title "$TAG" \
steps[1].run|  --notes "Instalar: curl -fsSL https://github.com/$GITHUB_REPOSITORY/releases/latest/download/bootstrap.sh | bash" \
steps[1].run|  SHA256SUMS "${files[@]}"
EOF
}

# O que está fora dos jobs, inteiro: gatilho só por tag, sem env nem defaults.
expected_top() {
  cat << 'EOF'
name=release
on.push.tags[0]=v*
permissions.contents=read
concurrency.group=release
concurrency.queue=max
concurrency.cancel-in-progress=false
EOF
}

# As linhas de <texto> que começam com <prefixo>, sem ele.
under() { # <texto> <prefixo>
  local line
  while IFS= read -r line; do
    [[ "$line" != "$2"* ]] || printf '%s\n' "${line#"$2"}"
  done <<< "$1"
}

# Diz o primeiro defeito da forma do workflow e devolve 1.
check_workflow() { # <arquivo>
  local flat line top="" jobs="" text id
  flat="$(flatten "$1" 2>&1)" || { echo "forma não lida: $flat"; return 1; }
  while IFS= read -r line; do
    if [[ "$line" != jobs.* ]]; then
      top+="$line"$'\n'
      continue
    fi
    id="${line#jobs.}" id="${id%%[.=|]*}"
    [[ " $jobs" == *" $id "* ]] || jobs+="$id "
    [[ "$line" =~ ^jobs\.[a-z0-9-]+\.(steps\[[0-9]+\]\.)?(if|continue-on-error|shell|defaults|strategy)[.=] ]] &&
      { echo "chave proibida: $line"; return 1; }
    [[ "$line" =~ \.run[=|] && "$line" == *"\${{"* ]] && { echo "expressão no run: $line"; return 1; }
  done <<< "$flat"
  [[ "${top%$'\n'}" == "$(expected_top)" ]] || { echo "fora dos jobs: $top"; return 1; }
  [[ "$jobs" == "build publicar release-prova release-prova-arm64 " ]] || { echo "jobs: $jobs"; return 1; }
  [[ "$(under "$flat" jobs.publicar.)" == "$(expected_publicar)" ]] || { echo "o job publicar mudou"; return 1; }
  check_readers "$flat"
}

# Os jobs sem escrita: dependências, gate antes do build e a mesma prova nas
# duas arquiteturas.
check_readers() { # <texto do flatten>
  local id text gate make
  for id in build release-prova release-prova-arm64; do
    text="$(under "$1" "jobs.$id.permissions")"
    [[ "$text" == ".contents=read" ]] || { echo "permissões do $id: $text"; return 1; }
    [[ "$(under "$1" "jobs.$id.")" != *"github.token"* ]] || { echo "token no $id"; return 1; }
  done
  [[ -z "$(under "$1" jobs.build.needs)" ]] || { echo "needs do build"; return 1; }
  gate="$(step_of "$1" 'bash scripts/gate.sh --ci')"
  make="$(step_of "$1" "bash scripts/release-build.sh \"\$TAG\" \"\$RUNNER_TEMP/release\"")"
  [[ -n "$gate" && -n "$make" && "$gate" -lt "$make" ]] || { echo "gate ($gate) antes do build ($make)"; return 1; }
  text="$(under "$1" jobs.release-prova.)"
  [[ "$text" == *$'\nneeds=publicar\nruns-on=ubuntu-26.04\n'* && "$text" == *"
container=ubuntu:26.04@sha256:"*"
steps[2].env.TAG=\${{ github.ref_name }}
steps[2].run=bash scripts/release-prova.sh \"https://github.com/\$GITHUB_REPOSITORY/releases/download\" \"\$TAG\"" ]] ||
    { echo "release-prova: $text"; return 1; }
  text="${text/name=release-prova/name=release-prova-arm64}"
  text="${text/runs-on=ubuntu-26.04/runs-on=ubuntu-26.04-arm}"
  [[ "$(under "$1" jobs.release-prova-arm64.)" == "$text" ]] || { echo "release-prova-arm64 difere"; return 1; }
}

# O índice do passo do build com exatamente este run.
step_of() { # <texto do flatten> <run>
  local line
  while IFS= read -r line; do
    [[ "$line" != "steps["*"].run=$2" ]] || { line="${line#steps[}"; printf '%s' "${line%%]*}"; }
  done <<< "$(under "$1" jobs.build.)"
}

case_forma() {
  OUT="$(check_workflow "$RELEASE")"
}

# Cada mutação do release.yml é acusada, pelo motivo certo.
refuses() { # <motivo> <programa sed>
  cp -- "$RELEASE" "$WORK/mutado.yml"
  edit "$WORK/mutado.yml" "$2"
  OUT="$(check_workflow "$WORK/mutado.yml")" && { echo "  passou: $2"; return 1; }
  [[ "$OUT" == *"$1"* ]] || { echo "  outro motivo: $2"; return 1; }
}

case_mutacoes() {
  refuses "expressão no run" "s/release-build.sh \"\\\$TAG\"/release-build.sh \"\\\${{ env.TAG }}\"/" &&
    refuses "publicar mudou" 's/^          sha256sum --check.*/&\n          sh release\/fetch.sh/' &&
    refuses "publicar mudou" 's/^      - name: criar a release/      - run: sh release\/fetch.sh\n&/' &&
    refuses "gate ()" '/run: bash scripts\/gate.sh --ci/d' &&
    refuses "gate ()" 's/gate.sh --ci/gate.sh --ci || true/' &&
    refuses "chave proibida" 's/^    needs: publicar/&\n    if: always()/' &&
    refuses "chave proibida" 's/^      - run: bash scripts\/gate.sh --ci/&\n        continue-on-error: true/' &&
    refuses "fora dos jobs" 's/^    tags:/    branches:\n      - main\n&/' &&
    refuses "fora dos jobs" 's/^  push:/  workflow_dispatch:\n&/' &&
    refuses "publicar mudou" 's/^    needs: build/    timeout-minutes: 9/;s/^    timeout-minutes: 10//' &&
    refuses "release-prova:" '/^    needs: publicar/d' &&
    refuses "permissões do build" 's/^      contents: read/      contents: write/' &&
    refuses "permissões do build" 's/^    outputs:/      actions: write\n&/' &&
    refuses "jobs:" 's/^  publicar:/  outro:\n    runs-on: ubuntu-26.04\n&/' &&
    refuses "arm64 difere" 's/ubuntu-26.04-arm/ubuntu-26.04/'
}

# O gate depois do build, no mesmo job.
case_gate_depois() {
  sed -E '/run: bash scripts\/gate.sh --ci/d; s/^      - name: guardar o commit.*/      - run: bash scripts\/gate.sh --ci\n&/' \
    "$RELEASE" > "$WORK/mutado.yml"
  OUT="$(check_workflow "$WORK/mutado.yml")" && return 1
  [[ "$OUT" == "gate (4) antes do build (3)" ]]
}

# As formas de YAML que esconderiam uma chave do leitor.
case_yaml_recusado() {
  local program
  for program in 's/^    needs: publicar/&\n    "if": always()/' 's/^    needs: publicar/&\n    <<: *x/' \
    's/^    needs: publicar/&\n    ? if/' 's/^    needs: publicar/&\n    !!str if: x/' 's/^  push:/  push: {branches: [main]}/' \
    's/^    needs: publicar/&\n      mais/' 's/^    needs: publicar/&\n    needs: build/' 's/^    needs: publicar/    needs:\tpublicar/' \
    's/^    needs: publicar/    needs: \&x publicar/' 's/run: \|/run: >/'; do
    refuses "forma não lida" "$program" || return 1
  done
}

# Toda action está por SHA completo e já é usada, igual, em outro workflow.
case_actions() {
  local line known count=0
  known="$(cat "$WORKFLOWS/ci.yml" "$WORKFLOWS/e2e.yml" "$WORKFLOWS/governance.yml")"
  while IFS= read -r line; do
    [[ "$line" =~ uses:\ (.*@[0-9a-f]{40}\ \#\ v[0-9.]+)$ && "$known" == *"uses: ${BASH_REMATCH[1]}"* ]] || return 1
    count=$((count + 1))
  done < <(grep 'uses:' "$RELEASE")
  [[ "$count" -ge 5 ]]
}

# Artefato em $W/release e gh falso, que anota cada chamada, um argumento por
# linha, e responde às releases com o jq de verdade sobre $W/releases.json.
new_artifact() { # [tag publicada...]
  local name
  W="$(mktemp -d "$WORK/pub.XXXXXX")" || exit 2
  mkdir "$W/release" "$W/bin"
  for name in devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh install-wsl.ps1; do
    echo "$name" > "$W/release/$name"
  done
  sums devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh install-wsl.ps1
  jq -n '[$ARGS.positional[] | {tag_name: ., draft: false, prerelease: false}]' --args "$@" > "$W/releases.json"
  cat > "$W/bin/gh" << 'EOF'
#!/bin/sh
printf '%s\n' "$@" >> "$FAKE_LOG"
case "$*" in
  # Como a API: commits/tags/ não acha a tag anotada, e commits/refs/tags/ devolve o commit.
  "api repos/dono/repo/commits/tags/"*)
    echo "gh: No commit found for SHA: tags/$TAG (HTTP 422)" >&2
    exit 1
    ;;
  "api repos/dono/repo/commits/refs/tags/$TAG --jq .sha") echo "$FAKE_COMMIT" ;;
  "api --paginate repos/dono/repo/releases?per_page=100 --jq "*)
    jq -r "$5" "$FAKE_RELEASES"
    exit "$FAKE_LIST"
    ;;
  "release create "*) exit "$FAKE_CREATE" ;;
  *) exit 98 ;;
esac
EOF
  chmod 755 "$W/bin/gh"
  : > "$W/log"
}

sums() { # <nome...>
  (cd -- "$W/release" && sha256sum -- "$@" > SHA256SUMS)
}

# Roda o passo como o runner: bash -e num arquivo, na pasta do job.
publish() { # [VAR=valor...]
  flatten "$RELEASE" | block_of 'jobs.publicar.steps[1].run' > "$W/passo.sh"
  [[ -s "$W/passo.sh" ]] || return 1
  capture env -C "$W" "PATH=$W/bin:$PATH" "FAKE_LOG=$W/log" "FAKE_COMMIT=$COMMIT" FAKE_CREATE=0 FAKE_LIST=0 \
    "FAKE_RELEASES=$W/releases.json" GITHUB_REPOSITORY=dono/repo "TAG=$TAG" "COMMIT=$COMMIT" "$@" bash -e "$W/passo.sh"
  LOG="$(< "$W/log")"
}

case_publica() {
  new_artifact
  publish
  [[ "$STATUS" -eq 0 && "$LOG" == *$'\nrelease\ncreate\n'"$TAG"$'\n--repo\ndono/repo\n--verify-tag\n'* &&
    "$LOG" == *$'\nSHA256SUMS\ndevstack-linux-amd64\ndevstack-linux-arm64\nbootstrap.sh\nfetch.sh\ninstall-wsl.ps1' ]] || return 1
  new_artifact
  rm -- "$W/release/install-wsl.ps1"
  sums devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh
  publish
  [[ "$STATUS" -eq 0 && "$LOG" == *$'\nfetch.sh' ]]
}

# <tag nova>|<latest esperado>|<tags publicadas>
case_latest() {
  local row tag want list
  local -a tags=()
  for row in "v0.1.0|true|" "v0.2.1|true|v0.2.0 v0.1.9" "v0.1.9|false|v0.2.0 v0.1.8" "v0.10.0|true|v0.9.0" \
    "v0.9.1|false|v0.9.0 v0.10.0" "v1.0.0|true|v0.99.99" "v0.0.2|false|v0.0.10 v0.0.1"; do
    IFS='|' read -r tag want list <<< "$row"
    read -r -a tags <<< "$list"
    new_artifact "${tags[@]}"
    publish "TAG=$tag"
    [[ "$STATUS" -eq 0 && "$LOG" == *$'\n'"--latest=$want"$'\n'* ]] || { echo "  $row"; return 1; }
  done
}

# Rascunho e pré-release maiores não contam, nem com tag de outra forma.
case_latest_rascunho() {
  new_artifact
  printf '%s' '[{"tag_name":"v9.0.0","draft":true,"prerelease":false},{"tag_name":"v8.0.0-rc1","draft":false,"prerelease":true},
    {"tag_name":"v1.2.2","draft":false,"prerelease":false}]' > "$W/releases.json"
  publish
  [[ "$STATUS" -eq 0 && "$LOG" == *$'\n--latest=true\n'* ]]
}

# Lista que falha (mesmo com parte da resposta) ou com tag que não se compara.
case_lista_ilegivel() {
  new_artifact v1.0.0
  publish FAKE_LIST=1
  [[ "$STATUS" -ne 0 && "$LOG" != *create* ]] || return 1
  new_artifact v1.0.0 antiga
  publish
  [[ "$STATUS" -eq 1 && "$LOG" != *create* && "$ERR" == *antiga* ]]
}

# Nada disso chega ao "gh release".
case_nao_publica() {
  local bad
  for bad in TAG=v1 TAG=v01.2.3 'TAG=v1.2.3;x' TAG= COMMIT= "FAKE_COMMIT=${COMMIT/0/1}"; do
    new_artifact
    publish "$bad"
    [[ "$STATUS" -ne 0 && "$LOG" != *create* ]] || { echo "  $bad"; return 1; }
  done
  new_artifact
  echo adulterado >> "$W/release/devstack-linux-arm64"
  publish
  [[ "$STATUS" -ne 0 && "$LOG" != *create* ]]
}

# SHA256SUMS com nome a menos, a mais ou repetido, todos com o hash certo.
case_sums_incompleto() {
  local names
  local -a list=()
  for names in "devstack-linux-amd64 bootstrap.sh fetch.sh install-wsl.ps1" \
    "devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh" \
    "devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh install-wsl.ps1 extra" \
    "devstack-linux-amd64 devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh install-wsl.ps1"; do
    read -r -a list <<< "$names"
    new_artifact
    echo extra > "$W/release/extra"
    sums "${list[@]}"
    publish
    [[ "$STATUS" -eq 1 && "$LOG" != *create* && "$ERR" == *"não cita exatamente"* ]] || { echo "  $names"; return 1; }
  done
}

# Release que já existe: na lista, nem tenta; só no gh (sai 1), falha sem repetir.
case_ja_existe() {
  new_artifact "$TAG"
  publish
  [[ "$STATUS" -eq 1 && "$LOG" != *create* ]] || return 1
  new_artifact
  publish FAKE_CREATE=1
  [[ "$STATUS" -eq 1 && "$LOG" != *--clobber* && "$(grep -c '^create$' "$W/log")" -eq 1 ]]
}

case_forma; report "forma do release.yml" $?
case_mutacoes; report "mutações do release.yml são acusadas" $?
case_gate_depois; report "gate depois do build é acusado" $?
case_yaml_recusado; report "YAML fora da forma simples é recusado" $?
case_actions; report "actions por SHA, as mesmas dos outros workflows" $?
case_publica; report "publica os seis arquivos, ou cinco, com --verify-tag" $?
case_latest; report "--latest só para a maior versão" $?
case_latest_rascunho; report "rascunho e pré-release não contam para a latest" $?
case_lista_ilegivel; report "lista de releases ilegível: não publica" $?
case_nao_publica; report "tag ruim, tag movida ou artefato adulterado: não publica" $?
case_sums_incompleto; report "SHA256SUMS que não cita os arquivos um a um: não publica" $?
case_ja_existe; report "release que já existe: falha" $?
finish
