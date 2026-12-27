#!/usr/bin/env bash
# Verificador das linhas novas (ADR 0013): as impressões digitais dos
# antipadrões no diff da base até a árvore de trabalho, mais os arquivos não
# rastreados e não ignorados, inteiros. A tabela AR-1 a AR-8 do ADR é o
# contrato.
#
#   AR-1  --no-verify em shell e workflow, fora de comentário.
#   AR-2  //nolint em .go.                                (ADR novo livra)
#   AR-3  t.Skip em .go sem issue na linha.
#   AR-4  valor de limite mudado, criado ou retirado.     (ADR novo livra)
#   AR-5  exclusão nova de lint.                          (ADR novo livra)
#   AR-6  source de caminho com catalog/, packs/, steps/ ou hooks/.
#   AR-7  o L-GREPQ do check-shell-lints.sh.
#   AR-8  o L-TXT do check-shell-lints.sh; em *_test.go, abrir um .go ou .sh.
#
# Uso: adversarial-review.sh [--json] [--base <commit>] [arquivo...]. Sem
# --base, a base é o merge-base com origin/main. Com arquivos (ou pastas), só
# eles contam; o ADR novo vale onde estiver no diff. Saída: `caminho: [id]
# linha N: texto`, ou o schema 1 (ADR 0006) com --json. Código 0 limpo, 1 com
# achado e 2 quando não deu para verificar. O que cada leitor não vê está no
# cabeçalho dele, em scripts/adversarial/.
set -euo pipefail
unset CDPATH
export LC_ALL=C GIT_OPTIONAL_LOCKS=0

readonly GOLANGCI=.golangci.yml LIMITS=scripts/check-limits.sh COVERAGE=scripts/check-coverage.sh
readonly CEILINGS=scripts/limits/ceilings.tsv
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
root="$(cd -- "$script_dir/.." && pwd -P)"
json=0
base=""
new_adr=0
scope=()
files=()
tmp=""
declare -A untracked=()

err() {
  printf 'adversarial-review: erro: %s\n' "$1" >&2
}

# O descritor 3 é o stdout de verdade: o unverified pode vir de uma função com
# a saída desviada para arquivo.
emit() { # <texto>
  printf '%s\n' "$1" >&3 || {
    err "não foi possível escrever a saída"
    exit 2
  }
}

# Não deu para verificar: avisa, emite o item unverified no --json e sai 2.
# escolha do executor: os itens ok e unverified têm o id
# "adversarial-review", e o unverified sai sozinho, como no ai-context-lint.
unverified() { # <motivo>
  local out
  err "$1"
  if [[ "$json" -eq 1 ]] && command -v jq > /dev/null; then
    out="$(jq -n --arg d "$1" '{schema: 1, exit: 2,
      items: [{id: "adversarial-review", state: "unverified", detail: $d}]}')" && emit "$out"
  fi
  exit 2
}

# Todo git passa por aqui. Aviso no stderr com código 0 (pasta ilegível, por
# exemplo) quer dizer lista incompleta: também é falha.
run_git() { # <argumentos do git...>
  git -C "$root" --literal-pathspecs -c core.quotePath=false -c core.safecrlf=false \
    -c core.fsmonitor=false -c core.splitIndex=false "$@" 2> "$tmp/git.err" &&
    [[ ! -s "$tmp/git.err" ]]
}

need_git() { # <argumentos do git...>
  run_git "$@" || unverified "git $1 falhou: $(< "$tmp/git.err")"
}

resolve_base() {
  local top
  top="$(git -C "$root" rev-parse --show-toplevel 2> /dev/null)" || unverified "fora de um repositório git"
  [[ "$top" == "$root" ]] || unverified "a raiz do git não é a pasta do script"
  if [[ -n "$1" ]]; then
    base="$(run_git rev-parse --verify --quiet --end-of-options "$1^{commit}")" ||
      unverified "base inválida: $1"
  else
    base="$(run_git merge-base HEAD refs/remotes/origin/main)" ||
      unverified "sem base: não há merge-base com refs/remotes/origin/main; use --base"
  fi
  [[ -n "$base" ]] || unverified "sem base"
}

