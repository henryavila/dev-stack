#!/usr/bin/env bash
# Testes de comportamento de scripts/gate.sh, do .golangci.yml, dos hooks e de
# scripts/install-hooks.sh. Cada caso monta um repositório git temporário com
# uma cópia do gate e verificadores falsos; nenhuma fixture que viola limite é
# versionada.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
TOOLS="$(readlink -f -- "$ROOT/.tools" || true)"
CHECKS=(check-terms.sh check-limits.sh check-coverage.sh check-nongoals.sh)
GIT=(git -c user.name=gate-test -c user.email=gate-test@example.invalid
  -c commit.gpgsign=false)

if [[ -z "$TOOLS" || ! -x "$TOOLS/bin/go" || ! -x "$TOOLS/bin/golangci-lint" ]]; then
  echo "gate_test: erro: .tools ausente; 'bash scripts/tools.sh' instala" >&2
  exit 2
fi

REPO=""
MARKS=""
TMPDIRS=()
OUT=""
ERR=""
STATUS=0
FAILED=0

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

new_dir() { # <variável>
  local new_dir_path
  new_dir_path="$(mktemp -d)"
  TMPDIRS+=("$new_dir_path")
  printf -v "$1" '%s' "$new_dir_path"
}

# Verificador falso: grava o próprio nome em $MARKS e sai com o código dado.
fake_check() { # <nome> <código>
  printf '#!/usr/bin/env bash\necho %s >> "%s/chamados"\nexit %d\n' \
    "$1" "$MARKS" "$2" > "$REPO/scripts/$1"
}

# Repositório com cópia do gate, go.mod e .golangci.yml reais, .tools ligado
# ao real e os quatro verificadores falsos saindo com 0.
new_repo() {
  local c
  new_dir REPO
  new_dir MARKS
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts"
  cp "$SCRIPT_DIR/gate.sh" "$REPO/scripts/gate.sh"
  cp "$ROOT/go.mod" "$ROOT/.golangci.yml" "$REPO/"
  ln -s "$TOOLS" "$REPO/.tools"
  for c in "${CHECKS[@]}"; do
    fake_check "$c" 0
  done
}

run_gate() {
  local errfile
  errfile="$(mktemp)"
  STATUS=0
  OUT="$(cd "$REPO" && bash scripts/gate.sh 2> "$errfile")" || STATUS=$?
  ERR="$(<"$errfile")"
  rm -f "$errfile"
}

# Verdadeiro quando o resumo do gate traz o passo com o código dado.
step_is() { # <passo> <código>
  [[ $'\n'"$OUT"$'\n' == *$'\n'"resumo: $1: $2"$'\n'* ]]
}

called() { # <verificador>
  [[ $'\n'"$(cat "$MARKS/chamados" 2>/dev/null)"$'\n' == *$'\n'"$1"$'\n'* ]]
}

# Função Go com <n> linhas de corpo, como o funlen conta.
go_func() { # <nome> <n>
  local i
  printf 'func %s() int {\n\tx := 0\n' "$1"
  for ((i = 0; i < $2 - 2; i++)); do
    printf '\tx++\n'
  done
  printf '\treturn x\n}\n'
}

