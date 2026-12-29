package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/platform/linux"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const siteTOML = "schema = 1\n[project]\nid = \"fixture-a\"\n" +
	"[sites.main]\ndomain = \"a.test\"\nroot = \"public\"\ntemplate = \"static\"\n"

// siteReader e siteWriter respondem pelos pacotes e pela travessia com o
// adaptador linux, sobre os programas do sandbox, e pelo resto, que mora no /etc,
// com o fake do testkit.
type siteReader struct {
	host.ReadPlatform
	linux host.ReadPlatform
}

func (r siteReader) Package(ctx context.Context, name string) (host.PackageState, error) {
	return r.linux.Package(ctx, name)
}

func (r siteReader) CanTraverse(ctx context.Context, dir string) (bool, error) {
	return r.linux.CanTraverse(ctx, dir)
}

type siteWriter struct {
	host.Platform
	linux host.Platform
}

func (w siteWriter) InstallPackage(ctx context.Context, name string) error {
	return w.linux.InstallPackage(ctx, name)
}

func (w siteWriter) CanTraverse(ctx context.Context, dir string) (bool, error) {
	return w.linux.CanTraverse(ctx, dir)
}

func (w siteWriter) AllowTraverse(ctx context.Context, dir string) error {
	return w.linux.AllowTraverse(ctx, dir)
}

// aclScripts são o getfacl e o setfacl. A pasta aberta é uma linha de open.
func aclScripts() map[string]string {
	return map[string]string{
		"getfacl": `
for last; do :; done
others=---
while read -r dir; do [ "$dir" != "$last" ] || others=--x; done < "$host/open"
printf 'user::rwx\nother::%s\n' "$others"
`,
		"setfacl": `
for last; do :; done
[ "$as_root" = yes ] || exit 1
echo "setfacl $last" >> "$host/changes"
echo "$last" >> "$host/open"
`,
	}
}

// siteHost é um Ubuntu sem o pacote acl: o getfacl e o setfacl só aparecem no
// PATH quando o apt o instala.
type siteHost struct {
	sandbox
	fakeMachine
	adapter *adapter
	at      string // a pasta do projeto
}

func newSiteHost(t *testing.T, toml string) siteHost {
	t.Helper()
	s := newSandbox(t)
	h := siteHost{sandbox: s, fakeMachine: s.fakes(t, map[string]string{"repo/acl": "2.3.2-2", "open": ""})}
	s.link(t, "ln")
	install := "host='" + h.dir + "'\n" + machineScript + "[ \"$1 $last\" = 'install acl' ] || exit 0\n"
	for name, script := range aclScripts() {
		away := filepath.Join(h.dir, name)
		write(t, away, "#!/bin/sh\nhost='"+h.dir+"'\n"+script, 0o755)
		install += "ln -s '" + away + "' '" + filepath.Join(s.bin, name) + "'\n"
	}
	s.program(t, "apt-get", install)
	h.dropACL(t)
	fake := testkit.NewPlatform(domain.PlatformLinux)
	h.adapter = &adapter{
		observations: linux.Observations(),
		read:         func(ro host.ReadPorts) host.ReadPlatform { return siteReader{fake.ReadOnly(), linux.NewRead(ro)} },
		write:        func(rw host.Ports) host.Platform { return siteWriter{fake, linux.New(rw)} },
	}
	h.at = s.project(t, filepath.Join("home", "p"), toml)
	if err := os.Mkdir(filepath.Join(h.at, "public"), 0o755); err != nil {
		t.Fatal(err)
	}
	return h
}

