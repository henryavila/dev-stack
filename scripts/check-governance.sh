#!/usr/bin/env bash
# Verificador de governança (M0-D03). Roda pelo pull_request_target com o
# código da main e decide se um PR pode entrar. Lê só o git do PR e o JSON do
# evento; nunca executa nada do conteúdo do PR.
#
# Uso: check-governance.sh --repo <dir> --base <sha> --head <sha> [--event <json>]
# Saída: 0 aceito; 1 recusado (cada motivo numa linha "motivo: detalhe" no
# stdout); 2 incompleto (uso, ambiente, entrada ausente ou falha inesperada:
# nada foi verificado). Avisos e o resumo vão para o stderr.
#
# O diff avaliado é o da base até o que entra na main: a árvore de
# "git merge-tree --write-tree base head", sem detecção de renomeação. Com
# mais de uma merge-base ou com conflito, o PR é recusado (rebase sobre a
# base) e as regras R2 a R5 não rodam.
#
# Regras (escopo v2: "Governança protegida (AP-9)", "Governo do escopo",
# decisões 25 e 26):
#   R1 fork: head.repo diferente de base.repo no evento. Sem --event, não roda.
#   R2 caminho de governança (GOV_PATHS, GOV_NAMES) no diff: o commit head
#      tem de ter assinatura SSH (PGP e X.509 não valem) e passar no git
#      verify-commit contra o .github/allowed_signers lido do commit base.
#   R3 desligar controle sem ADR novo no mesmo PR (com ADR, segue para o R2).
#   R4 job homônimo de um check dos verificadores fora do governance.yml.
#   R5 estrutura nova (domain, raiz de host/provider, go.mod ou go.work em
#      qualquer pasta, pacote de topo, .go novo fora de internal/ e cmd/ ou em
#      pasta _x/.x) sem ADR novo e sem mudança em .claude/rules/*.md.
#
# Detecção do R3, pelo diff, sem interpretar YAML de verdade:
#   - job some: chave do primeiro nível sob "jobs:" de um workflow do base que
#     falta no mesmo arquivo do merge (arquivo apagado ou renomeado conta);
#   - linha nova ou alterada com "if:" em qualquer workflow (job ou passo), e
#     linha nova "continue-on-error: true" (também com aspas ou ${{ }});
#   - arquivo apagado em scripts/hooks/, ou hook que perde o bit de execução;
#   - linha de comando (não vazia, não comentário) que sai do scripts/gate.sh
#     e não volta idêntica no mesmo diff (editar uma linha conta como remover);
#   - .golangci.* apagado; linha nova sob uma chave exclusions, exclude*,
#     disable* ou skip* do .golangci.yml/.yaml;
#   - linha nova da tabela governance/disabling-lines.tsv, em qualquer pasta:
#     em .go, //nolint, cabeçalho de código gerado, //go:build ignore,
#     .Skip/.SkipNow/.Skipf sem "#<n>" ou URL de issue na linha, #nosec e
#     //lint:ignore; diretiva shellcheck com disable= em .sh/.bash (linha só
#     de comentário); "disable=" no .shellcheckrc.
# Não pega: continuação de um "if: >-" de várias linhas, passo apagado de
# dentro de um job, "on:" ou paths-ignore que impedem o workflow de rodar,
# "exit 0" novo no gate.sh, mudança nos scripts que o gate.sh chama, limites
# afrouxados no .golangci, config de lint em outro formato (.toml/.json),
# build tag que nunca é ligada além de "ignore", .go em testdata/ (o go
# build e o lint não olham essa pasta), job criado por matrix ou workflow
# reutilizável com nome calculado (R4).
#
# Segurança: todo git passa por git_ro, com hooks e fsmonitor desligados,
# programa ssh fixo, gpg e x509 em false, e atributos lidos da árvore vazia
# (o .gitattributes do PR não vale); diff sempre como texto, sem driver
# externo e sem textconv, e leitura de blob por cat-file (sem filtros).
set -euo pipefail
set -E
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_EXTERNAL_DIFF GIT_PAGER
export LC_ALL=C.UTF-8

