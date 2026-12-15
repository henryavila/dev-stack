#!/usr/bin/env bash
# Sonda do vsock até o 9P do Windows (D05-16, ADR 0019). O verify.sh a roda ao
# lado dele, com o ambiente limpo. Ela tenta conectar, como o usuário que a
# roda, ao host da VM pelo vsock, em cada porta onde o Windows serve 9P.
#
# Fontes, no código do WSL (github.com/microsoft/WSL), conferidas do primeiro
# commit público (697572d, 2025-05-15) ao 726e0da (2026-12-15):
#   - CID 2 (VMADDR_CID_HOST): é assim que o init conecta ao host
#     (UtilConnectVsock, src/linux/init/util.cpp);
#   - portas de src/shared/inc/lxinitshared.h, servidas pelo Windows em
#     src/windows/service/exe/WslCoreVm.cpp:
#       50001 LX_INIT_UTILITY_VM_PLAN9_PORT: 9P hospedado (bibliotecas da GPU;
#             antes do de25862, também as pastas de plugin);
#       50002 LX_INIT_UTILITY_VM_PLAN9_DRVFS_PORT: drvfs (src/linux/init/drvfs.cpp);
#       50003 LX_INIT_UTILITY_VM_PLAN9_DRVFS_ADMIN_PORT: drvfs de administrador;
#       50006 LX_INIT_UTILITY_VM_PLAN9_PLUGIN_PORT: 9P das pastas de plugin. A
#             constante e o servidor nessa porta entram no de25862 (2026-09-10);
#             antes dele, o lxinitshared.h não define a 50006.
# 50000 (init), 50004 (pedidos de virtiofs) e 50005 (crash dump) não são 9P:
# são canais em que o serviço do WSL espera o init, e não são tentadas.
#
# Ferramenta: o python3 da distro, com socket.AF_VSOCK. O bash não abre vsock
# e o socat não vem na imagem. Roda por caminho absoluto, com -I (sem as
# variáveis PYTHON*, sem o site do usuário e sem o diretório atual no
# sys.path) e -S (sem o módulo site: a sonda só usa a biblioteca padrão).
# Não conectou: ECONNREFUSED, ECONNRESET ou ETIMEDOUT. O ETIMEDOUT só diz que
# a conexão não abriu em 10 s (o SO_VM_SOCKETS_CONNECT_TIMEOUT), não que a
# porta está fechada; que o hv_sock responda assim a porta sem servidor é
# suposição, não está no código do WSL. Qualquer outro erro, sem AF_VSOCK,
# sem python3, saída incompleta ou o limite de 90 s: a porta não foi tentada.
# Saída: uma linha. Códigos: 0 nenhuma porta conectou (e a linha é a de
# VSOCK_OK no verify-sondas.sh); 1 alguma conectou; 2 nenhuma conectou, mas
# alguma não pôde ser tentada.
set -Eeuo pipefail
unset CDPATH
export LC_ALL=C.UTF-8

PYTHON=/usr/bin/python3
TIMEOUT=/usr/bin/timeout
# PORTS muda junto com o VSOCK_OK do verify-sondas.sh.
PORTS=(50001 50002 50003 50006)
declare -A SERVES=([50001]="9P da GPU" [50002]="drvfs" [50003]="drvfs de administrador"
  [50006]="9P de plugin")

# Uma linha por porta: "conectou <porta>", "fechada <porta> <errno>" ou
# "erro <porta> <errno>". O 6 é o SO_VM_SOCKETS_CONNECT_TIMEOUT de 64 bits
# (linux/vm_sockets.h), que o módulo socket não exporta.
PROBE='
import errno, socket, struct, sys
CLOSED = (errno.ECONNREFUSED, errno.ECONNRESET, errno.ETIMEDOUT)
for port in sys.argv[1:]:
    try:
        s = socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM)
    except (AttributeError, OSError) as e:
        print("erro", port, errno.errorcode.get(getattr(e, "errno", None), "sem AF_VSOCK"))
        continue
    try:
        s.setsockopt(socket.AF_VSOCK, 6, struct.pack("@ll", 10, 0))
        s.connect((2, int(port)))
        print("conectou", port)
    except OSError as e:
        kind = "fechada" if e.errno in CLOSED else "erro"
        print(kind, port, errno.errorcode.get(e.errno, str(e.errno)))
    finally:
        s.close()
'

# shellcheck disable=SC2329 # chamada pelo trap ERR
on_err() {
  local s=$?
  trap - ERR
  printf 'falha inesperada da sonda (código %d)\n' "$s" || :
  exit 2
}
trap on_err ERR

# Imprime os itens separados por "; " e sai com <código>.
finish() { # <código> <item...>
  local code="$1" msg="$2" item
  shift 2
  for item in "$@"; do msg+="; $item"; done
  printf '%s\n' "$msg"
  exit "$code"
}

main() {
  local out status=0 kind port why tried=" "
  local -a found=() blind=()
  if [ ! -f "$PYTHON" ] || [ ! -x "$PYTHON" ]; then
    finish 2 "$PYTHON ausente; nenhuma porta foi tentada"
  fi
  out="$("$TIMEOUT" -k 5 90 "$PYTHON" -I -S -c "$PROBE" "${PORTS[@]}" 2> /dev/null)" || status=$?
  while read -r kind port why; do
    [ -n "$kind" ] || continue
    if [ -z "${SERVES[${port:-?}]+x}" ] || [[ "$tried" == *" $port "* ]]; then
      blind+=("saída inesperada do python3: $kind $port")
      continue
    fi
    tried+="$port "
    case "$kind" in
      conectou) found+=("porta $port (${SERVES[$port]}) conectou") ;;
      fechada) ;;
      *) blind+=("porta $port não tentada: ${why:-sem detalhe}") ;;
    esac
  done <<< "$out"
  case "$status" in
    0) ;;
    124) blind+=("o python3 passou do limite de 90 s") ;;
    *) blind+=("o python3 saiu $status") ;;
  esac
  [ "$tried" = " ${PORTS[*]} " ] || blind+=("nem toda porta foi tentada")
  [ "${#found[@]}" -eq 0 ] || finish 1 "${found[@]}"
  [ "${#blind[@]}" -eq 0 ] || finish 2 "${blind[@]}"
  finish 0 "portas ${PORTS[*]} sem conexão"
}

main "$@"
