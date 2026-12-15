#!/usr/bin/env bash
# Confere os sinais dos não-objetivos de docs/SPEC.md nos .go e go.mod
# rastreados (conteúdo do índice do git, como o check-terms.sh).
#
# Três tipos de sinal, definidos na tabela RULES abaixo:
#   import  — caminho de import (ou require do go.mod) igual ao prefixo ou
#             abaixo dele. Conta em todo .go, inclusive _test.go.
#   literal — string Go exata ("docker") em .go que não é _test.go;
#             comentário não conta.
#   word    — nome de framework em .go sob internal/ que não é _test.go,
#             inclusive em comentário. Casa como palavra, ciente de
#             camelCase: "isLaravel" casa, "partisan" e "horizontal" não.
# Pastas testdata/ ficam fora: o Go não as compila, são dados.
#
# Saída: "caminho:linha: [regra] mensagem" em stdout e "total: N achado(s)".
# Código: 0 sem achado; 1 com achado; 2 incompleto (nada foi verificado).
# Mudar a tabela é mudar o contrato do docs/SPEC.md: os dois andam juntos.
set -euo pipefail
set -E # o trap ERR vale também dentro de funções e substituições
unset CDPATH
export LC_ALL=C

# regra tipo valor
RULES='NG-container import github.com/docker
NG-container import github.com/moby
NG-container import github.com/containers
NG-container import github.com/containerd
NG-container import github.com/opencontainers
NG-container import github.com/fsouza/go-dockerclient
NG-container import github.com/testcontainers
NG-container import github.com/compose-spec
NG-container import k8s.io
NG-container import sigs.k8s.io
NG-container literal docker
NG-container literal docker-compose
NG-container literal podman
NG-container literal nerdctl
NG-container literal kubectl
NG-fleet import golang.org/x/crypto/ssh
NG-fleet import github.com/pkg/sftp
NG-fleet import github.com/melbahja/goph
NG-fleet import github.com/bramvdbogaerde/go-scp
NG-fleet import github.com/povsister/scp
NG-fleet import github.com/gliderlabs/ssh
NG-fleet import github.com/masterzen/winrm
NG-fleet literal scp
NG-fleet literal sftp
NG-sync import github.com/syncthing
NG-gui import fyne.io
NG-gui import gioui.org
NG-gui import github.com/webview
NG-gui import github.com/lxn/walk
NG-gui import github.com/wailsapp
NG-gui import github.com/therecipe/qt
NG-gui import github.com/gotk3
NG-gui import github.com/andlabs/ui
NG-gui import github.com/zserge/lorca
NG-gui import github.com/getlantern/systray
NG-gui import github.com/go-gl/glfw
NG-autoupdate import github.com/inconshreveable/go-update
NG-autoupdate import github.com/minio/selfupdate
NG-autoupdate import github.com/fynelabs/selfupdate
NG-autoupdate import github.com/rhysd/go-github-selfupdate
NG-autoupdate import github.com/creativeprojects/go-selfupdate
NG-autoupdate import github.com/sanbornm/go-selfupdate
NG-autoupdate import github.com/jpillora/overseer
NG-framework word laravel
NG-framework word artisan
NG-framework word horizon
NG-framework word wordpress'

GOALS='NG-container containers
NG-fleet frota e comandos em várias máquinas
NG-sync sincronização entre máquinas fora do cofre
NG-gui GUI
NG-autoupdate auto-update no login
NG-framework lógica de framework no núcleo'

