#!/usr/bin/env bash
# Testes do .github/workflows/release.yml (ADR 0030, item 1): as permissões e as
# actions de cada job, lidas como texto, e o passo que cria a release, tirado do
# arquivo e rodado com um gh falso. Nada fala com o GitHub.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/release-build_testlib.sh"

WORKFLOWS="$ROOT/.github/workflows"
TAG=v1.2.3
COMMIT=0123456789abcdef0123456789abcdef01234567

# As linhas do job <id>, sem comentário.
job() { # <id>
  awk -v id="$1" '
    /^ *#/ { next }
    /^[^ ]/ { inside = 0 }
    /^  [^ ]/ { inside = ($0 == "  " id ":") }
    inside { print }' "$WORKFLOWS/release.yml"
}

# O corpo do único "run: |" do job <id>, sem o recuo.
script_of() { # <id>
  job "$1" | awk '
    /^        run: \|$/ { inside = 1; count++; next }
    inside && !/^          / { inside = 0 }
    inside { print substr($0, 11) }
    END { if (count != 1) exit 1 }'
}

# Só o publicar escreve, e ele não faz checkout nem chama código do repositório.
case_permissoes() {
  local id text all
  all="$(job build; job publicar; job release-prova)"
  [[ "$(grep -c '^      contents: write$' <<< "$all")" -eq 1 && "$(grep -c ': write' "$WORKFLOWS/release.yml")" -le 2 ]] || return 1
  for id in build release-prova; do
    text="$(job "$id")"
    [[ "$text" == *$'\n    permissions:\n      contents: read\n'* && "$text" != *GH_TOKEN* ]] || return 1
  done
  text="$(job publicar)"
  [[ "$text" == *$'\n    permissions:\n      contents: write\n    steps:'* && "$text" != *actions/checkout* &&
    "$text" != *scripts/* && "$text" != *"bash "* ]]
}

# Toda action está por SHA completo e já é usada, igual, em outro workflow.
case_actions() {
  local line known count=0
  known="$(cat "$WORKFLOWS/ci.yml" "$WORKFLOWS/e2e.yml" "$WORKFLOWS/governance.yml")"
  while IFS= read -r line; do
    [[ "$line" =~ uses:\ (.*@[0-9a-f]{40}\ \#\ v[0-9.]+)$ && "$known" == *"uses: ${BASH_REMATCH[1]}"* ]] || return 1
    count=$((count + 1))
  done < <(grep 'uses:' "$WORKFLOWS/release.yml")
  [[ "$count" -ge 4 ]]
}

# O nome da tag, que quem empurra escolhe, nunca é colado num run:.
case_tag_por_env() {
  local line count=0
  while IFS= read -r line; do
    [[ "$line" == "          TAG: \${{ github.ref_name }}" ]] || return 1
    count=$((count + 1))
  done < <(grep -E 'github\.(ref|ref_name|event|head_ref)\b' "$WORKFLOWS/release.yml")
  [[ "$count" -eq 3 && "$(script_of publicar)" != *"\${{"* ]]
}

# Artefato em $W/release e gh falso, que anota cada chamada, um argumento por
# linha. FAKE_COMMIT é o commit da tag no GitHub; FAKE_CREATE, o código do create.
new_artifact() {
  local name
  W="$(mktemp -d "$WORK/pub.XXXXXX")" || exit 2
  mkdir "$W/release" "$W/bin"
  for name in devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh install-wsl.ps1; do
    echo "$name" > "$W/release/$name"
  done
  (cd -- "$W/release" && sha256sum -- * > SHA256SUMS)
  cat > "$W/bin/gh" << 'EOF'
#!/bin/sh
printf '%s\n' "$@" >> "$FAKE_LOG"
case "$1" in
  api) echo "$FAKE_COMMIT" ;;
  release) exit "$FAKE_CREATE" ;;
esac
EOF
  chmod 755 "$W/bin/gh"
  : > "$W/log"
}

# Roda o passo como o runner: bash -e num arquivo, na pasta do job.
publish() { # [VAR=valor...]
  script_of publicar > "$W/passo.sh" || return 1
  capture env -C "$W" "PATH=$W/bin:$PATH" "FAKE_LOG=$W/log" "FAKE_COMMIT=$COMMIT" FAKE_CREATE=0 \
    GITHUB_REPOSITORY=dono/repo "TAG=$TAG" "COMMIT=$COMMIT" "$@" bash -e "$W/passo.sh"
  LOG="$(< "$W/log")"
}

case_publica() {
  new_artifact
  publish
  [[ "$STATUS" -eq 0 && "$LOG" == *$'\nrelease\ncreate\n'"$TAG"$'\n--repo\ndono/repo\n--verify-tag\n'* &&
    "$LOG" == *$'\ndevstack-linux-amd64\ndevstack-linux-arm64\nSHA256SUMS\nbootstrap.sh\nfetch.sh\ninstall-wsl.ps1' ]]
}

# Nada disso chega ao "gh release".
case_nao_publica() {
  local bad
  for bad in TAG=v1 'TAG=v1.2.3;x' TAG= COMMIT= "FAKE_COMMIT=${COMMIT/0/1}"; do
    new_artifact
    publish "$bad"
    [[ "$STATUS" -ne 0 && "$LOG" != *release* ]] || { echo "  $bad"; return 1; }
  done
  new_artifact
  echo adulterado >> "$W/release/devstack-linux-arm64"
  publish
  [[ "$STATUS" -ne 0 && "$LOG" != *release* ]]
}

# Release que já existe (o gh sai 1): o passo falha, sem nova chamada.
case_ja_existe() {
  new_artifact
  publish FAKE_CREATE=1
  [[ "$STATUS" -eq 1 && "$LOG" != *--clobber* && "$(grep -c '^release$' "$W/log")" -eq 1 ]]
}

case_permissoes; report "só o publicar escreve, sem código do repositório" $?
case_actions; report "actions por SHA, as mesmas dos outros workflows" $?
case_tag_por_env; report "nome da tag só por env:" $?
case_publica; report "publica os seis arquivos com --verify-tag" $?
case_nao_publica; report "tag ruim, tag movida ou artefato adulterado: não publica" $?
case_ja_existe; report "release que já existe: falha" $?
finish
