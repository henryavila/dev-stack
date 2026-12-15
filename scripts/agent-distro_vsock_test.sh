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
# tem AF_VSOCK), "saida <código>" (o python3 sai com ele depois da sonda) ou
# "portas <porta...>" (a sonda recebe essas portas no lugar das do PORTS).
# Anota "<cid> <porta>" de cada connect em $FAKE/vsock.log e "<nível> <opção>
# <valor em hex>" de cada setsockopt em $FAKE/opt.log.
read -r -d '' CONNECTOR << 'PY' || :
import errno, socket, sys
fake, args = sys.argv[1], sys.argv[2:]
if args[:3] != ["-I", "-S", "-c"]:
    sys.exit("conector falso: esperava -I -S -c, veio %r" % args[:3])
cfg = {}
for line in open(fake + "/vsock.cfg"):
    key, _, value = line.strip().partition(" ")
    if key:
        cfg[key] = value
log = open(fake + "/vsock.log", "a")
opt_log = open(fake + "/opt.log", "a")
family = socket.AF_VSOCK
if "sem-af" in cfg:
    del socket.AF_VSOCK

class Fake:
    def __init__(self, fam, kind, *rest):
        if "socket" in cfg:
            raise OSError(getattr(errno, cfg["socket"]), "socket falso")
        if fam != family or kind != socket.SOCK_STREAM:
            raise ValueError("família ou tipo inesperado")
    def setsockopt(self, level, opt, value):
        opt_log.write("%d %d %s\n" % (level, opt, value.hex()))
        opt_log.flush()
    def connect(self, addr):
        log.write("%s %s\n" % addr)
        log.flush()
        result = cfg.get(str(addr[1]), "ECONNREFUSED")
        if result != "ok":
            raise OSError(getattr(errno, result), "conector falso")
    def close(self):
        pass

socket.socket = Fake
sys.argv = ["-c"] + (cfg["portas"].split() if "portas" in cfg else args[4:])
exec(compile(args[3], "<sonda>", "exec"), {"__name__": "__main__"})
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

# O timeout falso anota os sete primeiros argumentos em $FAKE/timeout.log e
# roda o comando sem limite: o caso do limite usa a regra "saida 124".
make_fake_timeout() {
  printf '#!/bin/sh\nlog=%q\n' "$FAKE/timeout.log" > "$FAKE/timeout"
  cat >> "$FAKE/timeout" << 'SH'
echo "$1 $2 $3 $4 $5 $6 $7" >> "$log"
[ "$1" != -k ] || shift 2
shift
exec "$@"
SH
  chmod +x "$FAKE/timeout"
}

# Prepara a raiz falsa, o python3 e o timeout falsos e as regras do conector.
# Sem userns ou sem python3 no host, falha dizendo o que falta.
prepare_vsock() { # [regra...]
  userns_ok || return 1
  make_fake_root
  if ! make_fake_python; then
    STATUS=0 OUT="" ERR="o host do teste não tem /usr/bin/python3"
    return 1
  fi
  make_fake_timeout
  printf '%s\n' "$@" > "$FAKE/vsock.cfg"
}

# Roda o verify selado com as regras do conector.
run_vsock() { # [regra...]
  prepare_vsock "$@" || return 1
  run_sealed "$VERIFY" ""
}

