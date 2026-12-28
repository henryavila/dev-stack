#!/usr/bin/env bash
# Aponta o core.hooksPath do repositório atual para scripts/hooks: o pre-commit
# e o pre-push chamam scripts/gate.sh, e o commit-msg, scripts/check-trailer.sh.
# Idempotente: rodar de novo não muda nada.
set -euo pipefail
unset CDPATH

hooks_path="scripts/hooks"

if ! root="$(git rev-parse --show-toplevel 2>/dev/null)"; then
  echo "install-hooks: erro: não é um repositório git" >&2
  exit 2
fi
if [[ ! -d "$root/$hooks_path" ]]; then
  echo "install-hooks: erro: pasta de hooks ausente: $hooks_path" >&2
  exit 2
fi

# Caminho relativo: o git o resolve a partir da raiz da árvore de trabalho,
# e nenhum caminho de máquina vai para a config.
current="$(git -C "$root" config --local --get-all core.hooksPath || true)"
if [[ "$current" == "$hooks_path" ]]; then
  echo "install-hooks: core.hooksPath já aponta para $hooks_path"
  exit 0
fi
# --replace-all: valores repetidos da chave viram um só.
if ! git -C "$root" config --local --replace-all core.hooksPath "$hooks_path"; then
  echo "install-hooks: erro: não foi possível gravar core.hooksPath" >&2
  exit 2
fi
echo "install-hooks: core.hooksPath aponta para $hooks_path"
