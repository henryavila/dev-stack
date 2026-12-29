#!/usr/bin/env bash
# Testes de comportamento de scripts/ai-hook.sh, o hook pós-edição do Claude
# Code (ADR 0013). Cada caso monta um repositório temporário com cópias do
# hook e dos dois verificadores, os de verdade, e passa o JSON pelo stdin.
set -uo pipefail
unset CDPATH

# shellcheck source=/dev/null # biblioteca dos testes do adversarial-review, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/adversarial-review_testlib.sh"

# Repositório com o hook, os verificadores e a origin/main no commit atual.
hook_repo() {
  new_repo
  cp "$SCRIPT_DIR/ai-hook.sh" "$SCRIPT_DIR/ai-context-lint.sh" "$REPO/scripts/"
  commit_base
  git -C "$REPO" update-ref refs/remotes/origin/main HEAD
}

# Roda <comando...> com <texto> no stdin e guarda código, stdout e stderr.
feed() { # <texto> <comando...>
  local errfile text=$1
  shift
  errfile="$(mktemp)"
  STATUS=0
  OUT="$("$@" 2> "$errfile" <<< "$text")" || STATUS=$?
  ERR="$(< "$errfile")"
  rm -f -- "$errfile"
}

payload() { # <caminho> [campo de tool_input]
  jq -n --arg p "$1" --arg k "${2:-file_path}" '{tool_name: "Edit", tool_input: {($k): $p}}'
}

run_hook() { # <caminho> [campo de tool_input]
  feed "$(payload "$@")" bash "$REPO/scripts/ai-hook.sh"
}

# Código 2 e, só no stderr, a linha do achado.
blocked() { # <começo da linha do achado>
  [[ "$STATUS" -eq 2 && -z "$OUT" && $'\n'"$ERR" == *$'\n'"$1"* ]] ||
    { echo "  quero achado '$1': $STATUS $OUT $ERR"; return 1; }
}

silent() {
  [[ "$STATUS" -eq 0 && -z "$OUT" && -z "$ERR" ]] || { echo "  quero silêncio: $STATUS $OUT $ERR"; return 1; }
}

# Código 1 e uma linha só no stderr, com <trecho>.
warned() { # <trecho>
  [[ "$STATUS" -eq 1 && -z "$OUT" && -n "$ERR" && "$ERR" != *$'\n'* && "$ERR" == *"$1"* ]] ||
    { echo "  quero aviso '$1': $STATUS $OUT $ERR"; return 1; }
}

BAD_GO=$'package p\n\nvar x = 1 //nolint\n'

# Um achado de cada verificador, e o caminho que vem em notebook_path.
case_achado() {
  hook_repo
  put p/a.go <<< "$BAD_GO"
  run_hook "$REPO/p/a.go"
  blocked "p/a.go: [AR-2] linha 3: " || return 1
  run_hook "$REPO/p/a.go" notebook_path
  blocked "p/a.go: [AR-2] linha 3: " || return 1
  put .ai/memory/solta.md <<< "texto"
  run_hook "$REPO/.ai/memory/solta.md"
  blocked ".ai/memory/solta.md: [CTX-1] linha 1: "
}

# Só o arquivo editado conta: o achado de outro arquivo não aparece.
case_limpo() {
  hook_repo
  put p/a.go <<< "$BAD_GO"
  put p/b.go <<< "package p"
  run_hook "$REPO/p/b.go"
  silent
}

case_espaco() {
  hook_repo
  put "com espaço/a b.go" <<< "$BAD_GO"
  run_hook "$REPO/com espaço/a b.go"
  blocked "com espaço/a b.go: [AR-2] linha 3: "
}

case_json_invalido() {
  local json
  hook_repo
  for json in 'isto não é json' '{"tool_input":' '' '{}' '[]' '{"tool_input":{"file_path":7}}' \
    '{"tool_input":{"file_path":""}}'; do
    feed "$json" bash "$REPO/scripts/ai-hook.sh"
    warned "JSON" || { echo "  json: $json"; return 1; }
  done
}

# De fora sai 0 mesmo sem base para o diff; pasta vizinha com o nome do
# repositório como prefixo também é de fora.
case_fora() {
  local other
  hook_repo
  git -C "$REPO" update-ref -d refs/remotes/origin/main
  other="$(mktemp -d)"
  TMPDIRS+=("$other" "$REPO-vizinho")
  mkdir "$REPO-vizinho"
  printf '%s' "$BAD_GO" > "$other/a.go"
  printf '%s' "$BAD_GO" > "$REPO-vizinho/a.go"
  run_hook "$other/a.go"
  silent || return 1
  run_hook "$REPO-vizinho/a.go"
  silent || return 1
  # O repositório alcançado por link é o repositório: sem base, avisa.
  put p/a.go <<< "$BAD_GO"
  ln -s "$REPO" "$other/link"
  run_hook "$other/link/p/a.go"
  warned "adversarial-review.sh"
}

