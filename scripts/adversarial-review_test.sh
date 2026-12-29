#!/usr/bin/env bash
# Testes do contrato do scripts/adversarial-review.sh (ADR 0013): base, lista
# de arquivos, argumentos, saída e códigos. As regras estão em
# adversarial-review_rules_test.sh.
set -uo pipefail
# shellcheck source-path=SCRIPTDIR source=adversarial-review_testlib.sh
source "$(dirname -- "${BASH_SOURCE[0]}")/adversarial-review_testlib.sh"

readonly BAD='git push --no-verify'

case_base() {
  local first
  new_repo
  run_check
  expect 0 || return 1
  put c.sh <<< "$BAD"
  commit_base
  first="$(git -C "$REPO" rev-parse HEAD)"
  rm -- "$REPO/c.sh"
  put a.sh <<< "$BAD"
  commit_base
  put b.sh <<< "$BAD"
  expect_unverified "origin/main" || return 1
  run_raw --base "$first"
  expect 1 "a.sh: [AR-1] linha 1" "b.sh: [AR-1] linha 1" || return 1
  # Sem --base, é o merge-base, não a ponta da origin/main.
  git -C "$REPO" update-ref refs/remotes/origin/main HEAD
  run_raw
  expect 1 "b.sh: [AR-1] linha 1" || return 1
  git -C "$REPO" checkout -q -b outra "$first" 2> /dev/null
  run_raw
  expect 1 "b.sh: [AR-1] linha 1" || return 1
  expect_unverified "base inválida" --base nao-existe || return 1
  expect_unverified "base inválida" --base "HEAD^{tree}" || return 1
  expect_unverified "uso" --base || return 1
  expect_unverified "uso" --base "" || return 1
  expect_unverified "uso" --outra
}

# O número é o da linha no arquivo novo, com remoção e vários trechos antes.
case_linha() {
  new_repo
  put a.sh <<< $'1\n2\n3\n4\n5\n6\n7\n8'
  commit_base
  put a.sh <<< $'1\nnova\nnova\n3\n6\n7\n'"$BAD"$'\n8'
  run_check
  expect 1 "a.sh: [AR-1] linha 7" || return 1
  # Contexto pedido pela configuração do usuário não muda a conta.
  git -C "$REPO" config diff.interHunkContext 9
  git -C "$REPO" config diff.noprefix true
  git -C "$REPO" config color.ui always
  run_check
  expect 1 "a.sh: [AR-1] linha 7"
}

case_nomes() {
  local f="pasta com espaço/ação 'x'.sh"
  new_repo
  put "$f" <<< "x"
  put "à toa.sh" <<< "x"
  commit_base
  put "$f" <<< $'x\nls | grep -q x\n'"$BAD"
  put "[a]*.sh" <<< "$BAD"
  git -C "$REPO" mv "à toa.sh" "é.sh"
  printf '%s\n' "$BAD" >> "$REPO/é.sh"
  run_check
  expect 1 "[a]*.sh: [AR-1] linha 1" "$f: [AR-7] linha 2" "$f: [AR-1] linha 3" "é.sh: [AR-1] linha 2" || return 1
  git -C "$REPO" add -A
  run_check
  expect 1 "[a]*.sh: [AR-1] linha 1" "$f: [AR-7] linha 2" "$f: [AR-1] linha 3" "é.sh: [AR-1] linha 2" || return 1
  # O nome com curinga não puxa as linhas novas de outro arquivo.
  put "[a]*.sh" <<< $'x\nx\n'"$BAD"
  commit_base
  put "[a]*.sh" <<< $'y\nx\n'"$BAD"
  put a2.sh <<< $'x\nx\nx'
  git -C "$REPO" add -A
  run_check
  expect 0 || return 1
  put $'com\ttab.sh' <<< "x"
  expect_unverified "nome de arquivo" --base HEAD || return 1
  new_repo
  put "a=b.sh" <<< "ls | grep -q x"
  expect_unverified "nome de arquivo" --base HEAD
}

