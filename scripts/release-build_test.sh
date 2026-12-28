#!/usr/bin/env bash
# Testes do release-build.sh (ADR 0030, itens 1 e 2): num clone temporário com
# uma tag, compila de verdade, e os scripts reais (bootstrap.sh, fetch.sh e
# release-prova.sh) instalam o resultado por file://.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/release-build_testlib.sh"

TAG=v1.2.3
ORIGIN="$WORK/origem"
NAMES=(devstack-linux-amd64 devstack-linux-arm64 bootstrap.sh fetch.sh install-wsl.ps1)

# A "main": os arquivos deste repositório como estão na árvore de trabalho. Só
# muda a base do download do bootstrap.sh, e o install-wsl.ps1 é um falso
# enquanto o de verdade não existe.
make_origin() {
  local f
  local -a files=()
  while IFS= read -r -d '' f; do
    [[ ! -f "$ROOT/$f" ]] || files+=("$f")
  done < <(git -C "$ROOT" ls-files -z -co --exclude-standard)
  mkdir -p "$ORIGIN"
  printf '%s\0' "${files[@]}" | tar -C "$ROOT" --null -T - -cf - | tar -C "$ORIGIN" -xf - || return 1
  local_base "$ORIGIN/bootstrap.sh"
  mkdir -p "$ORIGIN/windows"
  [[ -f "$ORIGIN/windows/install-wsl.ps1" ]] || printf 'exit 0\n' > "$ORIGIN/windows/install-wsl.ps1"
  git -C "$ORIGIN" init -q -b main && commit_all "$ORIGIN"
}

commit_all() { # <repositório>
  git -C "$1" add -A && git -C "$1" commit -q --no-gpg-sign -m fixture
}

# Clone novo, com as ferramentas deste repositório; o /.tools é ignorado.
new_clone() { # <nome>
  CLONE="$WORK/$1"
  git clone -q "$ORIGIN" "$CLONE" && ln -s -- "$ROOT/.tools" "$CLONE/.tools"
}

build() { # <tag> <pasta>
  capture bash "$CLONE/scripts/release-build.sh" "$@"
}

# Saiu <código>, sem a pasta de saída nem temporário ao lado dela, e o stderr
# traz <trecho>.
refused() { # <código> <trecho>
  local -a left=("$WORK"/.release-build.*)
  [[ "$STATUS" -eq "$1" && "$ERR" == *"$2"* && ! -e "$WORK/nada" && ! -e "${left[0]}" ]]
}

# Põe na frente do PATH do release-build.sh um <programa> que roda <código sh>.
build_with() { # <programa> <código sh>
  rm -rf -- "$WORK/troca"
  mkdir "$WORK/troca"
  printf '#!/bin/sh\n%s\n' "$2" > "$WORK/troca/$1"
  chmod 755 "$WORK/troca/$1"
  capture env "PATH=$WORK/troca:$PATH" bash "$CLONE/scripts/release-build.sh" "$TAG" "$WORK/nada"
}

