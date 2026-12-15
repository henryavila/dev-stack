#!/usr/bin/env bash
# Testes da declaração de scripts/tools.versions em scripts/tools.sh: chave
# ausente, formato de cada chave e linha que não é atribuição simples saem 2
# antes de qualquer efeito (ADR 0014, D05-20). Sem rede: o curl falso só
# registra a chamada.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes do tools.sh, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/tools_testlib.sh"

SHA_OK="$(printf '0%.0s' {1..64})"

# curl falso que só registra a chamada em <dir>/curl.log e falha.
logging_curl() { # <dir>
  mkdir -p "$1/fakebin"
  printf '#!/usr/bin/env bash\necho chamado >> %q\nexit 1\n' "$1/curl.log" >"$1/fakebin/curl"
  chmod +x "$1/fakebin/curl"
}

# As quatro chaves válidas de uma ferramenta, com uma delas trocada
# (chave=valor) ou apagada (chave=-).
tool_lines() { # <prefixo> [chave=valor]
  local key value
  for key in version file url sha256; do
    case "$key" in
      version) value="1.0.0" ;;
      file) value="ferramenta.tar.gz" ;;
      url) value="https://exemplo.invalid/v1/" ;;
      sha256) value="$SHA_OK" ;;
    esac
    [[ "${2:-}" != "$key="* ]] || value="${2#*=}"
    [[ "$value" == - ]] || printf '%s_%s="%s"\n' "$1" "$key" "$value"
  done
}

# Roda o tools.sh com <dir>/versions e confere: código 2, <mensagem> no
# stderr, nenhum pai do --dest criado e nenhum download.
expect_refused() { # <dir> <variante> <mensagem>
  local dir=$1 rc=0
  PATH="$dir/fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/novo/x" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "$2: código $rc, esperado 2"; cat "$dir/err"; return 1; }
  grep -F "$3" "$dir/err" >/dev/null || { echo "$2: stderr não diz $3"; cat "$dir/err"; return 1; }
  [[ ! -e "$dir/novo" ]] || { echo "$2: --dest criado antes de validar"; return 1; }
  [[ ! -e "$dir/curl.log" ]] || { echo "$2: download antes de validar"; return 1; }
}

case_chave_ausente() { # <dir>
  local dir=$1 sha rc=0
  sha="$(real_sha shellcheck)"
  write_versions "$dir/versions" shellcheck
  grep -v '^shellcheck_sha256=' "$dir/versions" >"$dir/versions_sem_sha"
  shellcheck_sha256="$sha" run_tools --versions "$dir/versions_sem_sha" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "código $rc, esperado 2"; return 1; }
  grep -F "declaração incompleta" "$dir/err" >/dev/null ||
    { echo "stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
  [[ ! -e "$dir/dest/bin/shellcheck" && ! -L "$dir/dest/bin/shellcheck" ]] ||
    { echo "bin/shellcheck foi criado"; return 1; }
}

case_tools_ausente() { # <dir>
  local dir=$1 rc=0
  write_versions "$dir/versions" shellcheck
  grep -v '^TOOLS=' "$dir/versions" >"$dir/versions_sem_tools"
  run_tools --versions "$dir/versions_sem_tools" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "sem TOOLS: código $rc, esperado 2"; return 1; }
  grep -F "declaração incompleta" "$dir/err" >/dev/null ||
    { echo "sem TOOLS: stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
  rc=0
  TOOLS="shellcheck" run_tools --versions "$dir/versions_sem_tools" --dest "$dir/dest" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ $rc -eq 2 ]] || { echo "TOOLS no ambiente: código $rc, esperado 2"; return 1; }
  grep -F "declaração incompleta" "$dir/err" >/dev/null ||
    { echo "TOOLS no ambiente: stderr não diz declaração incompleta"; cat "$dir/err"; return 1; }
}

# D05-20: a declaração inteira é validada antes de qualquer efeito. A primeira
# ferramenta está completa e válida e a falta vem no fim. Nada é baixado nem
# criado, nem o pai do --dest.
case_declaracao_antes_de_efeito() { # <dir>
  local dir=$1 variant
  logging_curl "$dir"
  for variant in vazia ausente sem-chaves; do
    {
      printf 'TOOLS="shellcheck shfmt"\n'
      tool_lines shellcheck
      case "$variant" in
        vazia) tool_lines shfmt sha256= ;;
        ausente) tool_lines shfmt sha256=- ;;
      esac
    } >"$dir/versions"
    expect_refused "$dir" "$variant" "declaração incompleta" || return 1
  done
}

