#!/usr/bin/env bash
# Testes do bootstrap.sh (ADR 0030, item 2): download, hash, binário local,
# arquitetura, corte do download e sinais. Os pacotes do apt estão em
# bootstrap-apt_test.sh. O curl é o real, com file://; só o caso do
# redirecionamento usa um servidor, em 127.0.0.1.
set -uo pipefail

# shellcheck source=/dev/null # biblioteca dos testes, ao lado deste arquivo
source "$(dirname -- "${BASH_SOURCE[0]}")/bootstrap_testlib.sh"

case_hash_certo() {
  new_machine
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && -x "$DEST" && "$("$DEST")" == amd64 ]] && only_in_bin devstack || return 1
  new_machine
  run_piped "$COPY" FAKE_UNAME="Linux aarch64"
  [[ "$STATUS" -eq 0 && "$("$DEST")" == arm64 ]]
}

case_hash_trocado() {
  new_machine
  old_binary
  printf 'adulterado\n' > "$W/rel/v1.2.3/devstack-linux-amd64"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 && "$ERR" == *"SHA-256"* ]] && old_intact || return 1
  # Sem binário antigo, nada é instalado.
  rm -- "$DEST"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 ]] && only_in_bin
}

# Arquivo que não está na release: 1, com o antigo intacto.
case_download_falha() {
  new_machine
  old_binary
  rm -- "$W/rel/v1.2.3/devstack-linux-amd64"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 && "$ERR" == *"baixar"* ]] && old_intact
}

# O arquivo do repositório, e a cópia com qualquer uma das linhas vazia ou fora
# do formato: 2, antes de mexer na máquina.
case_linhas_vazias() {
  local s bad
  new_machine
  rm -- "$W/bin/git"
  run_piped "$BOOTSTRAP"
  [[ "$STATUS" -eq 2 && "$LOG" != *apt-get* && ! -e "$W/home/.local" ]] || return 1
  s="$(sha_of "$W/rel/v1.2.3/devstack-linux-amd64")"
  for bad in "|$s|$s" "v1.2.3||$s" "v1.2.3|$s|" "v1.2|$s|$s" "v1.2.3|${s:1}|$s"; do
    IFS='|' read -r -a parts <<< "$bad|"
    fill "${parts[0]}" "${parts[1]}" "${parts[2]:-}" "file://$W/rel"
    run_piped "$COPY"
    [[ "$STATUS" -eq 2 && "$LOG" != *apt-get* && ! -e "$W/home/.local" ]] || return 1
  done
}

# DEVSTACK_BINARY com o hash: usa o arquivo local, sem as linhas da release e
# sem curl.
case_binario_local() {
  local b s
  new_machine
  rm -- "$W/bin/curl"
  b="$W/meu binario"
  printf '#!/bin/sh\necho local\n' > "$b"
  s="$(sha_of "$b")"
  run_piped "$BOOTSTRAP" "DEVSTACK_BINARY=$b" "DEVSTACK_SHA256=$s"
  [[ "$STATUS" -eq 0 && "$("$DEST")" == local && -f "$b" ]] && only_in_bin devstack || return 1
  old_binary
  run_piped "$BOOTSTRAP" "DEVSTACK_BINARY=$b" "DEVSTACK_SHA256=${s//[0-9]/a}"
  [[ "$STATUS" -eq 1 && -f "$b" ]] && old_intact
}

# Um sem o outro, vazio, arquivo que não existe ou hash fora do formato: 2, e
# nunca cai na release (a cópia está preenchida e funcionaria).
case_binario_local_incompleto() {
  local b="" s="" n
  local -a envs=()
  new_machine
  b="$W/rel/v1.2.3/devstack-linux-amd64"
  s="$(sha_of "$b")"
  for n in 1 2 3 4 5 6; do
    case "$n" in
      1) envs=("DEVSTACK_BINARY=$b") ;;
      2) envs=("DEVSTACK_SHA256=$s") ;;
      3) envs=(DEVSTACK_BINARY= "DEVSTACK_SHA256=$s") ;;
      4) envs=(DEVSTACK_BINARY= DEVSTACK_SHA256=) ;;
      5) envs=("DEVSTACK_BINARY=$W/nao-existe" "DEVSTACK_SHA256=$s") ;;
      6) envs=("DEVSTACK_BINARY=$b" "DEVSTACK_SHA256=${s:1}") ;;
    esac
    run_piped "$COPY" "${envs[@]}"
    [[ "$STATUS" -eq 2 && ! -e "$W/home/.local" ]] || { echo "  caso $n"; return 1; }
  done
}

