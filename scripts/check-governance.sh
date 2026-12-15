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
# A garantia vale para a base do momento do check. Sem branch atualizada
# antes do merge no ruleset, um PR verde contra uma base antiga entraria numa
# main que já mudou e o resultado nunca seria verificado. Por isso o ruleset
# exige branch atualizada, sem fila de merge (D05-02, ADR 0017).
#
# Regras (escopo v2: "Governança protegida (AP-9)", "Governo do escopo",
# decisões 25 e 26):
#   R1 fork: head.repo diferente de base.repo no evento. Sem --event, não roda.
#   R2 caminho de governança no diff: .github/, scripts/, docs/adr/, config
#      de lint e, em qualquer pasta, instrução e configuração de agente
#      (CLAUDE.md, AGENTS.md, GEMINI.md, .claude/, .opencode/, opencode.json,
#      .codex/, .gemini/, .cursor/, .cursorrules, .windsurfrules, .mcp.json
#      na raiz, .github/copilot-instructions.md), .shellcheckrc e
#      .gitattributes e a .ai/memory/ da raiz (lista em governance/paths.sh).
#      O commit head tem de ter assinatura SSH (PGP e X.509 não valem) e
#      passar no git verify-commit contra o .github/allowed_signers lido do
#      commit base.
#   R3 desligar controle sem ADR novo no mesmo PR (com ADR, segue para o R2).
#   R4 job homônimo de um check dos verificadores fora do governance.yml, ou
#      do check gate fora do job gate do ci.yml; num workflow novo ou
#      alterado, YAML que o R4 não lê (jobs ou job em fluxo, name: de job em
#      bloco, ver governance/name-values.awk) é recusado como
#      yaml-nao-suportado.
#   R5 estrutura nova (domain, raiz de host/provider, go.mod ou go.work em
#      qualquer pasta, pacote de topo, .go novo fora de internal/ e cmd/ ou em
#      pasta _x/.x) sem ADR novo e sem mudança em .claude/rules/*.md.
#
# A detecção do R3 e o que ela não pega estão no topo de governance/controls.sh;
# as listas de caminhos do R2 e o R5, em governance/paths.sh. Sem um desses
# auxiliares, ou se ele não carrega, sai 2 (D05-26).
#
# Segurança: todo git passa por git_ro, com hooks e fsmonitor desligados,
# programa ssh fixo, gpg e x509 em false, e atributos lidos da árvore vazia
# (o .gitattributes do PR não vale); diff sempre como texto, sem driver
# externo e sem textconv, e leitura de blob por cat-file (sem filtros).
# Precisa do git 2.43 ou mais novo (--attr-source no merge-tree); com git
# mais antigo ou versão ilegível sai 2.
set -euo pipefail
set -E
unset CDPATH GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_EXTERNAL_DIFF GIT_PAGER
export LC_ALL=C.UTF-8

VERIFIER_WORKFLOW=.github/workflows/governance.yml
VERIFIER_CHECKS=(governance-verifier terms-verifier)
# O check gate do ruleset (D05-90): só o job gate do ci.yml usa o nome.
GATE_CHECK=gate GATE_WORKFLOW=.github/workflows/ci.yml
ADR_RE='^docs/adr/[0-9]{4}-[^/]+\.md$'
RULE_RE='^\.claude/rules/[^/]+\.md$'
# O R3, o R5, os caminhos, os programas awk e as tabelas ficam ao lado, no
# código da main.
GOV_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/governance"
GOV_LIBS=(paths.sh controls.sh)
GOV_DATA=(gate-steps.awk golangci-exclusions.awk job-ids.awk name-values.awk
  patch-lines.awk disabling-lines.tsv shellcheck-allowed.txt)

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

# D05-26 (ADR 0021): sem um auxiliar de governance/ (ausente, link ou não
# arquivo regular) ou com uma biblioteca que não carrega, nada é verificado.
for gov_aux in "${GOV_LIBS[@]}" "${GOV_DATA[@]}"; do
  [ -f "$GOV_DIR/$gov_aux" ] && [ ! -L "$GOV_DIR/$gov_aux" ] ||
    incomplete "auxiliar ausente ou não é arquivo regular: scripts/governance/$gov_aux"
