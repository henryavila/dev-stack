#!/usr/bin/env bash
# Testes de scripts/shell/shebang.sh, a função shell_shebang que o gate.sh
# (shellcheck) e o check-limits.sh (limites) usam para reconhecer shell sem
# .sh. Cada caso grava a primeira linha num arquivo temporário e confere o
# código: 0 shell, 1 não é shell, 2 ilegível.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
# shellcheck source=/dev/null # a biblioteca testada
source "$SCRIPT_DIR/shell/shebang.sh"

DIR="$(mktemp -d)"
trap 'rm -rf -- "$DIR"' EXIT
FAILED=0
N=0

check_code() { # <esperado> <obtido> <descrição>
  if [[ "$2" == "$1" ]]; then
    echo "ok $3"
  else
    echo "FAIL $3 (obtido '$2', esperado '$1')"
    FAILED=$((FAILED + 1))
  fi
}

# Grava <conteúdo> (escapes de printf %b) e confere o código <esperado>.
expect_code() { # <esperado> <conteúdo> <descrição>
  local f got=0
  N=$((N + 1))
  f="$DIR/f$N"
  printf '%b' "$2" > "$f"
  shell_shebang "$f" || got=$?
  check_code "$1" "$got" "$3"
}

LONGO="/opt/ferramentas/versao-com-nome-bem-comprido/e-mais-uma-pasta/de-novo/bin"

# Shell reconhecido com segurança.
expect_code 0 '#!/bin/sh\n' "/bin/sh"
expect_code 0 '#!/bin/bash\n' "/bin/bash"
expect_code 0 '#! /bin/bash\n' "espaço depois do #!"
expect_code 0 '#!/bin/dash\n' "/bin/dash"
expect_code 0 '#!/bin/ksh\n' "/bin/ksh"
expect_code 0 '#!bash\n' "sem caminho"
expect_code 0 '#!/usr/bin/env bash\n' "env bash"
expect_code 0 '#!/usr/bin/env -S bash -eu\n' "env -S bash"
expect_code 0 '#!/usr/bin/env -Sbash\n' "env -Sbash, o ramo do -S colado (F3, R6)"
expect_code 0 '#!/usr/bin/env -Sbash -eu\n' "env -Sbash -eu"
expect_code 0 '#!/usr/bin/env --split-string=bash -eu\n' "env --split-string="
expect_code 0 '#!/usr/bin/env VAR=1 bash\n' "env VAR=1 bash (F3)"
expect_code 0 '#!/usr/bin/env -S VAR=1 LC_ALL=C sh -e\n' "env -S com atribuições"
expect_code 0 '#!/usr/bin/env -i -u HOME -C / bash\n' "env -i -u -C"
expect_code 0 '#!/usr/bin/env --unset=HOME --chdir=/ -- dash\n' "env com opções longas e --"
expect_code 0 '\357\273\277#!/bin/bash\n' "BOM antes do #! (F3)"
expect_code 0 '#!/bin/bash\r\n' "CR no fim da linha"
expect_code 0 "#!$LONGO/bash\\n" "shebang com mais de 64 bytes (F3)"
expect_code 0 "#!/usr/bin/env -S VAR=$LONGO bash\\n" "env com mais de 64 bytes"
expect_code 0 '#!/usr/bin/env\tbash\n' "tab entre as palavras"
# Lista fechada: os nomes que o shellcheck fixado lê e o busybox sh (R4).
# R7: ash (lido como dash, com o SC2187). R8: versão e .exe no nome.
for n in ksh88 ksh93 oksh bats ash bash5 bash-5.2 ksh2020 sh.exe bash5.exe dash-0.5 oksh7; do
  expect_code 0 "#!/usr/bin/$n\\n" "$n"
done
expect_code 0 '#!/bin/busybox sh\n' "busybox sh"
expect_code 0 '#!/usr/bin/env busybox sh -e\n' "env busybox sh"
expect_code 0 '#!/usr/bin/env -S busybox sh\n' "env -S busybox sh"
expect_code 0 '#!/usr/bin/env --default-signal -i --ignore-signal=INT --block-signal bash\n' \
  "env com opções de sinal"
