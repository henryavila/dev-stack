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
#   - passo que some do scripts/gate.sh: nome dado ao run_step no base que
#     falta no merge (governance/gate-steps.awk; renomear conta, editar o
#     comando ou o corpo de um passo não); gate.sh que o awk não lê é
#     recusado como gate-nao-suportado;
#   - .golangci.* apagado; linha nova sob uma chave exclusions, exclude*,
#     disable* ou skip* do .golangci.yml/.yaml;
#   - linha nova da tabela governance/disabling-lines.tsv, em qualquer pasta:
#     em workflow, "if:", "shell:" e "defaults:" novos ou alterados e
#     "continue-on-error: true" novo;
#     em .go, //nolint, cabeçalho de código gerado, //go:build ignore,
#     .Skip/.SkipNow/.Skipf sem "#<n>" ou URL de issue na linha, #nosec e
#     //lint:ignore; diretiva shellcheck com disable= (linha só de
#     comentário) em shell, reconhecido como o gate reconhece (file_kind,
#     também workflow ou .shellcheckrc com shebang; arquivo que vira shell
#     no merge conta inteiro), salvo "# shellcheck disable=<código> #
#     <motivo>" com um código só, da lista governance/shellcheck-allowed.txt;
#     "disable=" no .shellcheckrc;
#   - em workflow, linha nova com BASH_ENV ou ENV (com caixa, palavra
#     inteira), só como texto: o bash lê esse arquivo antes de cada passo
#     (D05-95);
#   - em workflow, linha nova com TAB, ou com chave que a tabela não lê por
#     texto: escape (\) em chave entre aspas duplas, tag (! ou !!), âncora
#     (&) ou alias (*) antes da chave, chave explícita "? " ou merge "<<:";
#     recusada como yaml-nao-suportado, nunca aceita sem ler;
#   - todo link com caminho de shell (.sh/.bash/.ksh ou scripts/hooks/) na
#     árvore do merge, novo, alterado ou já na base sem mudança:
#     link-de-shell, porque o linter do gate lê o alvo, que o R3 não segue
#     (um disable no alvo passaria).
# Não pega: continuação de um "if: >-" de várias linhas, .SkipNow passado
# como valor (f := t.SkipNow; f()), passo apagado de dentro de um job, "on:"
# ou paths-ignore que impedem o workflow de rodar, "exit 0" novo no gate.sh,
# no gate.sh, o que não tira o nome escrito de um passo (controle de fluxo
# em volta do run_step, variável do laço reatribuída, eval, comando trocado,
# código morto, run_step redefinido; fica com o R2),
# mudança nos scripts que o gate.sh chama, limites afrouxados no .golangci,
# config de lint em outro formato (.toml/.json), build tag que nunca é
# ligada além de "ignore", .go em testdata/ que nenhum pacote importa (o go
# build e o lint não olham essa pasta; importado, o passo "pacotes
# permitidos" o acusa, ADR 0002), job criado por matrix ou workflow
# reutilizável com nome calculado (R4), "run:" trocado no passo do gate da
# CI, o conteúdo de um run: que monta o BASH_ENV por partes ou reescreve o
# gate.sh num passo anterior, e env: calculado por expressão (fica com o R2).
# Falsos positivos conhecidos, que falham fechado: linha de um "run: |" que
# começa com "shell:", "defaults:", "if:", "! " ou "* "; que tem ", *" ou
# "{!"; que traz \ dentro de "..." num item ("- "); que traz ENV num
# comentário ou em --build-arg ENV=. O texto do script é lido como YAML.
# Também falha fechado o link .bash ou .ksh: o gate só passa ao linter o
# link .sh ou de scripts/hooks/, mas o R3 recusa os três.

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

