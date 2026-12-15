#!/usr/bin/env bash
# Testes de comportamento de scripts/check-nongoals.sh: literais (palavra,
# basename, escape, estados do leitor, código fora do build, cgo e
# go:generate). Mesmo esquema de scripts/check-nongoals_test.sh.
set -uo pipefail
unset CDPATH

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR source=nongoals/test-helpers.sh
source "$SCRIPT_DIR/nongoals/test-helpers.sh"

# F04 e F06: literal em qualquer lugar fora de comentário, inclusive com
# declaração indentada e por caminho absoluto.
case_literal() {
  new_module
  put internal/app/x.go <<'EOF'
package x

	func f() { run("docker", "ssh") }
func g() { run(`scp`, "rsync", "/usr/bin/docker", "mosh") }
func run(s ...string) {}
EOF
  run_check
  expect_hits "$(hit internal/app/x.go:3 NG-container literal docker)" \
    "$(hit internal/app/x.go:3 NG-fleet literal ssh)" \
    "$(hit internal/app/x.go:4 NG-fleet literal scp)" \
    "$(hit internal/app/x.go:4 NG-fleet literal rsync)" \
    "$(hit internal/app/x.go:4 NG-container literal docker /usr/bin/docker)" \
    "$(hit internal/app/x.go:4 NG-fleet literal mosh)"
}

case_literal_vizinhos() {
  new_module
  put internal/app/x.go <<'EOF'
package x

// run("docker") só em comentário
/* run("podman")
   run("kubectl") */ func h() { run(/* "nerdctl" */ "x") }
func f() { run("sshd", "dockerd", "/usr/sbin/sshd", "Docker") } // "podman"
func g() { run("dockerfile-lint", "mydocker", "docker-composer", "sshfs.sh") }
func run(s ...string) {}
EOF
  run_check
  expect_clean
}

# F04: cada palavra da string conta (espaço ou pontuação de shell), pelo
# basename e sem .exe; .sock de container conta em qualquer lugar; escape
# é decodificado antes.
case_literal_palavras() {
  new_module
  put a/a.go <<'EOF'
package a

var a = []string{"docker compose up -d", "sh -c 'docker ps'", "docker.exe", "ssh.exe"}
var b = []string{"./bin/docker", "C:\\tools\\podman.EXE", "--runtime=nerdctl"}
var c = []string{"lxc", "lxd", "incus", "limactl", "colima"}
var d = []string{"/var/run/docker.sock", "unix:///run/containerd/containerd.sock"}
var e = []string{"\x64ocker", "\u0070odman", "\156erdctl", "\U0000006Bubectl", "a\tssh"}
EOF
  run_check
  expect_hits "$(hit a/a.go:3 NG-container literal docker 'docker compose up -d')" \
    "$(hit a/a.go:3 NG-container literal docker "sh -c 'docker ps'")" \
    "$(hit a/a.go:3 NG-container literal docker docker.exe)" \
    "$(hit a/a.go:3 NG-fleet literal ssh ssh.exe)" \
    "$(hit a/a.go:4 NG-container literal docker ./bin/docker)" \
    "$(hit a/a.go:4 NG-container literal podman 'C:\tools\podman.EXE')" \
    "$(hit a/a.go:4 NG-container literal nerdctl --runtime=nerdctl)" \
    "$(hit a/a.go:5 NG-container literal lxc)" \
    "$(hit a/a.go:5 NG-container literal lxd)" \
    "$(hit a/a.go:5 NG-container literal incus)" \
    "$(hit a/a.go:5 NG-container literal limactl)" \
    "$(hit a/a.go:5 NG-container literal colima)" \
    "$(hit a/a.go:6 NG-container literal docker.sock /var/run/docker.sock)" \
    "$(hit a/a.go:6 NG-container literal containerd.sock unix:///run/containerd/containerd.sock)" \
    "$(hit a/a.go:7 NG-container literal docker)" \
    "$(hit a/a.go:7 NG-container literal podman)" \
    "$(hit a/a.go:7 NG-container literal nerdctl)" \
    "$(hit a/a.go:7 NG-container literal kubectl)" \
    "$(hit a/a.go:7 NG-fleet literal ssh 'a ssh')"
}

# Runtimes, construtores e clusters locais de container contam como
# literal, pelo basename; vizinhos com o nome dentro de outra palavra, não.
# kind fica fora da tabela: é nome comum de campo (json:"kind").
case_literal_container_mais() {
  new_module
  put a/a.go <<'EOF'
package a

var a = []string{"runc", "/usr/bin/buildah", "ctr images ls", "minikube.exe"}
var b = []string{"k3s", "k3d"}
var c = []string{"kindle", "ctrl", "crun", "runcx", "k3sup", "k3", "buildah2"}
var d = []string{"kind", "kind create cluster"}

type T struct {
	Kind string `json:"kind" toml:"kind"`
}
EOF
  run_check
  expect_hits "$(hit a/a.go:3 NG-container literal runc)" \
    "$(hit a/a.go:3 NG-container literal buildah /usr/bin/buildah)" \
    "$(hit a/a.go:3 NG-container literal ctr 'ctr images ls')" \
    "$(hit a/a.go:3 NG-container literal minikube minikube.exe)" \
    "$(hit a/a.go:4 NG-container literal k3s)" \
    "$(hit a/a.go:4 NG-container literal k3d)"
}

