#!/usr/bin/env bash
# Itens do verify.sh que rodam um programa para sondar o efeito (o sudo, a
# sonda MZ e a sonda do vsock até o 9P do Windows) e o AVISO da rede.
# Biblioteca: o verify.sh a carrega do diretório dele, e ela usa o report, o
# verdict, o rooted, o find_tool e as constantes dele. Na cópia de root, o
# check_self confere que ela é de root, como o verify.sh e o vsock-probe.sh.

# Root na distro monta o C: e o disco de outra distro.
check_sudo() {
  local label="usuário não vira root sem senha" sudo_bin status=0 found=""
  if ! sudo_bin="$(find_tool sudo)"; then
    report ok "$label"
    return 0
  fi
  "$sudo_bin" -n true < /dev/null > /dev/null 2>&1 || status=$?
  [ "$status" -ne 0 ] || found="sudo -n true funcionou"
  verdict "$label" "$found"
}

# Sonda do efeito: um arquivo com cabeçalho MZ não pode rodar com sucesso. Sem
# canal, o /init desiste em até 10 s (ACCEPT_TIMEOUT do binfmt.cpp) e sai 1.
check_exec_probe() {
  local label="arquivo MZ não executa" dir status=0
  if [ "$ROOT" != "/" ]; then
    report aviso "$label" "a sonda só roda na raiz real, não com --root"
    return 0
  fi
  if ! dir="$("$MKTEMP" -d /tmp/devstack-mz.XXXXXX 2> /dev/null)"; then
    report nv "$label" "mktemp falhou"
    return 0
  fi
  printf 'MZ\0\0\0\0\0\0\0\0\0\0\0\0\0\0' > "$dir/probe.exe"
  "$CHMOD" 0700 "$dir/probe.exe"
  # 30 s: acima dos 10 s que o /init espera pelo canal antes de desistir.
  "$TIMEOUT" 30 "$dir/probe.exe" < /dev/null > /dev/null 2>&1 || status=$?
  rm -rf "$dir"
  case "$status" in
    0) report falha "$label" "o arquivo MZ rodou e saiu 0" ;;
    124) report falha "$label" "o arquivo MZ ficou rodando até o timeout" ;;
    *) report ok "$label" ;;
  esac
}

# Linha que o vsock-probe.sh imprime quando tentou as quatro portas e nenhuma
# conectou. Muda junto com o PORTS de lá.
VSOCK_OK="portas 50001 50002 50003 50006 sem conexão"

# Sonda do vsock até o 9P do Windows (D05-16): o vsock-probe.sh, ao lado deste,
# diz as portas e as fontes. Roda com o ambiente limpo (sem BASH_ENV nem
# funções exportadas de quem chamou). Só o código 0 com a linha exata de
# sucesso é ok: uma sonda vazia ou cortada também sai 0, sem tentar nada.
check_vsock_probe() {
  local label="9P do Windows fora do alcance pelo vsock" out status=0
  if [ "$ROOT" != "/" ]; then
    report aviso "$label" "a sonda só roda na raiz real, não com --root"
    return 0
  fi
  out="$(/usr/bin/env -i "PATH=$SAFE_PATH" /bin/bash --noprofile --norc \
    "$SELF_DIR/vsock-probe.sh" 2>&1)" || status=$?
  if [ "$status" -eq 0 ] && [ "$out" = "$VSOCK_OK" ]; then
    report ok "$label"
  elif [ "$status" -eq 1 ]; then
    report falha "$label" "${out:-sem detalhe}"
  else
    report nv "$label" "${out:-sem saída}; código $status"
  fi
}

# Todas as distros dividem a rede da VM: o loopback é o mesmo. Só informa.
check_network() {
  local label="rede compartilhada com as outras distros" f state addr ports="" mode="NAT"
  local -A seen=()
  for f in "$(rooted /proc/net/tcp)" "$(rooted /proc/net/tcp6)"; do
    [ -r "$f" ] || continue
    while read -r _ addr _ state _; do
      [ "$state" = "0A" ] || continue
      case "${addr%:*}" in
        ??????7F | 00000000 | 00000000000000000000000001000000 | 00000000000000000000000000000000) ;;
        *) continue ;;
      esac
      seen[$((16#${addr##*:}))]=1
    done < <(tail -n +2 "$f")
  done
  ports="$(printf '%s\n' "${!seen[@]}" | sort -n | paste -sd, -)"
  [ ! -e "$(rooted /sys/class/net/loopback0)" ] || mode="espelhado (o localhost do Windows também)"
  report aviso "$label" "modo $mode; portas TCP em escuta no loopback: ${ports:-nenhuma}"
}

# Os quatro itens, na ordem da saída do verify.sh.
run_probes() {
  check_sudo
  check_exec_probe
  check_vsock_probe
  check_network
}