# Analisa um .go ou go.mod (stdin). Variáveis: label, mode (go|gomod),
# is_test (0|1), in_core (0|1), rules, goals.
# shellcheck disable=SC2016 # o texto é programa awk, não expansão do shell
AWK_PROG='
function isal(c) { return c ~ /^[A-Za-z]$/ }
function islo(c) { return c ~ /^[a-z]$/ }
function isup(c) { return c ~ /^[A-Z]$/ }
function report(rule, msg) {
  printf "%s:%d: [%s] %s: não-objetivo \"%s\" (docs/SPEC.md)\n", label, NR, rule, msg, goal[rule]
}
# Tira comentários respeitando strings; o estado st atravessa linhas
# (comentário de bloco e string crua).
function strip(s,   out, i, n, c) {
  out = ""; n = length(s); i = 1
  while (i <= n) {
    c = substr(s, i, 1)
    if (st == "bc") { if (substr(s, i, 2) == "*/") { st = ""; out = out " "; i += 2 } else i++; continue }
    if (st == "raw") { out = out c; if (c == "`") st = ""; i++; continue }
    if (st == "str" || st == "rune") {
      out = out c
      if (c == "\\") { out = out substr(s, i + 1, 1); i += 2; continue }
      if ((st == "str" && c == "\"") || (st == "rune" && c == "\047")) st = ""
      i++; continue
    }
    if (substr(s, i, 2) == "//") break
    if (substr(s, i, 2) == "/*") { st = "bc"; i += 2; continue }
    if (c == "\"") st = "str"; else if (c == "`") st = "raw"; else if (c == "\047") st = "rune"
    out = out c; i++
  }
  if (st == "str" || st == "rune") st = ""
  return out
}
function check_path(p, what,   r, i, pre) {
  for (i = 1; i <= nimp; i++) {
    pre = imp_val[i]
    if (p == pre || index(p, pre "/") == 1) { report(imp_rule[i], what " \"" p "\""); return }
  }
}
# Cada import entre aspas ou crases do texto já sem comentários.
function imports_in(t) {
  while (match(t, /"[^"]*"|`[^`]*`/)) {
    check_path(substr(t, RSTART + 1, RLENGTH - 2), "import")
    t = substr(t, RSTART + RLENGTH)
  }
}
function word_hit(s, w,   low, off, pos, st0, L, F, E, R, lok, rok) {
  low = tolower(s); off = 0
  while ((pos = index(substr(low, off + 1), w)) > 0) {
    st0 = off + pos
    L = (st0 > 1) ? substr(s, st0 - 1, 1) : ""
    F = substr(s, st0, 1); E = substr(s, st0 + length(w) - 1, 1)
    R = substr(s, st0 + length(w), 1)
    lok = !isal(L) || (islo(L) && isup(F))
    rok = !isal(R) || (islo(E) && isup(R))
    if (lok && rok) return 1
    off = st0
  }
  return 0
}
BEGIN {
  n = split(rules, lines, "\n")
  for (i = 1; i <= n; i++) {
    split(lines[i], f, " ")
    if (f[2] == "import") { nimp++; imp_rule[nimp] = f[1]; imp_val[nimp] = f[3] }
    else if (f[2] == "literal") { nlit++; lit_rule[nlit] = f[1]; lit_val[nlit] = f[3] }
    else if (f[2] == "word") { nwd++; wd_rule[nwd] = f[1]; wd_val[nwd] = f[3] }
  }
  n = split(goals, lines, "\n")
  for (i = 1; i <= n; i++) { r = lines[i]; sub(/ .*/, "", r); g = lines[i]; sub(/^[^ ]* /, "", g); goal[r] = g }
  st = ""; body = 0; inblock = 0
}
{ sub(/\r$/, "") }
mode == "gomod" {
  t = $0; sub(/\/\/.*/, "", t)
  if (inblock) { if (t ~ /^[ \t]*\)/) { inblock = 0; next } }
  else if (t ~ /^[ \t]*require[ \t]*\(/) { inblock = 1; next }
  else if (t ~ /^[ \t]*require[ \t]/) sub(/^[ \t]*require[ \t]+/, "", t)
  else next
  if (split(t, f, " ") > 0) check_path(f[1], "require")
  next
}
{
  raw = $0; t = strip(raw)
  if (!body) {
    if (inblock) {
      if (t ~ /\)/) { inblock = 0; sub(/\).*/, "", t) }
      imports_in(t)
    } else if (t ~ /^[ \t]*import[ \t]*\(/) {
      sub(/^[ \t]*import[ \t]*\(/, "", t); inblock = 1
      if (t ~ /\)/) { inblock = 0; sub(/\).*/, "", t) }
      imports_in(t)
    } else if (t ~ /^[ \t]*import[ \t"`]/) {
      sub(/^[ \t]*import/, "", t); imports_in(t)
    } else if (t ~ /^(func|type|var|const)([ \t(]|$)/) body = 1
  }
  if (body && !is_test)
    for (i = 1; i <= nlit; i++)
      if (index(t, "\"" lit_val[i] "\"") || index(t, "`" lit_val[i] "`"))
        report(lit_rule[i], "literal \"" lit_val[i] "\" em código que não é teste")
  if (in_core && !is_test)
    for (i = 1; i <= nwd; i++)
      if (word_hit(raw, wd_val[i]))
        report(wd_rule[i], "nome de framework \"" wd_val[i] "\" em internal/")
}
'

