#!/usr/bin/env bash
# R3 do check-governance.sh: desligar controle só com ADR novo no mesmo PR.
# Biblioteca carregada pelo check-governance.sh (código da main); só define
# funções e usa o estado dele (REPO, BASE, HEAD, RAW_*, TMP_DIR, GOV_DIR).
#
# Detecção do R3, pelo diff, sem interpretar YAML de verdade:
#   - job some: chave do primeiro nível sob "jobs:" de um workflow do base que
#     falta no mesmo arquivo do merge (arquivo apagado ou renomeado conta);
#   - linha nova ou alterada com "if:" em qualquer workflow (job ou passo), e
#     linha nova "continue-on-error: true" (também com aspas ou ${{ }}), em
#     bloco ou em fluxo ("- {run: x, if: false}");
#   - arquivo apagado em scripts/hooks/, ou hook que perde o bit de execução;
#   - linha de comando (não vazia, não comentário) que sai do scripts/gate.sh
#     e não volta idêntica no mesmo diff (editar uma linha conta como remover);
#   - .golangci.* apagado; linha nova sob uma chave exclusions, exclude*,
#     disable* ou skip* do .golangci.yml/.yaml;
#   - linha nova da tabela governance/disabling-lines.tsv, em qualquer pasta:
#     em .go, //nolint, cabeçalho de código gerado, //go:build ignore,
#     .Skip/.SkipNow/.Skipf sem "#<n>" ou URL de issue na linha, #nosec e
#     //lint:ignore; diretiva shellcheck com disable= (linha só de
#     comentário) em shell, reconhecido como o gate reconhece (file_kind);
#     "disable=" no .shellcheckrc.
# Não pega: continuação de um "if: >-" de várias linhas, .SkipNow passado
# como valor (f := t.SkipNow; f()), passo apagado de dentro de um job, "on:"
# ou paths-ignore que impedem o workflow de rodar, "exit 0" novo no gate.sh,
# mudança nos scripts que o gate.sh chama, limites afrouxados no .golangci,
# config de lint em outro formato (.toml/.json), build tag que nunca é
# ligada além de "ignore", .go em testdata/ que nenhum pacote importa (o go
# build e o lint não olham essa pasta; importado, o passo "pacotes
# permitidos" o acusa, ADR 0002), job criado por matrix ou workflow reutilizável com nome
# calculado (R4).

job_ids() {
  blob_of "$1" "$2" | awk -v q="'" -f "$GOV_DIR/job-ids.awk"
}

is_workflow() {
  [[ "$1" =~ ^\.github/workflows/[^/]+\.ya?ml$ ]]
}

workflows_at() {
  git_ro ls-tree -z --name-only "$1" -- .github/workflows/ | tr '\0' '\n'
}

rule_workflows() {
  local files f id base_ids head_ids
  local -A seen=()
  files="$(workflows_at "$BASE")"
  while IFS= read -r f; do
    is_workflow "$f" || continue
    base_ids="$(job_ids "$BASE" "$f")"
    head_ids="$(job_ids "$MERGED" "$f")"
    seen=()
    while IFS= read -r id; do
      [ -z "$id" ] || seen["$id"]=1
    done <<< "$head_ids"
    while IFS= read -r id; do
      if [ -n "$id" ] && [ -z "${seen[$id]:-}" ]; then
        refuse controle-desligado "o job '$(show "$id")' some de $(show "$f")"
      fi
    done <<< "$base_ids"
  done <<< "$files"
}

# Tipo de arquivo da tabela governance/disabling-lines.tsv.
# Shell como o gate classifica: extensão .sh/.bash/.ksh (sem caixa),
# scripts/hooks/ ou primeira linha (até 64 bytes) com shebang de sh, bash,
# dash ou ksh, direto ou por env [-S], lida da árvore do merge. Link não conta.
# testdata/ só tira o .go (o go build e o lint não olham a pasta); o shell e
# o .shellcheckrc de lá contam como em qualquer pasta.
SHELL_SHEBANG_RE='^#![[:space:]]*(/usr(/local)?)?/bin/(env[[:space:]]+(-S[[:space:]]+)?)?(sh|bash|dash|ksh)([[:space:]]|$)'

