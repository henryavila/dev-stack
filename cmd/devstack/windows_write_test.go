package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/platform/wsl"
	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

// fakeWindows é o powershell.exe de um Windows que guarda o que mudou em
// arquivos, ao lado dele. Anota em "chamadas" o que fez. O arquivo "recusa" é a
// pessoa que diz não.
const fakeWindows = `PATH=/usr/bin:/bin
did=le
rm -f in.*
while read -r name text; do printf %s "$text" | base64 -d > "in.$name"; did=limpa; done
if [ -e in.line ]; then
  set -- $(sed "s/.*}//; s/['\"]/ /g" in.line)
  did="administrador-$3"
  if [ -e recusa ]; then echo "$did" >> chamadas; exit 3; fi
  [ "$2" = "$(sha256sum < in.setup | cut -d' ' -f1)" ] || exit 9
  printf %s "$5" > sync
  if [ "$3" = untrust ]; then rm -f roots ca; fi
  if [ -n "$6" ]; then
    printf %s "$6" | tr a-f A-F > roots
    sha1sum < in.ca | cut -d' ' -f1 | tr a-f A-F | tr -d '\n' > ca
  fi
  printf 'EXIT=0 %s' "$4" > setup
  printf '{\\"heartbeat\\":\\"2026-12-28T12:00:00Z\\",\\"id\\":\\"\\",\\"code\\":0,\\"error\\":\\"\\"}' > status
elif [ -e in.request ]; then
  did=pede
  sed 1d in.request | grep -qvE '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test$' && exit 8
  id=$(sed -n '1s/devstack-1 //p' in.request)
  { printf '# devstack:begin\r\n'; sed '1d; s/^/127.0.0.1 /' in.request; printf '# devstack:end\r\n'; } | base64 -w0 > hosts
  printf '{\\"heartbeat\\":\\"2026-12-28T12:00:00Z\\",\\"id\\":\\"%s\\",\\"code\\":0,\\"error\\":\\"\\"}' "$id" > status
fi
echo "$did" >> chamadas
say() { printf ',"%s":"' "$1"; cat "$1" 2>/dev/null; printf '"'; }
printf '#devstack-leitura-1#{"now":"2026-12-28T12:00:00Z","sid":"S-1-5-21-1-2-3-1001"'
for f in sync status setup roots hosts ca; do say "$f"; done
printf '}\r\n'
`

// windowsInstall é o devstack sobre o fakeWindows, com o Linux do testkit: nada
// da máquina é alcançado, porque o disco que o adaptador vê é o do teste.
type windowsInstall struct {
	sandbox
	win   windowsHost
	linux *testkit.Platform
}

