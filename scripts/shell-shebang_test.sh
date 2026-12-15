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

# Grava <conteúdo> (escapes de printf %b) e confere o código <esperado>.
expect_code() { # <esperado> <conteúdo> <descrição>
  local f got=0
  N=$((N + 1))
  f="$DIR/f$N"
  printf '%b' "$2" > "$f"
  shell_shebang "$f" || got=$?
  if [[ "$got" -eq "$1" ]]; then
    echo "ok $3"
  else
    echo "FAIL $3 (código $got, esperado $1)"
    FAILED=$((FAILED + 1))
  fi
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
expect_code 0 '#!/usr/bin/env -Sbash\n' "env -Sbash (F3)"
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
# Não classificado com segurança e com "sh": shell, o lado mais estrito.
expect_code 0 '#!/usr/bin/ksh93\n' "ksh93"
expect_code 0 '#!/bin/mksh\n' "mksh"
expect_code 0 '#!/usr/bin/env --nova-opcao bash\n' "opção desconhecida do env"
# Não é shell.
expect_code 1 '#!/usr/bin/env python3\n' "env python3"
expect_code 1 '#!/usr/bin/env -S python3 -u\n' "env -S python3"
expect_code 1 '#!/usr/bin/perl -w\n' "perl"
expect_code 1 '#!/bin/zsh\n' "zsh (o shellcheck não lê)"
expect_code 1 '#!/usr/bin/env fish\n' "fish"
expect_code 1 '#!/bin/csh\n' "csh"
expect_code 1 '#!/usr/bin/env\n' "env sem comando nem sh"
expect_code 1 '#!/usr/bin/env -S\n#!/bin/bash\n' "env -S sem comando não lê a linha seguinte"
expect_code 1 '#!/usr/bin/env -u\n' "env -u sem comando"
expect_code 1 '#!\n' "#! sozinho"
expect_code 1 '# comentário\n#!/bin/bash\n' "shebang fora da primeira linha"
expect_code 1 '\n#!/bin/bash\n' "linha vazia antes"
expect_code 1 'echo oi\n' "sem shebang"
expect_code 1 '' "arquivo vazio"
expect_code 1 '\000\001ELF#!/bin/bash' "binário"

# Symlink e arquivo que não existe não são medidos (1); arquivo que não pode
# ser lido é 2 (F5).
# Confere o código de shell_shebang num caminho já preparado.
expect_path() { # <esperado> <caminho> <descrição>
  local got=0
  shell_shebang "$2" || got=$?
  if [[ "$got" -eq "$1" ]]; then
    echo "ok $3"
  else
    echo "FAIL $3 (código $got, esperado $1)"
    FAILED=$((FAILED + 1))
  fi
}

printf '#!/bin/bash\n' > "$DIR/alvo"
ln -s "$DIR/alvo" "$DIR/link"
expect_path 1 "$DIR/link" "symlink"
expect_path 1 "$DIR/nao-existe" "não existe"
printf '#!/bin/bash\n' > "$DIR/ilegivel"
chmod 000 "$DIR/ilegivel"
expect_path 2 "$DIR/ilegivel" "ilegível sai 2"

[[ "$FAILED" -eq 0 ]]
