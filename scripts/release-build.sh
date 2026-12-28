#!/usr/bin/env bash
# Monta a pasta que a release publica (ADR 0030, itens 1 e 2). Só escreve na
# pasta dada e em temporário; não publica nada e não usa credencial.
#
# Uso: release-build.sh <tag> <pasta>
#   <tag>: vN.N.N, que já existe, aponta para o HEAD e está na origin/main.
#   <pasta>: não pode existir, e a pasta acima dela, sim; é montada ao lado e
#     renomeada no fim, e só aparece se tudo deu certo.
#
# Tudo sai de um clone temporário no commit da tag, nunca da árvore de quem
# chama: um arquivo que o .git/info/exclude esconde do git status não entra.
#
# Conteúdo: devstack-linux-amd64, devstack-linux-arm64, bootstrap.sh (com a
# versão e os hashes), fetch.sh, install-wsl.ps1 (se windows/ o tem) e
# SHA256SUMS, com o hash dos outros.
#
# Códigos: 0 pronta; 1 a compilação, a versão gravada ou o preenchimento do
# bootstrap.sh falhou; 2 não dá para começar (argumento, tag, árvore, ferramenta).
set -euo pipefail
unset CDPATH
export LC_ALL=C GIT_NO_REPLACE_OBJECTS=1
umask 022

MODULE=github.com/henryavila/dev-stack
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
go="$root/.tools/bin/go"
work=""
src=""
stage=""

die() { # <código> <mensagem>
  printf 'release-build: erro: %s\n' "$2" >&2
  exit "$1"
}

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  [[ -z "$stage" ]] || rm -rf -- "$stage"
  [[ -z "$work" ]] || rm -rf -- "$work"
}