case_arquitetura() {
  local u
  new_machine
  rm -- "$W/bin/git"
  for u in "Linux riscv64" "Linux i686" "Darwin arm64"; do
    run_piped "$COPY" "FAKE_UNAME=$u"
    [[ "$STATUS" -eq 2 && "$ERR" == *"$u"* && "$LOG" != *apt-get* && ! -e "$W/home/.local" ]] || return 1
  done
}

case_duas_vezes() {
  new_machine
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 ]] || return 1
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && "$("$DEST")" == amd64 && "$LOG" != *apt-get* ]] && only_in_bin devstack
}

# Destino que é uma pasta: 1, sem pôr o binário dentro dela.
case_destino_pasta() {
  new_machine
  mkdir -p "$DEST"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 ]] && only_in_bin devstack && rmdir "$DEST"
}

# HOME ausente ou relativo e argumento: 2, sem mexer em nada.
case_uso() {
  new_machine
  run_piped "$COPY" HOME=
  [[ "$STATUS" -eq 2 && "$LOG" != *apt-get* ]] || return 1
  run_file "$COPY" --qualquer
  [[ "$STATUS" -eq 2 && -z "$LOG" && ! -e "$W/home/.local" ]]
}

# ~/.local/bin fora do PATH: avisa e não muda o .bashrc. Dentro: não avisa.
case_aviso_path() {
  new_machine
  printf 'meu bashrc\n' > "$W/home/.bashrc"
  run_piped "$COPY"
  [[ "$STATUS" -eq 0 && "$OUT" == *"export PATH="* && "$(< "$W/home/.bashrc")" == "meu bashrc" ]] || return 1
  run_piped "$COPY" "PATH=$W/bin:$W/home/.local/bin"
  [[ "$STATUS" -eq 0 && "$OUT" != *"export PATH="* ]]
}

# O script cortado em qualquer linha não chama nenhum programa. Aqui todos os
# programas são falsos que só anotam a chamada.
case_cortado() {
  local t n i
  local -a lines=()
  new_machine
  for t in "$W/bin"/*; do
    fake_program "${t##*/}" "#!/bin/sh
