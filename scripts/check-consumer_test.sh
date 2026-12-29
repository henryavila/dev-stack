#!/usr/bin/env bash
# Testes do scripts/check-consumer.sh (ADR 0027): quando o PR pede consumidor,
# o par Consumidor/Prova do corpo e o cruzamento com a tabela e os casos.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes do verificador
source "$(dirname -- "${BASH_SOURCE[0]}")/check-consumer_testlib.sh"

case_sem_funcionalidade() {
  new_repo
  change README.md internal/app/x.go internal/provider/raiz.go internal/platform/p.go
  run_args --body "$WORK/nao-existe" --cases "$WORK/nao-existe" --base "$BASE"
  expect 0 'sem funcionalidade'
}

case_so_teste() {
  new_repo
  change internal/provider/redis/redis_test.go internal/platform/linux/x_test.go
  run_check
  expect 0 'sem funcionalidade'
}

case_caminhos_que_pedem() {
  local p
  for p in internal/platform/linux/apt.go internal/provider/a/b/c.go catalog/redis.toml \
    catalog/embed_test.go packs/x/pack.toml; do
    new_repo
    change "$p"
    run_check
    expect 1 'nenhum par' "$p" || return 1
  done
}

case_arquivo_apagado() {
  new_repo
  rm "$REPO/internal/provider/velho/velho.go"
  commit_all apaga
  run_check
  expect 1 'internal/provider/velho/velho.go'
}

# --no-renames: o arquivo que sai do provider aparece mesmo virando teste.
case_renomeado() {
  new_repo
  mv "$REPO/internal/provider/velho/velho.go" "$REPO/internal/provider/velho/velho_test.go"
  commit_all renomeia
  run_check
  expect 1 'internal/provider/velho/velho.go'
}

# Três pontos: o que a base andou depois do ramo não conta.
case_base_andou() {
  new_repo
  "${GIT[@]}" -C "$REPO" checkout -q -b pr
  change README.md
  "${GIT[@]}" -C "$REPO" checkout -q main
  change catalog/outro.toml
  BASE="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  "${GIT[@]}" -C "$REPO" checkout -q pr
  run_check
  expect 0 'sem funcionalidade'
}

case_completo() {
  new_feature
  body '## Resumo' '' 'Consumidor: app-a-redis' 'Prova: container/redis_responde' 'fim'
  run_check
  expect 0 '1 par'
}

case_varios_consumidores_no_caso() {
  new_feature
  printf 'ruido\ncaso wsl/s consumidores=app-a-redis,app-a-site\n' > "$CASES"
  pair app-a-site wsl/s
  pair app-a-redis wsl/s
  run_check
  expect 0 '2 par'
}

case_sem_as_linhas() {
  new_feature
  body 'Só texto.'
  run_check
  expect 1 'nenhum par'
}

case_id_inexistente() {
  new_feature
  printf 'caso container/redis_responde consumidores=app-a-x\n' > "$CASES"
  pair app-a-x container/redis_responde
  run_check
  expect 1 'não está em docs/consumers.md: app-a-x'
}

case_caso_nao_rodou() {
  new_feature
  pair app-a-redis container/outro
  run_check
  expect 1 'caso não rodou ou não passou: container/outro'
}

case_ambiente_errado() {
  new_feature
  pair app-a-redis wsl/redis_responde
  run_check
  expect 1 'não rodou ou não passou'
}

case_caso_cita_outro() {
  new_feature
  pair app-a-site container/redis_responde
  run_check
  expect 1 'não cita' 'app-a-site'
}

case_segundo_par_ruim() {
  new_feature
  pair app-a-redis container/redis_responde
  pair app-a-site container/redis_responde
  run_check
  expect 1 'não cita'
}

case_todos_os_erros() {
  new_feature
  pair app-a-x container/redis_responde
  pair app-a-site container/nada
  body_extra 'Prova: container/redis_responde' 'Consumidor: app-a-redis'
  run_check
  expect 1 'não está em docs/consumers.md: app-a-x' 'não passou: container/nada' \
    'Prova sem Consumidor' 'Consumidor sem Prova'
}

body_extra() { # <linha...>
  printf '%s\n' "$@" >> "$BODY"
}

case_prova_sem_consumidor() {
  new_feature
  pair app-a-redis container/redis_responde
  body_extra '' 'Prova: container/redis_responde'
  run_check
  expect 1 'Prova sem Consumidor'
}

