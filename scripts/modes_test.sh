#!/usr/bin/env bash
# Modo dos scripts no índice do git. Um scripts/*.sh com shebang e cada
# scripts/hooks/* roda direto (bash scripts/x.sh ou ./scripts/x.sh, e o git
# chama o hook): 100755. A biblioteca que os testes carregam por `source`
# (scripts/*_testlib.sh) e um .sh sem shebang não rodam sozinhos: 100644.
# Nas outras subpastas de scripts/ vale a lista de entradas (ADR 0021,
# D05-23): só os pontos de entrada da distro dos agentes (AGENT_DISTRO_ENTRIES)
# ficam em 100755; todo o resto (bibliotecas, programas awk, dados, inclusive
# o que estiver dentro de scripts/hooks/<pasta>/) fica em 100644. Uma entrada
# nova numa subpasta muda a lista no mesmo commit.
# Fora de scripts/, só os scripts que a pessoa ou a CI baixa e roda
# (ROOT_ENTRIES: bootstrap.sh e preflight/fetch.sh, ADR 0030) são conferidos:
# 100755; o resto de preflight/ fica em 100644. Caminho que não existe no
# índice não é achado.
# Confere o repositório real e, para provar que a conferência acusa, um
# repositório temporário com modos errados.
# Uso: modes_test.sh [repositório]. Com o argumento, só confere esse
# repositório (o pre-commit do caso do `rm` o chama assim).
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
TMPDIRS=()
GIT=(git -c user.name=modes-test -c user.email=modes-test@example.invalid
  -c commit.gpgsign=false)
OUT=""
STATUS=0
FAILED=0
AGENT_DISTRO_ENTRIES=(create.sh setup.sh verify.sh vsock-probe.sh)
ROOT_ENTRIES=(bootstrap.sh preflight/fetch.sh)

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  local d
  for d in "${TMPDIRS[@]}"; do
    rm -rf -- "$d"
  done
}
trap cleanup EXIT