case_seis_arquivos() {
  local -a found=()
  new_clone um && git -C "$CLONE" tag "$TAG" || return 1
  build "$TAG" "$RELEASES/$TAG"
  [[ "$STATUS" -eq 0 && -z "$(git -C "$CLONE" status --porcelain)" ]] || return 1
  found=("$RELEASES/$TAG"/* "$RELEASES/$TAG"/.[!.]*)
  [[ "${#found[@]}" -eq 7 && "${found[6]}" == *'/.[!.]*' ]] || return 1
  cmp -s "$RELEASES/$TAG/fetch.sh" "$ROOT/preflight/fetch.sh" &&
    cmp -s "$RELEASES/$TAG/install-wsl.ps1" "$CLONE/windows/install-wsl.ps1"
}

# O SHA256SUMS traz os cinco nomes, na ordem, e cada hash bate.
case_hashes() {
  local name line
  local -a lines=()
  mapfile -t lines < "$RELEASES/$TAG/SHA256SUMS"
  [[ "${#lines[@]}" -eq "${#NAMES[@]}" ]] || return 1
  for name in "${NAMES[@]}"; do
    line="${lines[0]}"
    lines=("${lines[@]:1}")
    [[ "$line" == "$(sha_of "$RELEASES/$TAG/$name")  $name" ]] || return 1
  done
}

# Os dois binários, sem executar o arm64: versão, arquitetura, sem cgo, sem
# caminho da máquina e com o commit da tag.
case_binarios() {
  local arch info head
  head="$(git -C "$CLONE" rev-parse HEAD)"
  for arch in amd64 arm64; do
    info="$("$ROOT/.tools/bin/go" version -m "$RELEASES/$TAG/devstack-linux-$arch")" || return 1
    [[ "$info" == *$'\tmod\tgithub.com/henryavila/dev-stack\t'"$TAG"$'\t'* && "$info" == *"GOARCH=$arch"* &&
      "$info" == *GOOS=linux* && "$info" == *CGO_ENABLED=0* && "$info" == *-trimpath=true* &&
      "$info" == *"vcs.revision=$head"* && "$info" == *vcs.modified=false* ]] || return 1
  done
}

# Só as três linhas mudam, no lugar.
case_bootstrap_preenchido() {
  local changes
  changes="$(diff "$CLONE/bootstrap.sh" "$RELEASES/$TAG/bootstrap.sh")"
  [[ "$changes" == *$'\n> version="'"$TAG"$'"\n> sha256_amd64="'"$(sha_of "$RELEASES/$TAG/devstack-linux-amd64")"$'"\n> sha256_arm64="'"$(sha_of "$RELEASES/$TAG/devstack-linux-arm64")"'"' &&
    "$(diff "$CLONE/bootstrap.sh" "$RELEASES/$TAG/bootstrap.sh" | wc -l)" -eq 8 ]]
}

# O bootstrap.sh publicado, como em `curl | bash`: baixa pelo nome que ele monta.
case_bootstrap_instala() {
  mkdir "$WORK/casa"
  capture env "PATH=$FAKES:$PATH" "HOME=$WORK/casa" bash -c 'exec bash < "$1"' _ "$RELEASES/$TAG/bootstrap.sh"
  [[ "$STATUS" -eq 0 ]] && cmp -s "$WORK/casa/.local/bin/devstack" "$RELEASES/$TAG/devstack-linux-amd64"
}

# O fetch.sh publicado acha os dois binários pelos nomes, com o uname de cada
# arquitetura; o lock vem do SHA256SUMS.
case_fetch_baixa() {
  local machine arch
  mkdir -p "$WORK/projeto/.devstack" "$WORK/uname"
  printf 'schema = 1\n\n[devstack]\nversion = "%s"\n\n[devstack.sha256]\nlinux-amd64 = "%s"\nlinux-arm64 = "%s"\n' "$TAG" \
    "$(sha_of "$RELEASES/$TAG/devstack-linux-amd64")" "$(sha_of "$RELEASES/$TAG/devstack-linux-arm64")" \
    > "$WORK/projeto/.devstack/devstack.lock"
  for machine in x86_64:amd64 aarch64:arm64; do
    arch="${machine#*:}"
    printf "#!/bin/sh\n[ \"\$1\" = -s ] && echo Linux || echo %s\n" "${machine%:*}" > "$WORK/uname/uname"
    chmod 755 "$WORK/uname/uname"
    capture env "PATH=$WORK/uname:$PATH" "XDG_CACHE_HOME=$WORK/cache" \
      bash "$RELEASES/$TAG/fetch.sh" --project "$WORK/projeto" --base-url "file://$RELEASES"
    [[ "$STATUS" -eq 0 ]] && cmp -s "$OUT" "$RELEASES/$TAG/devstack-linux-$arch" || return 1
  done
}

case_prova_real() {
  prova "$TAG"
  [[ "$STATUS" -eq 0 && "$OUT" == *"$TAG instala"* ]]
}

# Outro clone, em outra pasta, com outro ambiente e outro umask, dá os mesmos
# bytes e os mesmos modos.
case_reproduzivel() {
  new_clone outro-caminho && git -C "$CLONE" tag "$TAG" || return 1
  capture env GOAMD64=v3 GOFLAGS=-tags=x bash -c 'umask 077; exec bash "$@"' _ \
    "$CLONE/scripts/release-build.sh" "$TAG" "$WORK/de-novo"
  [[ "$STATUS" -eq 0 ]] && same_as_release "$WORK/de-novo"
}

same_as_release() { # <pasta>
  diff -r "$RELEASES/$TAG" "$1" > /dev/null &&
    [[ "$(cd -- "$RELEASES/$TAG" && stat -c '%a %n' -- *)" == "$(cd -- "$1" && stat -c '%a %n' -- *)" ]]
}

# O que o git status não mostra não entra: um .go em .git/info/exclude e a
# mudança num arquivo marcado como assume-unchanged.
case_arquivo_ignorado() {
  new_clone ignorado && git -C "$CLONE" tag "$TAG" || return 1
  mkdir -p "$CLONE/.git/info"
  echo /cmd/devstack/extra.go >> "$CLONE/.git/info/exclude"
  printf 'package main\n\nfunc init() { println("extra") }\n' > "$CLONE/cmd/devstack/extra.go"
  git -C "$CLONE" update-index --assume-unchanged bootstrap.sh preflight/fetch.sh
  echo "# extra" >> "$CLONE/bootstrap.sh"
  echo "# extra" >> "$CLONE/preflight/fetch.sh"
  [[ -z "$(git -C "$CLONE" status --porcelain)" ]] || return 1
  build "$TAG" "$WORK/sem-ignorado"
  [[ "$STATUS" -eq 0 ]] && same_as_release "$WORK/sem-ignorado"
}

# A pasta pronta é montada ao lado do destino e renomeada uma vez; a falha no
# meio, ou na renomeação, não deixa nada.
case_saida_inteira() {
  new_clone inteira && git -C "$CLONE" tag "$TAG" || return 1
  build_with mv "echo \"\$*\" >> $WORK/mv.log; exit 1"
  refused 1 "não deu para gravar" || return 1
  [[ "$(< "$WORK/mv.log")" =~ ^-T\ --\ "$WORK"/\.release-build\.[A-Za-z0-9]+\ "$WORK/nada"$ ]] || return 1
  # O sha256sum com nomes é o do SHA256SUMS, o último passo.
  build_with sha256sum "[ \$# -eq 0 ] && exec $(type -P sha256sum); echo parcial; exit 1"
  refused 1 SHA256SUMS || return 1
  build "$TAG" "$WORK/sem-pasta/saida"
  [[ "$STATUS" -eq 2 && ! -e "$WORK/sem-pasta" ]]
}

case_tag_ruim() {
  local bad
  for bad in "" v1 v1.2 1.2.3 v1.2.3-rc1 v01.2.3 v1.2.3.4 vv1.2.3 $'v1.2.3\nv1.2.4' "v1.2.3;x" v1.2.x --help; do
    git -C "$CLONE" tag -- "$bad" 2> /dev/null
    build "$bad" "$WORK/nada"
    refused 2 "v1.2.3" || { printf '  tag %q\n' "$bad"; return 1; }
  done
  build "$TAG"
  refused 2 uso
}

# Tag que não existe, em outro commit, ou fora da main.
case_tag_fora_do_lugar() {
  new_clone lugar || return 1
  build v9.9.9 "$WORK/nada"
  refused 2 "não existe" || return 1
  git -C "$CLONE" tag "$TAG"
  git -C "$CLONE" commit -q --no-gpg-sign --allow-empty -m "fora da main"
  build "$TAG" "$WORK/nada"
  refused 2 HEAD || return 1
  git -C "$CLONE" tag v1.2.4
  build v1.2.4 "$WORK/nada"
  refused 2 origin/main || return 1
  # Sem a origin/main, não dá para saber.
  git -C "$CLONE" checkout -q "$TAG"
  git -C "$CLONE" update-ref -d refs/remotes/origin/main
  build "$TAG" "$WORK/nada"
  refused 2 origin/main
}

case_arvore_suja() {
  new_clone suja && git -C "$CLONE" tag "$TAG" || return 1
  echo sobra > "$CLONE/novo.txt"
  build "$TAG" "$WORK/nada"
  refused 2 novo.txt || return 1
  rm -- "$CLONE/novo.txt"
  echo >> "$CLONE/README.md"
  build "$TAG" "$WORK/nada"
  refused 2 README.md || return 1
  git -C "$CLONE" checkout -q README.md
  mkdir "$WORK/existe"
  build "$TAG" "$WORK/existe"
  [[ "$STATUS" -eq 2 && -z "$(ls -A "$WORK/existe")" ]]
}

# A versão que o Go grava não é a da tag: com duas tags no commit ele grava a
# maior, e com v2 num módulo sem /v2, uma pseudoversão.
case_versao_diferente() {
  new_clone versao && git -C "$CLONE" tag "$TAG" && git -C "$CLONE" tag v1.3.0 && git -C "$CLONE" tag v2.0.0 || return 1
  build "$TAG" "$WORK/nada"
  refused 1 "não traz a versão $TAG" || return 1
  build v2.0.0 "$WORK/nada"
  refused 1 "não traz a versão v2.0.0"
}

# Binário que diz outra versão no "version --json": 1.
case_version_json() {
  new_clone json || return 1
  edit "$CLONE/cmd/devstack/build.go" 's|Version: bi.Main.Version|Version: bi.Main.Version + "0"|'
  tag_on_main "$TAG" || return 1
  build "$TAG" "$WORK/nada"
  refused 1 "não diz a versão"
}

# Põe o que mudou no clone num commit que conta como da main, com a tag nele.
tag_on_main() { # <tag>
  commit_all "$CLONE" && git -C "$CLONE" update-ref refs/remotes/origin/main HEAD && git -C "$CLONE" tag "$1"
}

# Cada linha a preencher, faltando, repetida ou fora da coluna 0: 1.
case_linhas_do_bootstrap() {
  local n=0 program
  new_clone linhas || return 1
  for program in '/^version=""$/d' 's/^sha256_amd64=""$/&\n&/' 's/^sha256_arm64=""$/ &/'; do
    n=$((n + 1))
    git -C "$CLONE" checkout -q origin/main -- bootstrap.sh
    git -C "$ORIGIN" show main:bootstrap.sh > "$CLONE/bootstrap.sh"
    edit "$CLONE/bootstrap.sh" "$program"
    tag_on_main "v1.0.$n" || return 1
    build "v1.0.$n" "$WORK/nada"
    refused 1 "exatamente uma linha" || { echo "  programa $program"; return 1; }
  done
}

# Sem o install-wsl.ps1 a pasta sai sem ele, com aviso, e o SHA256SUMS não o cita.
case_sem_ps1() {
  new_clone sem-ps1 && rm -r -- "$CLONE/windows" && tag_on_main "$TAG" || return 1
  build "$TAG" "$WORK/sem-ps1-saida"
  [[ "$STATUS" -eq 0 && "$ERR" == *aviso*install-wsl.ps1* && ! -e "$WORK/sem-ps1-saida/install-wsl.ps1" &&
    "$(< "$WORK/sem-ps1-saida/SHA256SUMS")" != *install-wsl* ]]
}

make_origin || { echo "não montou o repositório de teste" >&2; exit 2; }
case_seis_arquivos; report "os seis arquivos, e a árvore fica limpa" $?
case_hashes; report "SHA256SUMS com os cinco nomes e os hashes certos" $?
case_binarios; report "binários com a versão, a arquitetura e o commit da tag" $?
case_bootstrap_preenchido; report "bootstrap.sh com só as três linhas trocadas" $?
case_bootstrap_instala; report "bootstrap.sh gerado instala por file://" $?
case_fetch_baixa; report "fetch.sh gerado baixa as duas arquiteturas" $?
case_prova_real; report "release-prova.sh aceita a release gerada" $?
case_reproduzivel; report "duas execuções com pasta, ambiente e umask diferentes dão os mesmos arquivos" $?
case_arquivo_ignorado; report "arquivo que o git status não mostra não entra" $?
case_saida_inteira; report "falha no meio não deixa a pasta de saída" $?
case_tag_ruim; report "tag fora de vN.N.N ou uso errado: 2" $?
case_tag_fora_do_lugar; report "tag ausente, em outro commit ou fora da main: 2" $?
case_arvore_suja; report "árvore suja ou pasta que já existe: 2" $?
case_versao_diferente; report "versão gravada diferente da tag: 1" $?
case_version_json; report "version --json diferente da tag: 1" $?
case_linhas_do_bootstrap; report "linha do bootstrap.sh faltando, repetida ou recuada: 1" $?
case_sem_ps1; report "sem install-wsl.ps1: aviso e cinco arquivos" $?
finish
