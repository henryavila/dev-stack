#!/usr/bin/env bash
# Funções comuns dos testes do gate (gate_test.sh, gate-go_test.sh e
# hooks_test.sh), carregadas por `source`. Não é teste nem hook: só monta
# repositórios temporários com uma cópia do gate e verificadores falsos.
# shellcheck disable=SC2329,SC2034 # as funções e variáveis são usadas pelos testes que carregam este arquivo

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
TOOLS="$(readlink -f -- "$ROOT/.tools" || true)"
CHECKS=(check-terms.sh check-limits.sh check-coverage.sh check-nongoals.sh check-shell-lints.sh ai-context-lint.sh adversarial-review.sh)
GIT=(git -c user.name=gate-test -c user.email=gate-test@example.invalid
  -c commit.gpgsign=false)
MODULE=github.com/henryavila/dev-stack

if [[ -z "$TOOLS" || ! -x "$TOOLS/bin/go" || ! -x "$TOOLS/bin/golangci-lint" ]]; then
  echo "gate_testlib: erro: .tools ausente; 'bash scripts/tools.sh' instala" >&2
  exit 2
fi

REPO=""
MARKS=""
TMPDIRS=()
GATE_ENV=()
OUT=""
ERR=""
STATUS=0
FAILED=0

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

# Repositório com cópia do gate (com scripts/gate/ e scripts/shell/), da
# lista de pacotes e do .golangci.yml reais, um go.mod mínimo (o módulo e a
# versão do Go do real, sem require: o passo "módulos Go" passa sem rede),
# .tools ligado ao real e os verificadores falsos saindo com 0.
new_repo() {
  local c
  new_dir REPO
  new_dir MARKS
  git -C "$REPO" init -q
  mkdir -p "$REPO/scripts"
  cp "$SCRIPT_DIR/gate.sh" "$SCRIPT_DIR/gate-packages.txt" "$REPO/scripts/"
  cp -R "$SCRIPT_DIR/gate" "$SCRIPT_DIR/shell" "$REPO/scripts/"
  cp "$ROOT/.golangci.yml" "$REPO/"
  printf 'module %s\n\n%s\n' "$MODULE" "$(grep -m1 '^go ' "$ROOT/go.mod")" > "$REPO/go.mod"
  ln -s "$TOOLS" "$REPO/.tools"
  for c in "${CHECKS[@]}"; do
    fake_check "$c" 0
  done
  GATE_ENV=()
}

# Argumentos de `env` para as próximas rodadas do gate (até o próximo new_repo).
gate_env() { # <argumentos de env...>
  GATE_ENV=("$@")
}

# Roda o gate do repositório temporário; GATE_ENV entra no ambiente dele.
run_gate() { # [argumentos do gate...]
  local errfile
  errfile="$(mktemp)"
  STATUS=0
  OUT="$(cd "$REPO" && env "${GATE_ENV[@]}" bash scripts/gate.sh "$@" 2> "$errfile")" ||
    STATUS=$?
  ERR="$(<"$errfile")"
  rm -f "$errfile"
}

# Verdadeiro quando o resumo do gate traz o passo com o código dado.
step_is() { # <passo> <código>
  [[ $'\n'"$OUT"$'\n' == *$'\n'"resumo: $1: $2"$'\n'* ]]
}

# Verdadeiro quando os passos do golangci de todos os GOOS têm o código dado.
lint_is() { # <código>
  step_is "golangci-lint (linux)" "$1" && step_is "golangci-lint (darwin)" "$1" &&
    step_is "golangci-lint (windows)" "$1"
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

# Arquivo Go no repositório temporário. O primeiro também cria um gatelint
# falso, que compila e sai 0: os passos do gatelint passam, e os testes do
# próprio passo trocam o main dele.
go_file() { # <caminho relativo> <pacote> <corpo>
  if [[ ! -e "$REPO/gatelint" ]]; then
    mkdir -p "$REPO/gatelint"
    printf 'package main\n\nfunc main() {}\n' > "$REPO/gatelint/main.go"
  fi
  mkdir -p "$REPO/$(dirname "$1")"
  printf '%s\n' "$3" > "$REPO/$1"
  sed -i "1i package $2\n" "$REPO/$1"
}

# --- pacotes permitidos (gate-packages_test.sh e gate-packages-grafo_test.sh)

LIST=""

# Repositório com um p.go rastreado em cada <pasta>.
packages_repo() { # <pasta...>
  local d
  new_repo
  LIST="$REPO/scripts/gate-packages.txt"
  for d in "$@"; do
    go_file "$d/p.go" p ""
    git -C "$REPO" add -- "$d/p.go"
  done
}

# Rastreia um .go de <pacote> com o <corpo> dado.
add_go() { # <arquivo> <pacote> <corpo>
  go_file "$1" "$2" "$3"
  git -C "$REPO" add -- "$1"
}

# cmd/devstack/<arquivo> no pacote main, importando <pacote do módulo>.
main_imports() { # <arquivo> <pacote relativo ao módulo>
  add_go "cmd/devstack/$1" main "import _ \"$MODULE/$2\"

func main() {}"
}

# Verdadeiro quando o passo achou <pasta> fora da lista.
outside() { # <pasta>
  [[ "$OUT" == *$'\n'"$1: pacote fora de scripts/gate-packages.txt"* ]]
}

found() { # <total>
  [[ "$OUT" == *$'\n'"total: $1 achado(s)"$'\n'* ]]
}

commit_all() { # <mensagem>
  "${GIT[@]}" -C "$REPO" add -A -- . ':!.tools' &&
    "${GIT[@]}" -C "$REPO" commit -q -m "$1"
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

finish() {
  if [[ "$FAILED" -ne 0 ]]; then
    exit 1
  fi
  exit 0
}
