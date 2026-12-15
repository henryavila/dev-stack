#!/usr/bin/env bash
# Testes da sonda do vsock até o 9P do Windows (verify.sh e vsock-probe.sh).
# O verify roda selado (run_sealed): na raiz real, num namespace sem rede, com
# o sudo tapado e o /usr/bin/python3 trocado por um falso. O falso roda o
# python3 de verdade com o módulo socket trocado por um conector falso, que
# nunca abre socket: o vsock não tem namespace, e a sonda real chegaria ao host.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=agent-distro_testlib.sh
source "$SCRIPT_DIR/agent-distro_testlib.sh"

LABEL="9P do Windows fora do alcance pelo vsock"

# Conector falso. Lê $FAKE/vsock.cfg, uma regra por linha: "<porta> ok" (a
# conexão abre), "<porta> <errno>" (o connect falha com ele; o padrão é
# ECONNREFUSED), "socket <errno>" (o socket() falha), "sem-af" (o módulo não
# tem AF_VSOCK) ou "saida <código>" (o python3 sai com ele depois da sonda).
# Anota "<cid> <porta>" de cada connect em $FAKE/vsock.log.
read -r -d '' CONNECTOR << 'PY' || :
import errno, socket, sys
fake, args = sys.argv[1], sys.argv[2:]
if args[:2] != ["-I", "-c"]:
    sys.exit("conector falso: esperava -I -c, veio %r" % args[:2])
cfg = {}
for line in open(fake + "/vsock.cfg"):
    key, _, value = line.strip().partition(" ")
    if key:
        cfg[key] = value
log = open(fake + "/vsock.log", "a")
family = socket.AF_VSOCK
if "sem-af" in cfg:
    del socket.AF_VSOCK

class Fake:
    def __init__(self, fam, kind, *rest):
        if "socket" in cfg:
            raise OSError(getattr(errno, cfg["socket"]), "socket falso")
        if fam != family or kind != socket.SOCK_STREAM:
            raise ValueError("família ou tipo inesperado")
    def setsockopt(self, *rest):
        pass
    def connect(self, addr):
        log.write("%s %s\n" % addr)
        log.flush()
        result = cfg.get(str(addr[1]), "ECONNREFUSED")
        if result != "ok":
            raise OSError(getattr(errno, result), "conector falso")
    def close(self):
        pass

socket.socket = Fake
sys.argv = ["-c"] + args[3:]
exec(compile(args[2], "<sonda>", "exec"), {"__name__": "__main__"})
sys.stdout.flush()
if "saida" in cfg:
    sys.exit(int(cfg["saida"]))
PY

# O python3 falso: uma cópia do de verdade, feita antes de o /usr/bin/python3
# ser tapado, roda o conector, que roda a sonda.
make_fake_python() {
  local real
  real="$(readlink -f /usr/bin/python3)" && [ -x "$real" ] || return 1
  cp "$real" "$FAKE/py"
  printf '%s\n' "$CONNECTOR" > "$FAKE/conector.py"
  printf '#!/bin/sh\nPYTHONHOME=/usr\nexport PYTHONHOME\nexec %q %q %q "$@"\n' \
    "$FAKE/py" "$FAKE/conector.py" "$FAKE" > "$FAKE/python3"
  chmod +x "$FAKE/python3"
}

# Roda o verify selado com as regras do conector. Sem userns ou sem python3 no
# host, o caso falha dizendo o que falta.
run_vsock() { # [regra...]
  userns_ok || return 1
  make_fake_root
  if ! make_fake_python; then
    STATUS=0 OUT="" ERR="o host do teste não tem /usr/bin/python3"
    return 1
  fi
  printf '%s\n' "$@" > "$FAKE/vsock.cfg"
  run_sealed "$VERIFY" ""
}

# O item da sonda começa com <tipo> e contém [texto].
vsock_says() { # <ok|FALHA|não verificado> [texto]
  local line
  while IFS= read -r line; do
    [[ "$line" == "$1: $LABEL"* ]] || continue
    [[ "$line" == *"${2:-}"* ]] && return 0
  done <<< "$OUT"
  return 1
}

# Uma porta que conecta é FALHA, mesmo com outra que não pôde ser tentada; o
# conector viu o CID 2 e as quatro portas 9P, nessa ordem.
case_conectou() {
  local tried
  run_vsock "50002 ok" || return 1
  vsock_says FALHA "porta 50002 (drvfs) conectou" || return 1
  tried="$(tr '\n' ' ' < "$FAKE/vsock.log")"
  [ "$tried" = "2 50001 2 50002 2 50003 2 50006 " ] || return 1
  run_vsock "50001 ok" "50003 ENODEV" || return 1
  vsock_says FALHA "porta 50001 (9P da GPU) conectou"
}

# Recusada, reiniciada ou sem resposta até o limite: a porta não conectou.
case_recusou() {
  run_vsock || return 1
  vsock_says ok || return 1
  run_vsock "50001 ECONNRESET" "50002 ETIMEDOUT" "50006 ECONNRESET" || return 1
  vsock_says ok
}

# Sem AF_VSOCK, socket() recusado, erro que não é porta fechada, python3 que
# passa do limite ou sai com erro, python3 ausente ou sem o vsock-probe.sh:
# não verificado, mesmo com todas as portas fechadas na saída.
case_sem_suporte() {
  run_vsock "socket EAFNOSUPPORT" || return 1
  vsock_says "não verificado" "porta 50001 não tentada: EAFNOSUPPORT" || return 1
  run_vsock "sem-af" || return 1
  vsock_says "não verificado" "não tentada: sem AF_VSOCK" || return 1
  run_vsock "50003 ENODEV" || return 1
  vsock_says "não verificado" "porta 50003 não tentada: ENODEV" || return 1
  run_vsock "saida 124" || return 1
  vsock_says "não verificado" "limite de 90 s" || return 1
  run_vsock "saida 1" || return 1
  vsock_says "não verificado" "o python3 saiu 1" || return 1
  run_vsock || return 1
  chmod 0644 "$FAKE/python3"
  run_sealed "$VERIFY" ""
  vsock_says "não verificado" "/usr/bin/python3 ausente" || return 1
  mkdir "$FAKE/solo"
  cp "$VERIFY" "$FAKE/solo/verify.sh"
  run_sealed "$FAKE/solo/verify.sh" ""
  vsock_says "não verificado" "vsock-probe.sh"
}

# Com --root a sonda não roda: AVISO, sem mudar o código.
case_raiz_falsa() {
  make_fake_root
  expect 0 "AVISO: $LABEL: a sonda só roda na raiz real" run_verify
}

case_conectou; report "vsock: porta 9P que conecta sai FALHA, e a sonda tenta o CID 2 nas quatro portas" $?
case_recusou; report "vsock: portas recusadas, reiniciadas ou sem resposta saem ok" $?
case_sem_suporte; report "vsock: sem AF_VSOCK, erro de transporte, limite, sem python3 ou sem a sonda sai não verificado" $?
case_raiz_falsa; report "vsock: com --root a sonda vira AVISO" $?

finish
