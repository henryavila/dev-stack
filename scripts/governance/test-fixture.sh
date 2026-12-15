#!/usr/bin/env bash
# Fixture dos testes de scripts/check-governance.sh, carregada pelos
# scripts/check-governance*_test.sh: repositório git em mktemp -d com um
# commit base e um PR por cima (branch pr), chaves ssh de teste e a captura
# da saída.

# A fixture não herda config do usuário nem do sistema (assinatura, hooks).
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=fixture GIT_AUTHOR_EMAIL=fixture@example.invalid
export GIT_COMMITTER_NAME=fixture GIT_COMMITTER_EMAIL=fixture@example.invalid

REPO="" BASE="" HEAD="" OUT="" ERR="" STATUS=0 FAILED=0

# Uma raiz por suíte, criada aqui (fora de subshell) e apagada pelo trap.
# O new_tmp cria subpastas nela e pode ser chamado dentro de $(...): nada
# depende de estado que o subshell perderia.
SUITE_TMP="$(mktemp -d)"
trap 'rm -rf "$SUITE_TMP"' EXIT
# Sem o core.excludesFile padrão ($XDG_CONFIG_HOME/git/ignore) do usuário:
# um .opencode/ ignorado lá sumiria do commit da fixture.
export XDG_CONFIG_HOME="$SUITE_TMP"

new_tmp() {
  mktemp -d "$SUITE_TMP/d.XXXXXX"
}

# Chaves ssh de teste: a do operador vai no allowed_signers do base.
KEYS="$(new_tmp)"
ssh-keygen -q -t ed25519 -N '' -C operador -f "$KEYS/operador"
ssh-keygen -q -t ed25519 -N '' -C intrusa -f "$KEYS/intrusa"

# Grava um arquivo da fixture: $1 caminho, o resto são as linhas.
w() {
  mkdir -p "$(dirname "$REPO/$1")"
  printf '%s\n' "${@:2}" > "$REPO/$1"
}

signer_line() {
  printf '%s@example.invalid namespaces="git" %s' "$1" "$(cat "$KEYS/$1.pub")"
}

# Base com workflows, gate, hook, lint, domain, regra, ADR e memória. Com
# --no-signers, o base não tem .github/allowed_signers.
new_fixture() {
  REPO="$(new_tmp)/repo"
  git init -q -b main "$REPO"
  [ "${1:-}" = --no-signers ] || w .github/allowed_signers "$(signer_line operador)"
  w .github/workflows/ci.yml 'name: ci' 'on: [pull_request]' 'jobs:' \
    '  test:' '    runs-on: ubuntu-latest' '    steps:' '      - run: bash scripts/gate.sh' \
    '  lint:' '    name: lint' '    runs-on: ubuntu-latest' '    steps:' '      - run: echo lint'
  w .github/workflows/governance.yml 'name: governance' 'on: pull_request_target' 'jobs:' \
    '  governance-verifier:' '    name: governance-verifier' '    runs-on: ubuntu-latest' \
    '    steps:' '      - run: echo ok'
  base_gate
  w scripts/util.sh '#!/usr/bin/env bash' 'echo util'
  w scripts/hooks/pre-push '#!/usr/bin/env bash' 'bash scripts/gate.sh'
  chmod +x "$REPO/scripts/hooks/pre-push"
  w .golangci.yml 'version: "2"' 'linters:' '  default: standard' '  exclusions:' \
    '    rules:' '      - path: x_test.go' '        linters: [dupl]' 'formatters:' '  enable: [gofmt]'
  w go.mod 'module example.invalid/devstack' '' 'go 1.27'
  w internal/domain/unit.go 'package domain'
  w internal/app/app.go 'package app' '' 'func Run() {}'
  w cmd/devstack/main.go 'package main' '' 'func main() {}'
  w .claude/rules/keeping-rules-current.md '# regra'
  w docs/adr/0001-inicial.md '# ADR 1'
  w .ai/memory/MEMORY.md '# Memória' '- [x](x.md)'
  w .ai/memory/x.md '# x'
  w README.md '# fixture'
  git -C "$REPO" add -A
  git -C "$REPO" commit -q -m base
  BASE="$(git -C "$REPO" rev-parse HEAD)"
  git -C "$REPO" switch -q -c pr
  HEAD="$BASE"
}