# Modo que o arquivo <caminho> de <repositório> deve ter no índice, ou vazio
# quando ele está fora da regra.
want_mode() { # <repositório> <caminho>
  local first="" entry
  for entry in "${ROOT_ENTRIES[@]}"; do
    [[ "$2" != "$entry" ]] || { echo 100755; return 0; }
  done
  case "$2" in
    scripts/hooks/*/*) echo 100644; return 0 ;;
    scripts/hooks/*) echo 100755; return 0 ;;
    scripts/agent-distro/*)
      for entry in "${AGENT_DISTRO_ENTRIES[@]}"; do
        if [[ "${2#scripts/agent-distro/}" == "$entry" ]]; then
          echo 100755
          return 0
        fi
      done
      echo 100644
      return 0
      ;;
    scripts/*/* | preflight/*) echo 100644; return 0 ;;
    scripts/*_testlib.sh) echo 100644; return 0 ;;
    scripts/*.sh) ;;
    *) return 0 ;;
  esac
  # O shebang vem do blob do índice, como o modo: um script apagado com rm
  # e ainda no índice não tem arquivo na árvore de trabalho.
  IFS= read -r first < <(git -C "$1" cat-file blob ":$2") || true
  if [[ "$first" == '#!'* ]]; then
    echo 100755
  else
    echo 100644
  fi
}

# Escreve `caminho: modo <atual>, esperado <modo>` por arquivo de
# <repositório> com modo errado; sai 1 se achou, 2 se o git falhou.
check_modes() { # <repositório>
  local list rec mode path want n=0
  local -a records=()
  # Roda dentro de $(...): o temporário é apagado aqui, não pelo trap.
  list="$(mktemp)" || return 2
  if ! git -C "$1" ls-files -s -z -- scripts bootstrap.sh preflight > "$list"; then
    rm -f -- "$list"
    return 2
  fi
  mapfile -d '' -t records < "$list"
  rm -f -- "$list"
  for rec in "${records[@]}"; do
    mode="${rec%% *}"
    path="${rec#*$'\t'}"
    want="$(want_mode "$1" "$path")"
    [[ -z "$want" || "$mode" == "$want" ]] && continue
    printf '%s: modo %s, esperado %s\n' "$path" "$mode" "$want"
    n=$((n + 1))
  done
  [[ "$n" -eq 0 ]]
}

run_modes() { # <repositório>
  STATUS=0
  OUT="$(check_modes "$1")" || STATUS=$?
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

case_repositorio() {
  run_modes "$ROOT"
  [[ "$STATUS" -eq 0 ]] || { printf '%s\n' "$OUT"; return 1; }
}

# Script com shebang em 100644, biblioteca em 100755 e hook em 100644 são
# achados; script certo, .sh sem shebang em 100644 e auxiliar de subpasta em
# 100644, não.
case_modos_errados() {
  local r f
  r="$(mktemp -d)"
  TMPDIRS+=("$r")
  git -C "$r" init -q
  mkdir -p "$r/scripts/hooks" "$r/scripts/sub"
  for f in a.sh b_testlib.sh c.sh hooks/pre-x sub/d.sh; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$r/scripts/$f"
  done
  printf 'X=1\n' > "$r/scripts/e.sh"
  git -C "$r" add -A
  git -C "$r" update-index --chmod=+x scripts/b_testlib.sh scripts/c.sh
  git -C "$r" update-index --chmod=-x scripts/a.sh scripts/hooks/pre-x scripts/sub/d.sh scripts/e.sh
  run_modes "$r"
  [[ "$STATUS" -eq 1 ]] || return 1
  [[ "$OUT" == "scripts/a.sh: modo 100644, esperado 100755"$'\n'"scripts/b_testlib.sh: modo 100755, esperado 100644"$'\n'"scripts/hooks/pre-x: modo 100644, esperado 100755" ]] ||
    { printf '  obtido: %q\n' "$OUT"; return 1; }
}

# D05-23: nas subpastas, só as entradas da distro dos agentes ficam em
# 100755; auxiliar executável e entrada sem o bit são achados. A lista casa
# por igualdade: um nome com espaço que junta duas entradas não é entrada.
case_subpastas() {
  local r f
  r="$(mktemp -d)"
  TMPDIRS+=("$r")
  git -C "$r" init -q
  mkdir -p "$r/scripts/agent-distro/sub" "$r/scripts/gate" "$r/scripts/terms" "$r/scripts/hooks/lib"
  for f in agent-distro/create.sh agent-distro/setup.sh agent-distro/verify.sh \
    agent-distro/vsock-probe.sh agent-distro/verify-sondas.sh agent-distro/sub/create.sh \
    'agent-distro/create.sh setup.sh' gate/packages.sh terms/objects.sh terms/x.awk hooks/lib/comum; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$r/scripts/$f"
  done
  git -C "$r" add -A
  git -C "$r" update-index --chmod=+x scripts/agent-distro/create.sh scripts/agent-distro/setup.sh \
    scripts/agent-distro/verify.sh scripts/agent-distro/verify-sondas.sh \
    scripts/agent-distro/sub/create.sh scripts/terms/x.awk scripts/hooks/lib/comum \
    'scripts/agent-distro/create.sh setup.sh'
  git -C "$r" update-index --chmod=-x scripts/agent-distro/vsock-probe.sh \
    scripts/gate/packages.sh scripts/terms/objects.sh
  run_modes "$r"
  [[ "$STATUS" -eq 1 ]] || { printf '  código %s: %q\n' "$STATUS" "$OUT"; return 1; }
  [[ "$OUT" == "scripts/agent-distro/create.sh setup.sh: modo 100755, esperado 100644"$'\n'"scripts/agent-distro/sub/create.sh: modo 100755, esperado 100644"$'\n'"scripts/agent-distro/verify-sondas.sh: modo 100755, esperado 100644"$'\n'"scripts/agent-distro/vsock-probe.sh: modo 100644, esperado 100755"$'\n'"scripts/hooks/lib/comum: modo 100755, esperado 100644"$'\n'"scripts/terms/x.awk: modo 100755, esperado 100644" ]] ||
    { printf '  obtido: %q\n' "$OUT"; return 1; }
}

# Os scripts da instalação, fora de scripts/: sem o bit são achados, e o
# auxiliar de preflight/ com o bit também. Sem os caminhos, nada a acusar.
case_instalacao() {
  local r f
  r="$(mktemp -d)"
  TMPDIRS+=("$r")
  git -C "$r" init -q
  mkdir -p "$r/preflight/sub"
  for f in bootstrap.sh preflight/fetch.sh preflight/lib.sh preflight/sub/fetch.sh; do
    printf '#!/usr/bin/env bash\nexit 0\n' > "$r/$f"
  done
  run_modes "$r"
  [[ "$STATUS" -eq 0 && -z "$OUT" ]] || return 1
  git -C "$r" add -A
  git -C "$r" update-index --chmod=-x bootstrap.sh preflight/fetch.sh
  git -C "$r" update-index --chmod=+x preflight/lib.sh preflight/sub/fetch.sh
  run_modes "$r"
  [[ "$STATUS" -eq 1 ]] || return 1
  [[ "$OUT" == "bootstrap.sh: modo 100644, esperado 100755"$'\n'"preflight/fetch.sh: modo 100644, esperado 100755"$'\n'"preflight/lib.sh: modo 100755, esperado 100644"$'\n'"preflight/sub/fetch.sh: modo 100755, esperado 100644" ]] ||
    { printf '  obtido: %q\n' "$OUT"; return 1; }
  git -C "$r" update-index --chmod=+x bootstrap.sh preflight/fetch.sh
  git -C "$r" update-index --chmod=-x preflight/lib.sh preflight/sub/fetch.sh
  run_modes "$r"
  [[ "$STATUS" -eq 0 ]]
}

# F03: script apagado com rm e ainda no índice. O pre-commit do repositório
# temporário roda esta conferência nele, como o gate faz (sem o índice do
# hook); o commit -a que apaga o script não pode travar.
case_rm_commit_a() {
  local r
  r="$(mktemp -d)"
  TMPDIRS+=("$r")
  git -C "$r" init -q
  mkdir -p "$r/scripts" "$r/.githooks"
  printf '#!/usr/bin/env bash\nexit 0\n' > "$r/scripts/a.sh"
  printf '#!/usr/bin/env bash\nexit 0\n' > "$r/scripts/b.sh"
  chmod +x "$r/scripts/a.sh" "$r/scripts/b.sh"
  git -C "$r" add -A
  "${GIT[@]}" -C "$r" commit -q -m base || return 1
  printf '#!/usr/bin/env bash\nunset GIT_DIR GIT_INDEX_FILE\nexec bash %q "%s"\n' \
    "$SCRIPT_DIR/modes_test.sh" "\$PWD" > "$r/.githooks/pre-commit"
  chmod +x "$r/.githooks/pre-commit"
  git -C "$r" config core.hooksPath .githooks
  rm "$r/scripts/a.sh"
  "${GIT[@]}" -C "$r" commit -q -a -m rm || return 1
  [[ "$(git -C "$r" ls-tree --name-only HEAD scripts/)" == scripts/b.sh ]]
}

if [[ $# -gt 0 ]]; then
  check_modes "$1"
  exit
fi

case_repositorio; report "modos dos scripts do repositório" $?
case_modos_errados; report "modo errado de script, biblioteca e hook é achado" $?
case_subpastas; report "D05-23 lista de entradas nas subpastas" $?
case_instalacao; report "modos do bootstrap.sh e do preflight/" $?
case_rm_commit_a; report "F03 script apagado com rm não trava o commit -a" $?

if [[ "$FAILED" -ne 0 ]]; then
  exit 1
fi
exit 0