go_file() { # <caminho relativo> <pacote> <corpo>
  mkdir -p "$REPO/$(dirname "$1")"
  printf '%s\n' "$3" > "$REPO/$1"
  sed -i "1i package $2\n" "$REPO/$1"
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_todos_zero() {
  local c
  new_repo
  run_gate
  [[ "$STATUS" -eq 0 ]] || return 1
  for c in "${CHECKS[@]}"; do
    called "$c" && step_is "$c" 0 || return 1
  done
}

case_um_achado() {
  new_repo
  fake_check check-limits.sh 1
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is check-limits.sh 1
}

case_um_incompleto() {
  new_repo
  fake_check check-coverage.sh 2
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is check-coverage.sh 2
}

case_um_ausente() {
  new_repo
  rm "$REPO/scripts/check-nongoals.sh"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is check-nongoals.sh 2
}

# Um que falha não impede os outros; 2 vence 1 no código final.
case_falha_nao_para() {
  local c
  new_repo
  fake_check check-terms.sh 1
  fake_check check-limits.sh 3
  run_gate
  [[ "$STATUS" -eq 2 ]] || return 1
  for c in "${CHECKS[@]}"; do
    called "$c" || return 1
  done
  step_is check-terms.sh 1 && step_is check-limits.sh 3 && step_is golangci-lint 0
}

case_sem_pacote_go() {
  local s
  new_repo
  run_gate
  [[ "$STATUS" -eq 0 ]] || return 1
  for s in "go vet" "go test" golangci-lint; do
    step_is "$s" 0 || return 1
    [[ "$OUT" == *"== $s"$'\n'"sem pacotes Go"$'\n'* ]] || return 1
  done
}

case_ferramenta_ausente() {
  new_repo
  rm "$REPO/.tools"
  run_gate
  [[ "$STATUS" -eq 2 ]] && step_is shellcheck 2 && step_is "go vet" 2 &&
    [[ "$ERR" == *"scripts/tools.sh"* ]]
}

case_fora_de_repo() {
  local d
  new_dir d
  cp "$SCRIPT_DIR/gate.sh" "$d/gate.sh"
  STATUS=0
  (cd "$d" && bash gate.sh > /dev/null 2>&1) || STATUS=$?
  [[ "$STATUS" -eq 2 ]]
}

case_shellcheck_e_testes() {
  new_repo
  printf "#!/usr/bin/env bash\necho \$1\n" > "$REPO/scripts/ruim.sh"
  printf '#!/usr/bin/env bash\nexit 1\n' > "$REPO/scripts/falha_test.sh"
  printf '#!/usr/bin/env bash\nexit 0\n' > "$REPO/scripts/passa_test.sh"
  git -C "$REPO" add scripts/ruim.sh scripts/falha_test.sh scripts/passa_test.sh
  run_gate
  [[ "$STATUS" -eq 1 ]] && step_is shellcheck 1 &&
    step_is "teste scripts/falha_test.sh" 1 && step_is "teste scripts/passa_test.sh" 0
}

# Fixture do funlen: 61 linhas falha; 60 passa (controle).
case_funlen() {
  new_repo
  go_file internal/fix/f.go fix "$(go_func Longa 61)"
  run_gate
  [[ "$STATUS" -eq 1 && "$OUT" == *"(funlen)"* ]] && step_is golangci-lint 1 &&
    step_is "go vet" 0 && step_is "go test" 0 || return 1
  go_file internal/fix/f.go fix "$(go_func Longa 60)"
  run_gate
  [[ "$STATUS" -eq 0 ]] && step_is golangci-lint 0
}

# Dois blocos iguais de 43 linhas (o limiar de 150 do dupl), sem passar
# do funlen: só o dupl pode acusar.
case_dupl() {
  local bloco="" r
  new_repo
  for r in 0 1 2 3; do
    bloco+="	for i := 0; i < total; i++ {
		switch {
		case i%3 == $r:
			total += i
		case i%5 == 0:
			total -= i / 2
		default:
			total++
		}
	}
"
  done
  go_file internal/fix/d.go fix "func A(total int) int {
${bloco}	return total
}

func B(total int) int {
${bloco}	return total
}"
  run_gate
  [[ "$STATUS" -eq 1 && "$OUT" == *"(dupl)"* && "$OUT" != *"(funlen)"* ]] &&
    step_is golangci-lint 1
}

# domain não importa nada do módulo; config importar domain é permitido.
case_depguard() {
  local m=github.com/henryavila/dev-stack/internal
  new_repo
  go_file internal/domain/d.go domain "import _ \"$m/config\""
  go_file internal/config/c.go config ""
  run_gate
  [[ "$STATUS" -eq 1 && "$OUT" == *"(depguard)"* ]] && step_is golangci-lint 1 || return 1
  go_file internal/domain/d.go domain ""
  go_file internal/config/c.go config "import _ \"$m/domain\""
  run_gate
  [[ "$STATUS" -eq 0 ]]
}

# Só o cabeçalho canônico exclui; outro cabeçalho não (controle).
case_gerado() {
  new_repo
  go_file internal/fix/g.go fix "$(go_func Gerada 70)"
  sed -i '1i // Code generated by gate_test. DO NOT EDIT.\n' "$REPO/internal/fix/g.go"
  run_gate
  [[ "$STATUS" -eq 0 ]] && step_is golangci-lint 0 || return 1
  sed -i '1c // Autogenerated file. Do not edit.' "$REPO/internal/fix/g.go"
  run_gate
  [[ "$STATUS" -eq 1 && "$OUT" == *"(funlen)"* ]]
}