# Shell pelo caminho: extensão .sh/.bash/.ksh (sem caixa) ou scripts/hooks/.
is_shell_path() { # <caminho>
  case "${1,,}" in
    *.sh | *.bash | *.ksh | scripts/hooks/*) return 0 ;;
  esac
  return 1
}

# 0 se o <caminho> é shell no <commit>, num superconjunto do que o gate
# manda ao linter de shell: pelo caminho ou, em arquivo regular (link não
# conta), pelo shell_shebang do scripts/shell/shebang.sh (a mesma função do
# gate.sh) sobre o blob do <commit> (o merge ou a base), copiado para um
# arquivo temporário, nunca sobre o checkout. Shebang que a função não
# classifica sai 2.
is_shell_at() { # <commit> <caminho> <modo>
  local rc=0
  ! is_shell_path "$2" || return 0
  [ "$3" = 100644 ] || [ "$3" = 100755 ] || return 1
  blob_of "$1" "$2" > "$TMP_DIR/kind"
  shell_shebang "$TMP_DIR/kind" || rc=$?
  [ "$rc" -ne 2 ] ||
    incomplete "o shebang de $(show "$2") não dá para classificar (opção do env desconhecida)"
  return "$rc"
}

# Tipos da tabela governance/disabling-lines.tsv do arquivo, em FILE_KIND
# (separados por espaço; vazio se nenhum). Um workflow ou .shellcheckrc com
# shebang de shell vai também ao linter do gate: ganha o tipo shell. O .go
# nunca vai. testdata/ só tira o .go (o go build e o lint não olham a pasta);
# o shell e o .shellcheckrc de lá contam como em qualquer pasta.
file_kind() { # <caminho> <modo novo>
  FILE_KIND=""
  if is_workflow "$1"; then
    FILE_KIND=workflow
  else
    case "$1" in
      *.go) [[ "/$1" == */testdata/* ]] || FILE_KIND=go; return 0 ;;
      .shellcheckrc | */.shellcheckrc) FILE_KIND=shellcheckrc ;;
    esac
  fi
  if is_shell_at "$MERGED" "$1" "$2"; then
    FILE_KIND+="${FILE_KIND:+ }shell"
  fi
  return 0
}

# Linhas novas que casam a regex e não casam a "a menos que" (se houver).
# Regex que o grep não compila (sai 2) deixa a tabela ilegível: sai 2.
matching_lines() { # <linhas> <regex> [<a menos que>]
  local out rc=0 kept=0
  out="$(printf '%s\n' "$1" | grep -a -E -i -e "$2" 2> /dev/null)" || rc=$?
  [ "$rc" -le 1 ] || incomplete "regex que o grep não lê: $(show "$2")"
  [ -n "${3:-}" ] || return "$rc"
  printf '%s\n' "$out" | grep -a -E -i -v -e "$3" > /dev/null 2>&1 || kept=$?
  [ "$kept" -le 1 ] || incomplete "regex que o grep não lê: $(show "$3")"
  [ "$rc" -eq 0 ] && [ "$kept" -eq 0 ]
}

# Começo de chave YAML numa linha: no começo (também depois de "- ") ou
# depois de { (que não é de ${{) ou , de um mapa em fluxo.
YAML_KEY_START="(^[ ]*(-[ ]+)?|(^|[^\${])\{[ ]*|,[ ]*)"
YAML_KEY_TRICK_RE="$YAML_KEY_START"'("[^:]*\\|[!&*]|\?([ ]|$)|<<[ ]*:)'
BASH_ENV_RE='(^|[^A-Za-z0-9_])(BASH_ENV|ENV)([^A-Za-z0-9_]|$)'

# Linhas novas de workflow que a tabela não pega por texto (D05-95).
check_workflow_lines() { # <caminho> <linhas>
  if [[ "$2" == *$'\t'* ]]; then
    refuse yaml-nao-suportado "$(show "$1") ganha TAB; o R3 não lê essa forma de YAML"
  fi
  if printf '%s\n' "$2" | grep -a -E -e "$YAML_KEY_TRICK_RE" > /dev/null; then
    refuse yaml-nao-suportado "$(show "$1") ganha chave com escape, tag, âncora, alias, ? ou <<; o R3 não lê essa forma de YAML"
  fi
  if printf '%s\n' "$2" | grep -a -E -e "$BASH_ENV_RE" > /dev/null; then
    refuse controle-desligado "$(show "$1") ganha BASH_ENV ou ENV (D05-95)"
  fi
}

# "a menos que" da diretiva shellcheck: "# shellcheck disable=<código> #
# <motivo>", com um código só da lista governance/shellcheck-allowed.txt e
# motivo não vazio. Lista vazia não livra nada; linha fora de "SC" e quatro
# dígitos deixa a lista ilegível (sai 2).
SHELLCHECK_ALLOWED_RE=""
shellcheck_allowed_re() {
  local line codes=""
  [ -z "$SHELLCHECK_ALLOWED_RE" ] || return 0
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in '' | '#'*) continue ;; esac
    [[ "$line" =~ ^SC[0-9]{4}$ ]] ||
      incomplete "governance/shellcheck-allowed.txt tem linha que não é código: $(show "$line")"
    codes+="${codes:+|}$line"
  done < "$GOV_DIR/shellcheck-allowed.txt"
  SHELLCHECK_ALLOWED_RE='^[[:space:]]*#[[:space:]]*shellcheck[[:space:]]+disable=('"${codes:-x^}"')[[:space:]]+#[[:space:]]*[^[:space:]]'
}