# O mesmo formato que o preflight/fetch.sh aceita no lock: sem zero à esquerda.
check_args() { # <argumentos...>
  local number='(0|[1-9][0-9]*)'
  [[ $# -eq 2 && -n "$2" ]] || die 2 "uso: release-build.sh <tag> <pasta>"
  [[ "$1" =~ ^v$number\.$number\.$number$ && ${#1} -le 32 ]] || die 2 "a tag não tem a forma v1.2.3"
  [[ ! -e "$2" && ! -L "$2" ]] || die 2 "a pasta de saída já existe: $2"
  [[ -d "$(dirname -- "$2")" ]] || die 2 "a pasta acima da de saída não existe: $2"
}

# escolha do executor: a tag tem de estar na origin/main; o ADR 0030 não diz, e
# sem isso uma tag numa branch publicaria código que não passou pelo PR.
check_tree() { # <tag>
  local dirty commit head
  [[ -x "$go" ]] || die 2 ".tools/bin/go ausente; rode bash scripts/tools.sh"
  dirty="$(git -C "$root" status --porcelain --untracked-files=all)" || die 2 "o git status falhou"
  [[ -z "$dirty" ]] || die 2 "a árvore tem mudança fora de commit:"$'\n'"$dirty"
  head="$(git -C "$root" rev-parse --verify --quiet HEAD)" || die 2 "não há commit no HEAD"
  commit="$(git -C "$root" rev-parse --verify --quiet "refs/tags/$1^{commit}")" || die 2 "a tag $1 não existe neste clone"
  [[ "$commit" == "$head" ]] || die 2 "a tag $1 não aponta para o commit do HEAD"
  git -C "$root" merge-base --is-ancestor "$head" refs/remotes/origin/main ||
    die 2 "o commit da tag $1 não está na origin/main (ou o clone não a tem)"
}

# Clona sem modelo nem hook, para nada de fora do commit chegar ao build. As
# tags vêm junto: é delas que o Go tira a versão.
clone_tag() { # <tag>
  src="$work/src"
  { git clone -q --shared --no-checkout --template= -- "$root" "$src" &&
    git -C "$src" -c core.autocrlf=false -c core.hooksPath=/dev/null checkout -q --detach "refs/tags/$1"; } ||
    die 2 "não deu para clonar a tag $1"
}

# Compila com o ambiente fixo. A versão vem da tag: o Go a grava em
# Main.Version, e qualquer desvio (árvore suja, outra tag no mesmo commit, v2
# sem /v2 no módulo) aparece ali.
build() { # <tag> <arquitetura>
  local out="$stage/devstack-linux-$2" info
  (cd -- "$src" && env -u GOEXPERIMENT -u GOAMD64 -u GOARM64 -u GOFIPS140 GOFLAGS='' GOENV=off GOWORK=off \
    GOTOOLCHAIN=local CGO_ENABLED=0 GOOS=linux "GOARCH=$2" \
    "$go" build -trimpath -buildvcs=true -o "$out" ./cmd/devstack) || die 1 "a compilação para linux-$2 falhou"
  info="$(GOENV=off GOTOOLCHAIN=local "$go" version -m "$out")" || die 1 "o go version -m falhou em linux-$2"
  [[ "$info" == *$'\tmod\t'"$MODULE"$'\t'"$1"$'\t'* && "$info" == *"GOARCH=$2"* && "$info" == *CGO_ENABLED=0* ]] ||
    die 1 "o binário linux-$2 não traz a versão $1:"$'\n'"$info"
}

hash_of() { # <nome na pasta>
  local line
  line="$(sha256sum < "$stage/$1")" || die 1 "não deu para calcular o SHA-256 de $1"
  printf '%s' "${line%% *}"
}

# Troca as três linhas vazias, cada uma no lugar e exatamente uma vez.
fill_bootstrap() { # <tag>
  local amd64 arm64
  amd64="$(hash_of devstack-linux-amd64)"
  arm64="$(hash_of devstack-linux-arm64)"
  awk -v version="$1" -v sha256_amd64="$amd64" -v sha256_arm64="$arm64" '
    BEGIN { value["version"] = version; value["sha256_amd64"] = sha256_amd64; value["sha256_arm64"] = sha256_arm64 }
    {
      for (name in value) if ($0 == name "=\"\"") { $0 = name "=\"" value[name] "\""; seen[name]++; break }
      print
    }
    END { for (name in value) if (seen[name] != 1) exit 1 }
  ' "$src/bootstrap.sh" > "$stage/bootstrap.sh" ||
    die 1 "o bootstrap.sh não tem exatamente uma linha vazia de version, sha256_amd64 e sha256_arm64"
}

main() {
  local tag out reported
  local -a names=(devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh)
  check_args "$@"
  tag=$1 out=$2
  check_tree "$tag"
  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  work="$(mktemp -d)" || die 2 "não deu para criar a pasta temporária"
  stage="$(mktemp -d "$(dirname -- "$out")/.release-build.XXXXXX")" || die 2 "não deu para gravar ao lado de $out"
  stage="$(cd -- "$stage" && pwd -P)"
  clone_tag "$tag"
  build "$tag" amd64
  build "$tag" arm64
  reported="$("$stage/devstack-linux-amd64" version --json)" || die 1 "o binário amd64 não rodou"
  [[ "$reported" == *"\"version\":\"$tag\""* ]] || die 1 "o binário amd64 não diz a versão $tag: $reported"
  fill_bootstrap "$tag"
  cp -- "$src/preflight/fetch.sh" "$stage/fetch.sh"
  if [[ -f "$src/windows/install-wsl.ps1" ]]; then
    cp -- "$src/windows/install-wsl.ps1" "$stage/install-wsl.ps1"
    names+=(install-wsl.ps1)
  else
    printf 'release-build: aviso: sem windows/install-wsl.ps1; a pasta sai sem ele\n' >&2
  fi
  (cd -- "$stage" && sha256sum -- "${names[@]}" > SHA256SUMS) || die 1 "não deu para gerar o SHA256SUMS"
  chmod 755 -- "$stage" "$stage/bootstrap.sh" "$stage/fetch.sh"
  mv -T -- "$stage" "$out" || die 1 "não deu para gravar $out"
  stage=""
  printf 'release-build: %s pronta em %s\n' "$tag" "$out"
}

main "$@"
