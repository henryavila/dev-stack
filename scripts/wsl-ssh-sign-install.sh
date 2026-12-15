#!/usr/bin/env bash
# Instala o programa de assinatura do WSL fora do clone (docs/signing.md).
#
# Copia wsl-ssh-sign.sh, wsl-ssh-sign.versions e .github/allowed_signers de um
# ref conferido (padrão refs/remotes/origin/main), lidos do banco de objetos
# do git e nunca da árvore de trabalho, para uma pasta do operador fora de
# qualquer repositório. Assim, trocar para a branch de um PR não troca o
# código que assina nem a lista de chaves que o `git verify-commit` local
# aceita.
#
# A pasta é um link para uma instalação completa, trocado de uma vez; a
# anterior é apagada. Imprime a config do git; só a grava (--global) com
# --apply-git-config. Saída: 0 instalado; 2 erro de uso, de ref ou de destino.
#
# O --ref é um nome completo (refs/...) que existe exatamente assim, ou um SHA
# completo. Um nome curto como origin/main é ambíguo: uma tag origin/main,
# empurrada por quem tem push e trazida pelo fetch, vence o refs/remotes/.
set -euo pipefail
unset CDPATH

prog="wsl-ssh-sign-install"
ref="refs/remotes/origin/main"
dest=""
apply=0
# <caminho no ref>:<nome instalado>:<modo>
files=(
  "scripts/wsl-ssh-sign.sh:wsl-ssh-sign.sh:0755"
  "scripts/wsl-ssh-sign.versions:wsl-ssh-sign.versions:0644"
  ".github/allowed_signers:allowed_signers:0644"
)
staging=""

die() {
  printf '%s: %s\n' "$prog" "$1" >&2
  exit 2
}

usage() {
  echo "uso: $0 [--ref <ref>] [--dest <pasta absoluta>] [--apply-git-config]" >&2
}

# Mesma busca de .git do wsl-ssh-sign.sh, que roda sozinho e não carrega
# arquivo nenhum: o caminho, ou um acima dele, tem `.git`.
in_git_tree() { # <caminho absoluto>
  local d=$1
  while true; do
    if [[ -e "$d/.git" ]]; then
      return 0
    fi
    if [[ "$d" == / || -z "$d" ]]; then
      return 1
    fi
    d="${d%/*}"
    d="${d:-/}"
  done
}