# O preâmbulo cgo é código C dentro de comentário: num arquivo cgo, o
# comentário é lido como código. //go:generate é um comando, lido como
# string.
case_cgo_e_generate() {
  new_module
  put a/c.go <<'EOF'
package a

// #include <stdlib.h>
// void f(void) { system("docker ps"); }
/*
void g(void) { system("podman ps"); }
*/
import "C"

// system("kubectl") fora do preâmbulo também conta.
EOF
  printf 'package g\n\n//go:generate sh -c "nerdctl build ."\n// go:generate kubectl\n' | put g/g.go
  run_check
  expect_hits "$(hit a/c.go:4 NG-container literal docker 'docker ps')" \
    "$(hit a/c.go:6 NG-container literal podman 'podman ps')" \
    "$(hit a/c.go:10 NG-container literal kubectl)" \
    "$(hit g/g.go:3 NG-container literal nerdctl 'sh -c "nerdctl build ."')"
}

# NG-gui: pacote de toolkit (gtk, qt, webkit, sem caixa) no #cgo
# pkg-config de um arquivo cgo, com ou sem build constraint na diretiva e
# depois de flag; num .go fora do build, também. Outro pacote, LDFLAGS e
# o comentário de um .go compilado que não é cgo não contam.
case_cgo_pkg_config() {
  new_module
  put a/c.go <<'EOF'
package a

// #cgo pkg-config: openssl gtk+-3.0
// #cgo linux pkg-config: --static Qt5Widgets
/*
#cgo darwin,amd64 pkg-config: webkit2gtk-4.1 zlib
#cgo LDFLAGS: -lgtk-3
#cgo pkg-config: libgtop-2.0 sqtx gdk-pixbuf-2.0 xgtk
*/
import "C"
EOF
  printf 'package b\n\n// #cgo pkg-config: gtk4\nfunc F() {}\n' | put b/b.go
  printf 'package x\n\n// #cgo pkg-config: webkitgtk-6.0\nimport "C"\n' | put _x/x.go
  run_check
  expect_hits "$(hit _x/x.go:3 NG-gui pkgfora webkitgtk-6.0)" \
    "$(hit a/c.go:3 NG-gui pkg-config gtk+-3.0)" \
    "$(hit a/c.go:4 NG-gui pkg-config Qt5Widgets)" \
    "$(hit a/c.go:6 NG-gui pkg-config webkit2gtk-4.1)"
}

# As formas da diretiva que o Go aceita: aspas simples, espaço antes do :,
# /* ... */ numa linha só e /*#cgo na linha que abre o comentário. Num
# arquivo compilado o pacote vem do go list e o achado vai para a linha;
# quando o texto não mostra o pacote (escape \+), vai para a pasta. A
# diretiva de um GOOS que não é alvo não compila e não conta.
case_cgo_pkg_config_formas() {
  new_module
  printf "package p\n\n// #cgo pkg-config: 'gtk+-3.0'\nimport \"C\"\n" | put p1/a.go
  printf 'package p\n\n// #cgo pkg-config : Qt5Core\nimport "C"\n' | put p2/a.go
  printf 'package p\n\n/* #cgo pkg-config: webkit2gtk-4.1*/\nimport "C"\n' | put p3/a.go
  printf 'package p\n\n/*#cgo pkg-config: gtk4 zlib\n*/\nimport "C"\n' | put p4/a.go
  printf 'package p\n\n// #cgo pkg-config: gtk\\+-2.0 --static\nimport "C"\n' | put p5/a.go
  printf 'package p\n\n// #cgo freebsd pkg-config: gtk+-3.0\nimport "C"\n' | put p6/a.go
  run_check
  expect_hits "$(hit p1/a.go:3 NG-gui pkg-config gtk+-3.0)" \
    "$(hit p2/a.go:3 NG-gui pkg-config Qt5Core)" \
    "$(hit p3/a.go:3 NG-gui pkg-config webkit2gtk-4.1)" \
    "$(hit p4/a.go:3 NG-gui pkg-config gtk4)" \
    "$(hit p5 NG-gui pkg-config gtk+-2.0)"
}

