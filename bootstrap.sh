#!/usr/bin/env bash
{
# Instala o devstack num Ubuntu recém-instalado, só com bash, curl e apt:
#   curl -fsSL https://github.com/henryavila/dev-stack/releases/latest/download/bootstrap.sh | bash
# Instala git e gh se faltam, baixa o binário da release, confere o SHA-256 e
# o põe em ~/.local/bin/devstack. Rodar de novo troca o binário pelo mesmo.
# DEVSTACK_BINARY=<arquivo> com DEVSTACK_SHA256=<hash> instala um binário local.
# Sai 0 (instalado), 1 (falhou) ou 2 (não dá para começar). ADR 0030.
# Cortado em qualquer ponto antes da chave da última linha, não executa nada:
# para o bash é erro de sintaxe.

# O job da release preenche estas três linhas na cópia publicada.
version=""
sha256_amd64=""
sha256_arm64=""
base_url="https://github.com/henryavila/dev-stack/releases/download"

die() { # <código> <mensagem>
  printf 'bootstrap: erro: %s\n' "$2" >&2
  exit "$1"
}

# Confere tudo o que não depende de rede antes de mudar a máquina. Deixa em
# want o hash esperado, em url o endereço (vazio com o binário local) e em
# as_root o "sudo " dos comandos do apt (vazio para quem já é root).
check_request() {
  local system uid
  local hash_re='^[0-9a-f]{64}$' version_re='^v[0-9]+\.[0-9]+\.[0-9]+$'
  [[ "${HOME:-}" == /* ]] || die 2 "a variável HOME não aponta para a sua pasta. Rode de novo num terminal aberto com o seu usuário."
  system="$(uname -sm)" || die 2 "o comando uname falhou; não sei qual é esta máquina."
  uid="$(id -u)" || die 2 "o comando id falhou; não sei qual é o seu usuário."
  [[ "$uid" == 0 ]] || as_root="sudo "
  case "$system" in
    "Linux x86_64") arch=amd64 want="$sha256_amd64" ;;
    "Linux aarch64" | "Linux arm64") arch=arm64 want="$sha256_arm64" ;;
    *) die 2 "não há devstack para esta máquina ($system). Use um Ubuntu em x86_64 ou arm64." ;;
  esac
  # Uma das duas definida, mesmo vazia, já pede o binário local: um valor
  # perdido no caminho não pode virar download da release.
  if [[ -n "${DEVSTACK_BINARY+x}${DEVSTACK_SHA256+x}" ]]; then
    [[ -n "${DEVSTACK_BINARY:-}" && -n "${DEVSTACK_SHA256:-}" ]] ||
      die 2 "DEVSTACK_BINARY e DEVSTACK_SHA256 só valem juntas. Preencha as duas ou apague as duas."
    [[ -f "$DEVSTACK_BINARY" && -r "$DEVSTACK_BINARY" ]] ||
      die 2 "não consigo ler o arquivo de DEVSTACK_BINARY: $DEVSTACK_BINARY. Confira o caminho."
    [[ "$DEVSTACK_SHA256" =~ $hash_re ]] ||
      die 2 "DEVSTACK_SHA256 precisa ter 64 caracteres, só 0-9 e a-f minúsculo, como o sha256sum mostra."
    want="$DEVSTACK_SHA256"
    return 0
  fi
  [[ "$version" =~ $version_re && "$sha256_amd64" =~ $hash_re && "$sha256_arm64" =~ $hash_re ]] ||
    die 2 "esta cópia do bootstrap.sh não traz a versão nem os hashes. Use a publicada: https://github.com/henryavila/dev-stack/releases/latest/download/bootstrap.sh"
  url="$base_url/$version/devstack-linux-$arch"
  type -P curl > /dev/null ||
    die 1 "falta o curl. Rode: ${as_root}apt-get update && ${as_root}apt-get install -y curl. Depois rode este script de novo."
}

# Instala git e gh pelo apt, só os que faltam.
install_packages() {
  local p cmd
  local -a missing=()
  for p in git gh; do
    type -P "$p" > /dev/null || missing+=("$p")
  done
  [[ ${#missing[@]} -gt 0 ]] || return 0
  cmd="${as_root}apt-get update && ${as_root}apt-get install -y ${missing[*]}"
  type -P apt-get > /dev/null ||
    die 1 "falta instalar: ${missing[*]}, e esta máquina não tem o apt-get. Instale e rode este script de novo."
  if [[ -n "$as_root" ]]; then
    type -P sudo > /dev/null ||
      die 1 "falta instalar: ${missing[*]}, e esta máquina não tem o sudo. Como root, rode: ${cmd//sudo /}. Depois rode este script de novo."
    sudo -n true 2> /dev/null || { : < /dev/tty; } 2> /dev/null ||
      die 1 "falta instalar: ${missing[*]}, e não há terminal para o sudo pedir a senha. Rode: $cmd. Depois rode este script de novo."
  fi
  printf 'Instalando pelo apt: %s\n' "${missing[*]}"
  { ${as_root:+sudo} apt-get update && ${as_root:+sudo} apt-get install -y "${missing[@]}"; } ||
    die 1 "o apt-get falhou; o motivo está nas linhas acima. Corrija e rode este script de novo. Para testar à parte: $cmd"
  type -P git gh > /dev/null || die 1 "o apt-get terminou, mas ainda falta algum destes: ${missing[*]}. Rode: $cmd"
}

# shellcheck disable=SC2329 # chamada pelo trap
cleanup() {
  if [[ -n "$child" ]]; then
    kill "$child" 2> /dev/null || true
    wait "$child" 2> /dev/null || true
  fi
  [[ -z "$tmp" ]] || rm -f -- "$tmp"
}

# Baixa (ou copia) para um temporário na pasta do destino, confere o hash e só
# então o torna executável e o renomeia por cima do antigo.
install_binary() {
  local got failed=0
  mkdir -p -- "$bin_dir" || die 1 "não consegui criar a pasta $bin_dir. Confira a permissão e o espaço em disco."
  trap cleanup EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 141' PIPE
  trap 'exit 143' TERM
  tmp="$(mktemp "$bin_dir/.devstack.XXXXXX")" || die 1 "não consegui escrever em $bin_dir. Confira a permissão e o espaço em disco."
  if [[ -n "$url" ]]; then
    printf 'Baixando o devstack %s (linux-%s)\n' "$version" "$arch"
    # Em segundo plano com wait, para um sinal ser atendido na hora. O file://
    # só vale se a base do script for trocada, como fazem os testes.
    curl -fsSL --proto '=https,file' --proto-redir '=https' --retry 3 --connect-timeout 30 \
      --speed-limit 1024 --speed-time 60 -o "$tmp" "$url" &
    child=$!
    wait "$child" || failed=$?
    child=""
    # 23 é o curl sem conseguir gravar: o problema é o disco, não a internet.
    [[ "$failed" -ne 23 ]] || die 1 "não consegui gravar o download em $bin_dir. Confira a permissão e o espaço em disco."
    [[ "$failed" -eq 0 ]] || die 1 "não consegui baixar $url. Confira a internet e rode este script de novo."
  else
    cp -- "$DEVSTACK_BINARY" "$tmp" || die 1 "não consegui copiar $DEVSTACK_BINARY para $bin_dir. Confira o espaço em disco."
  fi
  got="$(sha256sum < "$tmp")" || die 1 "não consegui calcular o SHA-256 do arquivo. Rode este script de novo."
  [[ "${got%% *}" == "$want" ]] ||
    die 1 "o SHA-256 do arquivo não confere, e ele não foi instalado (esperado $want, obtido ${got%% *}). Rode de novo; se repetir, não use o arquivo e avise em https://github.com/henryavila/dev-stack/issues"
  chmod 755 -- "$tmp" || die 1 "não consegui tornar o arquivo executável em $bin_dir. Confira a permissão da pasta."
  mv -fT -- "$tmp" "$bin_dir/devstack" ||
    die 1 "não consegui gravar $bin_dir/devstack. Se ele for uma pasta, mude o nome dela e rode este script de novo."
  tmp=""
}

show_next_step() {
  printf 'Pronto: devstack instalado em %s\n' "$bin_dir/devstack"
  if [[ ":${PATH:-}:" == *":$bin_dir:"* || ":${PATH:-}:" == *":$HOME/.local/bin:"* ]]; then
    printf 'Para conferir, rode: devstack version\n'
  else
    printf 'A pasta %s ainda não está no seu PATH. Feche e abra o terminal; se o comando devstack não for achado, ponha esta linha no fim do seu ~/.bashrc:\n' "$bin_dir"
    printf '  export PATH="%s:%s"\n' "$bin_dir" "\$PATH"
  fi
}

main() {
  set -euo pipefail
  # No `curl | bash` a entrada padrão é este script. O sudo usa o terminal.
  exec < /dev/null
  [[ $# -eq 0 ]] || die 2 "este script não recebe argumentos. Rode só: bash bootstrap.sh"
  arch="" want="" url="" as_root="" tmp="" child=""
  check_request
  # Sem as barras do fim do HOME.
  [[ "$HOME" =~ ^(.*[^/])?/*$ ]]
  bin_dir="${BASH_REMATCH[1]}/.local/bin"
  install_packages
  install_binary
  show_next_step
}

main "$@"
}
