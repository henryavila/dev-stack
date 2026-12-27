#!/usr/bin/env bash
# Testes do scripts/ai-context-lint.sh (CTX-1 a CTX-5; ADR 0013). Cada caso
# monta um repositório limpo em mktemp -d, com uma cópia do verificador, e
# estraga uma coisa só.
set -uo pipefail
unset CDPATH
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE GIT_COMMON_DIR

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
CHECK="$SCRIPT_DIR/ai-context-lint.sh"
REPO=""
OUT=""
ERR=""
STATUS=0
FAILED=0
TMPDIRS=()

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    chmod -R u+rwX -- "$d" 2>/dev/null
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Grava o stdin em <arquivo> do repositório.
put() { # <arquivo>
  mkdir -p "$REPO/$(dirname "$1")"
  cat > "$REPO/$1"
}

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts"
  cp "$CHECK" "$REPO/scripts/"
  put CLAUDE.md <<< "Ver [agentes](AGENTS.md)."
  put AGENTS.md <<< "Ver [claude](CLAUDE.md)."
  put .claude/rules/keeping-rules-current.md <<< "# Sempre"
  put .claude/rules/go.md <<'EOF'
---
paths:
  - "internal/**"
---
# Go
EOF
  put .ai/memory/MEMORY.md <<< "- [Status](devstack-status.md)"
  put .ai/memory/devstack-status.md <<< "# Status"
}

# Grava <n> linhas "x" em <arquivo>, depois da linha <primeira>.
put_lines() { # <arquivo> <primeira> <total>
  local i
  {
    printf '%s\n' "$2"
    for ((i = 1; i < $3; i++)); do echo x; done
  } | put "$1"
}

run_check() {
  local errfile
  errfile="$(mktemp)"
  STATUS=0
  OUT="$(cd "$REPO" && bash scripts/ai-context-lint.sh "$@" 2> "$errfile")" || STATUS=$?
  ERR="$(<"$errfile")"
  rm -f -- "$errfile"
}

# Confere o código e os achados ("arquivo: [id] linha N", em ordem).
expect() { # <código> <achado...>
  local code=$1 want="" a got
  shift
  for a in "$@"; do
    want+="$a"$'\n'
  done
  [[ "$STATUS" -eq "$code" ]] || { echo "  código $STATUS, quero $code: $OUT $ERR"; return 1; }
  got="$(sed -E 's/^([^:]+: \[CTX-[0-9]\] linha [0-9]+):.*/\1/' <<< "$OUT")"
  [[ "$got" == "${want%$'\n'}" ]] ||
    { printf '  saída:\n%s\n  quero:\n%s\n' "$OUT" "$want"; return 1; }
}

case_limpo() {
  new_repo
  run_check
  expect 0
}