// dropACL tira o pacote e os programas dele.
func (h siteHost) dropACL(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		filepath.Join(h.dir, "pkg", "acl"), filepath.Join(h.bin, "getfacl"), filepath.Join(h.bin, "setfacl"),
	} {
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

// devstack roda um comando no processo do teste, com o Exec real, e devolve um
// "estado id" por item, o detalhe do plano e o que mudou no host.
func (h siteHost) devstack(t *testing.T, args ...string) (r result, plan string, changes []string) {
	t.Helper()
	getenv := func(name string) string {
		for _, kv := range h.env {
			if v, ok := strings.CutPrefix(kv, name+"="); ok {
				return v
			}
		}
		return ""
	}
	var out, errb bytes.Buffer
	r.code = int(runWith(providers(), h.adapter, append(args, "--json"), getenv, &out, &errb))
	if errb.Len() != 0 {
		t.Errorf("%q: stderr = %q", args, &errb)
	}
	for _, it := range envelope(t, out.String()).Items {
		r.items = append(r.items, string(it.State)+" "+it.ID)
		if it.ID == "plan" {
			plan = it.Detail
		}
	}
	t.Logf("devstack %s -> código %d\n%s", strings.Join(args, " "), r.code, &out)
	return r, plan, h.lines(t, "changes")
}

// siteStep é um comando e o que ele mostra e muda.
type siteStep struct {
	args    []string
	code    domain.ExitCode
	items   []string
	changes []string
}

// siteSteps vão do host sem o acl ao site de pé, e de novo depois de o pacote
// sair. all são os recursos do projeto, na ordem do plano.
func (h siteHost) siteSteps(all []string) (first, again []siteStep) {
	items := func(missing ...string) []string {
		var out []string
		for _, ref := range all {
			state := domain.ItemOK
			if slices.Contains(missing, ref) {
				state = domain.ItemFail
			}
			out = append(out, string(state)+" "+ref)
		}
		return out
	}
	noACL := slices.DeleteFunc(slices.Clone(all), func(ref string) bool {
		return ref != "package/acl" && !strings.HasPrefix(ref, "site/")
	})
	check, install := []string{"check", "--project", h.at}, []string{"install"}
	done := append([]string{"ok plan"}, items()...)
	settled := []siteStep{{check, domain.ExitOK, items(), nil}, {install, domain.ExitOK, done, nil}}
	first = append([]siteStep{
		{[]string{"validate", "--project", h.at}, domain.ExitOK, []string{"ok validate:.devstack/devstack.toml"}, nil},
		{check, domain.ExitFail, items(all...), nil},
		{[]string{"project", "add", h.at}, domain.ExitOK, []string{"ok project/fixture-a"}, nil},
		{install, domain.ExitOK, done, []string{"update", "install acl", "setfacl " + h.home, "setfacl " + h.at,
			"setfacl " + h.at + "/public"}},
	}, settled...)
	again = append([]siteStep{
		{check, domain.ExitFail, items(noACL...), nil},
		{install, domain.ExitOK, done, []string{"update", "install acl"}},
	}, settled...)
	return first, again
}

// Sem o getfacl, o check diz o que falta, e o install põe o acl antes de abrir a
// pasta do site. Vale do zero e com o pacote tirado depois, também quando o apt do
// projeto já o pede e quando há dois sites: é um recurso só.
func TestSitePedeOACL(t *testing.T) {
	one := []string{"package/acl", "ca/local", "service/nginx", "site/a.test"}
	for name, c := range map[string]struct {
		toml string
		all  []string
	}{
		"so_o_site":  {siteTOML, one},
		"apt_tambem": {"apt = [\"acl\"]\n" + siteTOML, one},
		"dois_sites": {siteTOML + "[sites.outro]\ndomain = \"b.test\"\nroot = \"public\"\ntemplate = \"static\"\n",
			append(slices.Clone(one), "site/b.test")},
	} {
		t.Run(name, func(t *testing.T) {
			traps := trapParent(t)
			h := newSiteHost(t, c.toml)
			run := func(steps []siteStep) {
				var plan string
				for i, s := range steps {
					what := fmt.Sprintf("passo %d, %s", i+1, s.args[0])
					var got result
					var changes []string
					got, plan, changes = h.devstack(t, s.args...)
					got.want(t, what, result{int(s.code), s.items})
					if !slices.Equal(changes, s.changes) {
						t.Errorf("%s: mudou %q, quer %q", what, changes, s.changes)
					}
				}
				if plan != "nada a fazer" {
					t.Errorf("o último install planejou %q", plan)
				}
			}
			first, again := h.siteSteps(c.all)
			run(first)
			h.dropACL(t)
			run(again)
			untouched(t, traps)
		})
	}
}

// O getfacl que roda e falha não é pasta fechada: com o pacote ou sem ele, o
// check sai "não verificado".
func TestSiteGetfaclQueFalha(t *testing.T) {
	for _, installed := range []bool{true, false} {
		h := newSiteHost(t, siteTOML)
		for _, args := range [][]string{{"project", "add", h.at}, {"install"}} {
			if r, _, _ := h.devstack(t, args...); r.code != 0 {
				t.Fatalf("%q: %+v", args, r)
			}
		}
		if !installed {
			h.dropACL(t)
		}
		h.program(t, "getfacl", "exit 1\n")
		r, _, _ := h.devstack(t, "check", "--project", h.at)
		if r.code != int(domain.ExitIncomplete) || !slices.Contains(r.items, "unverified site/a.test") {
			t.Errorf("com o pacote = %v: %+v", installed, r)
		}
	}
}