# Caminhos de governança (escopo v2, "Governança protegida (AP-9)"). Prefixo
# terminado em / vale para a pasta; o resto é caminho exato. .golangci.* vale
# para qualquer formato da config de lint. GOV_NAMES vale em qualquer pasta:
# instruções de agente e configs que mudam o que as ferramentas veem.
GOV_PATHS=(.github/ scripts/ .golangci.yml .claude/ .mcp.json docs/adr/ docs/consumers.md)
GOV_NAMES=(CLAUDE.md AGENTS.md CLAUDE.local.md .shellcheckrc .gitattributes)
GOV_GOLANGCI_RE='^\.golangci\.[^/]+$'
VERIFIER_WORKFLOW=.github/workflows/governance.yml
VERIFIER_CHECKS=(governance-verifier terms-verifier)
ADR_RE='^docs/adr/[0-9]{4}-[^/]+\.md$'
RULE_RE='^\.claude/rules/[^/]+\.md$'
# O R3, os programas awk e a tabela do R3 ficam ao lado, no código da main.
GOV_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/governance"
# shellcheck source-path=SCRIPTDIR source=governance/controls.sh
source "$GOV_DIR/controls.sh"

REPO="" BASE="" HEAD="" EVENT="" TMP_DIR="" EMPTY_TREE=""
# Árvore do merge de HEAD em BASE: o que de fato entra na main.
MERGED=""
REASONS=()
RAW_STATUS=() RAW_PATH=() RAW_OLDMODE=() RAW_NEWMODE=()

# Os traps ficam em linha: o shellcheck não vê função chamada só por trap.
trap '[ -z "$TMP_DIR" ] || rm -rf "$TMP_DIR"' EXIT
# Qualquer falha que não seja um motivo de recusa termina em 2.
trap 's=$?; trap - ERR
printf "erro: falha inesperada (código %d); nada foi verificado\n" "$s" >&2 || :
exit 2' ERR

incomplete() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  exit 2
}

usage_error() {
  printf 'uso: check-governance.sh --repo <dir> --base <sha> --head <sha> [--event <event.json>]\n' >&2
  incomplete "$1"
}

refuse() {
  REASONS+=("$1: $2")
}

# Caracteres de controle de um caminho aparecem como ?.
show() {
  printf '%s' "${1//[[:cntrl:]]/?}"
}

# Todo git do PR passa por aqui: nada configurado pelo repositório roda, e os
# atributos (.gitattributes do PR, core.attributesFile) não valem: a fonte
# deles é a árvore vazia.
git_ro() {
  git -C "$REPO" --no-pager ${EMPTY_TREE:+"--attr-source=$EMPTY_TREE"} \
    -c core.attributesFile=/dev/null -c core.hooksPath=/dev/null \
    -c core.fsmonitor=false -c core.pager=cat -c gpg.ssh.program=ssh-keygen \
    -c gpg.program=false -c gpg.openpgp.program=false -c gpg.x509.program=false "$@"
}

# Diff com patch de um arquivo, sempre como texto, sem driver externo e sem
# textconv.
patch_of() {
  git_ro diff --text --no-ext-diff --no-textconv --no-renames --no-color -U0 \
    "$BASE" "$MERGED" -- ":(literal)$1"
}

# Conteúdo de um caminho num commit, sem filtros; vazio se não existe.
blob_of() {
  if git_ro cat-file -e "$1:$2" 2>/dev/null; then
    git_ro cat-file blob "$1:$2"
  fi
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --repo | --base | --head | --event)
        [ $# -ge 2 ] || usage_error "falta o valor de $1"
        case "$1" in
          --repo) REPO="$2" ;;
          --base) BASE="$2" ;;
          --head) HEAD="$2" ;;
          --event) EVENT="$2" ;;
        esac
        shift 2
        ;;
      *) usage_error "argumento desconhecido: $(show "$1")" ;;
    esac
  done
  [ -n "$REPO" ] || usage_error "falta --repo"
  [ -n "$BASE" ] || usage_error "falta --base"
  [ -n "$HEAD" ] || usage_error "falta --head"
}