case_nao_rastreado() {
  new_repo
  put .gitignore <<< "ignorado.sh"
  commit_base
  put ignorado.sh <<< "$BAD"
  put nova/a.sh <<< $'x\n'"$BAD"
  put nova/b_test.sh <<< "grep x a.sh"
  ln -s nova/a.sh "$REPO/link.sh"
  run_check
  expect 1 "nova/a.sh: [AR-1] linha 2" "nova/b_test.sh: [AR-8] linha 1"
}

# O verificador contém os padrões que procura, e só ele fica de fora.
case_proprio() {
  local f
  new_repo
  for f in scripts/adversarial-review_novo_test.sh scripts/adversarial/novo.sh \
    scripts/adversarial-review_x/a.sh scripts/adversarial.sh outro/scripts/adversarial/a.sh; do
    put "$f" <<< $'git push --no-verify\nls | grep -q x'
  done
  printf '%s\n' "$BAD" >> "$REPO/scripts/adversarial-review.sh.sh"
  run_check
  expect 1 "outro/scripts/adversarial/a.sh: [AR-1] linha 1" "outro/scripts/adversarial/a.sh: [AR-7] linha 2" \
    "scripts/adversarial-review_x/a.sh: [AR-1] linha 1" "scripts/adversarial-review_x/a.sh: [AR-7] linha 2" \
    "scripts/adversarial.sh: [AR-1] linha 1" "scripts/adversarial.sh: [AR-7] linha 2"
}

case_argumentos() {
  local f atalho
  new_repo
  put sub/a.sh <<< "$BAD"
  put sub/ab.sh <<< $'ls | grep -q x'
  atalho="$REPO.atalho"
  ln -s "$REPO" "$atalho"
  TMPDIRS+=("$atalho")
  ln -s "$REPO/sub/a.sh" "$REPO/link"
  for f in sub/a.sh ./sub/../sub/a.sh "$REPO/sub/a.sh" "$atalho/sub/a.sh" "$REPO/link"; do
    run_check "$f"
    expect 1 "sub/a.sh: [AR-1] linha 1" || { echo "  argumento $f"; return 1; }
  done
  for f in sub "$REPO" "$REPO/"; do
    run_check -- "$f"
    expect 1 "sub/a.sh: [AR-1] linha 1" "sub/ab.sh: [AR-7] linha 1" || { echo "  pasta $f"; return 1; }
  done
  for f in /etc/hosts ../sub/a.sh a.sh sumiu/x.sh "$REPO.outro/sub/a.sh"; do
    run_check "$f"
    [[ "$STATUS" -eq 0 && -z "$OUT" && -z "$ERR" ]] || { echo "  fora: $f: $STATUS $OUT $ERR"; return 1; }
  done
}

