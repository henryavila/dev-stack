#!/usr/bin/env bash
# Testes de comportamento de scripts/check-terms.sh: nada vaza termo, e falha de
# escrita sai 2.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=check-terms_testlib.sh
source "$SCRIPT_DIR/check-terms_testlib.sh"

# F01: nenhum termo, caminho ou pasta do repositório chega ao argv dos comandos.
case_argv_sem_termo() {
  local wrap log cmd real
  new_repo_named "$T_A-repo"
  mkdir -p "$REPO/$T_A-dir"
  printf 'conteudo limpo\n' > "$REPO/$T_A-dir/arquivo-$T_A.txt"
  git -C "$REPO" add .
  wrap="$(mktemp -d)"
  TMPDIRS+=("$wrap")
  log="$wrap/argv.log"
  : > "$log"
  for cmd in grep git cat sed awk; do
    real="$(type -P "$cmd")"
    cat > "$wrap/$cmd" <<EOF
#!/usr/bin/env bash
printf '%s\n' "$cmd \$*" >> "\$ARGV_LOG"
exec "$real" "\$@"
EOF
    chmod +x "$wrap/$cmd"
  done
  run_check env PATH="$wrap:$PATH" ARGV_LOG="$log" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$(<"$log")" "$T_A" && no_term "$ERR" "$T_A"
}

# F02: a saída não carrega nem pedaço de termo (nada de redação por troca).
case_saida_sem_pedaco() {
  new_repo
  printf '%s\n%s\n' "$T_B" "$T_C" > "$REPO/$T_C.txt"
  git -C "$REPO" add "$T_C.txt"
  run_check env FORBIDDEN_TERMS="$T_B"$'\n'"$T_C" bash "$CHECK"
  [ "$STATUS" -eq 1 ] || return 1
  no_term "$OUT" "$T_B" && no_term "$OUT" sec"reta" &&
    no_term "$ERR" "$T_B" && no_term "$ERR" sec"reta"
}

# F06: xtrace do chamador não imprime termo.
case_xtrace_sem_termo() {
  new_repo
  printf '%s\n' "$T_A" > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check env FORBIDDEN_TERMS="$T_A" bash -x "$CHECK"
  no_term "$ERR" "$T_A"
}

# F12: stderr de git e mktemp não vaza termo do caminho nem do TMPDIR.
# F18: o blob esvaziado fica num repositório principal com o termo no nome da
# pasta, e o verificador roda num worktree ligado fora dela. Ali o git escreve
# o caminho absoluto do objeto no stderr; no repositório comum ele é relativo
# e o caso passaria mesmo com o stderr cru do git.
case_stderr_sem_termo() {
  local td wt sha obj
  new_repo_named "$T_A-repo"
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  td="$(mktemp -d)"
  TMPDIRS+=("$td")
  run_check env TMPDIR="$(dirname "$REPO")/$T_A-inexistente" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A" || return 1

  git -C "$REPO" -c user.name=teste -c user.email=teste@example.invalid \
    -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -q -m inicial || return 1
  wt="$(mktemp -d)"
  TMPDIRS+=("$wt")
  git -C "$REPO" worktree add -q --detach "$wt/ligado" 2>/dev/null || return 1
  sha="$(git -C "$REPO" rev-parse :arquivo.txt)"
  obj="$REPO/.git/objects/${sha:0:2}/${sha:2}"
  chmod u+w "$obj"
  : > "$obj"
  run_check_in "$wt/ligado" env TMPDIR="$td" FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  no_term "$ERR" "$T_A"
}

# F15: falha de escrita sai 2; 1 só quando encontrou ocorrência.
# Decisão deste executor: num repositório limpo só há escrita em stderr, então
# >/dev/full sozinho não falha; o caso usa 2>&1 e um hit para o stdout.
case_falha_de_escrita() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check_full both env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  run_check_full err env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || return 1
  printf '%s\n' "$T_A" > "$REPO/arquivo2.txt"
  git -C "$REPO" add arquivo2.txt
  run_check_full out env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ]
}

# F19: escrita num pipe sem leitor sai 2, como qualquer falha de escrita, e
# não 141 por SIGPIPE.
case_pipe_sem_leitor() {
  new_repo
  printf 'limpo\n' > "$REPO/arquivo.txt"
  git -C "$REPO" add arquivo.txt
  run_check_closed_pipe err env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || { echo "limpo, stderr no pipe: código $STATUS"; return 1; }
  printf '%s\n' "$T_A" > "$REPO/arquivo2.txt"
  git -C "$REPO" add arquivo2.txt
  run_check_closed_pipe out env FORBIDDEN_TERMS="$T_A" bash "$CHECK"
  [ "$STATUS" -eq 2 ] || { echo "com ocorrência, stdout no pipe: código $STATUS"; return 1; }
}

case_argv_sem_termo; report "F01 nada de termo no argv" $?
case_saida_sem_pedaco; report "F02 saída sem pedaço de termo" $?
case_xtrace_sem_termo; report "F06 xtrace sem termo" $?
case_stderr_sem_termo; report "F12 stderr sem termo" $?
case_falha_de_escrita; report "F15 falha de escrita sai 2" $?
case_pipe_sem_leitor; report "F19 pipe sem leitor sai 2" $?

finish