# Acrescenta a scope o caminho do argumento relativo à raiz, se ele é do
# repositório. Vale o arquivo apagado e a pasta alcançada por link; de um
# link, contam ele e o alvo.
add_scope() { # <argumento>
  local arg path real head tail
  local -a paths=("$1")
  if [[ -L "$1" ]] && real="$(readlink -f -- "$1")"; then paths+=("$real"); fi
  for arg in "${paths[@]}"; do
    path="$(realpath -ms -- "$arg")" || unverified "caminho ilegível: $arg"
    head=$path tail=""
    while [[ "$head" == */* ]]; do
      tail="${head##*/}${tail:+/$tail}"
      head="${head%/*}"
      if real="$(cd -P -- "${head:-/}" 2> /dev/null && pwd -P)"; then
        path="${real%/}/$tail"
        break
      fi
    done
    [[ "$path/" != "$root"/* ]] || scope+=("${path#"$root"}")
  done
}

in_scope() { # <caminho>
  local s
  for s in "${scope[@]}"; do
    [[ "/$1" != "$s" && "/$1" != "$s"/* ]] || return 0
  done
  return 1
}

# Os arquivos do próprio verificador contêm os padrões (ADR 0013).
is_own() { # <caminho>
  [[ "$1" == scripts/adversarial/* || ("$1" == scripts/adversarial-review* && "${1#scripts/}" != */*) ]]
}

# Preenche files com o que mudou desde a base, untracked com o que o git não
# rastreia, e new_adr com o diff inteiro, antes de aplicar os argumentos.
load_files() { # <1 se houve argumentos>
  local f
  local -a others=() all=()
  local -A old=()
  need_git diff --name-only -z --no-renames --no-relative --no-ext-diff "$base" -- > "$tmp/changed"
  need_git ls-files -z -o --exclude-standard > "$tmp/others"
  need_git ls-tree -z --name-only "$base" -- docs/adr/ > "$tmp/adrs"
  mapfile -d '' -t others < "$tmp/others"
  for f in "${others[@]}"; do untracked["$f"]=1; done
  mapfile -d '' -t all < "$tmp/adrs"
  for f in "${all[@]}"; do old["$f"]=1; done
  sort -zu "$tmp/changed" "$tmp/others" > "$tmp/sorted" || unverified "sort falhou"
  mapfile -d '' -t all < "$tmp/sorted"
  for f in "${all[@]}"; do
    if [[ "$f" =~ ^docs/adr/[0-9]{4}-[^/]+\.md$ && -f "$root/$f" && ! -L "$root/$f" && -z "${old[$f]:-}" ]]; then
      new_adr=1
    fi
    ! is_own "$f" || continue
    [[ "$1" -eq 0 ]] || in_scope "$f" || continue
    # O awk do check-shell-lints.sh leria a=b.sh como atribuição.
    [[ "$f" != *[$'\t\n']* && ! "$f" =~ ^[A-Za-z_][A-Za-z0-9_]*= ]] ||
      unverified "nome de arquivo que o verificador não lê: $f"
    files+=("$f")
  done
}

# Arquivo regular; link, submódulo e apagado não têm linha para olhar.
is_regular() { # <caminho>
  [[ -f "$root/$1" && ! -L "$root/$1" ]] || return 1
  [[ -r "$root/$1" ]] || unverified "arquivo ilegível: $1"
}

# Números das linhas novas do arquivo, um por linha.
new_lines() { # <arquivo>
  if [[ -n "${untracked[$1]:-}" ]]; then
    awk '{ print NR }' < "$root/$1" || unverified "awk falhou em $1"
    return 0
  fi
  need_git diff -U0 --text --no-renames --no-relative --no-color --no-ext-diff \
    --no-textconv "$base" -- "$1" > "$tmp/patch"
  awk '/^@@ / { split($3, a, ","); n = substr(a[1], 2) + 0; h = 1; next }
    h && /^\+/ { print n++ }
    h && /^ / { n++ }' "$tmp/patch" || unverified "awk falhou em $1"
}