echo ${t##*/} >> $W/log"
  done
  mapfile -t lines < "$COPY"
  n=${#lines[@]}
  for ((i = 0; i < n; i++)); do
    head -n "$i" "$COPY" > "$W/corte.sh"
    run_piped "$W/corte.sh"
    [[ -z "$LOG" && -z "$OUT" && ! -e "$W/home/.local" ]] || { echo "  corte em $i"; return 1; }
  done
  # Controle: inteiro, o mesmo arquivo chama programas.
  run_piped "$COPY"
  [[ -n "$LOG" ]]
}

# Sinal no meio do download: o temporário e o curl somem, e o antigo fica. O
# "binário" é um FIFO sem escritor: o curl real fica parado nele.
case_sinal() {
  local sig pid i tmp
  for sig in TERM HUP INT; do
    new_machine
    old_binary
    rm -- "$W/rel/v1.2.3/devstack-linux-amd64"
    mkfifo "$W/rel/v1.2.3/devstack-linux-amd64"
    # O curl anota o PID dele e vira o real.
    fake_program curl "#!/bin/sh
echo \$\$ > $W/curl.pid
exec $(type -P curl) \"\$@\""
    start_copy
    pid=$!
    for ((i = 0; i < 100; i++)); do
      [[ ! -s "$W/curl.pid" ]] || break
      sleep 0.1
    done
    tmp=("$W/home/.local/bin"/.devstack.*)
    [[ -s "$W/curl.pid" && -f "${tmp[0]}" && ! -x "${tmp[0]}" ]] || { kill "$pid"; return 1; }
    kill -s "$sig" "$pid"
    # Script que só atende o sinal no fim do download é falha, não espera.
    for ((i = 0; i < 50; i++)); do
      kill -0 "$pid" 2> /dev/null || break
      sleep 0.1
    done
    [[ "$i" -lt 50 ]] || { kill "$(< "$W/curl.pid")"; wait "$pid"; return 1; }
    STATUS=0
    wait "$pid" || STATUS=$?
    collect
    if kill -0 "$(< "$W/curl.pid")" 2> /dev/null; then
      kill "$(< "$W/curl.pid")"
      return 1
    fi
    [[ "$STATUS" -eq $((128 + $(kill -l "$sig"))) ]] && old_intact || return 1
  done
}

# http direto é recusado pelo curl antes de conectar: erro 1, e não o 7 de
# quem tentou. O TCP para 255.255.255.255 falha no kernel, sem rede.
case_so_https() {
  local s
  new_machine
  s="$(sha_of "$W/rel/v1.2.3/devstack-linux-amd64")"
  fill v1.2.3 "$s" "$s" "http://255.255.255.255"
  run_piped "$COPY"
  [[ "$STATUS" -eq 1 && "$ERR" == *"curl: (1)"* ]] && only_in_bin
}

# https que redireciona para http: recusado do mesmo jeito. O servidor é o
# openssl em 127.0.0.1, com certificado feito na hora.
case_redirect_http() {
  local s port="" i line
  new_machine
  mkdir "$W/srv"
  openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=localhost \
    -addext subjectAltName=IP:127.0.0.1 -keyout "$W/k.pem" -out "$W/c.pem" 2> /dev/null || return 1
  mkdir -p "$W/srv/v1.2.3"
  printf 'HTTP/1.0 302 Found\r\nLocation: http://255.255.255.255/x\r\nContent-Length: 0\r\n\r\n' \
    > "$W/srv/v1.2.3/devstack-linux-amd64"
  : > "$W/srv.log"
  (cd -- "$W/srv" && exec openssl s_server -accept 127.0.0.1:0 -cert "$W/c.pem" -key "$W/k.pem" -HTTP) \
    > "$W/srv.log" 2>&1 < /dev/null &
  SERVER=$!
  for ((i = 0; i < 100; i++)); do
    while IFS= read -r line; do
      [[ ! "$line" =~ ^ACCEPT\ .*:([0-9]+)$ ]] || port="${BASH_REMATCH[1]}"
    done < "$W/srv.log"
    [[ -z "$port" ]] || break
    sleep 0.1
  done
  [[ -n "$port" ]] || return 1
  s="$(sha_of "$W/rel/v1.2.3/devstack-linux-amd64")"
  fill v1.2.3 "$s" "$s" "https://127.0.0.1:$port"
  run_piped "$COPY" "CURL_CA_BUNDLE=$W/c.pem"
  kill "$SERVER"
  wait "$SERVER" 2> /dev/null
  SERVER=""
  [[ "$STATUS" -eq 1 && "$ERR" == *"curl: (1)"* ]] && only_in_bin
}

# Teto do ADR 0030; o check-limits só cobra 400.
case_tamanho() {
  local -a lines=()
  mapfile -t lines < "$BOOTSTRAP"
  [[ "${#lines[@]}" -gt 0 && "${#lines[@]}" -le 150 ]]
}

case_hash_certo; report "hash certo instala o binário da arquitetura" $?
case_hash_trocado; report "hash trocado: 1, antigo intacto, nada sobrando" $?
case_download_falha; report "download que falha: 1, antigo intacto" $?
case_linhas_vazias; report "linhas vazias ou fora do formato: 2" $?
case_binario_local; report "DEVSTACK_BINARY com DEVSTACK_SHA256" $?
case_binario_local_incompleto; report "DEVSTACK_BINARY e DEVSTACK_SHA256 incompletos: 2" $?
case_arquitetura; report "arquitetura ou sistema desconhecido: 2" $?
case_duas_vezes; report "rodar duas vezes" $?
case_destino_pasta; report "destino que é pasta: 1" $?
case_uso; report "HOME vazio e argumento: 2" $?
case_aviso_path; report "aviso do PATH sem mudar o .bashrc" $?
case_cortado; report "cortado em cada linha não executa nada" $?
case_sinal; report "sinal no meio do download limpa tudo" $?
case_so_https; report "http direto é recusado" $?
case_redirect_http; report "redirecionamento de https para http é recusado" $?
case_tamanho; report "bootstrap.sh com até 150 linhas" $?

[[ "$FAILED" -eq 0 ]] || exit 1
exit 0