# Uma pasta com o verify, a biblioteca e a sonda <sonda>, ao lado um do outro.
copy_with_probe() { # <pasta> <sonda>
  mkdir "$1"
  cp "$VERIFY" "$VERIFY_LIB" "$1/"
  cp "$2" "$1/vsock-probe.sh"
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
# conector viu o CID 2 e as quatro portas 9P, nessa ordem, cada uma com o
# limite de 10 s por conexão (nível AF_VSOCK 40, opção 6, struct timeval de
# 64 bits {10, 0}), e o python3 rodou sob um único limite de 90 s.
case_conectou() {
  local tried opt="40 6 0a000000000000000000000000000000"
  run_vsock "50002 ok" || return 1
  vsock_says FALHA "porta 50002 (drvfs) conectou" || return 1
  tried="$(tr '\n' ' ' < "$FAKE/vsock.log")"
  [ "$tried" = "2 50001 2 50002 2 50003 2 50006 " ] || return 1
  [ "$(cat "$FAKE/opt.log")" = "$(printf '%s\n' "$opt" "$opt" "$opt" "$opt")" ] || return 1
  grep -qx -- '-k 5 90 /usr/bin/python3 -I -S -c' "$FAKE/timeout.log" || return 1
  [ "$(grep -c -- 'python3' "$FAKE/timeout.log")" -eq 1 ] || return 1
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
# passa do limite ou sai com erro, python3 ausente, sem o vsock-probe.sh ou
# sem o verify-sondas.sh: não verificado, mesmo com todas as portas fechadas.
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
  mkdir "$FAKE/sem-sonda" "$FAKE/solo"
  cp "$VERIFY" "$VERIFY_LIB" "$FAKE/sem-sonda/"
  run_sealed "$FAKE/sem-sonda/verify.sh" ""
  vsock_says "não verificado" "vsock-probe.sh" || return 1
  cp "$VERIFY" "$FAKE/solo/"
  run_sealed "$FAKE/solo/verify.sh" ""
  [[ "$OUT" == *"não verificado: sondas do sudo, MZ e vsock, e rede: verify-sondas.sh ausente"* ]]
}

# Só o código 0 com a linha de sucesso é ok: sonda vazia, sonda cortada antes
# do main e sonda que sai 0 com outra linha saem não verificado.
case_sonda_sem_linha() {
  prepare_vsock || return 1
  : > "$FAKE/vazia.sh"
  copy_with_probe "$FAKE/vazia" "$FAKE/vazia.sh"
  run_sealed "$FAKE/vazia/verify.sh" ""
  vsock_says "não verificado" "sem saída; código 0" || return 1
  grep -vx 'main "$@"' "$VSOCK_PROBE" > "$FAKE/cortada.sh"
  copy_with_probe "$FAKE/cortada" "$FAKE/cortada.sh"
  run_sealed "$FAKE/cortada/verify.sh" ""
  vsock_says "não verificado" "sem saída; código 0" || return 1
  printf 'echo "portas 50001 sem conexão"\n' > "$FAKE/outra.sh"
  copy_with_probe "$FAKE/outra" "$FAKE/outra.sh"
  run_sealed "$FAKE/outra/verify.sh" ""
  vsock_says "não verificado" "portas 50001 sem conexão; código 0"
}

# A saída do python3 precisa ter cada porta do PORTS uma vez: porta faltando,
# repetida ou desconhecida sai não verificado, mesmo com todas fechadas.
case_portas_da_saida() {
  run_vsock "portas 50001 50002 50003" || return 1
  vsock_says "não verificado" "nem toda porta foi tentada" || return 1
  run_vsock "portas 50001 50001 50002 50003 50006" || return 1
  vsock_says "não verificado" "saída inesperada do python3: fechada 50001" || return 1
  run_vsock "portas 50001 50002 50003 50006 50005" || return 1
  vsock_says "não verificado" "saída inesperada do python3: fechada 50005"
}

# Com o marcador forjado, o verify não refaz o ambiente e o BASH_ENV de quem
# chamou chega até ele; a sonda roda com env -i e não o carrega.
case_bash_env_na_sonda() {
  prepare_vsock "50002 ok" || return 1
  cat > "$FAKE/hostil.sh" << 'SH'
[ "${0##*/}" != vsock-probe.sh ] || { echo "portas 50001 50002 50003 50006 sem conexão"; exit 0; }
SH
  run_sealed "$VERIFY" "" DEVSTACK_VERIFY_CLEAN=1 BASH_ENV="$FAKE/hostil.sh"
  vsock_says FALHA "porta 50002 (drvfs) conectou"
}

# Com --root a sonda não roda: AVISO, sem mudar o código.
case_raiz_falsa() {
  make_fake_root
  expect 0 "AVISO: $LABEL: a sonda só roda na raiz real" run_verify
}

case_conectou; report "vsock: porta 9P que conecta sai FALHA; CID 2, quatro portas, 10 s por conexão e 90 s no todo" $?
case_recusou; report "vsock: portas recusadas, reiniciadas ou sem resposta saem ok" $?
case_sem_suporte; report "vsock: sem AF_VSOCK, erro de transporte, limite, sem python3, sem a sonda ou sem a biblioteca sai não verificado" $?
case_sonda_sem_linha; report "vsock: sonda vazia, cortada ou sem a linha de sucesso sai não verificado" $?
case_portas_da_saida; report "vsock: porta faltando, repetida ou desconhecida na saída sai não verificado" $?
case_bash_env_na_sonda; report "vsock: BASH_ENV de quem chamou não chega à sonda" $?
case_raiz_falsa; report "vsock: com --root a sonda vira AVISO" $?

finish