case_json() {
  new_repo
  run_check --json
  { [[ "$STATUS" -eq 0 ]] && jq -e '.schema == 1 and .exit == 0 and (.items | length) == 1 and
      .items[0].state == "ok" and .items[0].id == "adversarial-review"' <<< "$OUT" > /dev/null; } ||
    { echo "  limpo: $STATUS $OUT"; return 1; }
  put 'a"b.sh' <<< $'x\n'"$BAD"
  put b.go <<< "//nolint"
  run_check --json
  { [[ "$STATUS" -eq 1 ]] && jq -e '.schema == 1 and .exit == 1 and
      [.items[].id] == ["AR-1:a\"b.sh:2", "AR-2:b.go:1"] and
      [.items[].label] == ["AR-1", "AR-2"] and all(.items[]; .state == "fail") and
      (.items[0].detail | test("^linha 2: .*--no-verify"))' <<< "$OUT" > /dev/null; } ||
    { echo "  com achado: $STATUS $OUT"; return 1; }
  # Dois achados da mesma regra na mesma linha são um item só.
  put 'a"b.sh' <<< $'x\n'"$BAD; $BAD"
  run_check
  expect 1 'a"b.sh: [AR-1] linha 2' "b.go: [AR-2] linha 1"
}

# --json só vale como opção: não depois de --, como valor de --base nem dentro
# de um nome. O erro de uso antes de lê-lo sai em texto; depois, em JSON.
case_json_opcao() {
  local args
  new_repo
  put a.sh <<< "$BAD"
  run_check -- a.sh --json
  expect 1 "a.sh: [AR-1] linha 1" || { echo "  depois de --"; return 1; }
  put "b --json c.sh" <<< "$BAD"
  run_check "b --json c.sh"
  expect 1 "b --json c.sh: [AR-1] linha 1" || { echo "  no nome"; return 1; }
  for args in "--base --json" "--outra --json"; do
      read -ra args <<< "$args"
    run_raw "${args[@]}"
    [[ "$STATUS" -eq 2 && -z "$OUT" && -n "$ERR" ]] || { echo "  texto: ${args[*]}: $STATUS $OUT"; return 1; }
  done
  run_raw --json --outra
  { [[ "$STATUS" -eq 2 ]] && jq -e '.items[0].state == "unverified"' <<< "$OUT" > /dev/null; } ||
    { echo "  json depois de lido: $STATUS $OUT"; return 1; }
}

case_ilegivel() {
  new_repo
  put a.sh <<< "x"
  commit_base
  put a.sh <<< "xy"
  put pasta/b.sh <<< "x"
  put c.sh <<< "x"
  chmod 000 "$REPO/a.sh"
  # Para root o modo não vale.
  [[ ! -r "$REPO/a.sh" ]] || return 0
  expect_unverified "ilegível: a.sh" --base HEAD || return 1
  chmod 644 "$REPO/a.sh"
  chmod 000 "$REPO/c.sh"
  expect_unverified "ilegível: c.sh" --base HEAD || return 1
  chmod 644 "$REPO/c.sh"
  chmod 000 "$REPO/pasta"
  expect_unverified "git ls-files" --base HEAD || return 1
  chmod 755 "$REPO/pasta"
  chmod 000 "$REPO/scripts/adversarial/go.awk"
  expect_unverified "auxiliar" --base HEAD
}

# Falha de ferramenta: o git que cai no meio, o awk de uma regra e o lint.
case_ferramenta() {
  local bin real sub
  real="$(command -v git)"
  bin="$(mktemp -d)"
  TMPDIRS+=("$bin")
  for sub in "diff --name-only" "ls-files -z" "ls-tree -z" "diff -U0" "ls-tree x" "cat-file blob" "update-index"; do
    new_repo
    put scripts/check-coverage.sh <<< "MIN_TENTHS=1"
    commit_base
    put scripts/check-coverage.sh <<< "MIN_TENTHS=2"
    put a.sh <<< "x"
    printf '#!/bin/bash\n[[ " $* " != *" %s"* ]] || exit 1\nexec %q "$@"\n' "$sub" "$real" > "$bin/git"
    [[ "$sub" != "ls-tree x" ]] ||
      printf '#!/bin/bash\n[[ " $* " != *" ls-tree "*check-coverage* ]] || exit 1\nexec %q "$@"\n' "$real" > "$bin/git"
    chmod +x "$bin/git"
    PATH="$bin:$PATH" expect_unverified "git ${sub%% *}" --base HEAD || { echo "  git $sub"; return 1; }
  done
  for sub in shell go values; do
    new_repo
    put scripts/check-coverage.sh <<< "MIN_TENTHS=2"
    put a.go <<< "x"
    printf 'BEGIN { exit 3 }\n' > "$REPO/scripts/adversarial/$sub.awk"
    [[ "$sub" != values ]] || put .golangci.yml <<< "x: 1"
    expect_unverified "leitura de" --base HEAD || { echo "  $sub.awk"; return 1; }
  done
  for sub in 'exit 2' 'exit 0' 'exit 127' 'echo "total: 0 achado(s)"; exit 2'; do
    new_repo
    put a.sh <<< "$BAD"
    printf '%s\n' "$sub" > "$REPO/scripts/check-shell-lints.sh"
    expect_unverified "check-shell-lints.sh" --base HEAD || { echo "  lint: $sub"; return 1; }
  done
  new_repo
  put a <<< '#!/usr/bin/env --opcao-nova bash'
  expect_unverified "shebang que não dá para classificar: a" --base HEAD
}

case_fora_de_git() {
  new_repo
  rm -rf -- "$REPO/.git"
  expect_unverified "repositório git" --base HEAD || return 1
  new_repo
  mkdir "$REPO/sub"
  mv "$REPO/scripts" "$REPO/sub/"
  REPO="$REPO/sub" expect_unverified "raiz" --base HEAD
}

case_sem_jq() {
  local bin t
  new_repo
  bin="$(mktemp -d)"
  TMPDIRS+=("$bin")
  for t in bash git awk mktemp rm cat dirname sort; do ln -s "$(command -v "$t")" "$bin/$t"; done
  STATUS=0
  OUT="$(cd "$REPO" && PATH="$bin" bash scripts/adversarial-review.sh --json --base HEAD 2>&1)" || STATUS=$?
  [[ "$STATUS" -eq 2 && "$OUT" == *"jq ausente"* ]] || { echo "  $STATUS $OUT"; return 1; }
}

case_stdout() {
  local args
  new_repo
  put a.sh <<< "$BAD"
  for args in "" --json; do
    STATUS=0
    (cd "$REPO" && bash scripts/adversarial-review.sh --base HEAD ${args:+"$args"} > /dev/full 2> /dev/null) || STATUS=$?
    [[ "$STATUS" -eq 2 ]] || { echo "  stdout cheio $args: $STATUS"; return 1; }
  done
  STATUS=0
  (cd "$REPO" && bash scripts/adversarial-review.sh --base HEAD >&- 2> /dev/null) || STATUS=$?
  [[ "$STATUS" -eq 2 ]] || { echo "  stdout fechado: $STATUS"; return 1; }
}

# Não muda o índice nem deixa temporário.
case_sem_rastro() {
  local before t
  new_repo
  put a.sh <<< "$BAD"
  before="$(git -C "$REPO" status --porcelain; cksum < "$REPO/.git/index")"
  t="$(mktemp -d)"
  TMPDIRS+=("$t")
  TMPDIR="$t" run_check
  expect 1 "a.sh: [AR-1] linha 1" || return 1
  [[ "$before" == "$(git -C "$REPO" status --porcelain; cksum < "$REPO/.git/index")" ]] || { echo "  mudou o índice"; return 1; }
  [[ -z "$(ls -A "$t")" ]] || { echo "  deixou temporário"; return 1; }
}

case_base; report "base: --base, merge-base, ausente e inválida" $?
case_linha; report "número da linha no arquivo novo" $?
case_nomes; report "nome com espaço, acento, aspa e curinga" $?
case_nao_rastreado; report "não rastreado é visto, ignorado e link não" $?
case_proprio; report "os arquivos do verificador ficam de fora" $?
case_argumentos; report "argumentos: arquivo, pasta, link e fora do repositório" $?
case_json; report "--json em schema 1" $?
case_json_opcao; report "--json só vale como opção" $?
case_ilegivel; report "arquivo ou pasta ilegível sai 2" $?
case_ferramenta; report "falha de git, awk, lint ou shebang sai 2" $?
case_fora_de_git; report "fora de git sai 2" $?
case_sem_jq; report "jq ausente sai 2" $?
case_stdout; report "stdout cheio ou fechado sai 2" $?
case_sem_rastro; report "não muda o índice nem deixa temporário" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
