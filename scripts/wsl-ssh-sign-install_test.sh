#!/usr/bin/env bash
# Testes de comportamento de scripts/wsl-ssh-sign-install.sh. Cada caso monta
# um "origin" bare e um clone temporários; o Windows é falso
# (wsl-ssh-sign_testlib.sh).
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=/dev/null
source "$SCRIPT_DIR/wsl-ssh-sign_testlib.sh"
INSTALL="$SCRIPT_DIR/wsl-ssh-sign-install.sh"

export GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=teste GIT_AUTHOR_EMAIL=teste@example.invalid
export GIT_COMMITTER_NAME=teste GIT_COMMITTER_EMAIL=teste@example.invalid
unset XDG_DATA_HOME

# origin bare com a main (os três arquivos e o instalador) e um clone dela.
make_clone() { # <dir> <linha do allowed_signers>
  local dir=$1 work="$1/work"
  mkdir -p "$dir/home"
  export HOME="$dir/home" GIT_CONFIG_GLOBAL="$dir/home/.gitconfig"
  : >"$GIT_CONFIG_GLOBAL"
  git init -q --bare -b main "$dir/origin.git" || return 1
  git init -q -b main "$work" || return 1
  mkdir -p "$work/scripts" "$work/.github"
  cp "$SIGN" "$INSTALL" "$work/scripts/"
  # O .versions com o hash do ssh-keygen.exe falso (pin_keygen do setup_fakes).
  cp "$dir/versions.pinned" "$work/scripts/wsl-ssh-sign.versions"
  printf '%s\n' "$2" >"$work/.github/allowed_signers"
  git -C "$work" add -A && git -C "$work" commit -q -m main || return 1
  git -C "$work" push -q "$dir/origin.git" main 2>/dev/null || return 1
  git clone -q "$dir/origin.git" "$dir/clone" 2>/dev/null
}

DEST_REL=".local/share/devstack-dev/signing"

run_install() { # <dir> <args...>
  local dir=$1
  shift
  STATUS=0
  (cd "$dir/clone" && PATH="$dir/fakebin:$SAFE_PATH" "$INSTALL" "$@") \
    >"$dir/out" 2>"$dir/err" || STATUS=$?
}

expect_status() { # <dir> <código>
  [[ $STATUS -eq $2 ]] && return 0
  echo "código $STATUS, esperado $2"
  cat "$1/err"
  return 1
}

case_ref_inexistente() { # <dir>
  local dir=$1
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  run_install "$dir" --ref refs/remotes/origin/nao-existe
  expect_status "$dir" 2 || return 1
  [[ ! -e "$dir/home/.local/share/devstack-dev" ]] || { echo "criou algo no destino"; return 1; }
}

# Lê do ref, nunca da árvore de trabalho; modos 0755/0644; config global só
# com --apply-git-config.
case_nao_le_arvore() { # <dir>
  local dir=$1 dest="$1/home/$DEST_REL" f
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  printf 'openssh_banner="adulterado"\n' >>"$dir/clone/scripts/wsl-ssh-sign.versions"
  printf 'agente@example.invalid ssh-ed25519 BBBB\n' >>"$dir/clone/.github/allowed_signers"
  printf 'touch PR-CODE-RAN\n' >>"$dir/clone/scripts/wsl-ssh-sign.sh"
  run_install "$dir"
  expect_status "$dir" 0 || return 1
  for f in scripts/wsl-ssh-sign.sh scripts/wsl-ssh-sign.versions .github/allowed_signers; do
    cmp -s <(git -C "$dir/clone" show "refs/remotes/origin/main:$f") "$dest/${f##*/}" ||
      { echo "$f instalado não é o de origin/main"; return 1; }
  done
  [[ "$(stat -c %a "$dest/wsl-ssh-sign.sh")" == 755 ]] || { echo "script sem 0755"; return 1; }
  [[ "$(stat -c %a "$dest/wsl-ssh-sign.versions")" == 644 ]] || { echo "versions sem 0644"; return 1; }
  [[ "$(stat -c %a "$dest/allowed_signers")" == 644 ]] || { echo "allowed_signers sem 0644"; return 1; }
  [[ ! -s "$GIT_CONFIG_GLOBAL" ]] || { echo "mudou a config global sem --apply-git-config"; return 1; }
  [[ "$(cat "$dir/out")" == *"gpg.ssh.program $dest/wsl-ssh-sign.sh"* ]] ||
    { echo "não imprimiu a config"; cat "$dir/out"; return 1; }
}

