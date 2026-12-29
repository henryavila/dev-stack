#!/usr/bin/env bash
# Teste estrutural do job e2e-wsl do .github/workflows/e2e.yml (ADR 0025, item
# 9): ele roda o e2e/windows/run.sh, o código de cada wsl.exe é o do passo e a
# saída é publicada para o job consumidor (ADR 0027, item 5).
#
# Leitura textual, sem parser YAML (o gate não tem um), que falha fechado: no
# job só vale o que está aqui, e linha que o leitor não entende o recusa.
#   - chaves do workflow, na coluna 0: name, on, permissions e jobs;
#   - chaves do job: name, runs-on, timeout-minutes, env (WSL_UTF8 e WSLENV) e
#     steps; "if", "continue-on-error" e "defaults" não;
#   - chaves do passo: name, uses, with e run; o uses vem antes do with e é o
#     actions/checkout ou o actions/upload-artifact, por SHA completo com a
#     versão no comentário;
#   - o with do checkout só tem persist-credentials: false (um ref: faria o
#     checkout de outro commit); o do upload tem as quatro linhas de "want",
#     nem mais nem menos;
#   - "run:" de uma linha só o do core.autocrlf false; nenhuma outra linha do
#     job fala em autocrlf;
#   - "run: |" só tem pares: um comando wsl, sem separador fora de aspas
#     simples (ou o do start.ps1), e a conferência do $LASTEXITCODE na linha
#     seguinte, com [Environment]::Exit: o exit do PowerShell, no shell do
#     runner, troca todo código diferente de 0 por 1;
#   - o e2e/windows/run.sh roda com pipefail e tee, e depois dele vem o passo
#     de upload;
#   - depois do upload vem só a parte que muda o Windows, nesta ordem: o
#     start.ps1, a primeira metade, o wsl --shutdown e a segunda. A primeira
#     deixa passar o código 1, que a segunda devolve no fim; o --shutdown não
#     aparece em nenhum outro lugar do job;
#   - o WSLENV do job leva ao WSL as duas variáveis da trava, e mais nada.
set -uo pipefail
unset CDPATH

ROOT="$(cd "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)" || exit 2
E2E_YML="$ROOT/.github/workflows/e2e.yml"

TMP="$(mktemp -d)" || exit 2
trap 'rm -rf "$TMP"' EXIT
FAILED=0

report() {
  if [[ "$2" -eq 0 ]]; then
    echo "ok $1"
  else
    echo "FAIL $1"
    FAILED=$((FAILED + 1))
  fi
}

