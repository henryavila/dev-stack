#!/usr/bin/env bash
# gpg.ssh.program do git no WSL (docs/signing.md).
#
# `-Y sign` assina pelo ssh-keygen.exe do OpenSSH do Windows fixado em
# wsl-ssh-sign.versions, o único que enxerga o token FIDO2 no USB: o conteúdo
# e a chave são copiados para uma pasta própria no %TEMP% do Windows, que é
# apagada no fim, com ou sem falha. Qualquer outra chamada (verify,
# find-principals, check-novalidate, -l...) vai sem mudança ao ssh-keygen do
# Linux, para o `git verify-commit` funcionar no WSL e na CI.
#
# Antes de cada assinatura, confere a versão pelo banner do ssh.exe e o
# SHA-256 do ssh-keygen.exe contra os valores fixados (ADR 0018, D05-13).
#
# Saída: o código do ssh-keygen; 2 quando nada foi assinado por erro de uso,
# de ambiente, de versão do OpenSSH do Windows ou de hash do ssh-keygen.exe.
#
# Roda só da cópia que scripts/wsl-ssh-sign-install.sh instala fora do clone:
# dentro de um repositório git, o script pode ser o de uma branch de PR.
set -euo pipefail
unset CDPATH

prog="wsl-ssh-sign"
# Roda com o diretório do repositório que está sendo assinado, que não é o da
# devstack: o arquivo de versões é achado pelo caminho do próprio script.
self="$(readlink -f -- "${BASH_SOURCE[0]}")"
versions="${self%/*}/wsl-ssh-sign.versions"

openssh_version=""
openssh_banner=""
openssh_dir=""
openssh_keygen_sha256=""
openssh_linux=""
work=""

die() {
  printf '%s: %s\n' "$prog" "$1" >&2
  exit 2
}