# Quem tem push empurra uma tag origin/main para um commit dele, e o fetch do
# operador a traz: o git resolveria o nome curto pela tag. O padrão é o nome
# completo, um nome curto no --ref é recusado, um nome completo só vale se
# existe exatamente assim, um SHA só no tamanho do formato do repositório, e
# um SHA completo (o bootstrap) continua aceito.
case_tag_ambigua() { # <dir>
  local dir=$1 dest="$1/home/$DEST_REL" clone="$1/clone" main_sha f hex64
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  git -C "$dir/work" switch -q -c pr || return 1
  printf 'touch "%s/PR-CODE-RAN"\n' "$dir" >>"$dir/work/scripts/wsl-ssh-sign.sh"
  printf 'agente@example.invalid ssh-ed25519 BBBB\n' >"$dir/work/.github/allowed_signers"
  git -C "$dir/work" commit -q -am agente && git -C "$dir/work" tag origin/main &&
    git -C "$dir/work" push -q "$dir/origin.git" pr refs/tags/origin/main 2>/dev/null &&
    git -C "$clone" fetch -q origin 2>/dev/null || return 1
  git -C "$clone" show-ref --verify --quiet refs/tags/origin/main || { echo "o fetch não trouxe a tag"; return 1; }
  main_sha="$(git -C "$clone" show-ref --verify --hash refs/remotes/origin/main)" || return 1
  run_install "$dir"
  expect_status "$dir" 0 || return 1
  for f in scripts/wsl-ssh-sign.sh .github/allowed_signers; do
    cmp -s <(git -C "$clone" show "$main_sha:$f") "$dest/${f##*/}" || { echo "$f instalado é o da tag"; return 1; }
  done
  [[ "$(cat "$dest/SOURCE")" == *"commit=$main_sha"* ]] || { echo "SOURCE não é a main"; return 1; }
  run_install "$dir" --ref origin/main
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"nome curto"* ]] || { cat "$dir/err"; return 1; }
  git -C "$clone" tag refs/remotes/origin/fantasma refs/remotes/origin/pr || return 1
  run_install "$dir" --ref refs/remotes/origin/fantasma
  expect_status "$dir" 2 || return 1
  run_install "$dir" --ref "${main_sha:0:12}"
  expect_status "$dir" 2 || return 1
  # Num repositório sha1, 64 hexadecimais seriam o nome de uma tag.
  hex64="$(printf 'a%.0s' {1..64})"
  git -C "$clone" tag "$hex64" refs/remotes/origin/pr || return 1
  run_install "$dir" --ref "$hex64"
  expect_status "$dir" 2 || return 1
  cmp -s <(git -C "$clone" show "$main_sha:.github/allowed_signers") "$dest/allowed_signers" ||
    { echo "uma recusa mexeu na instalação"; return 1; }
  run_install "$dir" --ref "$main_sha"
  expect_status "$dir" 0 || return 1
  [[ "$(cat "$dest/SOURCE")" == *"commit=$main_sha"* ]] || { echo "SHA completo não instalou"; return 1; }
}