# O leitor do job, em awk; q é a aspa simples.
READER=""
read -r -d '' READER << 'AWK'
    function refuse(why) { print "linha " NR ": " why; bad = 1; exit 1 }
    function command_line(line,   rest) {
      if (line == (stage == 2 ? check01 : check)) {
        if (!pending) refuse("conferência sem comando wsl antes")
        pending = 0
        return
      }
      if (pending) refuse("comando wsl sem a conferência do código")
      if (ran) {
        if (!published) refuse("comando depois do e2e e antes do upload")
        if (line != hosted[stage + 1]) refuse("fora da ordem da parte do Windows")
        stage++
        pending = 1
        return
      }
      rest = line
      gsub(q "[^" q "]*" q, "", rest)
      if (line !~ /^wsl / || rest ~ /[;|&<>"`$#(){}]/ || index(rest, q))
        refuse("linha de run que não é um comando wsl")
      if (line == e2e) ran = 1
      pending = 1
    }
    function end_block() {
      if (block && pending) refuse("comando wsl sem a conferência do código")
      block = 0
    }
    function end_step() {
      if (action == "upload-artifact") {
        if (nwith != nwant) refuse("with do upload incompleto")
        if (!ran) refuse("upload antes do e2e")
        if (stage) refuse("upload depois da parte do Windows")
        published++
      }
      action = ""; nwith = 0; split("", seen)
    }
    function read_uses(line,   sha) {
      if (action != "") refuse("uses repetido")
      if (!match(line, /^uses: actions\/(checkout|upload-artifact)@/)) refuse("uses do passo")
      sha = substr(line, RLENGTH + 1, 40)
      if (length(sha) != 40 || sha ~ /[^0-9a-f]/ || substr(line, RLENGTH + 41) !~ /^ # v[0-9.]+$/)
        refuse("uses do passo")
      action = line
      sub(/^uses: actions\//, "", action); sub(/@.*/, "", action)
    }
    function read_with(line) {
      if (action == "checkout" && line == "persist-credentials: false") return
      if (action != "upload-artifact" || !(line in want) || seen[line]++) refuse("with do passo")
      nwith++
    }
    BEGIN {
      check = "if ($LASTEXITCODE -ne 0) { [Environment]::Exit($LASTEXITCODE) }"
      e2e = "wsl -d devstack-builder -u root -- bash -c " q "set -o pipefail && bash /root/repo/e2e/windows/run.sh | tee casos-wsl.txt" q
      want["name: casos-wsl-${{ github.run_id }}"]
      want["path: casos-wsl.txt"]
      want["if-no-files-found: error"]
      want["overwrite: true"]
      nwant = 4
      check01 = "if ($LASTEXITCODE -notin 0, 1) { [Environment]::Exit($LASTEXITCODE) }"
      half = "wsl -d devstack-builder -u root -- bash /root/repo/e2e/windows/run.sh --windows"
      hosted[1] = "powershell -NoProfile -ExecutionPolicy Bypass -File e2e\\windows\\start.ps1"
      hosted[2] = half
      hosted[3] = "wsl --shutdown"
      hosted[4] = half " --depois"
      wslenv = "WSLENV: GITHUB_ACTIONS/u:RUNNER_ENVIRONMENT/u"
    }
    /^[ \t]*(#.*)?$/ { next }
    /^[^ ]/ && !/^(name: .+|on:|permissions:|jobs:)$/ { refuse("chave do workflow") }
    /^  e2e-wsl:[ \t]*$/ { if (++jobs > 1) refuse("job repetido"); injob = 1; next }
    injob && !/^    / { end_block(); end_step(); injob = 0 }
    !injob { next }
    {
      match($0, /^ */); indent = RLENGTH
      line = substr($0, indent + 1)
      if (tolower(line) ~ /autocrlf/ && $0 != "      - run: git config --global core.autocrlf false")
        refuse("core.autocrlf")
      if (block && indent >= 10) { command_line(line); next }
      end_block()
      if (indent == 4) {
        if (line !~ /^((name|runs-on|timeout-minutes): .+|env:|steps:)$/) refuse("chave do job")
        part = line
        next
      }
      if (part == "env:") {
        if (indent != 6 || (line !~ /^WSL_UTF8: / && line != wslenv)) refuse("env do job")
        if (line == wslenv) shared = 1
        next
      }
      if (part != "steps:") refuse("linha fora do lugar")
      if (indent == 6 && line ~ /^- /) { end_step(); line = substr(line, 3); key = "" }
      else if (indent == 10 && key == "with") {
        read_with(line)
        next
      }
      else if (indent != 8) refuse("linha fora do lugar")
      if (line !~ /^(name|uses|with|run):( |$)/) refuse("chave do passo")
      if (line ~ /^with:/ && line != "with:") refuse("with do passo")
      if (line ~ /^uses:/) read_uses(line)
      key = line
      sub(/:.*/, "", key)
      if (key != "run") next
      if (line == "run: |") block = 1
      else if (line != "run: git config --global core.autocrlf false") refuse("run de uma linha")
    }
    END {
      if (bad) exit 1
      end_block()
      if (bad) exit 1
      end_step()
      if (bad) exit 1
      if (!jobs) { print "sem o job e2e-wsl"; exit 1 }
      if (!ran) { print "o job não roda o e2e/windows/run.sh"; exit 1 }
      if (published != 1) { print "o job não publica a saída do e2e"; exit 1 }
      if (stage != 4) { print "a parte do Windows está incompleta"; exit 1 }
      if (!shared) { print "o WSLENV não leva as variáveis da trava"; exit 1 }
    }
AWK

# 0 se o job passa; 1, com o motivo no stdout, se não.
job_ok() { # <e2e.yml>
  awk -v q="'" "$READER" "$1"
}

# Recusada: a mutação mudou a cópia e o leitor diz não, pelo motivo dado.
refused() { # <motivo> <programa do sed>
  local m="$TMP/e2e.yml" out
  sed "$2" "$E2E_YML" > "$m" || return 1
  ! cmp -s "$m" "$E2E_YML" || { echo "  a mutação não mudou nada: $2"; return 1; }
  if out="$(job_ok "$m")" || [[ "$out" != *"$1"* ]]; then
    echo "  $2: quero '$1', veio '$out'"
    return 1
  fi
}

case_real() {
  job_ok "$E2E_YML"
}

case_codigo_engolido() {
  refused "sem a conferência" '/tee casos-wsl\.txt'\''$/{n;s/Exit(.LASTEXITCODE)/Exit(0)/}' &&
    refused "sem a conferência" '/tools\.sh'\''$/{n;d}' &&
    refused "comando wsl" 's/tee casos-wsl\.txt'\''$/&; exit 0/' &&
    refused "antes do e2e" 's/tee casos-wsl\.txt'\''$/tee casos-wsl.txt || true'\''/' &&
    refused "antes do e2e" 's/set -o pipefail && bash/bash/' &&
    refused "antes do e2e" 's/windows\/run\.sh | tee/windows\/run.sh; true | tee/'
}

# O 2 do run.sh, ambiente que não subiu, chegaria ao job como 1.
case_codigo_trocado() {
  local job='/^  e2e-wsl:$/,/^  instalador-wsl:$/' after
  for after in 'no-launch$' 'tools\.sh'\''$' 'casos-wsl\.txt'\''$' 'start\.ps1$' 'run\.sh --windows$' 'wsl --shutdown$' '--depois$'; do
    refused "sem a conferência" "$job{/$after/{n;s/\[Environment\]::Exit(\(.*\)) }/exit \1 }/}}" || return 1
  done
}

case_sem_e2e() {
  refused "antes do e2e" '/- name: rodar o e2e$/,+3d' &&
    refused "linha de run" '/^  e2e-wsl:$/,/^  consumidor:$/{/- name: rodar o e2e$/,/overwrite:/d}' &&
    refused "não roda" '/^  e2e-wsl:$/,/^  consumidor:$/{/- name: rodar o e2e$/,/--depois$/{/--depois$/N;d}}' &&
    refused "sem o job" 's/^  e2e-wsl:$/  outro:/'
}

case_autocrlf() {
  refused "core.autocrlf" 's/core\.autocrlf false/core.autocrlf true/' &&
    refused "core.autocrlf" 's/git config --global --add safe/git config core.autocrlf true \&\& &/'
}

case_job_desligado() {
  refused "chave do job" 's/^  e2e-wsl:$/&\n    if: false/' &&
    refused "chave do job" 's/^  e2e-wsl:$/&\n    continue-on-error: true/' &&
    refused "chave do workflow" 's/^permissions:$/defaults:\n  run:\n    shell: bash\n&/'
}

# O defaults escondido por aspas ou espaço, e o checkout que roda outra ref.
case_disfarce() {
  refused "chave do workflow" 's/^permissions:$/"defaults":\n  run:\n    shell: bash\n&/' &&
    refused "chave do workflow" 's/^permissions:$/defaults :\n  run:\n    shell: bash\n&/' &&
    refused "chave do job" 's/^  e2e-wsl:$/&\n    "defaults":\n      run:\n        shell: bash/' &&
    refused "chave do job" 's/^  e2e-wsl:$/&\n    defaults :\n      run:\n        shell: bash/' &&
    refused "with do passo" '/^  e2e-wsl:$/,/^~/s/^          persist-credentials: false$/&\n          ref: main/' &&
    refused "with do passo" '/^  e2e-wsl:$/,/^~/s/^        with:$/        with: {ref: main}/'
}

case_passo_desligado() {
  refused "chave do passo" 's/^      - name: rodar o e2e$/&\n        if: false/' &&
    refused "chave do passo" 's/^      - name: rodar o e2e$/&\n        continue-on-error: true/' &&
    refused "chave do passo" 's/^      - name: rodar o e2e$/&\n        "if": false/'
}

# Só dentro do job e2e-wsl: o e2e-linux tem um passo igual.
case_publicacao() {
  local job='/^  e2e-wsl:$/,/^  consumidor:$/'
  refused "antes do upload" "$job{/- name: publicar a saída\$/,/overwrite:/d}" &&
    refused "não publica" "$job{/- name: publicar a saída\$/,/--depois\$/{/--depois\$/N;d}}" &&
    refused "with do upload" "$job{/if-no-files-found: error/d}" &&
    refused "with do passo" "$job{s/if-no-files-found: error/if-no-files-found: warn/}" &&
    refused "with do passo" "$job{s/path: casos-wsl/path: outros/}" &&
    refused "with do passo" "$job{s/\(name: casos-wsl\)-.*/\1/}" &&
    refused "with do passo" "$job{s/^\( *\)overwrite: true/&\n\1retention-days: 1/}" &&
    refused "uses do passo" "$job{s/upload-artifact@[0-9a-f]*/upload-artifact@v7/}" &&
    refused "uses do passo" "$job{s/actions\/upload-artifact@/outro\/upload-artifact@/}" &&
    refused "chave do passo" "$job{s/^      - name: publicar a saída\$/&\n        continue-on-error: true/}" &&
    refused "antes do upload" "$job{s/^      - name: publicar a saída\$/      - run: |\n          wsl -d x -- true\n&/}"
}

# A parte que muda o Windows: a ordem, o código de cada metade e o --shutdown.
case_parte_do_windows() {
  local first='/run\.sh --windows$/' last='/run\.sh --windows --depois$/' down='/^ *wsl --shutdown$/' start='/start\.ps1$/'
  refused "sem a conferência" "$first{n;s/-notin 0, 1/-ne 0/}" &&
    refused "sem a conferência" "$first{n;s/0, 1/0, 1, 2/}" &&
    refused "sem a conferência" "$last{n;s/-ne 0/-notin 0, 1/}" &&
    refused "sem a conferência" "$start{n;d}" &&
    refused "sem a conferência" "$down{n;d}" &&
    refused "fora da ordem" "$start{N;d}" &&
    refused "fora da ordem" "$first{N;d}" &&
    refused "fora da ordem" "$down{N;d}" &&
    refused "incompleta" "$last{N;d}" &&
    refused "fora da ordem" "$last{N;s/.*/&\n          wsl --shutdown/}" &&
    refused "fora da ordem" "$down{s/shutdown/unregister Ubuntu/}" &&
    refused "antes do upload" '/tee casos-wsl\.txt'\''$/{n;s/$/\n          wsl --shutdown/}' &&
    refused "linha fora do lugar" "$last{N;s/.*/&\n       wsl --shutdown/}" &&
    refused "chave do passo" 's/^      - name: rodar o e2e do Windows$/&\n        continue-on-error: true/' &&
    refused "WSLENV" '/^      WSLENV: /d' &&
    refused "env do job" 's/^      WSLENV: .*/&:PATH/'
}

# O prazo do job cobre os da suíte (900 s da primeira, no run.sh, e os das duas
# metades) e mais 30 min, metade para o preparo e metade de folga.
time_ok() { # <e2e.yml>
  local minutes halves
  minutes="$(awk '/^  [^ ]/ { injob = /^  e2e-wsl:$/ } injob && $1 == "timeout-minutes:" { print $2 }' "$1")"
  halves="$(
    export E2E_ROOT=/nada
    # shellcheck source=/dev/null # só define funções e variáveis
    source "$ROOT/e2e/windows/hosted.sh"
    echo "$((${hosted_limit_antes:?} + ${hosted_limit_depois:?}))"
  )"
  [[ "$minutes" =~ ^[0-9]+$ && "$halves" -gt 0 && $((minutes * 60)) -ge $((900 + halves + 1800)) ]]
}

case_prazo() {
  local m="$TMP/prazo.yml"
  time_ok "$E2E_YML" || return 1
  sed '/^  e2e-wsl:$/,/^    steps:$/s/timeout-minutes: .*/timeout-minutes: 45/' "$E2E_YML" > "$m"
  ! time_ok "$m"
}

# O comando do passo, com a cópia do checkout trocada por uma pasta de teste:
# o código é o do run.sh, e o stdout dele fica no arquivo.
case_comando_do_passo() {
  local body rc code repo="$TMP/repo"
  body="$(awk -F "'" '/^ *wsl .*bash \/root\/repo\/e2e\/windows\/run\.sh \| tee/ { print $2 }' "$E2E_YML")"
  [[ "$body" == *"/root/repo/"* ]] || return 1
  mkdir -p "$repo/e2e/windows" "$TMP/checkout"
  for code in 0 1 2; do
    printf 'echo caso; echo ruido >&2; exit %s\n' "$code" > "$repo/e2e/windows/run.sh"
    rc=0
    (cd "$TMP/checkout" && bash -c "${body//\/root\/repo/$repo}") > "$TMP/out" 2> /dev/null || rc=$?
    [[ "$rc" -eq "$code" && "$(<"$TMP/checkout/casos-wsl.txt")" == caso && "$(<"$TMP/out")" == caso ]] ||
      { echo "  run.sh saiu $code, o passo saiu $rc"; return 1; }
  done
}

case_real; report "e2e.yml: o job e2e-wsl roda o run.sh e confere cada wsl" $?
case_codigo_engolido; report "mutação: código do wsl engolido é recusado" $?
case_codigo_trocado; report "mutação: exit do PowerShell, que troca o 2 do run.sh por 1, é recusado" $?
case_sem_e2e; report "mutação: sem o passo do e2e ou sem o job é recusado" $?
case_autocrlf; report "mutação: autocrlf true é recusado" $?
case_job_desligado; report "mutação: job com if:, continue-on-error: ou defaults é recusado" $?
case_passo_desligado; report "mutação: passo com if: ou continue-on-error: é recusado" $?
case_publicacao; report "mutação: saída não publicada, ou por outro upload, é recusada" $?
case_parte_do_windows; report "mutação: parte do Windows fora de ordem, sem código ou com outro shutdown é recusada" $?
case_prazo; report "o prazo do job cobre as três suítes, o preparo e a folga; 45 min não" $?
case_comando_do_passo; report "o comando do passo sai com o código do run.sh e guarda a saída" $?
case_disfarce; report "mutação: defaults disfarçado e ref: no checkout são recusados" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