expect_code 0 '#!/usr/bin/env -0 -v --debug - bash\n' "env -0 -v --debug -"
# Opção do env que a função não conhece: não dá para saber, 2.
expect_code 2 '#!/usr/bin/env --nova-opcao bash\n' "opção longa desconhecida do env"
expect_code 2 '#!/usr/bin/env -iS bash\n' "opções curtas juntas do env"
expect_code 2 '#!/usr/bin/env -x python3\n' "opção curta desconhecida do env"
# Não é shell.
expect_code 1 '#!/usr/bin/env python3\n' "env python3"
expect_code 1 '#!/usr/bin/env -S python3 -u\n' "env -S python3"
expect_code 1 '#!/usr/bin/perl -w\n' "perl"
expect_code 1 '#!/bin/zsh\n' "zsh (o shellcheck não lê)"
expect_code 1 '#!/usr/bin/env fish\n' "fish"
expect_code 1 '#!/bin/csh\n' "csh"
expect_code 1 '#!/usr/bin/pwsh -NoProfile\n' "pwsh (R1)"
expect_code 1 '#!/usr/bin/env pwsh\n' "env pwsh (R1)"
expect_code 1 '#!/usr/bin/env xonsh\n' "xonsh (R1)"
expect_code 1 '#!/usr/bin/elvish\n' "elvish"
expect_code 1 '#!/usr/bin/ssh-agent bash\n' "ssh-agent (R1)"
expect_code 1 '#!/usr/bin/env --default-signal python3 -Wshell\n' "env --default-signal python3 -Wshell (R1)"
expect_code 1 '#!/bin/mksh\n' "mksh (fora da lista)"
expect_code 1 '#!/bin/ash5x\n' "versão seguida de outra coisa"
expect_code 1 '#!/bin/zsh5\n' "zsh com versão"
expect_code 1 '#!/bin/bash.exe5\n' ".exe antes da versão"
expect_code 1 '#!/bin/sh-\n' "hífen sem versão"
expect_code 1 '#!/bin/busybox ash\n' "busybox ash"
expect_code 1 '#!/bin/busybox\n' "busybox sem sh"
expect_code 1 '#!/usr/bin/bashful\n' "nome que só começa por bash"
expect_code 1 '#!/usr/bin/env\n' "env sem comando"
expect_code 1 '#!/usr/bin/env -S\n#!/bin/bash\n' "env -S sem comando não lê a linha seguinte"
expect_code 1 '#!/usr/bin/env -u\n' "env -u sem comando"
expect_code 1 '#!\n' "#! sozinho"
expect_code 1 '# comentário\n#!/bin/bash\n' "shebang fora da primeira linha"
expect_code 1 '\n#!/bin/bash\n' "linha vazia antes"
expect_code 1 'echo oi\n' "sem shebang"
expect_code 1 '' "arquivo vazio"
expect_code 1 '\000\001ELF#!/bin/bash' "binário"

# Com SIGPIPE ignorado, como na CI, o leitor do shebang não pode fechar o
# pipe antes de o `tr` terminar. Arquivo com mais de 8.192 bytes e shebang,
# repetido em paralelo para a corrida aparecer em até 5 segundos.
case_sigpipe() {
  local f out r i
  f="$DIR/grande"
  printf '#!/bin/bash\n%8192s\n' '' > "$f"
  trap '' PIPE
  out="$(
    for ((r = 0; r < 20; r++)); do
      for ((i = 0; i < 50; i++)); do
        (shell_shebang "$f" || echo "falha inesperada (código $?)") &
      done
      wait
    done 2>&1
  )"
  trap - PIPE
  if [[ -z "$out" ]]; then
    echo "ok shebang em arquivo grande não escreve no stderr com SIGPIPE ignorado"
  else
    echo "FAIL shebang em arquivo grande com SIGPIPE ignorado: $out"
    FAILED=$((FAILED + 1))
  fi
}

case_sigpipe

# Symlink e arquivo que não existe não são medidos (1); arquivo que não pode
# ser lido é 2 (F5).
# Confere o código de shell_shebang num caminho já preparado.
expect_path() { # <esperado> <caminho> <descrição>
  local got=0
  shell_shebang "$2" || got=$?
  check_code "$1" "$got" "$3"
}

printf '#!/bin/bash\n' > "$DIR/alvo"
ln -s "$DIR/alvo" "$DIR/link"
expect_path 1 "$DIR/link" "symlink"
expect_path 1 "$DIR/nao-existe" "não existe"
# Root lê qualquer arquivo: o caso do ilegível não vale para ele.
if [[ "$EUID" -eq 0 ]]; then
  echo "pulado ilegível sai 2: rodando como root"
else
  printf '#!/bin/bash\n' > "$DIR/ilegivel"
  chmod 000 "$DIR/ilegivel"
  expect_path 2 "$DIR/ilegivel" "ilegível sai 2"
fi

# A primeira linha é lida até 8.192 bytes (ADR 0015).
# Grava <prefixo>, "a" repetido e <sufixo>, que termina no byte <fim>.
long_line() { # <arquivo> <prefixo> <sufixo> <fim>
  {
    printf '%s' "$2"
    head -c "$(($4 - ${#2} - ${#3}))" /dev/zero | tr '\0' a
    printf '%s\n' "$3"
  } > "$1"
}

long_line "$DIR/no-limite" '#!/usr/bin/env V=' ' bash' 8192
expect_path 0 "$DIR/no-limite" "nome do shell termina no byte 8.192"
long_line "$DIR/alem" '#!/usr/bin/env V=' ' bash' 8193
expect_path 1 "$DIR/alem" "nome do shell passa do byte 8.192"
long_line "$DIR/argumentos" '#!/bin/bash -e ' ' -u' 8192
expect_path 0 "$DIR/argumentos" "bash com argumentos até 8.192 bytes"

# 10 MB sem quebra de linha, com o nome do shell no fim. Roda à parte, com
# prazo: sem o limite, a função levaria minutos.
{
  printf '#!/usr/bin/env V='
  head -c 10485760 /dev/zero | tr '\0' a
  printf ' bash'
} > "$DIR/enorme"
got=0
timeout 5 bash -c 'source "$1"; shell_shebang "$2"' _ \
  "$SCRIPT_DIR/shell/shebang.sh" "$DIR/enorme" || got=$?
check_code 1 "$got" "10 MB sem quebra de linha em menos de 5 s (124 é prazo estourado)"

# O byte nulo sai antes da captura: o nome se junta e o bash não avisa nada.
printf '#!/bin/ba\000sh\n' > "$DIR/nulo"
got=0
err="$( { shell_shebang "$DIR/nulo"; } 2>&1 )" || got=$?
check_code 0 "$got" "byte nulo no meio do nome"
check_code "" "$err" "byte nulo não escreve no stderr"

[[ "$FAILED" -eq 0 ]]