func newWindowsInstall(t *testing.T) windowsInstall {
	t.Helper()
	w := windowsInstall{newSandbox(t), newWindowsHost(t, fakeWindows), testkit.NewPlatform(domain.PlatformLinux)}
	w.terminal(t, "34816")
	if err := w.win.disk.WriteFile("/etc/hosts", []byte("127.0.0.1 localhost\n127.0.0.1 maquina\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w windowsInstall) terminal(t *testing.T, tty string) {
	t.Helper()
	if err := errors.Join(w.win.disk.MkdirAll("/proc/self", 0o755),
		w.win.disk.WriteFile("/proc/self/stat", []byte("1 (devstack) S 1 1 1 "+tty+" 1\n"), 0o444)); err != nil {
		t.Fatal(err)
	}
}

func (w windowsInstall) site(t *testing.T, name string, domains ...string) {
	t.Helper()
	toml := "schema = 1\n[project]\nid = \"" + name + "\"\n"
	for _, d := range domains {
		toml += "[sites." + strings.TrimSuffix(d, ".test") + "]\ndomain = \"" + d + "\"\nroot = \"p\"\ntemplate = \"static\"\nhttps = \"redirect\"\n"
	}
	dir := w.project(t, "home/"+name, toml)
	if err := os.MkdirAll(filepath.Join(dir, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, out, errb := w.run(t, "", "project", "add", dir); code != 0 {
		t.Fatalf("add: %d %s %s", code, out, errb)
	}
}

// install roda o comando num processo novo, no que é do adaptador, e devolve o
// código, os itens e as chamadas ao Windows.
func (w windowsInstall) install(t *testing.T) (domain.ExitCode, map[string]cli.Item, []string) {
	t.Helper()
	ad := &adapter{
		read:  func(host.ReadPorts) host.ReadPlatform { return w.linux.ReadOnly() },
		write: func(host.Ports) host.Platform { return w.linux },
		windows: &windowsSide{
			exec: newWindowsExec(wsl.Observations()),
			read: func(p host.ReadPlatform, ro host.ReadPorts) host.ReadPlatform {
				ro.FS = w.win.disk.ReadOnly()
				return wsl.NewRead(p, ro)
			},
			write: func(p host.Platform, rw host.Ports) host.Platform {
				rw.FS = w.win.disk
				rw.Exec = unitExec{rw.Exec, w.win.disk}
				return wsl.New(p, rw)
			},
		},
	}
	getenv := func(name string) string {
		for _, kv := range w.env {
			if v, ok := strings.CutPrefix(kv, name+"="); ok {
				return v
			}
		}
		return ""
	}
	var out, errb bytes.Buffer
	code := runWith(providers(), ad, []string{"install", "--json"}, getenv, &out, &errb)
	items := map[string]cli.Item{}
	for _, it := range envelope(t, out.String()).Items {
		items[it.ID] = it
	}
	log := filepath.Join(w.win.root, "chamadas")
	calls, err := os.ReadFile(log)
	if err != nil || errb.Len() != 0 {
		t.Fatalf("%v, stderr %q\n%s", err, errb.String(), out.String())
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	t.Logf("código %d, chamadas %q", code, strings.Fields(string(calls)))
	return code, items, strings.Fields(string(calls))
}

// O install inteiro, com os providers de verdade: um pedido de administrador na
// primeira vez, nenhum na segunda nem na troca de domínio.
func TestInstallNoWindows(t *testing.T) {
	w := newWindowsInstall(t)
	w.site(t, "app", "a.test")
	see := func(what string, want ...string) {
		t.Helper()
		code, items, calls := w.install(t)
		if code != domain.ExitOK || !slices.Equal(calls, want) {
			t.Errorf("%s: código %d, chamadas %q, quer %q\n%v", what, code, calls, want, items)
		}
	}
	see("primeiro", "le", "administrador-install", "le", "le", "pede", "le")
	see("segundo", "le")
	w.site(t, "app", "b.test")
	see("troca de domínio", "le", "le", "pede", "le")
	w.site(t, "outro", "c.test")
	see("segundo projeto", "le", "le", "pede", "le")
	names, err := w.linux.Hosts(context.Background())
	if want := []string{"a.test", "b.test", "c.test"}; err != nil || !slices.Equal(names, want) {
		t.Errorf("Linux: %q %v, quer %q", names, err, want)
	}
}

// Recusado ou sem terminal, o item espera pela pessoa, e o seguinte completa.
func TestInstallSemAceite(t *testing.T) {
	w := newWindowsInstall(t)
	w.site(t, "app", "a.test")
	refusal := filepath.Join(w.win.root, "recusa")
	if err := os.WriteFile(refusal, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	see := func(what string, state domain.ItemState, said string, want ...string) {
		t.Helper()
		_, items, calls := w.install(t)
		it := items["ca/local"]
		if it.State != state || !strings.Contains(it.Detail, said) || !slices.Equal(calls, want) {
			t.Errorf("%s: %+v, chamadas %q, quer %q", what, it, calls, want)
		}
	}
	see("recusado", domain.ItemAction, "foi recusado; rode devstack install de novo", "le", "administrador-install")
	if err := os.Remove(refusal); err != nil {
		t.Fatal(err)
	}
	w.terminal(t, "0")
	see("sem terminal", domain.ItemAction, "a partir de um terminal", "le", "le")
	w.terminal(t, "34816")
	see("aceito", domain.ItemOK, "aplicado", "le", "le", "administrador-install", "le", "le", "pede", "le")
}

// A espera pela pessoa vem depois de o Linux mudar: o que o devstack criou nele é
// "criado", ainda que outro comando complete.
func TestOrigemDoQueEsperou(t *testing.T) {
	origins := func(w windowsInstall) string {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(w.state, "devstack", "origins.json"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(text)), "")
	}
	see := func(w windowsInstall, id, origin string) {
		t.Helper()
		kind, name, _ := strings.Cut(id, "/")
		if row := `"kind":"` + kind + `","id":"` + name + `","origin":"` + origin + `"`; !strings.Contains(origins(w), row) {
			t.Errorf("quer %s em %s", row, origins(w))
		}
	}
	waits := func(w windowsInstall, id string) {
		t.Helper()
		w.terminal(t, "0")
		_, items, _ := w.install(t)
		if it := items[id]; it.State != domain.ItemAction || it.Hint != "faça o que falta e rode devstack install de novo" ||
			!strings.Contains(it.Detail, "rodar a partir de um terminal e aceitar o pedido de administrador do Windows") {
			t.Errorf("sem terminal: %+v", it)
		}
		see(w, id, "created")
		w.terminal(t, "34816")
		if code, items, _ := w.install(t); code != domain.ExitOK {
			t.Errorf("com terminal: código %d, %v", code, items)
		}
		see(w, id, "created")
	}
	w := newWindowsInstall(t)
	w.site(t, "app", "a.test")
	waits(w, "ca/local")
	// A tarefa sumiu do Windows, e a CA ficou: quem espera é o site novo.
	w.site(t, "outro", "c.test")
	if err := os.Remove(filepath.Join(w.win.root, "status")); err != nil {
		t.Fatal(err)
	}
	waits(w, "site/c.test")
}
