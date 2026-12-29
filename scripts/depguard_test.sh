#!/usr/bin/env bash
# Testes das regras de dependência entre pacotes do .golangci.yml (depguard).
# Monta um módulo temporário com o grafo que a tabela do escopo permite (tem
# que passar) e acrescenta uma importação proibida por vez (tem que falhar,
# acusada pela regra certa).
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd -P)"
TOOLS="$(readlink -f -- "$ROOT/.tools/bin" || true)"
MOD=github.com/henryavila/dev-stack

if [[ -z "$TOOLS" || ! -x "$TOOLS/go" || ! -x "$TOOLS/golangci-lint" ]]; then
  echo "depguard_test: erro: .tools ausente; 'bash scripts/tools.sh' instala" >&2
  exit 2
fi
export PATH="$TOOLS:$PATH" GOTOOLCHAIN=local

DIR="$(mktemp -d)"
# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  rm -rf -- "$DIR"
}
trap cleanup EXIT
cp "$ROOT/go.mod" "$ROOT/go.sum" "$ROOT/.golangci.yml" "$DIR/"
FAILED=0
OUT=""
STATUS=0

# Arquivo Go no pacote <dir> que só importa os pacotes dados (do módulo).
go_file() { # <dir> <arquivo> <importação...>
  local dir=$1 file=$2 pkg i
  shift 2
  pkg="$(basename "$dir")"
  [[ "$file" != *_test.go ]] || pkg="${pkg}_test"
  [[ "$dir" != cmd/* ]] || pkg=main
  mkdir -p "$DIR/$dir"
  {
    printf 'package %s\n\n' "$pkg"
    for i in "$@"; do
      printf 'import _ "%s/%s"\n' "$MOD" "$i"
    done
    [[ "$pkg" != main ]] || printf '\nfunc main() {}\n'
  } > "$DIR/$dir/$file"
}

# Arquivo Go no pacote <dir> que importa os caminhos dados como estão (da
# biblioteca padrão ou de outro módulo).
std_file() { # <dir> <arquivo> <importação...>
  local dir=$1 file=$2 pkg i
  shift 2
  pkg="$(basename "$dir")"
  [[ "$file" != *_test.go ]] || pkg="${pkg}_test"
  [[ "$dir" != gatelint ]] || pkg=main
  mkdir -p "$DIR/$dir"
  {
    printf 'package %s\n\n' "$pkg"
    for i in "$@"; do
      printf 'import _ "%s"\n' "$i"
    done
    [[ "$pkg" != main ]] || printf '\nfunc main() {}\n'
  } > "$DIR/$dir/$file"
}

lint() {
  STATUS=0
  OUT="$(cd "$DIR" && golangci-lint run --config "$DIR/.golangci.yml" ./... 2>&1)" ||
    STATUS=$?
}

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

# Grafo permitido pela tabela; cmd monta tudo.
allowed_graph() {
  local d f imports
  while read -r d f imports; do
    # shellcheck disable=SC2086 # a lista de importações é separada por espaço
    go_file "$d" "$f" $imports
  done <<'EOF'
internal/domain d.go
internal/domain/sub s.go
internal/domain d_test.go internal/domain internal/domain/sub internal/testkit
internal/config c.go internal/domain internal/domain/sub
internal/config c_test.go internal/config internal/domain internal/testkit
internal/resolve r.go internal/domain
internal/plan p.go internal/domain
internal/plan p_test.go internal/plan internal/testkit
internal/seal s.go internal/domain
internal/seal s_test.go internal/seal internal/domain internal/testkit
internal/vaultgit g.go internal/domain internal/host
internal/vaultgit g_test.go internal/vaultgit internal/domain internal/host internal/testkit
internal/vaultdisk g.go internal/host
internal/vaultdisk g_test.go internal/vaultdisk internal/host internal/testkit
internal/provider/vault v.go internal/domain internal/host internal/provider internal/seal internal/vaultgit internal/vaultdisk
internal/provider/vault v_test.go internal/provider/vault internal/seal internal/vaultgit internal/vaultdisk internal/testkit
internal/host h.go internal/domain
internal/host h_test.go internal/host internal/testkit
internal/host/porta p.go internal/domain
internal/host/porta p_test.go internal/host/porta internal/host internal/testkit
internal/host/real r.go internal/domain internal/host
internal/host/real r_test.go internal/host/real internal/host internal/testkit
internal/state s.go internal/domain internal/host
internal/state s_test.go internal/state internal/testkit
internal/provider p.go internal/domain
internal/provider/tool t.go internal/domain internal/host internal/provider
internal/provider/other o.go
internal/provider/tool t_test.go internal/provider/tool internal/testkit
internal/platform/linux l.go internal/domain internal/host internal/provider
internal/platform/wsl w.go internal/domain internal/host internal/provider
internal/app a.go internal/domain internal/config internal/resolve internal/plan internal/state internal/host internal/provider
internal/app a_test.go internal/app internal/testkit
internal/ui/cli u.go internal/app internal/domain
internal/ui/cli u_test.go internal/ui/cli internal/testkit
internal/testkit k.go internal/domain internal/host internal/provider
internal/testkit/fake f.go internal/testkit internal/domain
e2e/suite s_test.go internal/domain internal/host internal/host/real internal/provider internal/testkit
internal/novo n.go
internal/novo/cmd c.go
internal/domainx x.go
cmd/devstack main.go internal/host/real internal/app internal/ui/cli internal/platform/linux internal/provider/tool
cmd/devstack/monta m.go internal/host/real
EOF
}

allowed_graph
lint
[[ "$STATUS" -eq 0 ]]
report "grafo permitido pela tabela passa" $?

# Verdadeiro se a saída acusa a importação por uma das regras (a|b). Quando
# duas regras negam a mesma importação, o depguard acusa só uma, e qual delas
# varia entre execuções.
denied_by() { # <importação> <regras>
  local r
  local -a rules
  IFS='|' read -ra rules <<< "$2"
  for r in "${rules[@]}"; do
    [[ "$OUT" != *"'$MOD/$1' is not allowed from list '$r'"* ]] || return 0
  done
  return 1
}

# <pacote> <arquivo> <importação proibida> <regras que podem acusar>
while read -r d f imp rule; do
  go_file "$d" "$f" "$imp"
  lint
  [[ "$STATUS" -eq 1 ]] && denied_by "$imp" "$rule"
  report "$d/$f importando $imp falha ($rule)" $?
  rm -f -- "${DIR:?}/${d:?}/${f:?}"
done <<'EOF'
internal/domain v.go internal/novo domain
internal/domain/sub v.go internal/domain domain
internal/domain v_test.go internal/config domain-test
internal/config v.go internal/novo pure
internal/config v.go internal/domainx pure
internal/plan v.go internal/platform/linux pure
internal/resolve v.go internal/testkit pure|testkit-importers
internal/config v_test.go internal/novo config-test
internal/seal v.go internal/host seal
internal/seal v.go internal/provider seal
internal/seal v_test.go internal/provider seal-test
internal/app v.go internal/seal app|seal-importers
internal/app v_test.go internal/seal app-test|seal-importers
internal/provider/tool v.go internal/seal seal-importers
internal/provider/tool v_test.go internal/seal seal-importers
internal/provider v.go internal/seal provider|seal-importers
internal/platform/linux v.go internal/seal seal-importers
internal/novo v.go internal/seal seal-importers
cmd/novo v.go internal/seal seal-importers
e2e/suite v_test.go internal/seal suite|seal-importers
internal/vaultgit v.go internal/seal vaultgit|seal-importers
internal/vaultgit v.go internal/provider vaultgit
internal/vaultgit v_test.go internal/provider vaultgit-test
internal/app v.go internal/vaultgit app|vaultgit-importers
internal/app v_test.go internal/vaultgit app-test|vaultgit-importers
internal/provider/tool v.go internal/vaultgit vaultgit-importers
internal/provider/tool v_test.go internal/vaultgit vaultgit-importers
internal/provider v.go internal/vaultgit provider|vaultgit-importers
internal/platform/linux v.go internal/vaultgit vaultgit-importers
internal/seal v.go internal/vaultgit seal|vaultgit-importers
internal/novo v.go internal/vaultgit vaultgit-importers
cmd/novo v.go internal/vaultgit vaultgit-importers
e2e/suite v_test.go internal/vaultgit suite|vaultgit-importers
internal/vaultdisk v.go internal/seal vaultdisk|seal-importers
internal/vaultdisk v.go internal/domain vaultdisk
internal/vaultdisk v.go internal/provider vaultdisk
internal/vaultdisk v_test.go internal/provider vaultdisk-test
internal/app v.go internal/vaultdisk app|vaultdisk-importers
internal/app v_test.go internal/vaultdisk app-test|vaultdisk-importers
internal/provider/tool v.go internal/vaultdisk vaultdisk-importers
internal/provider/tool v_test.go internal/vaultdisk vaultdisk-importers
internal/provider v.go internal/vaultdisk provider|vaultdisk-importers
internal/platform/linux v.go internal/vaultdisk vaultdisk-importers
internal/seal v.go internal/vaultdisk seal|vaultdisk-importers
internal/novo v.go internal/vaultdisk vaultdisk-importers
cmd/novo v.go internal/vaultdisk vaultdisk-importers
e2e/suite v_test.go internal/vaultdisk suite|vaultdisk-importers
internal/vaultdisk v.go internal/vaultgit vaultdisk|vaultgit-importers
internal/vaultgit v.go internal/vaultdisk vaultgit|vaultdisk-importers
internal/host v.go internal/novo host
internal/host/real v.go internal/provider host-real
internal/host/porta v.go internal/host host
internal/host/porta v.go internal/state host
internal/host/porta v_test.go internal/host/real host-test|host-real-importers
internal/novo/cmd v.go internal/host/real host-real-importers
internal/state v.go internal/provider state
internal/state v.go internal/host/real state|host-real-importers
internal/provider v.go internal/host provider
internal/provider/tool v.go internal/provider/other adapters
internal/platform/wsl v.go internal/platform/linux adapters
internal/app v.go internal/host/real app|host-real-importers
internal/app v.go internal/provider/tool app
internal/ui/cli v.go internal/state ui
internal/testkit v.go internal/state testkit
e2e/suite v_test.go internal/app suite
e2e/suite v_test.go internal/provider/tool suite
internal/novo v.go internal/host/real host-real-importers
internal/novo v.go internal/testkit testkit-importers
EOF

# A lista de negação (ADR 0023, regras 4 e 6) e as regras do gatelint
# (ADR 0024, item 3). Primeiro o que passa: a lista casa o caminho exato, e
# o gatelint importa o golang.org/x/tools.
std_file internal/provider/tool url.go net/url
std_file internal/platform/wsl url_test.go net/url net/netip
std_file internal/domain url.go net/url
std_file internal/plan os_test.go os
std_file gatelint main.go golang.org/x/tools/go/analysis
std_file internal/host/real term.go golang.org/x/term golang.org/x/sys/unix
lint
[[ "$STATUS" -eq 0 ]]
report "net/url em provider, platform e domain, os em teste de plan e x/tools no gatelint passam" $?
if [[ "$STATUS" -ne 0 ]]; then
  printf '%s\n' "$OUT"
fi

# Verdadeiro se a saída acusa a importação <imp> pela regra <regra>.
std_denied_by() { # <importação> <regra>
  [[ "$OUT" == *"'$1' is not allowed from list '$2'"* ]]
}

# <pacote> <arquivo> <importação proibida> <regra>
while read -r d f imp rule; do
  std_file "$d" "$f" "$imp"
  lint
  [[ "$STATUS" -eq 1 ]] && std_denied_by "$imp" "$rule"
  report "$d/$f importando $imp falha ($rule)" $?
  rm -f -- "${DIR:?}/${d:?}/${f:?}"
done <<'EOF'
internal/domain v.go os purity
internal/domain v.go os/user purity
internal/plan v.go os/exec purity
internal/resolve v.go net/http/httptest purity
internal/resolve v.go net/rpc/jsonrpc purity
internal/seal v.go os purity
internal/seal v.go net/http purity
internal/domain v.go golang.org/x/term purity
internal/provider/tool v.go golang.org/x/term ports
internal/platform/wsl v_test.go golang.org/x/term ports
internal/provider v.go os ports
internal/vaultgit v.go os/exec ports
internal/vaultgit v_test.go os ports
internal/vaultdisk v.go os/exec ports
internal/vaultdisk v_test.go os ports
internal/provider/tool v.go os ports
internal/provider/tool v.go os/exec ports
internal/provider/tool v_test.go os ports
internal/platform/wsl v.go os ports
internal/platform/wsl v.go os/exec ports
internal/platform/wsl v_test.go syscall ports
internal/app v.go golang.org/x/tools/go/analysis x-tools
internal/app v_test.go golang.org/x/tools/go/packages x-tools
EOF

go_file gatelint m.go internal/domain
sed -i 's/^package gatelint$/package main/' "$DIR/gatelint/m.go"
lint
[[ "$STATUS" -eq 1 ]] && denied_by internal/domain gatelint
report "gatelint importando o módulo falha (gatelint)" $?

if [[ "$FAILED" -ne 0 ]]; then
  exit 1
fi
exit 0