# $1 é o nome da variável que tem o SHA e recebe o SHA completo.
resolve_commit() {
  local sha="${!1}" full status=0
  [[ "$sha" =~ ^[0-9a-fA-F]{7,64}$ ]] || incomplete "--${1,,} não é um SHA: $(show "$sha")"
  full="$(git_ro rev-parse --verify --quiet --end-of-options "$sha^{commit}")" || status=$?
  [ "$status" -eq 0 ] || incomplete "--${1,,} $sha não existe no repositório"
  printf -v "$1" '%s' "$full"
}

setup() {
  command -v git > /dev/null 2>&1 || incomplete "git ausente"
  [ -d "$REPO" ] || incomplete "--repo não é uma pasta: $(show "$REPO")"
  git_ro rev-parse --git-dir > /dev/null 2>&1 || incomplete "--repo não é um repositório git"
  EMPTY_TREE="$(git_ro hash-object -t tree /dev/null)" ||
    incomplete "não foi possível calcular a árvore vazia"
  resolve_commit BASE
  resolve_commit HEAD
  umask 077
  TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/check-governance.XXXXXX")" ||
    incomplete "mktemp falhou"
}

# O que entra na main é o merge de HEAD em BASE (escopo: merge commit). Com
# mais de uma merge-base o resultado depende da estratégia, e com conflito
# não há resultado: os dois casos são recusados e nada mais é avaliado.
merge_target() {
  local bases status=0 out
  bases="$(git_ro merge-base --all "$BASE" "$HEAD")" || status=$?
  [ "$status" -le 1 ] || incomplete "git merge-base falhou (código $status)"
  [ -n "$bases" ] || incomplete "base e head não têm ancestral comum"
  if [ "$(printf '%s\n' "$bases" | wc -l)" -gt 1 ]; then
    refuse merge-base-multipla "histórico com mais de uma merge-base; rebase sobre a base"
    return 1
  fi
  status=0
  out="$(git_ro -c merge.renames=true -c merge.directoryRenames=conflict \
    merge-tree --write-tree --no-messages "$BASE" "$HEAD")" || status=$?
  case "$status" in
    0) MERGED="${out%%$'\n'*}" ;;
    1) refuse conflito "conflito com a base; atualize o PR sobre a base"; return 1 ;;
    *) incomplete "git merge-tree falhou (código $status)" ;;
  esac
}

