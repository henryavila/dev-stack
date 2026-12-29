package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/platform/wsl"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// kernelFS é um disco com o kernel dado.
func kernelFS(t *testing.T, release string) *testkit.FS {
	t.Helper()
	disk := testkit.NewFS()
	if err := errors.Join(disk.MkdirAll("/proc/sys/kernel", 0o755),
		disk.WriteFile("/proc/sys/kernel/osrelease", []byte(release+"\n"), 0o444)); err != nil {
		t.Fatal(err)
	}
	return disk
}

// A sonda do wsl vem antes da do linux, que também diz sim no WSL; outra máquina
// fica sem adaptador, ainda que o kernel fale em WSL. Aqui não há interop: só o
// adaptador do WSL deixa de responder pelos nomes, nas duas portas.
func TestPlatformAdapter(t *testing.T) {
	const onLinux = string(domain.PlatformLinux)
	for _, c := range []struct {
		goos, release    string
		adapted, windows bool
	}{
		{onLinux, "6.18.58.1-microsoft-standard-WSL2", true, true},
		{onLinux, "6.17.0-1010-azure", true, false},
		{"darwin", "", false, false},
		{"darwin", "6.18.58.1-microsoft-standard-WSL2", false, false},
		{"plan9", "", false, false},
		{"", "", false, false},
	} {
		disk := kernelFS(t, c.release)
		ad := platformAdapter(disk.ReadOnly(), c.goos)
		if (ad != nil) != c.adapted {
			t.Fatalf("%+v: adaptador %+v", c, ad)
		}
		if ad == nil {
			continue
		}
		read := ad.readPlatform(host.ReadPorts{FS: disk.ReadOnly()}, real.NewExec(nil))
		write := ad.writePorts(host.Ports{FS: disk, Exec: testkit.NewExec(nil)}).Platform
		for what, p := range map[string]host.ReadPlatform{"leitura": read, "escrita": write} {
			if _, err := p.Hosts(context.Background()); (err != nil) != c.windows {
				t.Errorf("%+v, %s: %v", c, what, err)
			}
		}
	}
}

// hostsObserver mostra os nomes que a Platform vê.
type hostsObserver struct{ ro host.ReadPorts }

func (o hostsObserver) Observe(ctx context.Context, _ domain.Resource) (domain.State, error) {
	names, err := o.ro.Platform.Hosts(ctx)
	return domain.State{Exists: true, Spec: map[string]string{"names": strings.Join(names, " ")}}, err
}

// runApplier roda um comando inofensivo pela porta de escrita.
type runApplier struct{ rw host.Ports }

func (a runApplier) Apply(ctx context.Context, _ domain.Action) error {
	_, err := a.rw.Exec.Run(ctx, host.Call{Argv: []string{"true"}, Limit: time.Second})
	return err
}

// platformApplier muda o host só pela Platform, como os providers.
type platformApplier struct{ rw host.Ports }

func (a platformApplier) Apply(ctx context.Context, _ domain.Action) error {
	return a.rw.Platform.RefreshPackages(ctx)
}

// windowsHost é um WSL de mentira: um disco do testkit com a montagem do Windows
// numa pasta de verdade, em que o powershell.exe é um script do teste.
type windowsHost struct {
	disk      *testkit.FS
	root      string
	adapter   *adapter
	observers map[domain.ResourceKind]provider.Observer
	appliers  map[domain.ResourceKind]provider.Applier
}

const shellDir = "Windows/System32/WindowsPowerShell/v1.0"

func newWindowsHost(t *testing.T, script string) windowsHost {
	t.Helper()
	h := windowsHost{disk: kernelFS(t, "6.18.58.1-microsoft-standard-WSL2"), root: t.TempDir()}
	bin, decoy := filepath.Join(h.root, shellDir), filepath.Join(h.root, "isca")
	put := func(name, text string) error {
		return errors.Join(h.disk.MkdirAll(filepath.Dir(name), 0o755), h.disk.WriteFile(name, []byte(text), 0o644))
	}
	err := errors.Join(
		os.MkdirAll(bin, 0o755), os.MkdirAll(decoy, 0o755),
		os.WriteFile(filepath.Join(bin, "powershell.exe"), []byte("#!/bin/sh\n"+script), 0o755),
		os.WriteFile(filepath.Join(decoy, "powershell.exe"), []byte("#!/bin/sh\n: > '"+h.root+"/enganou'\n"), 0o755),
		put("/proc/mounts", `C:\134 `+h.root+` 9p rw,aname=drvfs;path=C:\ 0 0`+"\n"),
		put("/proc/sys/fs/binfmt_misc/WSLInterop", "enabled\n"),
		put(filepath.Join(bin, "powershell.exe"), ""),
		put("/etc/hosts", "127.0.0.1 a.test\n127.0.0.1 b.test\n"),
		h.disk.MkdirAll("/run/systemd/system", 0o755),
	)
	// A unit entra pelo adaptador de verdade. O Windows ainda não responde, e o
	// erro dele não impede a parte do Linux.
	_ = wsl.New(testkit.NewPlatform(domain.PlatformLinux), host.Ports{FS: h.disk, Exec: unitExec{testkit.NewExec(nil), h.disk}}).
		EditHosts(context.Background(), []string{"a.test", "b.test"}, nil)
	_, errUnit := h.disk.ReadFile("/etc/devstack/hosts.bloco")
	err = errors.Join(err, errUnit)
	if err != nil {
		t.Fatal(err)
	}
	fs := []factory{{
		describe: func() provider.Descriptor {
			return provider.Descriptor{Kind: domain.KindSite, Removal: domain.RemovalNever}
		},
		newObserver: func(ro host.ReadPorts) provider.Observer { return hostsObserver{ro} },
		newApplier:  func(rw host.Ports) provider.Applier { return runApplier{rw} },
	}}
	run := real.NewExec([]string{"PATH=" + decoy + ":" + os.Getenv("PATH"), "SEGREDO=1"})
	ad := platformAdapter(h.disk.ReadOnly(), string(domain.PlatformLinux))
	h.adapter = ad
	h.observers = observers(fs, host.ReadPorts{FS: h.disk.ReadOnly()}, run, ad)
	h.appliers = appliers(fs, host.Ports{FS: h.disk, Exec: run}, ad)
	return h
}