case_ctx1() {
  new_repo
  put .ai/memory/orfa.md <<< "o nome orfa.md solto não é ponteiro"
  put .ai/memory/sub/funda.md <<< "x"
  put ".ai/memory/com espaco.md" <<< "x"
  put .ai/memory/MEMORY.md <<'EOF'
- [Status](./devstack-status.md#agora)
- [Espaço](com%20espaco.md)
orfa.md e `[x](orfa.md)`
EOF
  # O achado vale para o arquivo já no índice, não só para o não rastreado.
  git -C "$REPO" add -A
  run_check
  expect 1 ".ai/memory/orfa.md: [CTX-1] linha 1" ".ai/memory/sub/funda.md: [CTX-1] linha 1"
}

case_ctx2() {
  new_repo
  put_lines .ai/memory/MEMORY.md "- [Status](devstack-status.md)" 120
  run_check
  expect 0 || return 1
  put_lines .ai/memory/MEMORY.md "- [Status](devstack-status.md)" 121
  run_check
  expect 1 ".ai/memory/MEMORY.md: [CTX-2] linha 121"
}

case_ctx3() {
  new_repo
  put_lines .ai/memory/devstack-status.md "# Status" 30
  run_check
  expect 0 || return 1
  put_lines .ai/memory/devstack-status.md "# Status" 31
  run_check
  expect 1 ".ai/memory/devstack-status.md: [CTX-3] linha 31" || return 1
  # Sem a quebra no fim, a última linha também conta.
  printf '%s' "$(<"$REPO/.ai/memory/devstack-status.md")" > "$REPO/.ai/memory/devstack-status.md"
  run_check
  expect 1 ".ai/memory/devstack-status.md: [CTX-3] linha 31"
}

# Sem paths: no frontmatter é achado; a lista ALWAYS_ON livra só o caminho
# exato em .claude/rules/.
case_ctx4() {
  new_repo
  printf -- '---\r\npaths:\r\n  - "a"\r\n---\r\n' | put .claude/rules/crlf.md
  put .claude/rules/corpo.md <<'EOF'
# Sem frontmatter
paths:
EOF
  put .claude/rules/aberto.md <<'EOF'
---
paths:
EOF
  put .claude/rules/sub/keeping-rules-current.md <<'EOF'
---
description: x
---
paths:
EOF
  run_check
  expect 1 ".claude/rules/aberto.md: [CTX-4] linha 1" ".claude/rules/corpo.md: [CTX-4] linha 1" \
    ".claude/rules/sub/keeping-rules-current.md: [CTX-4] linha 1"
}

case_ctx5() {
  new_repo
  put docs/a.md <<< "x"
  put "docs/com espaco.md" <<< "x"
  put CLAUDE.md <<'EOF'
[ok](docs/a.md#secao) [dir](docs/) [ancora](#aqui) [url](https://example.invalid/x.md)
[mail](mailto:a@example.invalid) [abs](/nao/existe) [titulo](docs/a.md "t")
[ang](<docs/com espaco.md>) [pct](docs/com%20espaco.md)
`[cr](morto-a.md)` e ``um ` dentro [x](morto-b.md)``
`span que
[continua](morto-c.md)` aqui

```sh
[cerca](morto-d.md)
```
texto

    [indentado](morto-f.md)

- item
  ~~~~
  [cerca no item](morto-e.md)
  ~~~
  ~~~~

[`nome`](morto1.md) e
![img](morto2.png#x)

[ref]: morto3.md
- item

    [continuação do item](morto4.md)

colchete escapado [x\](nao-e-link.md)
EOF
  run_check
  expect 1 "CLAUDE.md: [CTX-5] linha 21" "CLAUDE.md: [CTX-5] linha 22" \
    "CLAUDE.md: [CTX-5] linha 24" "CLAUDE.md: [CTX-5] linha 27"
}

# O link é relativo à pasta do arquivo, em toda a camada.
case_ctx5_camada() {
  local fora
  new_repo
  # Existe na máquina, mas fora da raiz: o link é achado.
  fora="$(mktemp "$REPO.fora.XXXXXX")"
  TMPDIRS+=("$fora")
  put .claude/rules/go.md <<'EOF'
---
paths:
  - "x"
---
[certo](../../CLAUDE.md) [errado](CLAUDE.md)
EOF
  printf '[x](nao.md)\n[f](../%s)\n' "${fora##*/}" | put AGENTS.md
  put .ai/memory/devstack-status.md <<< "[x](../nao.md)"
  run_check
  expect 1 ".ai/memory/devstack-status.md: [CTX-5] linha 1" ".claude/rules/go.md: [CTX-5] linha 5" \
    "AGENTS.md: [CTX-5] linha 1" "AGENTS.md: [CTX-5] linha 2"
}

# Com arquivos, só roda se algum for da camada, e aí confere a camada toda.
case_argumentos() {
  local f
  new_repo
  put AGENTS.md <<< "[x](nao.md)"
  put docs/a.md <<< "x"
  run_check docs/a.md scripts/ai-context-lint.sh /etc/hosts ../CLAUDE.md docs/CLAUDE.md
  [[ "$STATUS" -eq 0 && -z "$OUT" && -z "$ERR" ]] || { echo "  fora da camada: $STATUS $OUT $ERR"; return 1; }
  run_check --json docs/a.md
  [[ "$STATUS" -eq 0 && -z "$OUT" ]] || { echo "  fora da camada com --json: $STATUS $OUT"; return 1; }
  for f in CLAUDE.md "$REPO/CLAUDE.md" ./.claude/rules/apagada.md .ai/memory/sumiu/x.md docs/../AGENTS.md; do
    run_check docs/a.md "$f"
    expect 1 "AGENTS.md: [CTX-5] linha 1" || { echo "  argumento $f"; return 1; }
  done
  run_check --outra
  [[ "$STATUS" -eq 2 && "$ERR" == *uso* ]] || { echo "  opção desconhecida: $STATUS $ERR"; return 1; }
}

# O repositório alcançado por link, com o argumento numa pasta apagada ou
# ilegível: continua sendo da camada.
case_por_link() {
  local atalho
  new_repo
  atalho="$REPO.atalho"
  ln -s "$REPO" "$atalho"
  TMPDIRS+=("$atalho")
  put AGENTS.md <<< "[x](nao.md)"
  run_check "$atalho/.claude/rules/sumiu/fundo/a.md"
  expect 1 "AGENTS.md: [CTX-5] linha 1" || return 1
  chmod 000 "$REPO/.claude/rules"
  # Para root o modo não vale.
  [[ ! -r "$REPO/.claude/rules" ]] || return 0
  run_check "$atalho/.claude/rules/go.md"
  [[ "$STATUS" -eq 2 && "$ERR" == *ilegível* ]] || { echo "  ilegível por link: $STATUS $OUT $ERR"; return 1; }
}

case_json() {
  new_repo
  run_check --json
  { [[ "$STATUS" -eq 0 ]] && jq -e '.schema == 1 and .exit == 0 and (.items | length) == 1 and .items[0].state == "ok" and
      .items[0].id == "ai-context-lint"' \
    <<< "$OUT" > /dev/null; } || { echo "  json limpo: $STATUS $OUT"; return 1; }
  put AGENTS.md <<< '[x](a"b.md)'
  put .ai/memory/orfa.md <<< "x"
  run_check --json
  { [[ "$STATUS" -eq 1 ]] && jq -e '.schema == 1 and .exit == 1 and
      [.items[].id] == ["CTX-1:.ai/memory/orfa.md:1", "CTX-5:AGENTS.md:1"] and
      all(.items[]; .state == "fail") and (.items[1].detail | contains("a\"b.md"))' \
    <<< "$OUT" > /dev/null; } || { echo "  json com achado: $STATUS $OUT"; return 1; }
}

# Espera o código 2: aviso no stderr sem --json, item unverified com ele.
expect_unverified() {
  run_check
  [[ "$STATUS" -eq 2 && -z "$OUT" && -n "$ERR" ]] || { echo "  texto: $STATUS $OUT $ERR"; return 1; }
  run_check --json
  { [[ "$STATUS" -eq 2 ]] && jq -e '.schema == 1 and .exit == 2 and (.items | length) == 1 and
      .items[0].state == "unverified" and .items[0].id == "ai-context-lint"' <<< "$OUT" > /dev/null; } || { echo "  json: $STATUS $OUT"; return 1; }
}

case_ilegivel() {
  local alvo
  for alvo in AGENTS.md .ai/memory/MEMORY.md .claude/rules; do
    new_repo
    chmod 000 "$REPO/$alvo"
    # Para root o modo não vale; o link morto abaixo cobre esse caso.
    [[ -r "$REPO/$alvo" ]] && continue
    expect_unverified || { echo "  $alvo"; return 1; }
  done
  new_repo
  ln -sf nao-existe "$REPO/AGENTS.md"
  expect_unverified
}

case_fora_de_git() {
  new_repo
  rm -rf -- "$REPO/.git"
  expect_unverified || return 1
  # Numa subpasta de outro repositório, a raiz do script não é a do git.
  new_repo
  mkdir "$REPO/sub"
  mv "$REPO/scripts" "$REPO/sub/"
  REPO="$REPO/sub" expect_unverified
}

case_sem_jq() {
  local bin t
  new_repo
  bin="$(mktemp -d)"
  TMPDIRS+=("$bin")
  for t in bash git awk mktemp rm cat dirname sort; do
    ln -s "$(command -v "$t")" "$bin/$t"
  done
  STATUS=0
  OUT="$(cd "$REPO" && PATH="$bin" bash scripts/ai-context-lint.sh --json 2>&1)" || STATUS=$?
  [[ "$STATUS" -eq 2 && "$OUT" == *jq* ]] || { echo "  $STATUS $OUT"; return 1; }
}

case_stdout() {
  local args
  new_repo
  put AGENTS.md <<< "[x](nao.md)"
  for args in "" --json; do
    STATUS=0
    (cd "$REPO" && bash scripts/ai-context-lint.sh ${args:+"$args"} > /dev/full 2> /dev/null) || STATUS=$?
    [[ "$STATUS" -eq 2 ]] || { echo "  stdout cheio $args: $STATUS"; return 1; }
  done
}

case_repositorio() {
  local out status=0
  out="$(bash "$CHECK" 2>&1)" || status=$?
  [[ "$status" -eq 0 ]] || { printf '  código %s:\n%s\n' "$status" "$out"; return 1; }
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_limpo; report "repositório limpo sai 0" $?
case_ctx1; report "CTX-1 memória órfã" $?
case_ctx2; report "CTX-2 índice: 120 passa, 121 é achado" $?
case_ctx3; report "CTX-3 status: 30 passa, 31 é achado" $?
case_ctx4; report "CTX-4 regra sem paths fora de ALWAYS_ON" $?
case_ctx5; report "CTX-5 link morto, âncora, URL e código" $?
case_ctx5_camada; report "CTX-5 em toda a camada, relativo ao arquivo" $?
case_argumentos; report "arquivo fora da camada sai 0 sem saída" $?
case_por_link; report "repositório por link: pasta apagada ou ilegível" $?
case_json; report "--json em schema 1" $?
case_ilegivel; report "arquivo ilegível sai 2" $?
case_fora_de_git; report "fora de git sai 2" $?
case_sem_jq; report "jq ausente sai 2" $?
case_stdout; report "stdout cheio sai 2" $?
case_repositorio; report "o próprio repositório sai 0" $?

if [[ "$FAILED" -ne 0 ]]; then
  exit 1
fi
exit 0