# As mesmas formas num .go fora do build, lidas só pelo texto; #cgo sem
# espaço, linha que começa com * e outro verbo não são a diretiva.
case_cgo_pkg_config_formas_fora() {
  new_module
  printf "package p\n\n// #cgo pkg-config: 'gtk+-3.0'\nimport \"C\"\n" | put _x/p1/a.go
  printf 'package p\n\n// #cgo pkg-config : Qt5Core\nimport "C"\n' | put _x/p2/a.go
  printf 'package p\n\n/* #cgo pkg-config: webkit2gtk-4.1*/\nimport "C"\n' | put _x/p3/a.go
  printf 'package p\n\n/*#cgo pkg-config: gtk4 zlib\n*/\nimport "C"\n' | put _x/p4/a.go
  printf 'package p\n\n// #cgopkg-config: gtk4\n//  * #cgo pkg-config: gtk4\n// #cgo LDFLAGS: gtk4.o\n' |
    put _x/p5/a.go
  run_check
  expect_hits "$(hit _x/p1/a.go:3 NG-gui pkgfora gtk+-3.0)" \
    "$(hit _x/p2/a.go:3 NG-gui pkgfora Qt5Core)" \
    "$(hit _x/p3/a.go:3 NG-gui pkgfora webkit2gtk-4.1)" \
    "$(hit _x/p4/a.go:3 NG-gui pkgfora gtk4)"
}

# Go inválido fora do build: string sem fim na linha e string crua sem
# fim no arquivo são lidas assim mesmo.
case_string_sem_fim() {
  new_module
  put _x/u.go <<'EOF'
package u

var a = "docker
var b = `
podman
EOF
  run_check
  expect_hits "$(hit _x/u.go:3 NG-container literal docker)" \
    "$(hit _x/u.go:4 NG-container literal podman '?podman?')"
}

# Um import sem barra ("docker") não isenta a string igual dele.
case_import_sem_barra() {
  new_module
  printf 'package a\n\nimport _ "docker"\n\nvar s = "docker"\n' | put a/a.go
  run_check
  expect_hits "$(hit a/a.go:3 NG-container literal docker)" "$(hit a/a.go:5 NG-container literal docker)"
}

# F09: literal conta também em _test.go; o nome de framework, não.
case_literal_em_teste() {
  new_module
  printf 'package x\n\n// laravel\nvar s = "docker"\n' | put internal/app/x_test.go
  run_check
  expect_hits "$(hit internal/app/x_test.go:4 NG-container literal docker)"
}

# F07: código fora do build (pasta _x ou .x, build tag própria, testdata/
# solto) é lido: import vira achado "fora do build", literal e framework
# contam; string crua de várias linhas também.
case_fora_do_build() {
  new_module
  printf 'package x\n\nimport _ "fyne.io/fyne"\n\nvar s = "docker"\n' | put _x/x.go
  printf 'package y\n\n// artisan\nvar s = "podman"\n' | put .y/y.go
  printf '//go:build mytag\n\npackage p\n\nimport _ "github.com/moby/moby"\n' | put p/t.go
  put p/p.go <<'EOF'
package p

var s = `
set -e
kubectl apply
`
EOF
  run_check
  expect_hits "$(hit .y/y.go:3 NG-framework word artisan)" \
    "$(hit .y/y.go:4 NG-container literal podman)" \
    "$(hit _x/x.go:3 NG-gui fora fyne.io/fyne)" \
    "$(hit _x/x.go:5 NG-container literal docker)" \
    "$(hit p/p.go:3 NG-container literal kubectl '?set -e?kubectl apply?')" \
    "$(hit p/t.go:5 NG-container fora github.com/moby/moby)"
}

# F07: estados do leitor (rune, escape, string crua) não escondem literal.
case_estados_do_leitor() {
  new_module
  put s/s.go <<'EOF'
package s

func a() { c := '"'; run("docker", string(c)) }
func b() { run("a\"b", "podman") }
func c() { p := `/*`; run(p, "kubectl") }
func run(s ...string) {}
EOF
  run_check
  expect_hits "$(hit s/s.go:3 NG-container literal docker)" \
    "$(hit s/s.go:4 NG-container literal podman)" \
    "$(hit s/s.go:5 NG-container literal kubectl)"
}

case_literal; report "F04/F06 literal, basename e declaração indentada" $?
case_literal_vizinhos; report "literal em comentário ou vizinho passa" $?
case_literal_palavras; report "F04 palavra, basename, .exe, .sock e escape" $?
case_literal_container_mais; report "runc, buildah, ctr, minikube, k3s e k3d contam; kind não" $?
case_cgo_e_generate; report "preâmbulo cgo e go:generate são lidos" $?
case_cgo_pkg_config; report "toolkit de GUI no #cgo pkg-config conta" $?
case_cgo_pkg_config_formas; report "formas da diretiva pkg-config, pelo go list" $?
case_cgo_pkg_config_formas_fora; report "formas da diretiva pkg-config fora do build" $?
case_string_sem_fim; report "string sem fim é lida" $?
case_import_sem_barra; report "import sem barra não isenta literal" $?
case_literal_em_teste; report "F09 literal conta em _test.go" $?
case_fora_do_build; report "F07 código fora do build é lido" $?
case_estados_do_leitor; report "F07 rune, escape e string crua" $?

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
exit 0
