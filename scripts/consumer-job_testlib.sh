#!/usr/bin/env bash
# Biblioteca dos testes do scripts/consumer-job.sh: um PR de teste num
# repositório temporário, o gh falso e as saídas do e2e. Pede a
# check-consumer_testlib.sh carregada antes.

RUN=4242 LINE='caso container/redis_responde consumidores=app-a-redis'
HEAD="" MERGE="" ART="" EVENT="" ENVS=()
# Lidas pelo expect da biblioteca.
export OUT ERR STATUS

# gh falso: só responde ao pedido do PR 7, com o $GH_PR_JSON.
fake_gh() {
  mkdir -p "$WORK/bin"
  cat > "$WORK/bin/gh" << 'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_LOG"
[[ "$*" == "api repos/dono/repo/pulls/7" && -n "${GH_TOKEN:-}" && -z "${GH_FAIL:-}" ]] || exit 1
cat -- "$GH_PR_JSON"
EOF
  chmod +x "$WORK/bin/gh"
}

# JSON do PR, na forma do evento (com .pull_request) ou da API.
pr_json() { # <head> <base> <branch da base> <corpo>
  jq -n --arg h "$1" --arg b "$2" --arg r "$3" --arg t "$4" \
    '{number: 7, head: {sha: $h}, base: {sha: $b, ref: $r}, body: $t}'
}

event() { # <corpo>
  pr_json "$HEAD" "$BASE" main "$1" | jq '{pull_request: .}' > "$EVENT"
}

api() { # <corpo>
  pr_json "$HEAD" "$BASE" main "$1" > "$WORK/pr.json"
}

artifact() { # <linux ou wsl> <texto>
  mkdir -p "$ART/casos-$1-$RUN"
  printf '%s\n' "$2" > "$ART/casos-$1-$RUN/casos-$1.txt"
}

# PR de funcionalidade com o checkout no merge de teste, as duas saídas do
# e2e e o par certo no corpo da API. <caminho> troca o arquivo que ele muda.
new_pr() { # [<caminho>]
  new_repo
  cp "$SCRIPT_DIR/consumer-job.sh" "$REPO/scripts/"
  commit_all job
  BASE="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  "${GIT[@]}" -C "$REPO" checkout -q -b pr
  change "${1:-internal/provider/redis/redis.go}"
  HEAD="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
  merge_onto "$BASE"
  ART="$WORK/art" EVENT="$WORK/event.json" ENVS=()
  fake_gh
  event 'corpo antigo'
  api $'Consumidor: app-a-redis\nProva: container/redis_responde'
  artifact linux $'=== RUN   TestSuite\n'"$LINE"$'\ne2e/linux: suíte passou'
  artifact wsl $'caso wsl/redis_responde consumidores=app-a-redis\ne2e/windows: suíte passou'
}

merge_onto() { # <commit>
  "${GIT[@]}" -C "$REPO" checkout -q --detach "$1"
  "${GIT[@]}" -C "$REPO" merge -q --no-ff -m merge "$HEAD"
  MERGE="$("${GIT[@]}" -C "$REPO" rev-parse HEAD)"
}

# Roda o job; ENVS troca ou acrescenta variáveis.
run_job() {
  STATUS=0
  OUT="$(cd "$WORK" && env PATH="$WORK/bin:$PATH" GH_TOKEN=falso GH_LOG="$WORK/gh.log" \
    GH_PR_JSON="$WORK/pr.json" GITHUB_EVENT_NAME=pull_request GITHUB_EVENT_PATH="$EVENT" \
    GITHUB_REPOSITORY=dono/repo GITHUB_RUN_ID="$RUN" GITHUB_SHA="$MERGE" RESULT_LINUX=success \
    RESULT_WSL=success "${ENVS[@]}" bash "$REPO/scripts/consumer-job.sh" --artifacts "$ART" \
    2> "$WORK/err")" || STATUS=$?
  ERR="$(<"$WORK/err")"
}

expect_job() { # <código> <trecho...>
  run_job
  expect "$@"
}