# Verdadeiro quando o diretório, ou um acima dele, tem `.git`. Só olha o disco,
# sem chamar o git, para GIT_DIR e afins não mudarem a resposta.
in_git_tree() { # <dir absoluto>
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

# Verdadeiro quando a chamada pede `-Y sign`, em qualquer posição.
is_sign() {
  local arg prev=""
  for arg in "$@"; do
    if [[ "$arg" == "-Ysign" || ("$prev" == "-Y" && "$arg" == "sign") ]]; then
      return 0
    fi
    prev=$arg
  done
  return 1
}

passthrough() {
  local keygen
  keygen="$(type -P ssh-keygen)" || die "ssh-keygen do Linux não encontrado no PATH"
  exec "$keygen" "$@"
}

# Lê só linhas nome="valor"; nada do arquivo é executado.
load_versions() {
  local line name value n=0
  [[ -r "$versions" ]] || die "arquivo de versões ilegível: $versions"
  while IFS= read -r line || [[ -n "$line" ]]; do
    n=$((n + 1))
    line="${line%$'\r'}"
    if [[ -z "$line" || "$line" == \#* ]]; then
      continue
    fi
    if [[ ! "$line" =~ ^([a-z][a-z0-9_]*)=\"([^\"]*)\"$ ]]; then
      die "linha $n inválida em $versions (esperado nome=\"valor\")"
    fi
    name=${BASH_REMATCH[1]}
    value=${BASH_REMATCH[2]}
    case "$name" in
      openssh_version) openssh_version=$value ;;
      openssh_banner) openssh_banner=$value ;;
      openssh_dir) openssh_dir=$value ;;
      openssh_keygen_sha256) openssh_keygen_sha256=$value ;;
    esac
  done <"$versions"
  if [[ -z "$openssh_version" || -z "$openssh_banner" || -z "$openssh_dir" || -z "$openssh_keygen_sha256" ]]; then
    die "declaração incompleta em $versions: openssh_version, openssh_banner, openssh_dir e openssh_keygen_sha256 são obrigatórios"
  fi
  if [[ ! "$openssh_keygen_sha256" =~ ^[0-9a-fA-F]{64}$ ]]; then
    die "openssh_keygen_sha256 não preenchido em $versions (\"$openssh_keygen_sha256\" não é um SHA-256): grave o hash do ssh-keygen.exe da versão fixada (docs/signing.md); nada foi assinado"
  fi
  openssh_keygen_sha256=${openssh_keygen_sha256,,}
}

version_error() { # <encontrada>
  die "OpenSSH do Windows em $openssh_dir: esperada $openssh_banner (Win32-OpenSSH $openssh_version), encontrada $1; nada foi assinado"
}

# Confere a pasta fixada e a versão pelo `ssh.exe -V` da mesma pasta.
check_openssh() {
  local found
  type -P wslpath >/dev/null || die "wslpath não encontrado: a assinatura pelo Windows só roda no WSL"
  openssh_linux="$(wslpath -u "$openssh_dir" 2>/dev/null)" || openssh_linux=""
  if [[ -z "$openssh_linux" || ! -x "$openssh_linux/ssh-keygen.exe" ]]; then
    version_error "nenhum ssh-keygen.exe"
  fi
  if [[ ! -x "$openssh_linux/ssh.exe" ]]; then
    version_error "nenhum ssh.exe"
  fi
  found="$("$openssh_linux/ssh.exe" -V 2>&1 </dev/null)" || found=""
  found="${found%%$'\n'*}"
  found="${found%$'\r'}"
  found="${found%%, *}"
  [[ "$found" == "$openssh_banner" ]] || version_error "${found:-saída vazia de ssh.exe -V}"
  check_keygen_hash
}

# Confere o SHA-256 do ssh-keygen.exe que vai assinar: um ssh-keygen.exe
# trocado na pasta, com o mesmo banner no ssh.exe, não assina. O sha256sum vai
# por caminho absoluto: um falso antes no PATH imprimiria o hash fixado.
check_keygen_hash() {
  local exe="$openssh_linux/ssh-keygen.exe" sum
  sum="$(/usr/bin/sha256sum 2>/dev/null <"$exe")" || sum=""
  sum="${sum%% *}"
  if [[ ! "$sum" =~ ^[0-9a-f]{64}$ ]]; then
    die "não consegui calcular o SHA-256 de $exe; nada foi assinado"
  fi
  if [[ "$sum" != "$openssh_keygen_sha256" ]]; then
    die "ssh-keygen.exe em $openssh_dir: SHA-256 esperado $openssh_keygen_sha256, encontrado $sum; nada foi assinado"
  fi
}

# Imprime o %TEMP% do Windows como caminho do Linux.
windows_temp() {
  local raw dir
  type -P cmd.exe >/dev/null || die "cmd.exe não encontrado: sem interop com o Windows"
  # cmd.exe reclama de diretório atual em caminho UNC; a pasta do OpenSSH é
  # caminho do Windows.
  raw="$(cd -- "$openssh_linux" && cmd.exe /d /c 'echo %TEMP%' 2>/dev/null)" || raw=""
  raw="${raw%%$'\n'*}"
  raw="${raw%%$'\r'*}"
  if [[ -z "$raw" || "$raw" == *%* ]]; then
    die "não consegui ler o %TEMP% do Windows pelo cmd.exe"
  fi
  dir="$(wslpath -u "$raw" 2>/dev/null)" || dir=""
  [[ -n "$dir" && -d "$dir" ]] || die "%TEMP% do Windows não é uma pasta acessível: $raw"
  printf '%s\n' "$dir"
}

# shellcheck disable=SC2329 # chamada pelo trap EXIT
cleanup() {
  if [[ -n "$work" ]]; then
    rm -rf -- "$work"
  fi
}

# Copia a chave e o par dela para $work, como o ssh-keygen os acha: -f
# <privada> com <privada>.pub ao lado, ou -f <chave>.pub com a privada (ou o
# identificador FIDO2) sem o .pub. Imprime o nome da cópia que vai no -f.
stage_key() { # <chave>
  local key=$1 name=key pair="$1.pub" pair_name=key.pub
  if [[ "$key" == *.pub ]]; then
    name=key.pub pair=${key%.pub} pair_name=key
  fi
  cp -- "$key" "$work/$name" || die "não consegui copiar a chave $key"
  if [[ -f "$pair" ]]; then
    cp -- "$pair" "$work/$pair_name" || die "não consegui copiar $pair"
  fi
  # O ssh-keygen recusa chave privada legível por outros.
  chmod 600 "$work/$name" || die "não consegui ajustar as permissões em $work"
  if [[ -f "$work/$pair_name" ]]; then
    chmod 600 "$work/$pair_name" || die "não consegui ajustar as permissões em $work"
  fi
  printf '%s' "$name"
}

# Copia o conteúdo a assinar para $work/buffer.
stage_buffer() { # <arquivo ou vazio para stdin>
  local file=$1
  if [[ -n "$file" ]]; then
    cp -- "$file" "$work/buffer" || die "não consegui copiar o arquivo a assinar"
  else
    cat >"$work/buffer" || die "não consegui ler o conteúdo da entrada padrão"
  fi
}

# Entrega a assinatura onde o ssh-keygen entregaria: <arquivo>.sig, ou a
# saída padrão quando o conteúdo veio da entrada padrão. O CR de fim de linha
# do Windows sai, para o ssh-keygen do Linux ler a assinatura.
deliver() { # <arquivo ou vazio>
  local file=$1 sig="$work/buffer.sig"
  [[ -s "$sig" ]] || die "ssh-keygen.exe terminou sem erro, mas não gerou a assinatura"
  if [[ -z "$file" ]]; then
    tr -d '\r' <"$sig" || die "não consegui escrever a assinatura na saída padrão"
    return 0
  fi
  if ! tr -d '\r' <"$sig" >"$file.sig.$$" || ! mv -f -- "$file.sig.$$" "$file.sig"; then
    rm -f -- "$file.sig.$$"
    die "não consegui gravar $file.sig"
  fi
}

sign() {
  local key="" rc=0 temp key_name win_key win_buf
  local -a pass=() files=()
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -Y) [[ "${2:-}" == sign ]] || die "uso: -Y sign"; shift 2 ;;
      -Ysign) shift ;;
      -n | -O) [[ $# -ge 2 ]] || die "uso: $1 sem valor"; pass+=("$1" "$2"); shift 2 ;;
      -n?* | -O?*) pass+=("$1"); shift ;;
      -f) [[ $# -ge 2 ]] || die "uso: -f sem valor"; key=$2; shift 2 ;;
      -f?*) key=${1#-f}; shift ;;
      -U | -q | -v) pass+=("$1"); shift ;;
      --) shift; files+=("$@"); break ;;
      -*) die "opção não suportada em -Y sign: $1" ;;
      *) files+=("$1"); shift ;;
    esac
  done
  [[ -n "$key" ]] || die "uso: -Y sign exige -f <chave>"
  [[ -r "$key" ]] || die "chave ilegível: $key"
  [[ ${#files[@]} -le 1 ]] || die "uso: -Y sign assina um arquivo por vez"
  files+=("")
  if [[ -n "${files[0]}" && ! -r "${files[0]}" ]]; then
    die "arquivo a assinar ilegível: ${files[0]}"
  fi

  load_versions
  check_openssh
  temp="$(windows_temp)" || exit 2

  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  work="$(mktemp -d "$temp/devstack-ssh-sign.XXXXXX")" || die "não consegui criar pasta temporária em $temp"
  key_name="$(stage_key "$key")" || exit 2
  stage_buffer "${files[0]}"
  win_key="$(wslpath -w "$work/$key_name")" || die "wslpath -w falhou para $work/$key_name"
  win_buf="$(wslpath -w "$work/buffer")" || die "wslpath -w falhou para $work/buffer"

  # A saída do ssh-keygen.exe vai para o stderr: o stdout é só da assinatura.
  (cd -- "$work" && "$openssh_linux/ssh-keygen.exe" -Y sign "${pass[@]}" -f "$win_key" "$win_buf") >&2 || rc=$?
  if [[ $rc -ne 0 ]]; then
    exit "$rc"
  fi
  deliver "${files[0]}"
}

main() {
  if in_git_tree "${self%/*}"; then
    die "recuso rodar de dentro de um repositório git (${self%/*}): instale com scripts/wsl-ssh-sign-install.sh (docs/signing.md)"
  fi
  if is_sign "$@"; then
    sign "$@"
  else
    passthrough "$@"
  fi
}

main "$@"
