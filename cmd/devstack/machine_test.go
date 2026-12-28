package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// machineScript faz o papel de todo programa do sistema; o nome decide. Só usa
// o que o sh traz embutido, porque o PATH do sandbox não tem mais nada. O host é
// uma pasta: pkg/<nome> é o pacote instalado, repo/<nome> o que há para baixar,
// lists/<nome> a candidata das listas, up/<unit> o serviço de pé.
const machineScript = `
me=${0##*/}
printf '%s\n' "$me $*" >> "$host/calls"
for last; do :; done
need_root() {
	[ "$as_root" = yes ] || { echo "$me: precisa de root" >&2; exit 100; }
}
say() { # <arquivo>
	read -r line < "$1"
	printf '%s\n' "$line"
}
case "$me $1" in
'sudo -n')
	[ ! -e "$host/no-sudo" ] || { echo 'sudo: a password is required' >&2; exit 1; }
	shift
	[ "$1" != -- ] || shift
	as_root=yes
	export as_root
	exec "$@"
	;;
'timeout --'*)
	while :; do case $1 in --*) shift ;; *) break ;; esac; done
	shift
	exec "$@"
	;;
'env '*)
	while :; do case $1 in *=*) export "$1"; shift ;; *) break ;; esac; done
	exec "$@"
	;;
'true ') ;;
'dpkg-query -W')
	[ -e "$host/pkg/$last" ] || { echo "dpkg-query: no packages found matching $last" >&2; exit 1; }
	echo "installed $(say "$host/pkg/$last")"
	;;
'apt-cache policy')
	[ -e "$host/lists/$last" ] || exit 0
	printf '%s:\n  Installed: (none)\n  Candidate: %s\n  Version table:\n' "$last" "$(say "$host/lists/$last")"
	;;
'apt-get update')
	need_root
	echo update >> "$host/changes"
	for f in "$host"/repo/*; do say "$f" > "$host/lists/${f##*/}"; done
	;;
'apt-get install')
	need_root
	echo "install $last" >> "$host/changes"
	[ -e "$host/lists/$last" ] || { echo "E: Unable to locate package $last" >&2; exit 100; }
	say "$host/lists/$last" > "$host/pkg/$last"
	;;
'systemctl show')
	state=inactive file=disabled load=loaded
	[ -e "$host/pkg/${2%.service}" ] || load=not-found file=
	[ ! -e "$host/up/$2" ] || state=active file=enabled
	printf 'LoadState=%s\nActiveState=%s\nUnitFileState=%s\n' "$load" "$state" "$file"
	;;
'systemctl enable')
	need_root
	echo "enable $last" >> "$host/changes"
	: > "$host/up/$last"
	;;
*)
	echo "$me: chamada fora do roteiro: $*" >&2
	echo "INESPERADA $me $*" >> "$host/changes"
	exit 98
	;;
esac
`

// fakeMachine é a pasta do host de mentira.
type fakeMachine struct{ dir string }

// fakes põe na bin do sandbox os programas de mentira do sistema, sobre um host
// com os arquivos dados ("pkg/acl": "2.3.2-2").
func (s sandbox) fakes(t *testing.T, files map[string]string) fakeMachine {
	t.Helper()
	m := fakeMachine{filepath.Join(s.root, "host")}
	for _, dir := range []string{"pkg", "repo", "lists", "up"} {
		if err := os.MkdirAll(filepath.Join(m.dir, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(m.dir, name), []byte(content+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range append(hostPrograms(), "true") {
		s.program(t, name, "host='"+m.dir+"'\n"+machineScript)
	}
	return m
}

// lines lê e esquece um registro: calls, com todo argv, ou changes, com o que
// mudou o host.
func (m fakeMachine) lines(t *testing.T, name string) []string {
	t.Helper()
	path := filepath.Join(m.dir, name)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}