finding() { # <arquivo> <id> <linha> <texto>
  [[ "$new_adr" -eq 0 || "$2" != AR-[245] ]] || return 0
  printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" >> "$tmp/raw" || unverified "não foi possível gravar os achados"
}

# Lê `primeira<TAB>última<TAB>id<TAB>texto` e guarda o trecho que tem linha
# nova; o achado sai na última delas.
keep_new() { # <arquivo> <candidatos>
  local first last id text n
  local -A new=()
  while read -r n; do new["$n"]=1; done < "$tmp/new"
  while IFS=$'\t' read -r first last id text; do
    for ((n = last; n >= first; n--)); do
      [[ -n "${new[$n]:-}" ]] || continue
      finding "$1" "$id" "$n" "$text"
      break
    done
  done < "$2"
}

# Shell pelo caminho, como no check-governance, ou pelo shebang.
is_shell() { # <arquivo>
  local status=0
  case "$1" in
    *.go | *.[pP][sS]1 | *.[pP][sS][mM]1 | *.[pP][sS][dD]1) return 1 ;;
    *.sh | *.bash | *.ksh | scripts/hooks/*) return 0 ;;
  esac
  shell_shebang "$root/$1" || status=$?
  [[ "$status" -ne 2 ]] || unverified "shebang que não dá para classificar: $1"
  return "$status"
}

# AR-5: chave entre aspas ou em fluxo entra aqui, porque o
# golangci-exclusions.awk só lê a chave nua no começo da linha. Ele dá só a
# primeira linha nova sob uma exclusão.
ar5() { # <arquivo>
  local n key='["\047]?(exclusions|exclude[A-Za-z_-]*|disable[A-Za-z_-]*|skip[A-Za-z_-]*)["\047]?[ \t]*:'
  if [[ "$1" == "$GOLANGCI" ]]; then
    sed -E "s/^([ -]*)[\"']([A-Za-z0-9_.-]+)[\"'][ ]*:/\1\2:/" "$root/$1" > "$tmp/golangci" || return 2
    awk '{ printf "@@ -0,0 +%d @@\n+\n", $1 }' "$tmp/new" > "$tmp/hunks" || return 2
    n="$(awk -f "$script_dir/governance/golangci-exclusions.awk" "$tmp/golangci" "$tmp/hunks")" || return 2
    [[ -z "$n" ]] || finding "$1" AR-5 "$n" "exclusão de lint nova sem ADR novo no diff (AP-9)"
    awk -v key="[{,][ \t]*$key" '{ sub(/(^|[ \t])#.*/, "") }
      $0 ~ key { print NR "\t" NR "\tAR-5\texclusão de lint nova sem ADR novo no diff (AP-9)" }' \
      "$root/$1" > "$tmp/spans" || return 2
  else
    awk '{ sub(/(^|[ \t])#.*/, "") }
      /(^|[ \t])disable[ \t]*=/ { print NR "\t" NR "\tAR-5\tdisable= novo sem ADR novo no diff (AP-9)" }' \
      "$root/$1" > "$tmp/spans" || return 2
  fi
  keep_new "$1" "$tmp/spans"
}