case_nao_escreve() {
  local antes depois
  new_repo
  go_file internal/fix/f.go fix "$(go_func Curta 5)"
  "${GIT[@]}" -C "$REPO" add -A
  "${GIT[@]}" -C "$REPO" commit -q -m fixture || return 1
  antes="$(cd "$REPO" && find . -path ./.git -prune -o -printf '%p %s %T@\n' | sort)"
  run_gate
  depois="$(cd "$REPO" && find . -path ./.git -prune -o -printf '%p %s %T@\n' | sort)"
  [[ "$STATUS" -eq 0 && "$antes" == "$depois" ]] &&
    [[ -z "$(git -C "$REPO" status --porcelain)" ]]
}

hooks_repo() {
  new_dir REPO
  new_dir MARKS
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts"
  cp -R "$SCRIPT_DIR/hooks" "$REPO/scripts/hooks"
  cp "$SCRIPT_DIR/install-hooks.sh" "$REPO/scripts/"
  printf "#!/usr/bin/env bash\necho \"\$1\" >> '%s/gate'\nexit \"\${GATE_EXIT:-0}\"\n" \
    "$MARKS" > "$REPO/scripts/gate.sh"
}

case_install_hooks() {
  local v
  hooks_repo
  git -C "$REPO" config --add core.hooksPath x
  git -C "$REPO" config --add core.hooksPath y
  (cd "$REPO/scripts" && bash install-hooks.sh > /dev/null) || return 1
  v="$(git -C "$REPO" config --get-all core.hooksPath)"
  [[ "$v" == "scripts/hooks" ]] || return 1
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  v="$(git -C "$REPO" config --get-all core.hooksPath)"
  [[ "$v" == "scripts/hooks" ]] || return 1
  new_dir v
  STATUS=0
  (cd "$v" && bash "$SCRIPT_DIR/install-hooks.sh" > /dev/null 2>&1) || STATUS=$?
  [[ "$STATUS" -eq 2 ]]
}

commits() {
  "${GIT[@]}" -C "$REPO" rev-list --all --count
}

case_pre_commit() {
  hooks_repo
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  "${GIT[@]}" -C "$REPO" add -A
  "${GIT[@]}" -C "$REPO" commit -q -m um || return 1
  [[ "$(<"$MARKS/gate")" == "" && "$(commits)" -eq 1 ]] || return 1
  echo x > "$REPO/x"
  "${GIT[@]}" -C "$REPO" add x
  GATE_EXIT=1 "${GIT[@]}" -C "$REPO" commit -q -m dois 2> /dev/null && return 1
  [[ "$(commits)" -eq 1 && "$(wc -l < "$MARKS/gate")" -eq 2 ]]
}

case_pre_push() {
  local bare
  hooks_repo
  new_dir bare
  git -C "$bare" init -q --bare
  "${GIT[@]}" -C "$REPO" add -A
  "${GIT[@]}" -C "$REPO" commit -q -m um || return 1
  (cd "$REPO" && bash scripts/install-hooks.sh > /dev/null) || return 1
  GATE_EXIT=1 "${GIT[@]}" -C "$REPO" push -q "$bare" HEAD:refs/heads/main 2> /dev/null &&
    return 1
  [[ -f "$MARKS/gate" ]] || return 1
  "${GIT[@]}" -C "$REPO" push -q "$bare" HEAD:refs/heads/main 2> /dev/null || return 1
  [[ "$(git -C "$bare" rev-list --all --count)" -eq 1 ]]
}

case_todos_zero; report "verificadores 0 dão 0" $?
case_um_achado; report "um verificador 1 dá 1" $?
case_um_incompleto; report "um verificador 2 dá 2" $?
case_um_ausente; report "verificador ausente dá 2" $?
case_falha_nao_para; report "falha não impede os outros passos" $?
case_sem_pacote_go; report "módulo sem pacote Go passa" $?
case_ferramenta_ausente; report "ferramenta ausente dá 2" $?
case_fora_de_repo; report "fora de repositório git dá 2" $?
case_shellcheck_e_testes; report "shellcheck e testes de scripts rodam" $?
case_funlen; report "funlen: 61 linhas falha, 60 passa" $?
case_dupl; report "dupl: blocos duplicados falham" $?
case_depguard; report "depguard: domain importando config falha" $?
case_gerado; report "código gerado fica fora só pelo cabeçalho" $?
case_nao_escreve; report "gate não escreve no repositório" $?
case_install_hooks; report "install-hooks aponta core.hooksPath e é idempotente" $?
case_pre_commit; report "pre-commit chama o gate" $?
case_pre_push; report "pre-push chama o gate" $?

if [[ "$FAILED" -ne 0 ]]; then
  exit 1
fi
exit 0