// calls são as pastas de que o powershell.exe foi chamado.
func (h windowsHost) calls(t *testing.T) []string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(h.root, "enganou")); !os.IsNotExist(err) {
		t.Errorf("rodou o powershell.exe do PATH: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(h.root, "chamadas"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Fields(string(data))
}

// answering é o powershell.exe que anota a chamada e responde com os nomes de
// <root>/nomes, em base64.
const answering = `echo "$PWD$SEGREDO" >> chamadas
read -r names < nomes
printf 'ruido\r\n#devstack-leitura-1#{"now":"2026-12-28T12:00:00Z","sid":"S-1-5-21-1","roots":"","hosts":"%s"}\r\n' "$names"
`

func (h windowsHost) names(t *testing.T, names ...string) {
	t.Helper()
	text := "# devstack:begin\r\n127.0.0.1 " + strings.Join(names, " ") + "\r\n# devstack:end\r\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	if err := os.WriteFile(filepath.Join(h.root, "nomes"), []byte(encoded+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Muitos recursos leem o Windows uma vez só, pelo programa da montagem, da pasta
// dela e sem o ambiente da pessoa. Depois de uma ação, lê de novo.
func TestWindowsUmaLeitura(t *testing.T) {
	ctx := context.Background()
	h := newWindowsHost(t, answering)
	see := func(want string, calls int) {
		t.Helper()
		st, err := h.observers[domain.KindSite].Observe(ctx, domain.Resource{})
		if got := h.calls(t); err != nil || st.Spec["names"] != want || len(got) != calls ||
			slices.ContainsFunc(got, func(dir string) bool { return dir != h.root }) {
			t.Errorf("%q, %v, chamadas %q; quer %q e %d", st.Spec["names"], err, got, want, calls)
		}
	}
	h.names(t, "a.test")
	see("a.test", 1)
	see("a.test", 1)
	h.names(t, "a.test", "b.test")
	if err := h.appliers[domain.KindSite].Apply(ctx, domain.Action{}); err != nil {
		t.Fatal(err)
	}
	see("a.test b.test", 2)
	see("a.test b.test", 2)
}

// O erro também vale para os seguintes: cada um esperaria o limite de novo.
func TestWindowsErroUmaVez(t *testing.T) {
	h := newWindowsHost(t, "echo \"$PWD\" >> chamadas\nexit 3\n")
	for range 2 {
		_, err := h.observers[domain.KindSite].Observe(context.Background(), domain.Resource{})
		if err == nil || !strings.Contains(err.Error(), "código 3") {
			t.Errorf("%v", err)
		}
	}
	if got := h.calls(t); len(got) != 1 {
		t.Errorf("chamadas %q", got)
	}
}

// O comando que a Platform roda também faz esquecer o que se leu. O roteiro vazio
// recusa o apt: nenhum processo roda.
func TestWindowsEsquecePelaPlatform(t *testing.T) {
	ctx := context.Background()
	h := newWindowsHost(t, answering)
	see := func(want string) {
		t.Helper()
		st, err := h.observers[domain.KindSite].Observe(ctx, domain.Resource{})
		if err != nil || st.Spec["names"] != want {
			t.Errorf("%q, %v; quer %q", st.Spec["names"], err, want)
		}
	}
	h.names(t, "a.test")
	see("a.test")
	h.names(t, "a.test", "b.test")
	see("a.test")
	fs := []factory{{
		describe:   func() provider.Descriptor { return provider.Descriptor{Kind: domain.KindPackage} },
		newApplier: func(rw host.Ports) provider.Applier { return platformApplier{rw} },
	}}
	rw := host.Ports{FS: h.disk, Exec: testkit.NewExec(nil)}
	if err := appliers(fs, rw, h.adapter)[domain.KindPackage].Apply(ctx, domain.Action{}); err == nil {
		t.Error("o roteiro vazio respondeu")
	}
	see("a.test b.test")
}

// O erro do próprio Run fica guardado, ainda que o programa passe a responder,
// até uma ação.
func TestWindowsErroDoRunFicaGuardado(t *testing.T) {
	const limit = 200 * time.Millisecond
	for name, script := range map[string]string{
		"limite":   "#!/bin/sh\nwhile :; do :; done\n",
		"nao_roda": "#!/nao/existe\n",
	} {
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "x")
			w := newWindowsExec([]domain.Observation{{Program: "x", Limit: time.Minute}})
			put := func(text string) {
				if err := errors.Join(os.WriteFile(bin+".novo", []byte(text), 0o755), os.Rename(bin+".novo", bin)); err != nil {
					t.Fatal(err)
				}
			}
			call := host.Call{Argv: []string{bin}, Limit: limit}
			put(script)
			_, first := w.Observe(context.Background(), call)
			if first == nil || (name == "limite") != errors.Is(first, host.ErrLimit) {
				t.Fatalf("primeira: %v", first)
			}
			put("#!/bin/sh\n")
			call.Limit = time.Minute
			if _, err := w.Observe(context.Background(), call); !errors.Is(err, first) {
				t.Errorf("segunda: %v, quer %v", err, first)
			}
			w.forget()
			if _, err := w.Observe(context.Background(), call); err != nil {
				t.Errorf("depois da ação: %v", err)
			}
		})
	}
}

