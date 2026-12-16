#!/usr/bin/env bash
# Testes do scripts/check-shell-lints.sh (L-EVAL, L-GREPQ, L-AP13 e L-TXT de
# shell; ADR 0024). Cada caso monta um repositório em mktemp -d com uma
# cópia do verificador e dos auxiliares dele, escreve os arquivos e
# confere os achados e o código. O texto que viola fica em heredoc: para o
# verificador, corpo de heredoc é dado, e este arquivo passa nele.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
CHECK="$SCRIPT_DIR/check-shell-lints.sh"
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
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

new_repo() {
  REPO="$(mktemp -d)"
  TMPDIRS+=("$REPO")
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts/shell" "$REPO/scripts/shell-lints"
  cp "$CHECK" "$REPO/scripts/"
  cp "$SCRIPT_DIR/shell/shebang.sh" "$REPO/scripts/shell/"
  cp "$SCRIPT_DIR/shell-lints/rules.awk" "$REPO/scripts/shell-lints/"
}

# Grava o stdin em <arquivo> do repositório e o rastreia.
put() { # <arquivo>
  mkdir -p "$REPO/$(dirname "$1")"
  cat > "$REPO/$1"
  git -C "$REPO" add -- "$1"
}

run_check() {
  local errfile
  errfile="$(mktemp)"
  STATUS=0
  OUT="$(cd "$REPO" && bash scripts/check-shell-lints.sh "$@" 2> "$errfile")" || STATUS=$?
  ERR="$(<"$errfile")"
  rm -f -- "$errfile"
}

# Roda o verificador com o stdout em <destino> (ex.: /dev/full): a saída não
# cabe, então nada garante que verificou e o código tem de ser 2.
run_check_stdout() { # <destino> [argumento...]
  local dest=$1 errfile
  shift
  errfile="$(mktemp)"
  STATUS=0
  (cd "$REPO" && bash scripts/check-shell-lints.sh "$@" > "$dest" 2> "$errfile") || STATUS=$?
  ERR="$(<"$errfile")"
  rm -f -- "$errfile"
}

# Confere o código e os achados (linhas "arquivo:linha: [id]", em ordem).
expect() { # <código> <achado...>
  local code=$1 want="" a
  shift
  for a in "$@"; do
    want+="$a"$'\n'
  done
  want+="total: $# achado(s)"
  [[ "$STATUS" -eq "$code" ]] || { echo "  código $STATUS, quero $code: $OUT $ERR"; return 1; }
  [[ "$(sed -E 's/^([^ ]+ \[L-[A-Z0-9]+\]).*/\1/' <<< "$OUT")" == "$want" ]] ||
    { printf '  saída:\n%s\n  quero:\n%s\n' "$OUT" "$want"; return 1; }
}

case_eval() {
  new_repo
  put a.sh <<'EOF'
eval "$x"
y="$(eval x)"
builtin eval x
command eval x
x=eval; echo "eval" 'eval'; my_eval; evaluate; ${eval:-}; a.eval
# eval no comentário
cat <<'FIM'
eval no corpo de heredoc
FIM
z='
eval numa aspa de várias linhas
'; eval z
e\
val true
e\
cho ok
EOF
  run_check
  expect 1 "a.sh:1: [L-EVAL]" "a.sh:2: [L-EVAL]" "a.sh:3: [L-EVAL]" "a.sh:4: [L-EVAL]" "a.sh:12: [L-EVAL]" "a.sh:14: [L-EVAL]"
}

case_grepq() {
  new_repo
  put b.sh <<'EOF'
a | grep -q x
a | grep -qs x
a | grep -Eq x
a | grep -E -q x
a |& grep --quiet x
a | egrep --silent x
out="$(a | command grep -q x)"
grep -q x arquivo
a | grep x
a | grep -- -q
a | grep 'x -q'
a | grep -e -q x
printf x |
  grep -q x
printf x | \
  grep -q x
printf x |
  grep x
EOF
  run_check
  expect 1 "b.sh:1: [L-GREPQ]" "b.sh:2: [L-GREPQ]" "b.sh:3: [L-GREPQ]" "b.sh:4: [L-GREPQ]" \
    "b.sh:5: [L-GREPQ]" "b.sh:6: [L-GREPQ]" "b.sh:7: [L-GREPQ]" "b.sh:12: [L-GREPQ]" \
    "b.sh:14: [L-GREPQ]" "b.sh:16: [L-GREPQ]"
}

case_tee() {
  new_repo
  put c.sh <<'EOF'
a | tee f
a |& tee -a f
tee f < x
a | teepee
echo "a | tee f"
EOF
  run_check
  expect 1 "c.sh:1: [L-AP13]" "c.sh:2: [L-AP13]"
}