case_nao_verificado() {
  local bin tool
  hook_repo
  put p/a.go <<< "$BAD_GO"
  # PATH sem jq, só com o que o hook usa antes dele.
  bin="$(mktemp -d)"
  TMPDIRS+=("$bin")
  for tool in bash dirname; do ln -s "$(command -v "$tool")" "$bin/$tool"; done
  feed "$(payload "$REPO/p/a.go")" env PATH="$bin" bash "$REPO/scripts/ai-hook.sh"
  warned "jq ausente" || return 1
  # Verificador que quebra com 1 e sem achado não é achado.
  printf 'echo quebrou >&2\necho de novo >&2\nexit 1\n' > "$REPO/scripts/ai-context-lint.sh"
  run_hook "$REPO/p/b.go"
  warned "ai-context-lint.sh" || return 1
  rm "$REPO/scripts/ai-context-lint.sh"
  run_hook "$REPO/p/b.go"
  warned "ai-context-lint.sh" || return 1
  # Um não verificou e o outro achou: o achado vence e os dois aparecem.
  run_hook "$REPO/p/a.go"
  blocked "p/a.go: [AR-2] linha 3: " && [[ "$ERR" == *"não verificado: ai-context-lint.sh"* ]]
}

# Um link do repositório que aponta para fora é do repositório: é conferido
# (sem base, o verificador avisa).
case_link_para_fora() {
  local other
  hook_repo
  git -C "$REPO" update-ref -d refs/remotes/origin/main
  other="$(mktemp -d)"
  TMPDIRS+=("$other")
  printf '%s' "$BAD_GO" > "$other/a.go"
  mkdir "$REPO/p"
  ln -s "$other/a.go" "$REPO/p/link.go"
  run_hook "$REPO/p/link.go"
  warned "adversarial-review.sh"
}

# O nome que começa por - é arquivo, não opção do verificador.
case_nome_com_traco() {
  hook_repo
  put ./-a.go <<< "$BAD_GO"
  cd -- "$REPO" || return 1
  run_hook -a.go
  cd -- "$SCRIPT_DIR" || return 1
  blocked "-a.go: [AR-2] linha 3: "
}

# Sem realpath, ou com um que falha, não dá para saber de onde é o arquivo.
case_realpath() {
  local bin tool
  hook_repo
  put p/a.go <<< "$BAD_GO"
  bin="$(mktemp -d)"
  TMPDIRS+=("$bin")
  for tool in bash dirname jq; do ln -s "$(command -v "$tool")" "$bin/$tool"; done
  feed "$(payload "$REPO/p/a.go")" env PATH="$bin" bash "$REPO/scripts/ai-hook.sh"
  [[ "$STATUS" -eq 1 && -z "$OUT" && "$ERR" == *"ai-hook: não verificado: caminho ilegível: $REPO/p/a.go" ]] ||
    { echo "  ausente: $STATUS $OUT $ERR"; return 1; }
  printf '#!/bin/sh\nexit 1\n' > "$bin/realpath"
  chmod +x "$bin/realpath"
  feed "$(payload "$REPO/p/a.go")" env PATH="$bin" bash "$REPO/scripts/ai-hook.sh"
  warned "caminho ilegível"
}

# O comando do settings.json, como o Claude Code o roda: pelo shell, com o
# CLAUDE_PROJECT_DIR no ambiente, aqui com espaço no caminho.
case_settings() {
  local settings="$SCRIPT_DIR/../.claude/settings.json" command link
  jq -e 'keys == ["hooks"] and (.hooks | keys) == ["PostToolUse"] and
    (.hooks.PostToolUse | length) == 1 and
    .hooks.PostToolUse[0].matcher == "Edit|Write|MultiEdit|NotebookEdit" and
    (.hooks.PostToolUse[0].hooks | length) == 1 and
    .hooks.PostToolUse[0].hooks[0].type == "command" and
    .hooks.PostToolUse[0].hooks[0].timeout == 30' "$settings" > /dev/null || return 1
  command="$(jq -er '.hooks.PostToolUse[0].hooks[0].command' "$settings")" || return 1
  hook_repo
  put p/a.go <<< "$BAD_GO"
  link="$(mktemp -d)"
  TMPDIRS+=("$link")
  ln -s "$REPO" "$link/com espaço"
  feed "$(payload "$REPO/p/a.go")" env CLAUDE_PROJECT_DIR="$link/com espaço" bash -c "$command"
  blocked "p/a.go: [AR-2] linha 3: "
}

case_achado; report "achado sai 2 com o texto no stderr" $?
case_limpo; report "arquivo limpo sai 0 sem saída" $?
case_espaco; report "caminho com espaço" $?
case_json_invalido; report "JSON inválido ou sem caminho sai 1" $?
case_fora; report "arquivo de fora do repositório sai 0" $?
case_nao_verificado; report "jq ausente ou verificador que não verifica sai 1" $?
case_settings; report "o comando do settings.json chama o hook" $?
case_link_para_fora; report "link do repositório que aponta para fora é conferido" $?
case_nome_com_traco; report "nome que começa por - não vira opção" $?
case_realpath; report "realpath ausente ou que falha sai 1" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