# Lista do diff entre a base e o que entra (modos, status e caminho), sem
# renomeação.
load_diff() {
  local -a recs=()
  local i old new status
  git_ro diff --text --no-ext-diff --no-textconv --no-renames --raw -z \
    "$BASE" "$MERGED" > "$TMP_DIR/raw" || incomplete "git diff falhou"
  mapfile -d '' -t recs < "$TMP_DIR/raw"
  for ((i = 0; i + 1 < ${#recs[@]}; i += 2)); do
    read -r old new _ _ status <<< "${recs[i]#:}"
    RAW_OLDMODE+=("$old")
    RAW_NEWMODE+=("$new")
    RAW_STATUS+=("$status")
    RAW_PATH+=("${recs[i + 1]}")
  done
}

# R1 (decisão 26): PR de fork não entra.
rule_fork() {
  local head_repo base_repo
  if [ -z "$EVENT" ]; then
    printf 'aviso: R1 (fork) não verificada: sem --event\n' >&2
    return 0
  fi
  command -v jq > /dev/null 2>&1 || incomplete "jq ausente; o evento não pode ser lido"
  [ -f "$EVENT" ] && [ -r "$EVENT" ] || incomplete "evento ilegível: $(show "$EVENT")"
  jq -e '.pull_request | type == "object"' "$EVENT" > /dev/null 2>&1 ||
    incomplete "o evento não tem pull_request"
  base_repo="$(jq -r '.pull_request.base.repo.full_name // empty' "$EVENT")" ||
    incomplete "não foi possível ler o evento"
  [ -n "$base_repo" ] || incomplete "o evento não tem pull_request.base.repo.full_name"
  head_repo="$(jq -r '.pull_request.head.repo.full_name // empty' "$EVENT")" ||
    incomplete "não foi possível ler o evento"
  if [ "$head_repo" != "$base_repo" ]; then
    refuse fork "o head vem de '$(show "${head_repo:-<ausente>}")' e a base é '$(show "$base_repo")'"
  fi
}

is_gov_path() {
  local p="$1" g
  [[ "$p" =~ $GOV_GOLANGCI_RE ]] && return 0
  for g in "${GOV_NAMES[@]}"; do
    [ "${p##*/}" = "$g" ] && return 0
  done
  for g in "${GOV_PATHS[@]}"; do
    case "$g" in
      */) [[ "$p" == "$g"* ]] && return 0 ;;
      *) [ "$p" = "$g" ] && return 0 ;;
    esac
  done
  return 1
}

adr_added() {
  local i
  for i in "${!RAW_PATH[@]}"; do
    [ "${RAW_STATUS[i]}" = A ] && [[ "${RAW_PATH[i]}" =~ $ADR_RE ]] && return 0
  done
  return 1
}

# R2: caminho de governança exige o head assinado por uma chave do base.
rule_signature() {
  local i first="" signers="$TMP_DIR/allowed_signers" entry
  for i in "${!RAW_PATH[@]}"; do
    if is_gov_path "${RAW_PATH[i]}"; then
      first="${RAW_PATH[i]}"
      break
    fi
  done
  [ -n "$first" ] || return 0
  entry="$(git_ro ls-tree "$BASE" -- .github/allowed_signers)" ||
    incomplete "git ls-tree falhou no base"
  if [[ "$entry" != 100644\ blob\ * && "$entry" != 100755\ blob\ * ]]; then
    refuse allowed-signers-ausente "o PR muda caminho de governança ($(show "$first")) e o base ${BASE:0:12} não tem .github/allowed_signers"
    return 0
  fi
  git_ro cat-file blob "$BASE:.github/allowed_signers" > "$signers" ||
    incomplete "não foi possível ler o .github/allowed_signers do base"
  command -v ssh-keygen > /dev/null 2>&1 || incomplete "ssh-keygen ausente"
  # Chave fora do allowed_signers dá "No principal matched" (%G? = U) e o
  # verify-commit já sai diferente de 0: gpg.minTrustLevel não muda nada.
  if ! ssh_signed "$HEAD" || ! git_ro -c gpg.format=ssh -c gpg.ssh.allowedSignersFile="$signers" \
    verify-commit "$HEAD" > /dev/null 2>&1; then
    refuse assinatura "o PR muda caminho de governança ($(show "$first")) e o head ${HEAD:0:12} não tem assinatura válida de uma chave do .github/allowed_signers do base"
  fi
}

# Todo cabeçalho gpgsig do commit tem de ser uma assinatura SSH: com PGP ou
# X.509 o verify-commit nem roda (e o git_ro fixa os programas deles em false).
# Linhas de continuação (" ...") pertencem ao cabeçalho anterior. Commit sem
# assinatura passa aqui e cai no verify-commit.
ssh_signed() {
  local line
  git_ro cat-file commit "$1" > "$TMP_DIR/commit" || incomplete "git cat-file falhou no head"
  while IFS= read -r line; do
    [ -n "$line" ] || break
    case "$line" in
      'gpgsig -----BEGIN SSH SIGNATURE-----' | 'gpgsig-sha256 -----BEGIN SSH SIGNATURE-----') ;;
      gpgsig*) return 1 ;;
    esac
  done < "$TMP_DIR/commit"
}