# Só em *_test.sh, e só nos arquivos do grep: o padrão e o redirecionamento
# não contam.
case_txt() {
  local body
  body="$(
    cat <<'EOF'
grep -n foo scripts/gate.sh
grep -q x "$DIR/a.sh"
grep x scripts/hooks/pre-commit
grep -q 'scripts/a.sh' "$ERR"
grep -v x "$P" > saida.sh
grep -e a.sh -- "$F"
a | grep x
grep -c x "$LOG" && grep -l y b.sh
EOF
  )"
  new_repo
  put scripts/x_test.sh <<< "$body"
  put scripts/x.sh <<< "$body"
  put scripts/x_testlib.sh <<< "$body"
  run_check
  expect 1 "scripts/x_test.sh:1: [L-TXT]" "scripts/x_test.sh:2: [L-TXT]" \
    "scripts/x_test.sh:3: [L-TXT]" "scripts/x_test.sh:8: [L-TXT]"
}

# O contrato de códigos do gate: sem argumentos; argumento extra é erro (2).
case_argumento() {
  new_repo
  printf 'echo ok\n' | put a.sh
  run_check extra
  [[ "$STATUS" -eq 2 && "$ERR" == *"uso"* ]] || { echo "  argumento extra: $STATUS $ERR"; return 1; }
}

# Falha de escrita no stdout é incompleto (2), não achado (1), nos dois
# caminhos de saída: com arquivos e sem nenhum.
case_stdout() {
  new_repo
  printf 'eval x\n' | put a.sh
  run_check_stdout /dev/full
  [[ "$STATUS" -eq 2 ]] || { echo "  stdout cheio com arquivos: $STATUS"; return 1; }
  new_repo
  run_check_stdout /dev/full
  [[ "$STATUS" -eq 2 ]] || { echo "  stdout cheio sem arquivos: $STATUS"; return 1; }
}

# Quais arquivos entram: os do shellcheck do gate.
case_arquivos() {
  new_repo
  printf '#!/usr/bin/env bash\neval x\n' | put ferramenta
  printf 'eval x\n' | put scripts/hooks/pre-x
  printf '#!/usr/bin/env bash\neval x\n' | put s.ps1
  printf '#!/usr/bin/env python3\neval(x)\n' | put py
  printf 'eval x\n' | put texto.txt
  printf 'echo ok\n' | put limpo.sh
  run_check
  expect 1 "ferramenta:2: [L-EVAL]" "scripts/hooks/pre-x:1: [L-EVAL]"
}

case_limpo() {
  new_repo
  put a.sh <<'EOF'
set -euo pipefail
if grep -q x arquivo; then echo "| grep -q e | tee"; fi
printf x |
  grep x
e\
cho ok
EOF
  run_check
  expect 0
}

# Não conseguiu verificar: 2, sem achado inventado.
case_incompleto() {
  local aux
  new_repo
  printf 'eval x\n' | put a.sh
  printf '#!/usr/bin/env --opcao-nova bash\n' | put ferramenta
  run_check
  [[ "$STATUS" -eq 2 && "$ERR" == *"shebang de ferramenta"* ]] || { echo "  env: $STATUS $ERR"; return 1; }
  for aux in shell/shebang.sh shell-lints/rules.awk; do
    new_repo
    printf 'eval x\n' | put a.sh
    rm -- "$REPO/scripts/$aux"
    run_check
    [[ "$STATUS" -eq 2 && -z "$OUT" && "$ERR" == *"scripts/$aux"* ]] || { echo "  sem $aux: $STATUS"; return 1; }
  done
  new_repo
  rm -rf -- "$REPO/.git"
  run_check
  [[ "$STATUS" -eq 2 && -z "$OUT" ]] || { echo "  sem git: $STATUS $OUT"; return 1; }
  new_repo
  printf 'eval x\n' | put a.sh
  printf 'BEGIN { exit 3 }\n' > "$REPO/scripts/shell-lints/rules.awk"
  run_check
  [[ "$STATUS" -eq 2 && -z "$OUT" ]] || { echo "  awk falhando: $STATUS $OUT"; return 1; }
  printf '{ print FILENAME ": x" }\n' > "$REPO/scripts/shell-lints/rules.awk"
  run_check
  [[ "$STATUS" -eq 2 && -z "$OUT" ]] || { echo "  awk sem total: $STATUS $OUT"; return 1; }
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_eval; report "L-EVAL: todo eval, fora de aspa, comentário e heredoc" $?
case_grepq; report "L-GREPQ: grep -q e afins em pipe" $?
case_tee; report "L-AP13: | tee" $?
case_txt; report "L-TXT: grep em script só em *_test.sh, sem o padrão nem o redirecionamento" $?
case_arquivos; report "arquivos de shell como no gate (shebang, hooks, sem PowerShell)" $?
case_argumento; report "argumento extra sai 2" $?
case_stdout; report "falha de escrita no stdout sai 2" $?
case_limpo; report "sem achado sai 0" $?
case_incompleto; report "shebang ilegível, auxiliar ausente, git e awk falhando saem 2" $?

if [[ "$FAILED" -ne 0 ]]; then
  exit 1
fi
exit 0