# Controle: a mesma declaração, válida, com comentários e linhas vazias,
# passa da validação e chega ao download (o curl falso registra e falha).
case_declaracao_valida() { # <dir>
  local dir=$1 rc=0
  logging_curl "$dir"
  {
    printf '# comentário\n\n  # recuado\n\t# com tab\n \t \nTOOLS="shellcheck shfmt"\n'
    tool_lines shellcheck
    tool_lines shfmt url=file:///tmp/fixture/
  } >"$dir/versions"
  PATH="$dir/fakebin:$PATH" run_tools --versions "$dir/versions" --dest "$dir/novo/x" \
    >"$dir/out" 2>"$dir/err" || rc=$?
  [[ -e "$dir/curl.log" ]] || { echo "não chegou ao download (código $rc)"; cat "$dir/err"; return 1; }
  ! grep -F "declaração" "$dir/err" >/dev/null || { cat "$dir/err"; return 1; }
}

# F1: o valor de cada chave vira caminho ou URL; formato errado na última
# linha sai 2 antes de qualquer efeito.
case_formato_antes_de_efeito() { # <dir>
  local dir=$1 variant tools
  logging_curl "$dir"
  for variant in 'sha256=nao-hex' "sha256=${SHA_OK:1}" "sha256=${SHA_OK}0" \
    "sha256=${SHA_OK:1}A" 'file=../../fora' 'file=a/b.tar.gz' 'file=.oculto' \
    'version=../x' 'version=1/2' 'url=http://exemplo.invalid/' \
    'url=https://exemplo.invalid/sem-barra' 'url=https://exemplo.invalid/a b/' \
    'url=/caminho/local/' 'tool=x.y' 'tool=-x' 'tool=../x'; do
    tools="shellcheck shfmt"
    [[ "$variant" != tool=* ]] || tools="shellcheck ${variant#tool=}"
    {
      printf 'TOOLS="%s"\n' "$tools"
      tool_lines shellcheck
      [[ "$variant" == tool=* ]] || tool_lines shfmt "$variant"
    } >"$dir/versions"
    expect_refused "$dir" "$variant" "declaração inválida" || return 1
  done
}

# F2: o arquivo é lido por source; antes dele, toda linha que não é
# comentário nem vazia tem de ser atribuição simples de uma chave do esquema.
# Uma linha de comando não roda. R3: \r, \f e \v não são branco (o bash
# rodaria a linha como comando e sairia 127).
case_linha_antes_do_source() { # <dir>
  local dir=$1 line
  local -a lines=('TOOLS = "shellcheck"' 'shfmt_version' "touch $dir/marca"
    "shfmt_url=\"\$(touch $dir/marca)/\"" "shfmt_url=\"\`touch $dir/marca\`/\""
    'shfmt_file="a\\b"' 'shfmt_file=a' "shfmt_file='a'" 'export shfmt_file="a"'
    'PATH="/x"' 'shfmt_version="1" ; touch x' ' shfmt_version="1"'
    $'\r' $'\f' $'\v' $' \r' $'\r# comentário' 'TOOLS="shellcheck"'$'\r')
  logging_curl "$dir"
  for line in "${lines[@]}" "touch $dir/marca#sem-fim"; do
    {
      printf 'TOOLS="shellcheck"\n'
      tool_lines shellcheck
      if [[ "$line" == *'#sem-fim' ]]; then
        printf '%s' "touch $dir/marca"
      else
        printf '%s\n' "$line"
      fi
    } >"$dir/versions"
    expect_refused "$dir" "$line" "declaração inválida" || return 1
    [[ ! -e "$dir/marca" ]] || { echo "$line: a linha rodou"; return 1; }
  done
}

tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_chave_ausente "$tmp" )
run_case "chave ausente no arquivo não vem do ambiente" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_tools_ausente "$tmp" )
run_case "TOOLS ausente do arquivo é declaração incompleta" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_declaracao_antes_de_efeito "$tmp" )
run_case "declaração incompleta no fim não baixa nem cria nada" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_declaracao_valida "$tmp" )
run_case "declaração válida, com comentários, chega ao download" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_formato_antes_de_efeito "$tmp" )
run_case "SHA, arquivo, versão, URL ou nome em formato errado no fim sai 2 sem efeito" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_linha_antes_do_source "$tmp" )
run_case "linha que não é atribuição simples sai 2 antes do source" $?

finish
