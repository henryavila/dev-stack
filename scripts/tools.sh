#!/usr/bin/env bash
# Baixa as ferramentas do gate para .tools/, conferindo o SHA-256 de cada
# arquivo antes de extrair. Falha fechado se o hash não bate.
set -euo pipefail
# CDPATH faz `cd` imprimir o caminho e resolver --dest relativo em outro lugar.
unset CDPATH

root="$(git rev-parse --show-toplevel)"
versions="$root/scripts/tools.versions"
dest="$root/.tools"
usage() { echo "uso: $0 [--versions <arquivo>] [--dest <dir>]" >&2; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --versions) [[ $# -ge 2 ]] || { usage; exit 2; }; versions="$2"; shift 2 ;;
    --dest) [[ $# -ge 2 ]] || { usage; exit 2; }; dest="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) usage; exit 2 ;;
  esac
done

# Decisão do executor: erro de uso e arquivo de versões ausente saem com 2,
# como a plataforma não suportada; hash diferente sai com 1.
if [[ ! -f "$versions" ]]; then
  echo "tools.sh: arquivo de versões não encontrado: $versions" >&2
  exit 2
fi

# Antes de qualquer efeito (mkdir, download): nada é criado em plataforma errada.
if [[ "$(uname -s)" != "Linux" || "$(uname -m)" != "x86_64" ]]; then
  echo "tools.sh: plataforma não suportada: $(uname -s) $(uname -m) (só Linux x86_64)" >&2
  exit 2
fi

# O arquivo de versões é a única fonte das chaves: descarta variáveis herdadas
# do ambiente com o mesmo esquema de nomes, para que uma chave ausente no
# arquivo falhe como declaração incompleta em vez de ser preenchida por fora.
while IFS= read -r inherited; do
  unset "$inherited"
done < <(compgen -e | grep -E '^(TOOLS|[[:alnum:]_]+_(version|file|url|sha256))$' || true)

# A declaração inteira é validada antes de qualquer efeito: uma linha
# inválida no fim do arquivo não deixa pasta criada nem download feito (ADR
# 0014, D05-20). Saem 2, sem efeito nenhum:
#   - antes do source, linha que não é comentário, vazia (só espaço e tab;
#     \r, \f e \v não são branco) ou atribuição simples
#     de TOOLS ou de <ferramenta>_(version|file|url|sha256), com o valor entre
#     aspas duplas sem $, crase, \ nem aspas (o source só atribui);
#   - depois, TOOLS vazio, nome de ferramenta fora de [A-Za-z][A-Za-z0-9_-]*,
#     chave ausente ou vazia, versão ou arquivo que não é um nome simples (sem
#     /, sem começar por . ou -), URL que não é https:// ou file:// terminada
#     em / e SHA-256 que não tem 64 caracteres hexadecimais minúsculos.
incomplete() { echo "tools.sh: declaração incompleta: $1 em $versions" >&2; exit 2; }
invalid() { echo "tools.sh: declaração inválida: $1 em $versions" >&2; exit 2; }
[[ -r "$versions" ]] || invalid "arquivo ilegível"
blank_re=$'^[ \t]*(#.*)?$'
line_re='^(TOOLS|[A-Za-z_][A-Za-z0-9_]*_(version|file|url|sha256))="[^"$`\\]*"$'
lineno=0
while IFS= read -r line || [[ -n "$line" ]]; do
  lineno=$((lineno + 1))
  [[ "$line" =~ $blank_re || "$line" =~ $line_re ]] ||
    invalid "linha $lineno não é atribuição simples"
done < "$versions"

# shellcheck source=/dev/null
source "$versions"

name_re='^[A-Za-z0-9][A-Za-z0-9._+-]*$'
read -r -a tools_list <<< "${TOOLS:-}"
[[ ${#tools_list[@]} -gt 0 ]] || incomplete "TOOLS não declarado"
for tool in "${tools_list[@]}"; do
  [[ "$tool" =~ ^[A-Za-z][A-Za-z0-9_-]*$ ]] || invalid "nome de ferramenta inválido ($tool)"
  prefix="${tool//-/_}"
  for key in version file url sha256; do
    var="${prefix}_$key"
    [[ -n "${!var-}" ]] || incomplete "$var ausente ou vazio para $tool"
  done
  var="${prefix}_version"
  [[ "${!var}" =~ $name_re ]] || invalid "$var não é um nome simples"
  var="${prefix}_file"
  [[ "${!var}" =~ $name_re ]] || invalid "$var não é um nome simples"
  var="${prefix}_url"
  [[ "${!var}" =~ ^(https|file)://[^[:space:]]+/$ ]] || invalid "$var não é https:// ou file:// terminada em /"
  var="${prefix}_sha256"
  [[ "${!var}" =~ ^[0-9a-f]{64}$ ]] || invalid "$var não tem 64 caracteres hexadecimais"
done

# --dest pode vir relativo; resolve para absoluto antes de criar links, senão
# os links de bin/ apontam para caminho relativo ao diretório atual e quebram.
mkdir -p "$dest"
dest="$(cd -- "$dest" && pwd -P)"

cache="$dest/cache"
bin="$dest/bin"
mkdir -p "$cache" "$bin"

tmp_download=""
tmp_extract=""
cleanup() {
  [[ -z "$tmp_download" ]] || rm -f "$tmp_download"
  [[ -z "$tmp_extract" ]] || rm -rf "$tmp_extract"
}
trap cleanup EXIT

sha_of() {
  local out
  out="$(sha256sum "$1")"
  printf '%s' "${out%% *}"
}

hash_error() { echo "tools.sh: hash inválido para $1: esperado $2, obtido $3" >&2; exit 1; }

# Falha de rede que pode passar: resolução e conexão (5, 6, 7), transferência
# cortada ou parada (18, 28), TLS que cai no handshake ou no meio (35, 52, 55,
# 56), stream do HTTP/2 (92) e, com o 22 do -f, só 408, 429 e 5xx.
transient() { # <código do curl> <status http>
  case "$1" in
    5 | 6 | 7 | 18 | 28 | 35 | 52 | 55 | 56 | 92) return 0 ;;
    22) [[ "$2" =~ ^(408|429|5[0-9][0-9])$ ]] ;;
    *) return 1 ;;
  esac
}

# No máximo 4 tentativas, com 2, 4 e 8 s de espera, e nenhuma nova depois de
# 100 s. Cada uma desiste da conexão em 20 s, da transferência parada em 30 s
# e de tudo em 300 s: sem rede, o erro sai em menos de 2 minutos.
# escolha do executor: download que não acontece sai 2 (incompleto).
download() { # <ferramenta> <url> <destino>
  local tool=$1 url=$2 out=$3 attempt=0 status http start now
  start="$(date +%s)"
  while :; do
    attempt=$((attempt + 1))
    status=0
    http="$(curl -fsSL --connect-timeout 20 --speed-limit 1 --speed-time 30 --max-time 300 \
      -w '%{http_code}' -o "$out" "$url")" || status=$?
    [[ $status -ne 0 ]] || return 0
    now="$(date +%s)"
    if ! transient "$status" "$http" || [[ $attempt -ge 4 || $((now - start)) -ge 100 ]]; then
      break
    fi
    sleep $((1 << attempt))
  done
  echo "tools.sh: não foi possível baixar $tool de $url (curl $status, $attempt tentativa(s))" >&2
  exit 2
}

fetch() { # <ferramenta> <url> <arquivo> <sha esperado>
  local tool=$1 url=$2 file=$3 expected=$4
  local archive="$cache/$file" got
  if [[ ! -f "$archive" ]]; then
    tmp_download="$cache/.$file.$$"
    download "$tool" "$url$file" "$tmp_download"
    mv -f "$tmp_download" "$archive"
    tmp_download=""
  fi
  got="$(sha_of "$archive")"
  if [[ "$got" != "$expected" ]]; then
    rm -f "$archive"
    hash_error "$tool" "$expected" "$got"
  fi
}

binaries() { # <ferramenta>
  case "$1" in
    go) printf 'go gofmt' ;;
    *) printf '%s' "$1" ;;
  esac
}

link() { # <dir instalado> <nome do binário>
  local target
  target="$(find "$1" -type f -name "$2" -perm -u+x -print -quit)"
  if [[ -z "$target" ]]; then
    echo "tools.sh: binário $2 não encontrado em $1" >&2
    exit 1
  fi
  ln -sfn "$target" "$bin/.$2.$$"
  mv -Tf "$bin/.$2.$$" "$bin/$2"
}

is_elf() { # <arquivo>
  local magic=""
  IFS= read -r -n 4 -d '' magic <"$1" || :
  [[ "$magic" == $'\x7fELF' ]]
}

install() { # <ferramenta> <versão> <arquivo>
  local tool=$1 version=$2 archive="$cache/$3"
  local dir="$dest/$tool-$version"
  local name names=() sha marker=""
  sha="$(sha_of "$archive")"
  [[ ! -f "$dir/.installed" ]] || marker="$(cat "$dir/.installed")"
  if [[ "$marker" != "$sha" ]]; then
    tmp_extract="$(mktemp -d "$dest/.extract.XXXXXX")"
    case "$archive" in
      *.tar.gz) tar -xzf "$archive" -C "$tmp_extract" ;;
      *.tar.xz) tar -xJf "$archive" -C "$tmp_extract" ;;
      *)
        # Binário solto (ex.: shfmt): só ELF; o resto é formato desconhecido.
        if ! is_elf "$archive"; then
          echo "tools.sh: formato desconhecido: $archive" >&2; exit 1
        fi
        cp "$archive" "$tmp_extract/$tool"
        chmod 0755 "$tmp_extract/$tool"
        ;;
    esac
    rm -rf "$dir"
    mv "$tmp_extract" "$dir"
    tmp_extract=""
    printf '%s\n' "$sha" > "$dir/.installed"
  fi
  read -ra names <<< "$(binaries "$tool")"
  for name in "${names[@]}"; do link "$dir" "$name"; done
}

for tool in "${tools_list[@]}"; do
  prefix="${tool//-/_}"
  version_var="${prefix}_version"
  file_var="${prefix}_file"
  url_var="${prefix}_url"
  sha_var="${prefix}_sha256"
  version="${!version_var}"
  file="${!file_var}"
  url="${!url_var}"
  sha="${!sha_var}"
  fetch "$tool" "$url" "$file" "$sha"
  install "$tool" "$version" "$file"
  echo "$tool $version"
done

# Todo link de bin/ precisa resolver para um alvo executável; link quebrado
# (por exemplo, de uma instalação antiga) é erro.
for installed_link in "$bin"/*; do
  [[ -e "$installed_link" || -L "$installed_link" ]] || continue
  if [[ ! -x "$installed_link" ]]; then
    echo "tools.sh: link quebrado ou não executável em $bin: $installed_link" >&2
    exit 1
  fi
done