# O par é de linhas seguidas; com texto no meio, as duas sobram.
case_par_separado() {
  new_feature
  body 'Consumidor: app-a-redis' 'texto' 'Prova: container/redis_responde'
  run_check
  expect 1 'Consumidor sem Prova' 'Prova sem Consumidor'
}

case_formato_ruim() {
  new_feature
  body 'Consumidor:app-a-redis' 'Prova: container/redis_responde' \
    'Consumidor: App_A' 'Prova: sem-barra'
  run_check
  expect 1 'formato de Consumidor' 'id inválido: App_A' 'formato de Prova'
}

case_crlf() {
  new_feature
  printf 'Consumidor: app-a-redis\r\nProva: container/redis_responde\r\n' > "$BODY"
  printf 'caso container/redis_responde consumidores=app-a-redis\r\n' > "$CASES"
  sed -i 's/$/\r/' "$REPO/docs/consumers.md"
  run_check
  expect 0 '1 par'
}

case_sem_quebra_final() {
  new_feature
  printf 'Consumidor: app-a-redis\nProva: container/redis_responde' > "$BODY"
  printf 'caso container/redis_responde consumidores=app-a-redis' > "$CASES"
  run_check
  expect 0 '1 par'
}

# Byte nulo dentro do id não some; fora das linhas do par, não muda nada.
case_byte_nulo() {
  new_feature
  printf 'Consumidor: app-a-\0redis\nProva: container/redis_responde\n' > "$BODY"
  run_check
  expect 1 'id inválido' || return 1
  printf 'a\0b\nConsumidor: app-a-redis\nProva: container/redis_responde\n' > "$BODY"
  run_check
  expect 0 '1 par'
}