done
# shellcheck source-path=SCRIPTDIR source=governance/paths.sh
source "$GOV_DIR/paths.sh" || incomplete "a biblioteca scripts/governance/paths.sh não carrega"
# shellcheck source-path=SCRIPTDIR source=governance/controls.sh
source "$GOV_DIR/controls.sh" || incomplete "a biblioteca scripts/governance/controls.sh não carrega"
for gov_aux in is_gov_path rule_structure rule_controls job_ids is_workflow workflows_at; do
  declare -F "$gov_aux" > /dev/null || incomplete "as bibliotecas de scripts/governance/ não definem $gov_aux"
done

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

# O --attr-source chegou no git 2.41, e o merge-tree com ele só deixou de
# quebrar no 2.43 (RelNotes 2.41.0 e 2.43.0). Versão ilegível também para.
git_new_enough() {
  local v re='^git version ([0-9]+)\.([0-9]+)'
  v="$(git version 2> /dev/null)" || return 1
  [[ "$v" =~ $re ]] || return 1
  local major=$((10#${BASH_REMATCH[1]})) minor=$((10#${BASH_REMATCH[2]}))
  ((major > 2 || (major == 2 && minor >= 43)))
}

setup() {
  command -v git > /dev/null 2>&1 || incomplete "git ausente"
  git_new_enough || incomplete "precisa do git 2.43 ou mais novo (--attr-source no merge-tree)"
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
# verificadores, nem name: de job cujo valor contenha esse nome (sem caixa);
# o nome gate (D05-90) vale assim em todo workflow, salvo no job gate do
# ci.yml. Comentário, comando e o name: do workflow ou de passo não contam.
# Num workflow novo ou alterado, a forma de YAML que o name-values.awk não lê
# (jobs ou job em fluxo, name: em bloco, entre outras) é recusada.
rule_homonym() {
  local files f i
  local -A changed=()
  for i in "${!RAW_PATH[@]}"; do
    changed["${RAW_PATH[i]}"]=1
  done
  files="$(workflows_at "$MERGED")"
  while IFS= read -r f; do
    is_workflow "$f" || continue
    homonyms_in "$f" "${changed[$f]:-}"
  done <<< "$files"
}

# O job <id> do <workflow> pode usar o nome reservado <check>.
reserved_ok() { # <workflow> <id> <check>
  [ "$3" = "$GATE_CHECK" ] && [ "$1" = "$GATE_WORKFLOW" ] && [ "$2" = "$GATE_CHECK" ]
}

homonyms_in() { # <workflow> <alterado (vazio se não)>
  local f="$1" c id v line ids out unsupported=""
  local -a reserved=("$GATE_CHECK")
  local -A hit=()
  [ "$f" = "$VERIFIER_WORKFLOW" ] || reserved+=("${VERIFIER_CHECKS[@]}")
  ids="$(job_ids "$MERGED" "$f")"
  while IFS= read -r id; do
    for c in "${reserved[@]}"; do
      [ -z "$id" ] || [ "${id,,}" != "$c" ] || reserved_ok "$f" "$id" "$c" || hit[$c]=1
    done
  done <<< "$ids"
  # Fora de <(...): uma falha do awk cai no trap ERR (sai 2). LC_ALL=C: o
  # awk procura NEL, U+2028 e U+2029 byte a byte.
  out="$(blob_of "$MERGED" "$f" | LC_ALL=C awk -v q="'" -f "$GOV_DIR/name-values.awk")"
  while IFS= read -r line; do
    case "$line" in
      'n '*)
        line="${line#n }" id="${line%% *}" v="${line#* }"
        for c in "${reserved[@]}"; do
          [[ "${v,,}" != *"$c"* ]] || reserved_ok "$f" "$id" "$c" || hit[$c]=1
        done
        ;;
      'u '*) unsupported="${unsupported:-${line#u }}" ;;
    esac
  done <<< "$out"
  if [ -n "$unsupported" ] && [ -n "$2" ]; then
    refuse yaml-nao-suportado "$(show "$f"): $unsupported; o R4 não lê essa forma de YAML"
  fi
  for c in "${reserved[@]}"; do
    [ -z "${hit[$c]:-}" ] ||
      refuse job-homonimo "$(show "$f") usa o nome reservado '$c' de um check obrigatório"
  done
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