# gate.sh da base: passos pelo run_step, com nomes de laço sobre um array
# literal (check-a.sh, check-b.sh) e sobre palavras (lint linux, lint darwin).
base_gate() {
  mkdir -p "$REPO/scripts"
  cat > "$REPO/scripts/gate.sh" << 'EOF'
#!/usr/bin/env bash
set -euo pipefail
run_step() { # <nome> <comando...>
  shift
  "$@"
}
CHECKS=(check-a.sh check-b.sh)
for c in "${CHECKS[@]}"; do
  run_step "$c" bash "scripts/$c"
done
run_step "go test" go test ./...
for goos in linux darwin; do
  run_step "lint $goos" golangci-lint run
done
EOF
}

pr_commit() {
  git -C "$REPO" add -A
  git -C "$REPO" commit -q --allow-empty -m "${1:-pr}"
  HEAD="$(git -C "$REPO" rev-parse HEAD)"
}

# Aprovação: commit vazio assinado no topo com a chave $1.
sign() {
  git -C "$REPO" -c gpg.format=ssh -c user.signingkey="$KEYS/$1" \
    commit -q -S --allow-empty -m aprovado
  HEAD="$(git -C "$REPO" rev-parse HEAD)"
}

add_adr() {
  w docs/adr/0002-decisao.md '# ADR 2'
}

run_raw() {
  local err_file
  err_file="$(new_tmp)/err"
  STATUS=0
  OUT="$("$@" 2> "$err_file")" || STATUS=$?
  ERR="$(< "$err_file")"
}

run_gov() {
  run_raw bash "$CHECK" --repo "$REPO" --base "$BASE" --head "$HEAD"
}

run_gov_event() { # <arquivo do evento>
  run_raw bash "$CHECK" --repo "$REPO" --base "$BASE" --head "$HEAD" --event "$1"
}

has_reason() {
  [[ $'\n'"$OUT" == *$'\n'"$1: "* ]]
}

# expect <código> [motivo que precisa aparecer] [motivo que não pode aparecer]
expect() {
  [ "$STATUS" -eq "$1" ] || return 1
  if [ -n "${2:-}" ]; then has_reason "$2" || return 1; fi
  if [ -n "${3:-}" ]; then ! has_reason "$3" || return 1; fi
  return 0
}

report() {
  if [ "$2" -eq 0 ]; then
    echo "ok $1"
  else
    echo "FAIL $1 (código $STATUS)"
    printf '  | %s\n' "$OUT" "$ERR"
    FAILED=$((FAILED + 1))
  fi
}

# git no repositório da fixture.
g() { git -C "$REPO" "$@"; }

# $1: edição do ci.yml (sed) que desliga um controle.
r3_workflow() {
  new_fixture
  sed -i "$1" "$REPO/.github/workflows/ci.yml"
  pr_commit
  sign operador
  run_gov
  expect 1 controle-desligado || return 1
  add_adr
  pr_commit
  sign operador
  run_gov
  expect 0
}

# Fim da suíte: 1 se algum caso falhou.
finish() {
  [ "$FAILED" -eq 0 ] || exit 1
  exit 0
}

event_file() { # <repo do head> <repo da base>
  local f
  f="$(new_tmp)/event.json"
  printf '{"pull_request":{"head":{"repo":{"full_name":"%s"}},"base":{"repo":{"full_name":"%s"}}}}\n' \
    "$1" "$2" > "$f"
  printf '%s' "$f"
}
