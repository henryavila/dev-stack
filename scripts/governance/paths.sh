#!/usr/bin/env bash
# Caminhos de governança (R2) e estrutura nova (R5) do check-governance.sh.
# Biblioteca carregada por ele (código da main); só define constantes e
# funções e usa o estado dele (BASE, RAW_*, git_ro, refuse, show, adr_added).

# Caminhos de governança (escopo v2, "Governança protegida (AP-9)"). Prefixo
# terminado em / vale para a pasta; o resto é caminho exato. .golangci.* vale
# para qualquer formato da config de lint. GOV_NAMES (arquivo) e GOV_DIRS
# (pasta) valem em qualquer nível: são instrução e configuração de agente
# (Claude, opencode, Codex, Gemini, Cursor, Windsurf; o Copilot lê de
# .github/) e configs que mudam o que as ferramentas veem. .ai/memory/ entra
# inteira (ADR 0017, D05-06): o harness carrega a memória em toda sessão.
# gatelint/ entra inteira (ADR 0024): é o analisador do gate, e mudar a
# análise é mudar o gate.
GOV_PATHS=(.github/ scripts/ gatelint/ .golangci.yml .mcp.json docs/adr/ docs/consumers.md
  .ai/memory/)
GOV_NAMES=(CLAUDE.md AGENTS.md CLAUDE.local.md GEMINI.md opencode.json opencode.jsonc
  .cursorrules .windsurfrules .shellcheckrc .gitattributes)
GOV_DIRS=(.claude .opencode .codex .gemini .cursor)
GOV_GOLANGCI_RE='^\.golangci\.[^/]+$'

# Sem caixa: num checkout de Windows ou Mac, Scripts/ e CLAUDE.MD são os
# mesmos arquivos.
is_gov_path() {
  local p="${1,,}" g
  [[ "$p" =~ $GOV_GOLANGCI_RE ]] && return 0
  for g in "${GOV_NAMES[@],,}"; do
    [ "${p##*/}" = "$g" ] && return 0
  done
  for g in "${GOV_DIRS[@],,}"; do
    [[ "/$p" == */"$g"/* ]] && return 0
  done
  for g in "${GOV_PATHS[@],,}"; do
    case "$g" in
      # A entrada com o nome exato, sem a barra (symlink, gitlink ou
      # arquivo no lugar da pasta), também conta.
      */) [[ "$p" == "$g"* || "$p" == "${g%/}" ]] && return 0 ;;
      *) [ "$p" = "$g" ] && return 0 ;;
    esac
  done
  return 1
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
# go ignora (_x, .x, também no nome do arquivo). testdata/ não conta aqui: o
# go só a vê quando alguém a importa, e aí ela vira pacote do grafo, que o
# passo "pacotes permitidos" do gate acusa por não estar em
# scripts/gate-packages.txt (ADR 0002, D05-28).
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