# R4: nenhum workflow fora do governance.yml tem job com o id de um check dos
# verificadores, nem chave name: cujo valor contenha esse nome (sem caixa).
# Comentário e comando que citam o nome não contam.
rule_homonym() {
  local files f c ids names
  files="$(workflows_at "$MERGED")"
  while IFS= read -r f; do
    is_workflow "$f" || continue
    [ "$f" != "$VERIFIER_WORKFLOW" ] || continue
    ids="$(job_ids "$MERGED" "$f")"
    ids=$'\n'"${ids,,}"$'\n'
    names="$(blob_of "$MERGED" "$f" | awk -v q="'" -f "$GOV_DIR/name-values.awk")"
    names="${names,,}"
    for c in "${VERIFIER_CHECKS[@]}"; do
      if [[ "$ids" == *$'\n'"$c"$'\n'* || "$names" == *"$c"* ]]; then
        refuse job-homonimo "$(show "$f") usa o nome reservado '$c' de um check dos verificadores"
      fi
    done
  done <<< "$files"
}

# Pacote de topo novo: .go direto em internal/<x>/ ou cmd/<x>/ (ou na raiz de
# internal/ ou cmd/) onde o base não tem .go direto.
new_top_package() {
  local p="$1" dir names
  [[ "$p" =~ ^(internal|cmd)/([^/]+/)?[^/]+\.go$ ]] || return 1
  dir="${p%/*}/"
  names="$(git_ro ls-tree --name-only "$BASE" -- "$dir")"
  ! printf '%s\n' "$names" | grep -E -c '\.go$' > /dev/null
}

# Estrutura que muda o que o go vê: módulo ou workspace (go.mod, go.work em
# qualquer pasta) ou um .go novo fora de internal/ e cmd/, ou numa pasta que o
# go ignora (_x, .x, também no nome do arquivo). testdata/ não conta: o build
# e o lint não olham.
structure_kind() { # <caminho> <status>
  local p="$1"
  case "${p##*/}" in
    go.mod | go.work) return 0 ;;
  esac
  [ "$2" = A ] && [[ "$p" == *.go ]] || return 1
  [[ "/$p" != */testdata/* ]] || return 1
  [[ "$p" =~ ^(internal|cmd)/ ]] || return 0
  [[ "/$p" == */[_.]* ]]
}

# R5 (escopo, "Governo do escopo"): estrutura nova exige ADR novo e regra
# por caminho mudada no mesmo PR.
rule_structure() {
  local i p s hit="" rule=0
  for i in "${!RAW_PATH[@]}"; do
    p="${RAW_PATH[i]}" s="${RAW_STATUS[i]}"
    [[ "$p" =~ $RULE_RE ]] && [[ "$s" == [AM] ]] && rule=1
    [ -z "$hit" ] || continue
    if [[ "$p" == internal/domain/* ]] || structure_kind "$p" "$s" ||
      [[ "$p" =~ ^internal/(host|provider)/[^/]+\.go$ ]]; then
      hit="$p"
    elif [ "$s" = A ] && new_top_package "$p"; then
      hit="$p (pacote de topo novo)"
    fi
  done
  [ -n "$hit" ] || return 0
  adr_added || refuse estrutura-sem-adr "$(show "$hit") exige um ADR novo em docs/adr/ no mesmo PR"
  [ "$rule" -eq 1 ] || refuse estrutura-sem-regra "$(show "$hit") exige mudar ao menos um .claude/rules/*.md no mesmo PR"
}

main() {
  local r
  parse_args "$@"
  setup
  rule_fork
  if merge_target; then
    load_diff
    rule_signature
    rule_controls
    rule_homonym
    rule_structure
  fi
  if [ ${#REASONS[@]} -eq 0 ]; then
    printf 'governança: aceito (%d arquivo(s) no diff)\n' "${#RAW_PATH[@]}" >&2
    exit 0
  fi
  for r in "${REASONS[@]}"; do
    printf '%s\n' "$r"
  done
  printf 'governança: recusado (%d motivo(s))\n' "${#REASONS[@]}" >&2
  exit 1
}

main "$@"
