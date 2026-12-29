package wsl

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// Sem a unit instalada, igual e ligada, o nome sumiria no próximo início: ele não
// conta como certo.
func TestHostsPedeAUnit(t *testing.T) {
	ctx := context.Background()
	good := keeperOf([]string{"a.test", "b.test"})
	for name, c := range map[string]struct {
		change func(k *keeper)
		want   []string
	}{
		"certa":              {func(*keeper) {}, []string{"a.test", "b.test"}},
		"ausente":            {func(k *keeper) { *k = keeper{} }, nil},
		"unit_ausente":       {func(k *keeper) { k.unit = "" }, nil},
		"unit_diferente":     {func(k *keeper) { k.unit += "#\n" }, nil},
		"desligada":          {func(k *keeper) { k.link = "" }, nil},
		"script_ausente":     {func(k *keeper) { k.restore = "" }, nil},
		"script_diferente":   {func(k *keeper) { k.restore = "exit 0\n" }, nil},
		"bloco_ausente":      {func(k *keeper) { k.block = "" }, nil},
		"bloco_sem_um_nome":  {func(k *keeper) { k.block = keeperOf([]string{"b.test"}).block }, []string{"b.test"}},
		"bloco_com_parecido": {func(k *keeper) { k.block = keeperOf([]string{"xa.test", "b.test.test"}).block }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t)
			checkErr(t, b.linux.EditHosts(ctx, []string{"a.test", "b.test"}, nil))
			k := good
			c.change(&k)
			b.keeper(k)
			b.answer(map[string]any{"hosts": block("a.test", "b.test")})
			both(t, b, func(t *testing.T, p host.ReadPlatform) {
				if got, err := p.Hosts(ctx); err != nil || !slices.Equal(got, c.want) {
					t.Errorf("%q %v, quer %q", got, err, c.want)
				}
			})
		})
	}
}

func TestUnitIlegivel(t *testing.T) {
	for _, name := range []string{unitFile, unitLink, restoreFile, savedFile} {
		b := newBox(t)
		b.keeper(keeperOf([]string{"a.test"}))
		b.answer(map[string]any{"hosts": block("a.test")})
		b.write(hostsFile, "127.0.0.1 a.test\n")
		p := NewRead(b.linux.ReadOnly(), host.ReadPorts{FS: brokenDisk{b.disk.ReadOnly(), name}, Exec: b})
		if got, err := p.Hosts(context.Background()); err == nil {
			t.Errorf("%s ilegível: %q", name, got)
		}
	}
}

// O bloco é guardado antes de o /etc/hosts mudar, só quando algo falta, e sai com
// o último nome.
func TestGuardaOBloco(t *testing.T) {
	ctx := context.Background()
	const both = "# devstack:begin\n127.0.0.1 a.test\n127.0.0.1 b.test\n# devstack:end\n"
	m := newMachine(t).ready(nil, "b.test")
	m.onKeep = func() (host.Result, error) {
		if names, err := m.linux.Hosts(ctx); err != nil || len(names) != 0 {
			t.Errorf("o /etc/hosts mudou antes de o bloco ser guardado: %q %v", names, err)
		}
		return host.Result{}, nil
	}
	see := func(what string, add, remove []string, want ...string) {
		t.Helper()
		m.kept = nil
		checkErr(t, m.process().EditHosts(ctx, add, remove))
		if !slices.Equal(m.kept, want) {
			t.Errorf("%s: guardou %q, quer %q", what, m.kept, want)
		}
	}
	see("primeiro", []string{"a.test"}, nil, both)
	m.onKeep = nil
	see("de novo", []string{"a.test"}, nil)
	for name, spoil := range map[string]func(k *keeper){
		"unit diferente": func(k *keeper) { k.unit = "x" },
		"desligada":      func(k *keeper) { k.link = "" },
		"sem unit":       func(k *keeper) { *k = keeper{} },
	} {
		k := keeperOf([]string{"a.test", "b.test"})
		spoil(&k)
		m.keeper(k)
		see(name, []string{"a.test"}, nil, both)
	}
	see("sai um", nil, []string{"b.test"}, "# devstack:begin\n127.0.0.1 a.test\n# devstack:end\n")
	see("sai o último", nil, []string{"a.test"}, "")
	if k, err := m.process().(*platform).read.keeper(); err != nil || k != (keeper{}) {
		t.Errorf("sobrou %+v %v", k, err)
	}
	see("nada para tirar", nil, []string{"a.test"})
}

// Sem conseguir guardar, o /etc/hosts e o Windows ficam como estavam. Com o bloco
// guardado, a falta de root que vem depois não diz que nada mudou.
func TestGuardarFalhou(t *testing.T) {
	ctx := context.Background()
	add := []string{"a.test"}
	for name, c := range map[string]struct {
		res    host.Result
		err    error
		noRoot bool
		want   string
	}{
		"sem_root": {host.Result{}, host.ErrNoRoot, true, "guardar os nomes"},
		"código":   {host.Result{Code: 1, Stderr: []byte("pasta\x1b[2J estranha\n")}, nil, false, "código 1: pasta[2J estranha"},
	} {
		m := newMachine(t).ready(nil)
		m.onKeep = func() (host.Result, error) { return c.res, c.err }
		err := m.process().EditHosts(ctx, add, nil)
		if err == nil || errors.Is(err, host.ErrNoRoot) != c.noRoot || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		m.hosts(name, nil, nil)
	}
	m := newMachine(t).ready(nil)
	m.linux.Fail("EditHosts", host.ErrNoRoot)
	if err := m.process().EditHosts(ctx, add, nil); err == nil || errors.Is(err, host.ErrNoRoot) || !strings.Contains(err.Error(), "parte já está feita") {
		t.Errorf("sem root depois de guardar: %v", err)
	}
	m = newMachine(t).ready(nil)
	if err := m.process().EditHosts(ctx, []string{"a.test\n10.0.0.1 b.test"}, nil); err == nil || len(m.kept) != 0 {
		t.Errorf("nome hostil: %v, guardou %q", err, m.kept)
	}
}