# As regras que olham o arquivo linha a linha.
review_file() { # <arquivo>
  local f=$1 test=0 testdata=0
  new_lines "$f" > "$tmp/new"
  [[ -s "$tmp/new" ]] || return 0
  [[ "$f" != *_test.go ]] || test=1
  [[ "/$f" != */testdata/* ]] || testdata=1
  : > "$tmp/spans"
  if [[ "$f" == *.go ]]; then
    awk -v test="$test" -v testdata="$testdata" -f "$script_dir/adversarial/go.awk" \
      < "$root/$f" > "$tmp/spans" || return 2
  elif [[ "$f" =~ ^\.github/workflows/[^/]+\.ya?ml$ ]]; then
    awk -v yaml=1 -f "$script_dir/adversarial/shell.awk" < "$root/$f" > "$tmp/spans" || return 2
  elif is_shell "$f"; then
    awk -f "$script_dir/adversarial/shell.awk" < "$root/$f" > "$tmp/spans" || return 2
  fi
  keep_new "$f" "$tmp/spans"
  [[ "$f" != "$GOLANGCI" && "${f##*/}" != .shellcheckrc ]] || ar5 "$f"
}

limits_of() { # <caminho no repositório> <arquivo a ler>
  case "$1" in
    "$CEILINGS") awk -v kind=tsv -f "$script_dir/adversarial/values.awk" < "$2" ;;
    "$GOLANGCI") awk -v kind=yaml -f "$script_dir/adversarial/values.awk" < "$2" ;;
    "$LIMITS") awk -v names='MAX_[A-Za-z0-9_]*' -f "$script_dir/adversarial/shell.awk" < "$2" ;;
    "$COVERAGE") awk -v names=MIN_TENTHS -f "$script_dir/adversarial/shell.awk" < "$2" ;;
  esac
}

# AR-4: compara os pares nome e valor da base com os da árvore, sem ligar
# para a ordem. escolha do executor: valor retirado (ou o arquivo inteiro)
# também é mudança, e sai na linha 1 porque não tem linha no arquivo novo.
ar4() { # <arquivo>
  local entry line text
  : > "$tmp/before"
  : > "$tmp/after"
  entry="$(need_git ls-tree "$base" -- "$1")" || exit 2
  if [[ "$entry" == 100* ]]; then
    need_git cat-file blob "$base:$1" > "$tmp/blob"
    limits_of "$1" "$tmp/blob" > "$tmp/before" || return 2
  fi
  if is_regular "$1"; then
    limits_of "$1" "$root/$1" > "$tmp/after" || return 2
  fi
  awk -F '\t' 'FILENAME == ARGV[1] { old[$2 FS $3]++; total[$2]++; next }
    { total[$2]-- }
    old[$2 FS $3] > 0 { old[$2 FS $3]--; next }
    { print $1 "\tlimite mudado: " $2 " = " $3 }
    END { for (k in total) if (total[k] > 0) print "1\tlimite retirado: " k }' \
    "$tmp/before" "$tmp/after" > "$tmp/limits" || return 2
  while IFS=$'\t' read -r line text; do
    finding "$1" AR-4 "$line" "$text; pede ADR novo no diff (AP-9)"
  done < "$tmp/limits"
}