# shellcheck disable=SC2329 # chamada pelo trap EXIT
cleanup() {
  if [[ -n "$staging" ]]; then
    rm -rf -- "$staging"
  fi
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --ref) [[ $# -ge 2 && -n "$2" ]] || { usage; exit 2; }; ref=$2; shift 2 ;;
      --dest) [[ $# -ge 2 && -n "$2" ]] || { usage; exit 2; }; dest=$2; shift 2 ;;
      --apply-git-config) apply=1; shift ;;
      -h | --help) usage; exit 0 ;;
      *) usage; exit 2 ;;
    esac
  done
  if [[ -z "$dest" ]]; then
    [[ -n "${HOME:-}" ]] || die "HOME não definido; use --dest"
    dest="${XDG_DATA_HOME:-$HOME/.local/share}/devstack-dev/signing"
  fi
  [[ "$dest" == /* ]] || die "--dest precisa ser caminho absoluto: $dest"
  dest="${dest%/}"
}

# Escreve os arquivos do commit em $staging, com os modos fixos.
fill_staging() { # <commit>
  local sha=$1 spec path name mode
  for spec in "${files[@]}"; do
    IFS=: read -r path name mode <<<"$spec"
    git cat-file blob "$sha:$path" >"$staging/$name" || die "não consegui ler $path de $sha"
    chmod "$mode" "$staging/$name" || die "não consegui ajustar o modo de $name"
  done
  printf 'ref=%s\ncommit=%s\n' "$ref" "$sha" >"$staging/SOURCE"
  chmod 0644 "$staging/SOURCE" || die "não consegui ajustar o modo de SOURCE"
  chmod 0755 "$staging" || die "não consegui ajustar o modo de $staging"
}

# Troca o link $dest para a instalação nova e apaga a anterior, se era nossa.
swap() {
  local parent=${dest%/*} name=${dest##*/} old="" link
  if [[ -L "$dest" ]]; then
    old="$(readlink -- "$dest")"
  fi
  link="$parent/.$name.link.$$"
  ln -s -- "${staging##*/}" "$link" || die "não consegui criar o link em $parent"
  mv -Tf -- "$link" "$dest" || { rm -f -- "$link"; die "não consegui trocar $dest"; }
  staging=""
  if [[ "$old" == ".$name."* && "$old" != */* && -d "$parent/$old" ]]; then
    rm -rf -- "${parent:?}/$old"
  fi
}

print_config() {
  local cmd
  for cmd in "gpg.format ssh" \
    "gpg.ssh.program $(printf '%q' "$dest/wsl-ssh-sign.sh")" \
    "gpg.ssh.allowedSignersFile $(printf '%q' "$dest/allowed_signers")"; do
    printf 'git config --global %s\n' "$cmd"
  done
}

# Imprime o commit do ref sem a busca por nome curto do git: um nome completo
# é lido pelo show-ref exato (sem ele, refs/remotes/x cairia numa tag
# refs/tags/refs/remotes/x), e um SHA completo, no tamanho do formato do
# repositório, vale como objeto.
resolve_ref() {
  local oid fmt len
  # O SHA tem o tamanho do formato do repositório: num repositório sha1, 64
  # hexadecimais não são objeto, e o git os leria como nome de ref (uma tag).
  fmt="$(git rev-parse --show-object-format 2>/dev/null)" || fmt=""
  case "$fmt" in
    sha1) len=40 ;;
    sha256) len=64 ;;
    *) die "não consegui ler o formato de objeto do repositório: ${fmt:-vazio}" ;;
  esac
  if [[ "$ref" =~ ^[0-9a-f]+$ && ${#ref} -eq $len ]]; then
    oid=$ref
  elif [[ "$ref" == refs/* ]]; then
    oid="$(git show-ref --verify --hash "$ref" 2>/dev/null)" || die "ref não encontrado: $ref"
  else
    die "--ref precisa ser um nome completo (refs/...) ou um SHA completo, nunca um nome curto, que pode ser ambíguo (uma tag origin/main, por exemplo): $ref"
  fi
  git rev-parse --verify --quiet "$oid^{commit}" || die "ref não encontrado: $ref"
}

main() {
  local sha spec path parent
  parse_args "$@"
  git rev-parse --git-dir >/dev/null 2>&1 || die "rode de dentro do clone da devstack"
  sha="$(resolve_ref)" || exit 2
  for spec in "${files[@]}"; do
    path=${spec%%:*}
    git cat-file -e "$sha:$path" 2>/dev/null || die "$path ausente em $ref ($sha)"
  done
  parent=${dest%/*}
  parent=${parent:-/}
  if in_git_tree "$parent"; then
    die "destino dentro de um repositório git: $dest"
  fi
  if [[ -e "$dest" && ! -L "$dest" ]]; then
    die "$dest existe e não é o link de uma instalação; confira e apague à mão"
  fi

  mkdir -p -- "$parent" || die "não consegui criar $parent"
  trap cleanup EXIT
  staging="$(mktemp -d "$parent/.${dest##*/}.XXXXXX")" || die "não consegui criar pasta em $parent"
  fill_staging "$sha"
  swap

  echo "instalado $ref ($sha) em $dest"
  if [[ $apply -eq 1 ]]; then
    git config --global gpg.format ssh
    git config --global gpg.ssh.program "$dest/wsl-ssh-sign.sh"
    git config --global gpg.ssh.allowedSignersFile "$dest/allowed_signers"
    echo "config global do git gravada:"
  else
    echo "para usar, rode (ou repita com --apply-git-config):"
  fi
  print_config
}

main "$@"