// cutLinux é o linux com uma gravação cortada: só o EditHosts, que a acerta,
// mostra os nomes de antes.
type cutLinux struct {
	host.Platform
	settled bool
}

func (c *cutLinux) Hosts(ctx context.Context) ([]string, error) {
	if !c.settled {
		return nil, nil
	}
	return c.Platform.Hosts(ctx)
}

func (c *cutLinux) EditHosts(ctx context.Context, add, remove []string) error {
	c.settled = true
	return c.Platform.EditHosts(ctx, add, remove)
}

func TestGuardaOQueOLinuxAcertou(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t).ready(nil)
	checkErr(t, m.linux.EditHosts(ctx, []string{"velho.test"}, nil))
	// Só a união: a que vem depois da espera pelo Windows esconderia a falta.
	p := New(&cutLinux{Platform: m.linux}, host.Ports{FS: m.disk, Exec: m}).(*platform)
	_, err := p.union(ctx, nil, []string{"a.test"}, nil)
	checkErr(t, err)
	if want := keeperOf([]string{"a.test", "velho.test"}).block; len(m.kept) == 0 || m.kept[len(m.kept)-1] != want {
		t.Errorf("guardou %q, quer no fim %q", m.kept, want)
	}
}

// O ErrNoRoot diz que nada mudou (ADR 0010): depois da primeira gravação, ou da
// espera pelo Windows, ele não sai mais.
func TestSemRootDepoisDeMudar(t *testing.T) {
	ctx := context.Background()
	add := []string{"a.test"}
	check := func(what string, m *machine, err error) {
		t.Helper()
		if err == nil || errors.Is(err, host.ErrNoRoot) || !strings.Contains(err.Error(), "parte já está feita") || len(m.kept) != 1 {
			t.Errorf("%s: %v, guardou %q", what, err, m.kept)
		}
	}
	second := func(m *machine) func() (host.Result, error) {
		return func() (host.Result, error) {
			if len(m.kept) > 0 {
				return host.Result{}, host.ErrNoRoot
			}
			return host.Result{}, nil
		}
	}
	m := newMachine(t).ready(nil)
	checkErr(t, m.linux.EditHosts(ctx, []string{"velho.test"}, nil))
	m.onKeep = second(m)
	_, err := New(&cutLinux{Platform: m.linux}, host.Ports{FS: m.disk, Exec: m}).(*platform).union(ctx, nil, add, nil)
	check("nome que o linux acertou", m, err)

	m = newMachine(t)
	m.onKeep = second(m)
	m.onGrant = func(g grant) (int, error) {
		m.names = []string{"vizinho.test"}
		return m.accept(g)
	}
	check("nome que chegou durante a espera", m, m.process().EditHosts(ctx, add, nil))
}

// Sem systemd a unit nunca rodaria: não é exigida nem instalada, e a que sobrou de
// antes sai.
func TestSemSystemd(t *testing.T) {
	ctx := context.Background()
	m := newMachine(t).ready(nil)
	checkErr(t, m.disk.Remove("/run/systemd/system"))
	see := func(what string, kept, names []string) {
		t.Helper()
		got, err := m.process().Hosts(ctx)
		if err != nil || !slices.Equal(got, names) || !slices.Equal(m.kept, kept) {
			t.Errorf("%s: %q %v, guardou %q; quer %q e %q", what, got, err, m.kept, names, kept)
		}
	}
	checkErr(t, m.process().EditHosts(ctx, []string{"a.test", "b.test"}, nil))
	see("põe", nil, []string{"a.test", "b.test"})
	m.keeper(keeperOf([]string{"a.test", "b.test"}))
	checkErr(t, m.process().EditHosts(ctx, nil, []string{"b.test"}))
	see("a unit de antes sai", []string{""}, []string{"a.test"})
	checkErr(t, m.process().EditHosts(ctx, nil, []string{"a.test"}))
	see("tira o último", []string{""}, nil)
}

// A unit roda antes do nginx, sobre os arquivos que o adaptador lê e grava, e o
// link que diz que ela está ligada é o do alvo dela.
func TestTextoDaUnit(t *testing.T) {
	keys := map[string]string{}
	for line := range strings.Lines(hostsUnit) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			keys[key] = value
		}
	}
	for key, want := range map[string]string{
		"Before": "nginx.service", "Type": "oneshot", "WantedBy": "multi-user.target",
		"ExecStart": "/bin/sh " + restoreFile + " " + hostsFile + " " + savedFile,
	} {
		if keys[key] != want {
			t.Errorf("%s=%q, quer %q", key, keys[key], want)
		}
	}
	if want := strings.Replace(unitFile, "system/", "system/"+keys["WantedBy"]+".wants/", 1); unitLink != want {
		t.Errorf("o link é %s, quer %s", unitLink, want)
	}
}
