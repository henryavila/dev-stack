#!/usr/bin/env bash
# Teste estrutural do job e2e-wsl do .github/workflows/e2e.yml (ADR 0025, item
# 9): ele roda o e2e/windows/run.sh e o código de cada wsl.exe é o do passo.
#
# Leitura textual, sem parser YAML (o gate não tem um), que falha fechado: no
# job só vale o que está aqui, e linha que o leitor não entende o recusa.
#   - chaves do workflow, na coluna 0: name, on, permissions e jobs;
#   - chaves do job: name, runs-on, timeout-minutes, env (só WSL_UTF8) e
#     steps; "if", "continue-on-error" e "defaults" não;
#   - chaves do passo: name, uses, with e run; o with é um bloco que só tem
#     persist-credentials: false (um ref: faria o checkout de outro commit);
#   - "run:" de uma linha só o do core.autocrlf false; nenhuma outra linha do
#     job fala em autocrlf;
#   - "run: |" só tem pares: um comando wsl, sem separador fora de aspas
#     simples, e a conferência do $LASTEXITCODE na linha seguinte;
#   - um dos comandos é o que roda o e2e/windows/run.sh.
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
      if (line == check) {
        if (!pending) refuse("conferência sem comando wsl antes")
        pending = 0
        return
      }
      if (pending) refuse("comando wsl sem a conferência do código")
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
    BEGIN {
      check = "if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }"
      e2e = "wsl -d devstack-builder -u root -- bash -c " q "cd /root/repo && bash e2e/windows/run.sh" q
    }
    /^[ \t]*(#.*)?$/ { next }
    /^[^ ]/ && !/^(name: .+|on:|permissions:|jobs:)$/ { refuse("chave do workflow") }
    /^  e2e-wsl:[ \t]*$/ { if (++jobs > 1) refuse("job repetido"); injob = 1; next }
    injob && !/^    / { end_block(); injob = 0 }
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
        if (indent != 6 || line !~ /^WSL_UTF8: /) refuse("env do job")
        next
      }
      if (part != "steps:") refuse("linha fora do lugar")
      if (indent == 6 && line ~ /^- /) { line = substr(line, 3); key = "" }
      else if (indent == 10 && key == "with") {
        if (line != "persist-credentials: false") refuse("with do passo")
        next
      }
      else if (indent != 8) refuse("linha fora do lugar")
      if (line !~ /^(name|uses|with|run):( |$)/) refuse("chave do passo")
      if (line ~ /^with:/ && line != "with:") refuse("with do passo")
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
      if (!jobs) { print "sem o job e2e-wsl"; exit 1 }
      if (!ran) { print "o job não roda o e2e/windows/run.sh"; exit 1 }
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
  refused "sem a conferência" '/run\.sh'\''$/{n;s/exit .LASTEXITCODE/exit 0/}' &&
    refused "sem a conferência" '/tools\.sh'\''$/{n;d}' &&
    refused "comando wsl" 's/run\.sh'\''$/run.sh'\''; exit 0/' &&
    refused "não roda" 's/run\.sh'\''$/run.sh || true'\''/'
}

case_sem_e2e() {
  refused "não roda" '/- name: rodar o e2e$/,+3d' &&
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

case_real; report "e2e.yml: o job e2e-wsl roda o run.sh e confere cada wsl" $?
case_codigo_engolido; report "mutação: código do wsl engolido é recusado" $?
case_sem_e2e; report "mutação: sem o passo do e2e ou sem o job é recusado" $?
case_autocrlf; report "mutação: autocrlf true é recusado" $?
case_job_desligado; report "mutação: job com if:, continue-on-error: ou defaults é recusado" $?
case_passo_desligado; report "mutação: passo com if: ou continue-on-error: é recusado" $?
case_disfarce; report "mutação: defaults disfarçado e ref: no checkout são recusados" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