func TestWindowsExecRecusa(t *testing.T) {
	ctx, w := context.Background(), newWindowsExec([]domain.Observation{{Program: "sh", Prefix: []string{"-c", "exit 0"}, Limit: time.Second}})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sh := filepath.Join(dir, "sh")
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	// A interrupção não fica guardada: a primeira da tabela é a mesma chamada.
	if _, err := w.Observe(canceled, host.Call{Argv: []string{sh, "-c", "exit 0"}, Limit: time.Second}); !errors.Is(err, context.Canceled) {
		t.Errorf("interrompida: %v", err)
	}
	for name, c := range map[string]struct {
		call host.Call
		want error
	}{
		"declarada":  {host.Call{Argv: []string{sh, "-c", "exit 0"}, Limit: time.Second}, nil},
		"so_o_nome":  {host.Call{Argv: []string{"sh", "-c", "exit 0"}, Limit: time.Second}, host.ErrUndeclared},
		"sem_nome":   {host.Call{Limit: time.Second}, host.ErrUndeclared},
		"outro_argv": {host.Call{Argv: []string{sh, "-c", "exit 1"}, Limit: time.Second}, host.ErrUndeclared},
		"root":       {host.Call{Argv: []string{sh, "-c", "exit 0", "r"}, Limit: time.Second, Root: true}, host.ErrRootDenied},
		"limite":     {host.Call{Argv: []string{sh, "-c", "exit 0", "l"}, Limit: time.Minute}, host.ErrOverLimit},
	} {
		if _, err := w.Observe(ctx, c.call); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, quer %v", name, err, c.want)
		}
	}
}

// No check sem interop, o que é do Windows sai "não verificado", nunca certo nem
// errado, e o que é do Linux sai normal.
func TestCheckSemInterop(t *testing.T) {
	h := newWindowsHost(t, answering)
	h.names(t, "a.test")
	for _, k := range domain.ResourceKinds() {
		if k != domain.KindSite {
			h.observers[k] = existing{}
		}
	}
	s := newSandbox(t)
	dir := s.project(t, "p", "schema = 1\napt = [\"acl\"]\n[project]\nid = \"p\"\n"+
		"[sites.a]\ndomain = \"a.test\"\nroot = \"p\"\ntemplate = \"static\"\nhttps = \"off\"\n")
	if err := h.disk.Remove("/proc/sys/fs/binfmt_misc/WSLInterop"); err != nil {
		t.Fatal(err)
	}
	got := map[string]domain.ItemState{}
	app.Check(context.Background(), app.ReadDeps{FS: real.NewFS().ReadOnly(), Observers: h.observers},
		app.CheckInput{Dir: dir}, func(e domain.Event) { got[e.Item.ID] = e.Item.State })
	if got["site/a.test"] != domain.ItemUnverified || got["package/acl"] != domain.ItemOK {
		t.Errorf("%v", got)
	}
	if calls := h.calls(t); len(calls) != 0 {
		t.Errorf("chamou o Windows: %q", calls)
	}
}

// existing é o recurso que está como o pedido.
type existing struct{}

func (existing) Observe(_ context.Context, r domain.Resource) (domain.State, error) {
	return domain.State{Exists: true, Spec: r.Spec}, nil
}