list_tmp="" blob_tmp=""
# shellcheck disable=SC2329
cleanup() {
  local f
  for f in "$list_tmp" "$blob_tmp"; do
    if [ -n "$f" ]; then
      rm -f "$f"
    fi
  done
  return 0
}
trap cleanup EXIT

# Qualquer falha que não seja "achado" termina em 2.
# shellcheck disable=SC2329
on_err() {
  local s=$?
  trap - ERR
  printf 'erro: falha inesperada (código %d); nada foi verificado\n' "$s" >&2 || :
  exit 2
}
trap on_err ERR

fail_closed() {
  printf 'erro: %s; nada foi verificado\n' "$1" >&2
  exit 2
}

new_tmp() {
  local p status=0
  p="$(umask 077 && mktemp "${TMPDIR:-/tmp}/check-nongoals.XXXXXX" 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "mktemp falhou (código $status); não foi possível criar arquivo temporário"
  fi
  printf -v "$1" '%s' "$p"
}

# Diz em stdout o modo de análise do caminho $1, ou nada se não é alvo.
target_mode() {
  case "/$1" in
    */testdata/*) return 0 ;;
    */go.mod) printf 'gomod' ;;
    *.go) printf 'go' ;;
  esac
}

# Analisa um arquivo: $1 caminho, $2 modo, $3 sha do blob. Imprime achados.
analyze() {
  local path="$1" mode="$2" sha="$3" label is_test=0 in_core=0 status=0
  label="${path//[[:cntrl:]]/?}"
  case "$path" in *_test.go) is_test=1 ;; esac
  case "$path" in internal/*) in_core=1 ;; esac
  git cat-file blob "$sha" > "$blob_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git cat-file falhou (código $status) em $label"
  fi
  status=0
  awk -v label="$label" -v mode="$mode" -v is_test="$is_test" \
    -v in_core="$in_core" -v rules="$RULES" -v goals="$GOALS" \
    "$AWK_PROG" < "$blob_tmp" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "awk falhou (código $status) em $label"
  fi
}

main() {
  local root rec rest mode sha path kind out status count=0
  local -a records=()

  new_tmp list_tmp
  new_tmp blob_tmp

  if ! git rev-parse --is-inside-work-tree > /dev/null 2>&1; then
    fail_closed "não é um repositório git; não há arquivos rastreados para verificar"
  fi
  status=0
  root="$(git rev-parse --show-toplevel 2>/dev/null)" || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git rev-parse falhou (código $status); não foi possível localizar a raiz do repositório"
  fi
  cd "$root" || fail_closed "não foi possível entrar na raiz do repositório"

  # A lista é gravada antes do uso: falha do git nunca vira "nada rastreado".
  status=0
  git ls-files -s -z > "$list_tmp" 2>/dev/null || status=$?
  if [ "$status" -ne 0 ]; then
    fail_closed "git ls-files falhou (código $status); a lista de arquivos rastreados não é confiável"
  fi
  mapfile -d '' -t records < "$list_tmp"

  for rec in "${records[@]}"; do
    [ -n "$rec" ] || continue
    mode="${rec%% *}"
    rest="${rec#* }"
    sha="${rest%% *}"
    path="${rest#*$'\t'}"
    kind="$(target_mode "$path")"
    [ -n "$kind" ] || continue
    # Só arquivo comum tem conteúdo a analisar; link e submódulo, não.
    case "$mode" in
      100644 | 100755) ;;
      *) continue ;;
    esac
    # A mensagem de falha já saiu em stderr dentro da substituição.
    out="$(analyze "$path" "$kind" "$sha")" || exit 2
    if [ -n "$out" ]; then
      printf '%s\n' "$out"
      count=$((count + $(printf '%s\n' "$out" | wc -l)))
    fi
  done

  printf 'total: %d achado(s)\n' "$count"
  if [ "$count" -eq 0 ]; then
    exit 0
  fi
  exit 1
}

main "$@"