case_linha_enorme() {
  local long
  new_feature
  long="$(head -c 2000000 /dev/zero | tr '\0' x)"
  printf '%s\nConsumidor: app-a-redis\nProva: container/redis_responde\n' "$long" > "$BODY"
  run_check
  expect 0 '1 par' || return 1
  printf 'Consumidor: %s\nProva: container/redis_responde\n' "$long" > "$BODY"
  run_check
  expect 1 'longa demais' || return 1
  [[ ${#OUT} -lt 2000 ]]
}

# Texto de fora nunca executa, nunca vira padrão e não sai cru.
case_texto_hostil() {
  new_feature
  body $'Consumidor: $(touch pwned)' $'Prova: `touch pwned2`/x' \
    'Consumidor: *' $'Prova: \e[31m##[error]/x' 'Consumidor: a.*' 'Prova: */*'
  run_check
  expect 1 'id inválido' 'formato de Prova' || return 1
  [[ ! -e "$WORK/pwned" && ! -e "$WORK/pwned2" ]] || return 1
  [[ "$OUT$ERR" != *$'\e'* && "$OUT$ERR" != *'##['* ]] || return 1
  body $'Prova: \e[31m##[error]x'
  run_check
  expect 1 'Prova sem Consumidor' '??[error]x' || return 1
  [[ "$OUT$ERR" != *$'\e'* && "$OUT$ERR" != *'##['* ]]
}

case_corpo_ilegivel() {
  new_feature
  run_args --body "$WORK/nao-existe" --cases "$CASES" --base "$BASE"
  expect 2 'corpo' || return 1
  run_args --body "$WORK" --cases "$CASES" --base "$BASE"
  expect 2 'corpo'
}

case_casos_ilegiveis() {
  new_feature
  pair app-a-redis container/redis_responde
  run_args --body "$BODY" --cases "$WORK/nao-existe" --base "$BASE"
  expect 2 'casos'
}

case_tabela_ruim() {
  local t
  new_feature
  pair app-a-redis container/redis_responde
  for t in "$(table app-a-redis app-a-redis)" "$(table app-a-redis App_B)" "$(table)" \
    'sem tabela' "$(table app-a-redis)"$'\n| so | tres | celulas |' \
    "$(table app-a-redis)"$'\n\n| solta | a | b | c |'; do
    printf '%s\n' "$t" > "$REPO/docs/consumers.md"
    run_check
    expect 2 'docs/consumers.md' || return 1
  done
  rm "$REPO/docs/consumers.md"
  run_check
  expect 2 'docs/consumers.md'
}

case_base_invalida() {
  local b
  new_feature
  for b in 0000000000000000000000000000000000000000 nao-existe -x ''; do
    run_args --body "$BODY" --cases "$CASES" --base "$b"
    expect 2 || { echo "  base $b"; return 1; }
  done
}

case_sem_ancestral() {
  new_feature
  "${GIT[@]}" -C "$REPO" checkout -q --orphan solto
  commit_all solto
  run_check
  expect 2 'merge-base'
}

case_uso() {
  new_repo
  run_args --body "$BODY" --cases "$CASES"
  expect 2 'uso' || return 1
  run_args --body "$BODY" --cases "$CASES" --base
  expect 2 'uso' || return 1
  run_args --body "$BODY" --cases "$CASES" --base "$BASE" --x y
  expect 2 'uso'
}

case_saida_cheia() {
  new_feature
  STATUS=0
  bash "$REPO/scripts/check-consumer.sh" --body "$BODY" --cases "$CASES" --base "$BASE" \
    > /dev/full 2> /dev/null || STATUS=$?
  [[ "$STATUS" -eq 2 ]]
}

# A tabela do repositório é lida e tem as quatro necessidades do M1.
case_tabela_do_repositorio() {
  local id
  new_feature
  cp "$SCRIPT_DIR/../docs/consumers.md" "$REPO/docs/consumers.md"
  printf 'caso container/c consumidores=app-a-site,app-a-redis,app-a-node,app-a-check\n' > "$CASES"
  for id in app-a-site app-a-redis app-a-node app-a-check; do
    pair "$id" container/c
  done
  run_check
  expect 0 '4 par'
}

case_varias_merge_bases() {
  local x1 m1
  new_repo
  "${GIT[@]}" -C "$REPO" checkout -q -b pr
  change internal/provider/redis/redis.go
  x1="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  "${GIT[@]}" -C "$REPO" checkout -q main
  change README.md
  m1="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  "${GIT[@]}" -C "$REPO" merge -q --no-ff -m m2 "$x1"
  BASE="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  "${GIT[@]}" -C "$REPO" checkout -q pr
  "${GIT[@]}" -C "$REPO" merge -q --no-ff -m x2 "$m1"
  run_check
  expect 2 'mais de uma merge-base'
}

case_brancos_no_par() {
  new_feature
  body $'Consumidor:   \tapp-a-redis \t ' $'Prova: container/redis_responde\t  '
  run_check
  expect 0 '1 par'
}

# Só a linha exata do caso vale: nada antes nem depois.
case_linha_do_caso_exata() {
  local line
  new_feature
  pair app-a-redis container/redis_responde
  for line in 'caso x caso container/redis_responde consumidores=app-a-redis' \
    'caso container/redis_responde consumidores=app-a-redis FAIL'; do
    printf '%s\n' "$line" > "$CASES"
    run_check
    expect 1 'não rodou ou não passou' || return 1
  done
}

case_id_inteiro() {
  new_feature
  printf 'caso container/redis_responde consumidores=app-a-site-novo\n' > "$CASES"
  pair app-a-site container/redis_responde
  run_check
  expect 1 'não cita o consumidor app-a-site'
}

# Acento, aspas e quebra de linha no nome não escondem o arquivo; o README
# vem antes na lista do diff.
case_caminho_estranho() {
  new_repo
  change README.md $'internal/provider/redis/a\xc3\xa7"o\n\'.go'
  run_check
  expect 1 'nenhum par' '(1 arquivo(s))'
}

case_dica_de_formato() {
  new_feature
  body '- **Consumidor:** app-a-redis' '- **Prova:** container/redis_responde'
  run_check
  expect 1 'nenhum par' 'primeira coluna' 'sem lista nem negrito' \
    "'Consumidor: <id>'" "'Prova: <ambiente>/<caso>'" \
    'Consumidor: app-a-redis' 'Prova: container-dono/redis_responde' || return 1
  body 'Consumidor: app-a-redis'
  run_check
  expect 1 'Consumidor sem Prova' 'primeira coluna'
}

for c in sem_funcionalidade so_teste caminhos_que_pedem arquivo_apagado renomeado \
  base_andou completo varios_consumidores_no_caso sem_as_linhas id_inexistente \
  caso_nao_rodou ambiente_errado caso_cita_outro segundo_par_ruim todos_os_erros \
  prova_sem_consumidor par_separado formato_ruim crlf sem_quebra_final byte_nulo \
  linha_enorme texto_hostil corpo_ilegivel casos_ilegiveis tabela_ruim base_invalida \
  sem_ancestral uso saida_cheia tabela_do_repositorio varias_merge_bases brancos_no_par \
  linha_do_caso_exata id_inteiro caminho_estranho dica_de_formato; do
  "case_$c"
  report "$c" $?
done
finish