# Linha nova que desliga controle, pela tabela governance/disabling-lines.tsv.
# O "a menos que" @shellcheck-allowed é a lista do D05-07 (ADR 0017).
# Arquivo que vira shell no merge (shebang trocado, por exemplo) e não era
# shell na base: todas as linhas dele contam como novas para o tipo shell.
check_added_patterns() { # <caminho> <modo antigo> <modo novo>
  local p="$1" kinds lines shell_lines use k re what unless
  file_kind "$p" "$3"
  [ -n "$FILE_KIND" ] || return 0
  kinds=" $FILE_KIND "
  lines="$(patch_of "$p" | awk -v want=+ -f "$GOV_DIR/patch-lines.awk")"
  shell_lines="$lines"
  if [[ "$kinds" == *" shell "* ]] && ! is_shell_at "$BASE" "$p" "$2"; then
    shell_lines="$(blob_of "$MERGED" "$p" | LC_ALL=C tr -d '\000')"
  fi
  [[ "$kinds" != *" workflow "* ]] || check_workflow_lines "$p" "$lines"
  while IFS=$'\t' read -r k re what unless; do
    [[ "$kinds" == *" $k "* ]] || continue
    use="$lines"
    [ "$k" != shell ] || use="$shell_lines"
    if [ "$unless" = @shellcheck-allowed ]; then
      shellcheck_allowed_re
      unless="$SHELLCHECK_ALLOWED_RE"
    fi
    if matching_lines "$use" "$re" "$unless" > /dev/null; then
      refuse controle-desligado "$(show "$p") $what"
    fi
  done < "$GOV_DIR/disabling-lines.tsv"
}

# Passos (nome dado ao run_step) do scripts/gate.sh num commit, pelo
# governance/gate-steps.awk; vazio se o arquivo não existe.
gate_steps_at() { # <commit>
  blob_of "$1" scripts/gate.sh | LC_ALL=C awk -f "$GOV_DIR/gate-steps.awk"
}

# D05-94: o passo cujo nome some do gate.sh é controle desligado. O R3 só vê
# o nome escrito de cada passo; o resto fica com o R2 e a revisão do operador. Um
# gate.sh que o awk não lê, na base ou no merge, é recusado.
check_gate_steps() {
  local before after line
  local -A kept=()
  before="$(gate_steps_at "$BASE")"
  after="$(gate_steps_at "$MERGED")"
  gate_unsupported base "$before"
  gate_unsupported merge "$after"
  while IFS= read -r line; do
    [[ "$line" != 'n '* ]] || kept["${line#n }"]=1
  done <<< "$after"
  while IFS= read -r line; do
    [[ "$line" == 'n '* ]] && [ -z "${kept["${line#n }"]:-}" ] || continue
    kept["${line#n }"]=1
    refuse controle-desligado "scripts/gate.sh perde o passo '$(show "${line#n }")'"
  done <<< "$before"
}

# Primeira forma que o gate-steps.awk não lê, num lado da comparação.
gate_unsupported() { # <lado> <saída do awk>
  local line
  while IFS= read -r line; do
    [[ "$line" == 'u '* ]] || continue
    refuse gate-nao-suportado "scripts/gate.sh ($1): $(show "${line#u }"); o R3 não lê essa forma de shell"
    return 0
  done <<< "$2"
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
# Todo link com caminho de shell na árvore do merge, mudado ou não pelo PR:
# o gate passa ao linter o link .sh ou de scripts/hooks/, e o linter lê o
# alvo, que pode não ser shell para o R3 (um disable no alvo passaria).
check_shell_links() {
  local entry p
  git_ro ls-tree -r -z --full-tree "$MERGED" > "$TMP_DIR/tree" ||
    incomplete "git ls-tree falhou no merge"
  while IFS= read -r -d '' entry; do
    [[ "$entry" == "120000 "* ]] || continue
    p="${entry#*$'\t'}"
    is_shell_path "$p" || continue
    refuse link-de-shell "$(show "$p") é link com caminho de shell; o R3 não segue link"
  done < "$TMP_DIR/tree"
}

rule_controls() {
  local i p s
  adr_added && return 0
  rule_workflows
  check_shell_links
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
    [ "$p" != scripts/gate.sh ] || check_gate_steps
    if [[ "$p" =~ ^\.golangci\.ya?ml$ ]] && [ "$s" != D ]; then
      check_golangci "$p"
    fi
    [ "$s" = D ] || check_added_patterns "$p" "${RAW_OLDMODE[i]}" "${RAW_NEWMODE[i]}"
  done
}