# AR-7 e AR-8 em shell: o check-shell-lints.sh lê os rastreados do índice;
# aqui ele recebe um índice temporário só com os arquivos do diff, para ver
# também os não rastreados. O achado sai na linha em que o comando termina;
# o trecho começa na primeira linha dele.
shell_lints() {
  local f id line status=0 empty re='^(.*):([0-9]+): \[(L-GREPQ|L-TXT)\] (.*)$' last
  local -a regular=()
  local -A hits=()
  for f in "${files[@]}"; do ! is_regular "$f" || regular+=("$f"); done
  [[ ${#regular[@]} -gt 0 ]] || return 0
  empty="$(git -C "$root" hash-object --stdin < /dev/null)" || unverified "git hash-object falhou"
  printf "100644 $empty\t%s\0" "${regular[@]}" > "$tmp/entries"
  GIT_INDEX_FILE="$tmp/index" need_git update-index -z --index-info < "$tmp/entries"
  GIT_INDEX_FILE="$tmp/index" bash "$script_dir/check-shell-lints.sh" \
    < /dev/null > "$tmp/lints" 2> "$tmp/lints.err" || status=$?
  last="$(tail -n 1 "$tmp/lints")" || return 2
  [[ "$status" -le 1 && "$last" == "total: "* ]] ||
    unverified "o check-shell-lints.sh não verificou (código $status): $(< "$tmp/lints.err")"
  while IFS= read -r line; do
    [[ "$line" =~ $re ]] || continue
    id=AR-7
    [[ "${BASH_REMATCH[3]}" == L-GREPQ ]] || id=AR-8
    hits["${BASH_REMATCH[1]}"]+="${BASH_REMATCH[2]}"$'\t'"$id"$'\t'"${BASH_REMATCH[4]}"$'\n'
  done < "$tmp/lints"
  for f in "${!hits[@]}"; do
    new_lines "$f" > "$tmp/new"
    printf '%s' "${hits[$f]}" > "$tmp/hits"
    awk -F '\t' 'FILENAME == ARGV[1] {
        sub(/\r$/, "")
        blank = $0 ~ /^[ \t]*(#.*)?$/
        start[FNR] = open ? start[FNR - 1] : FNR
        open = blank ? open : ($0 ~ /\\$/ || $0 ~ /\|&?[ \t]*(#.*)?$/)
        next
      }
      { print start[$1] "\t" $0 }' "$root/$f" "$tmp/hits" > "$tmp/spans" || return 2
    keep_new "$f" "$tmp/spans"
  done
}

# Um lugar só formata os achados, em texto ou em JSON.
report() { # <arquivo de achados>
  local out file id line text
  if [[ "$json" -eq 1 ]]; then
    out="$(jq -R -n '[inputs | split("\t") | {id: "\(.[1]):\(.[0]):\(.[2])", state: "fail",
        label: .[1], detail: "linha \(.[2]): \(.[3:] | join("\t"))"}]
      | {schema: 1, exit: (if length == 0 then 0 else 1 end),
         items: (if length == 0 then [{id: "adversarial-review", state: "ok"}] else . end)}' < "$1")" ||
      unverified "jq falhou"
    emit "$out"
  else
    while IFS=$'\t' read -r file id line text; do
      emit "$file: [$id] linha $line: $text"
    done < "$1"
  fi
  [[ ! -s "$1" ]] || exit 1
}

load_libs() {
  local aux
  for aux in adversarial/shell.awk adversarial/go.awk adversarial/values.awk \
    governance/golangci-exclusions.awk shell/shebang.sh check-shell-lints.sh; do
    [[ -f "$script_dir/$aux" && -r "$script_dir/$aux" ]] || unverified "auxiliar ausente ou ilegível: scripts/$aux"
  done
  # shellcheck source-path=SCRIPTDIR source=shell/shebang.sh
  source "$script_dir/shell/shebang.sh" || unverified "scripts/shell/shebang.sh não carrega"
}

main() {
  local wanted="" f scoped=0 usage="uso: adversarial-review.sh [--json] [--base <commit>] [arquivo...]"
  local -a args=()
  exec 3>&1 || exit 2
  [[ " $* " != *" --json "* ]] || json=1
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --json) ;;
      --base)
        [[ -n "${2:-}" ]] || unverified "$usage"
        wanted=$2
        shift
        ;;
      --)
        shift
        args+=("$@")
        break
        ;;
      -*) unverified "$usage" ;;
      *) args+=("$1") ;;
    esac
    shift
  done
  [[ "$json" -eq 0 ]] || command -v jq > /dev/null || unverified "jq ausente"
  tmp="$(mktemp -d)" || unverified "mktemp falhou"
  trap 'rm -rf -- "$tmp"' EXIT
  load_libs
  resolve_base "$wanted"
  [[ ${#args[@]} -eq 0 ]] || scoped=1
  for f in "${args[@]}"; do add_scope "$f"; done
  load_files "$scoped"
  : > "$tmp/raw"
  for f in "${files[@]}"; do
    case "$f" in
      "$CEILINGS" | "$GOLANGCI" | "$LIMITS" | "$COVERAGE") ar4 "$f" || unverified "leitura de $f falhou" ;;
    esac
    is_regular "$f" || continue
    review_file "$f" || unverified "leitura de $f falhou"
  done
  shell_lints || unverified "leitura do check-shell-lints.sh falhou"
  sort -t $'\t' -k1,1 -k3,3n -k2,2 "$tmp/raw" > "$tmp/sorted" || unverified "sort falhou"
  awk -F '\t' '!seen[$1, $2, $3]++' "$tmp/sorted" > "$tmp/findings" || unverified "awk falhou"
  report "$tmp/findings"
}

main "$@"