# Reinstalar troca a instalação inteira pelo link e apaga a anterior.
case_reinstala() { # <dir>
  local dir=$1 dest="$1/home/$DEST_REL" first left
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  run_install "$dir"
  expect_status "$dir" 0 || return 1
  first="$(readlink -f "$dest")"
  printf 'reserva@example.invalid ssh-ed25519 CCCC\n' >>"$dir/work/.github/allowed_signers"
  git -C "$dir/work" commit -q -am reserva && git -C "$dir/work" push -q "$dir/origin.git" main 2>/dev/null &&
    git -C "$dir/clone" fetch -q || return 1
  run_install "$dir"
  expect_status "$dir" 0 || return 1
  [[ -L "$dest" && "$(readlink -f "$dest")" != "$first" ]] || { echo "o link não foi trocado"; return 1; }
  [[ ! -e "$first" ]] || { echo "a instalação anterior sobrou"; return 1; }
  cmp -s "$dest/allowed_signers" "$dir/work/.github/allowed_signers" || { echo "não atualizou"; return 1; }
  left="$(find "${dest%/*}" -mindepth 1 -maxdepth 1 ! -path "$dest" ! -path "$(readlink -f "$dest")")"
  [[ -z "$left" ]] || { echo "sobrou em ${dest%/*}: $left"; return 1; }
}

case_destino_em_repo() { # <dir>
  local dir=$1
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  run_install "$dir" --dest "$dir/clone/assinatura"
  expect_status "$dir" 2 || return 1
  [[ ! -e "$dir/clone/assinatura" ]] || { echo "instalou dentro do clone"; return 1; }
}

# O cenário da revisão: com a instalação, aprovar a branch de um PR que troca
# o script e o allowed_signers não roda nada do PR nem aceita a chave dele.
case_pr_nao_roda() { # <dir>
  local dir=$1 clone="$1/clone" calls
  setup_fakes "$dir"
  use_real_exe "$dir" || return 1
  make_key "$dir" chave && make_key "$dir" agente && chmod 600 "$dir/home/agente" || return 1
  make_clone "$dir" "op@example.invalid namespaces=\"git\" $(cat "$dir/home/chave.pub")" || return 1
  (
    export PATH="$dir/fakebin:$SAFE_PATH"
    cd "$clone" || exit 1
    bash <(git show refs/remotes/origin/main:scripts/wsl-ssh-sign-install.sh) --apply-git-config >/dev/null || exit 1
    git config --global user.signingkey "$dir/home/chave"
    git switch -q -c pr
    printf '#!/usr/bin/env bash\ntouch "%s/PR-CODE-RAN"\nexec ssh-keygen "$@"\n' "$dir" >scripts/wsl-ssh-sign.sh
    printf 'agente@example.invalid namespaces="git" %s\n' "$(cat "$dir/home/agente.pub")" >.github/allowed_signers
    git commit -q -am "pr" &&
      git -c gpg.ssh.program=ssh-keygen -c user.signingkey="$dir/home/agente" commit -q -S --allow-empty -m "agente" ||
      exit 1
    if git verify-commit HEAD 2>/dev/null; then echo "aceitou a chave do allowed_signers do PR"; exit 1; fi
    git commit -q -S --allow-empty -m "aprova" || exit 1
    git log -1 --show-signature >/dev/null 2>&1
    git verify-commit HEAD 2>"$dir/verify.err" || { echo "aprovação não verifica"; cat "$dir/verify.err"; exit 1; }
  ) || return 1
  [[ ! -e "$dir/PR-CODE-RAN" ]] || { echo "código do PR rodou no host"; return 1; }
  calls="$(cat "$dir/exe.calls" 2>/dev/null)"
  [[ "$calls" == "sign" ]] || { echo "a aprovação não passou pelo ssh-keygen.exe: '$calls'"; return 1; }
}

# Reinstalar só apaga a instalação anterior se ela é uma pasta nossa ao lado do
# link: um link adulterado para ../vitima não leva a vítima junto.
case_nao_apaga_fora() { # <dir>
  local dir=$1 dest="$1/home/$DEST_REL" victim="$1/home/.local/share/vitima"
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  run_install "$dir"
  expect_status "$dir" 0 || return 1
  mkdir -p "$victim" && printf 'dado\n' >"$victim/arquivo"
  ln -sfn ../vitima "$dest" || return 1
  run_install "$dir"
  expect_status "$dir" 0 || return 1
  [[ -f "$victim/arquivo" ]] || { echo "a reinstalação apagou ../vitima"; return 1; }
  [[ -L "$dest" && -f "$dest/allowed_signers" ]] || { echo "não reinstalou"; return 1; }
}

# Destino que é pasta de verdade, não o link: 2, com a pasta intacta.
case_destino_nao_link() { # <dir>
  local dir=$1 dest="$1/home/$DEST_REL"
  setup_fakes "$dir"
  make_clone "$dir" "op@example.invalid ssh-ed25519 AAAA" || return 1
  mkdir -p "$dest" && printf 'dado\n' >"$dest/arquivo"
  run_install "$dir"
  expect_status "$dir" 2 || return 1
  [[ "$(cat "$dir/err")" == *"não é o link de uma instalação"* ]] || { cat "$dir/err"; return 1; }
  [[ -f "$dest/arquivo" && ! -e "$dest/allowed_signers" ]] || { echo "mexeu na pasta"; return 1; }
}

# Hooks do cliente que um PR pode plantar numa pasta versionada; cada um deixa
# um rastro PR-HOOK-RAN-<nome>.
CLIENT_HOOKS=(applypatch-msg pre-applypatch post-applypatch pre-commit pre-merge-commit
  prepare-commit-msg commit-msg post-commit pre-rebase post-checkout post-merge pre-push
  reference-transaction push-to-checkout pre-auto-gc post-rewrite post-index-change)

# O fluxo do docs/signing.md: aprovar com `git commit-tree -S` sobre o topo do
# PR, sem checkout, de um clone na main. Nem o script nem nenhum hook do PR
# roda, mesmo com o clone apontando core.hooksPath para uma pasta versionada.
case_aprova_sem_checkout() { # <dir>
  local dir=$1 work="$1/work" aprov hook ran
  setup_fakes "$dir"
  use_real_exe "$dir" || return 1
  make_key "$dir" chave || return 1
  make_clone "$dir" "op@example.invalid namespaces=\"git\" $(cat "$dir/home/chave.pub")" || return 1
  git -C "$work" switch -q -c pr && mkdir -p "$work/.githooks" || return 1
  printf '#!/usr/bin/env bash\ntouch "%s/PR-CODE-RAN"\nexec ssh-keygen "$@"\n' "$dir" >"$work/scripts/wsl-ssh-sign.sh"
  for hook in "${CLIENT_HOOKS[@]}"; do
    printf '#!/usr/bin/env bash\ntouch "%s/PR-HOOK-RAN-%s"\ncat >/dev/null\n' "$dir" "$hook" >"$work/.githooks/$hook"
  done
  chmod +x "$work/.githooks/"*
  git -C "$work" add -A && git -C "$work" commit -q -m pr && git -C "$work" push -q "$dir/origin.git" pr 2>/dev/null ||
    return 1
  aprov="$(
    export PATH="$dir/fakebin:$SAFE_PATH"
    cd "$dir/clone" || exit 1
    git config core.hooksPath .githooks
    bash <(git show refs/remotes/origin/main:scripts/wsl-ssh-sign-install.sh) --apply-git-config >/dev/null || exit 1
    git config --global user.signingkey "$dir/home/chave"
    git fetch -q origin || exit 1
    aprov="$(git commit-tree -S "refs/remotes/origin/pr^{tree}" -p refs/remotes/origin/pr -m "aprova: pr")" || exit 1
    git verify-commit "$aprov" 2>/dev/null || exit 1
    git push -q origin "$aprov:refs/heads/pr" 2>/dev/null || exit 1
    printf '%s' "$aprov"
  )" || { echo "fluxo de aprovação falhou"; return 1; }
  [[ "$(git -C "$dir/origin.git" rev-parse pr)" == "$aprov" ]] || { echo "o topo do PR não é a aprovação"; return 1; }
  ran="$(find "$dir" -maxdepth 1 -name 'PR-*-RAN*' -printf '%f ')"
  [[ -z "$ran" ]] || { echo "código do PR rodou no host: $ran"; return 1; }
}

tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_ref_inexistente "$tmp" )
report "ref inexistente sai 2 sem criar nada" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_nao_le_arvore "$tmp" )
report "instala do ref, não da árvore de trabalho, com modos 0755/0644" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_tag_ambigua "$tmp" )
report "tag origin/main não muda o que instala; nome curto ou inexato sai 2; SHA completo instala" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_reinstala "$tmp" )
report "reinstalar troca o link e apaga a instalação anterior" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_destino_em_repo "$tmp" )
report "destino dentro de repositório git sai 2" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_nao_apaga_fora "$tmp" )
report "reinstalar com link adulterado não apaga pasta fora da instalação" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_destino_nao_link "$tmp" )
report "destino que é pasta real sai 2 e fica intacto" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_pr_nao_roda "$tmp" )
report "aprovar a branch de um PR não roda o script nem aceita a chave do PR" $?
tmp="$(mktemp -d)"
( trap 'rm -rf "$tmp"' EXIT; case_aprova_sem_checkout "$tmp" )
report "aprovar por commit-tree -S sem checkout não roda script nem hook do PR" $?

exit $((FAILED > 0))