file_kind() { # <caminho> <modo novo>
  local first=""
  if is_workflow "$1"; then
    printf workflow
    return 0
  fi
  case "$1" in
    *.go) [[ "/$1" == */testdata/* ]] || printf go; return 0 ;;
    .shellcheckrc | */.shellcheckrc) printf shellcheckrc; return 0 ;;
  esac
  case "${1,,}" in
    *.sh | *.bash | *.ksh | scripts/hooks/*) printf shell; return 0 ;;
  esac
  [ "$2" = 100644 ] || [ "$2" = 100755 ] || return 0
  blob_of "$MERGED" "$1" > "$TMP_DIR/kind"
  IFS= read -r first < "$TMP_DIR/kind" || :
  [[ "${first:0:64}" =~ $SHELL_SHEBANG_RE ]] && printf shell
  return 0
}

# Linhas novas que casam a regex e não casam a "a menos que" (se houver).
matching_lines() { # <linhas> <regex> [<a menos que>]
  if [ -z "${3:-}" ]; then
    printf '%s\n' "$1" | grep -a -E -i -e "$2"
  else
    printf '%s\n' "$1" | grep -a -E -i -e "$2" | grep -a -E -i -v -e "$3"
  fi
}

# Linha nova que desliga controle, pela tabela governance/disabling-lines.tsv.
check_added_patterns() { # <caminho> <modo novo>
  local p="$1" kind lines k re what unless
  kind="$(file_kind "$p" "$2")"
  [ -n "$kind" ] || return 0
  lines="$(patch_of "$p" | awk -v want=+ -f "$GOV_DIR/patch-lines.awk")"
  while IFS=$'\t' read -r k re what unless; do
    [ "$k" = "$kind" ] || continue
    if matching_lines "$lines" "$re" "$unless" > /dev/null; then
      refuse controle-desligado "$(show "$p") $what"
    fi
  done < "$GOV_DIR/disabling-lines.tsv"
}

check_gate_steps() {
  local gone
  gone="$(awk -f "$GOV_DIR/gate-steps.awk" "$TMP_DIR/gate.add" "$TMP_DIR/gate.del")"
  if [ -n "$gone" ]; then
    refuse controle-desligado "scripts/gate.sh perde o passo '$(show "$gone")'"
  fi
}

check_golangci() {
  local p="$1" n
  blob_of "$MERGED" "$p" > "$TMP_DIR/golangci"
  patch_of "$p" > "$TMP_DIR/golangci.patch"
  n="$(awk -f "$GOV_DIR/golangci-exclusions.awk" "$TMP_DIR/golangci" "$TMP_DIR/golangci.patch")"
  if [ -n "$n" ]; then
    refuse controle-desligado "exclusão de lint nova em $(show "$p") (linha $n)"
  fi
}

# R3: desligar controle só com ADR novo no mesmo PR.
rule_controls() {
  local i p s
  adr_added && return 0
  rule_workflows
  for i in "${!RAW_PATH[@]}"; do
    p="${RAW_PATH[i]}" s="${RAW_STATUS[i]}"
    if [[ "$p" == scripts/hooks/* ]]; then
      if [ "$s" = D ]; then
        refuse controle-desligado "o hook $(show "$p") foi apagado"
      elif [ "${RAW_OLDMODE[i]}" = 100755 ] && [ "${RAW_NEWMODE[i]}" != 100755 ]; then
        refuse controle-desligado "o hook $(show "$p") perde o bit de execução"
      fi
    fi
    if [[ "$p" =~ $GOV_GOLANGCI_RE ]] && [ "$s" = D ]; then
      refuse controle-desligado "a config de lint $(show "$p") foi apagada"
    fi
    if [ "$p" = scripts/gate.sh ]; then
      patch_of "$p" | awk -v want=+ -f "$GOV_DIR/patch-lines.awk" > "$TMP_DIR/gate.add"
      patch_of "$p" | awk -v want=- -f "$GOV_DIR/patch-lines.awk" > "$TMP_DIR/gate.del"
      check_gate_steps
    fi
    if [[ "$p" =~ ^\.golangci\.ya?ml$ ]] && [ "$s" != D ]; then
      check_golangci "$p"
    fi
    [ "$s" = D ] || check_added_patterns "$p" "${RAW_NEWMODE[i]}"
  done
}
