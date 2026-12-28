package testkit

import (
	"context"
	"path"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// portCase é um provider de teste sobre a porta Platform: cada fase é uma
// função das portas dela.
type portCase struct {
	kind    domain.ResourceKind
	removal domain.Removal
	exists  func(context.Context, host.ReadPorts) (bool, error)
	apply   map[domain.Effect]func(context.Context, host.Ports) error
}

type portObserver struct {
	c  portCase
	ro host.ReadPorts
}

func (o portObserver) Observe(ctx context.Context, _ domain.Resource) (domain.State, error) {
	ok, err := o.c.exists(ctx, o.ro)
	return domain.State{Exists: ok}, err
}

type portApplier struct {
	c  portCase
	rw host.Ports
}

func (a portApplier) Apply(ctx context.Context, act domain.Action) error {
	if fn := a.c.apply[act.Effect]; fn != nil {
		return fn(ctx, a.rw)
	}
	return nil
}

// runContract devolve as falhas do harness com esse provider só.
func (c portCase) runContract(t *testing.T) *recTB {
	t.Helper()
	rec := &recTB{TB: t}
	pending := slices.DeleteFunc(domain.ResourceKinds(), func(k domain.ResourceKind) bool { return k == c.kind })
	Contract(rec, []Case{{
		Describe:    func() provider.Descriptor { return provider.Descriptor{Kind: c.kind, Removal: c.removal} },
		NewObserver: func(ro host.ReadPorts) provider.Observer { return portObserver{c, ro} },
		NewApplier:  func(rw host.Ports) provider.Applier { return portApplier{c, rw} },
		Sample:      domain.Resource{Kind: c.kind, ID: "exemplo"},
	}}, pending)
	return rec
}

func packageCase() portCase {
	return portCase{
		kind: domain.KindPackage, removal: domain.RemovalNever,
		exists: func(ctx context.Context, ro host.ReadPorts) (bool, error) {
			st, err := ro.Platform.Package(ctx, "acl")
			return st.Installed, err
		},
		apply: map[domain.Effect]func(context.Context, host.Ports) error{
			domain.EffectCreate: func(ctx context.Context, rw host.Ports) error {
				return rw.Platform.InstallPackage(ctx, "acl")
			},
		},
	}
}

func serviceCase() portCase {
	return portCase{
		kind: domain.KindService, removal: domain.RemovalTested,
		exists: func(ctx context.Context, ro host.ReadPorts) (bool, error) {
			st, err := ro.Platform.Service(ctx, "redis")
			return st.Active, err
		},
		apply: map[domain.Effect]func(context.Context, host.Ports) error{
			domain.EffectCreate: func(ctx context.Context, rw host.Ports) error {
				return rw.Platform.InstallService(ctx, "redis")
			},
			domain.EffectDestructive: func(ctx context.Context, rw host.Ports) error {
				return rw.Platform.RemoveService(ctx, "redis")
			},
		},
	}
}

func siteCase() portCase {
	return portCase{
		kind: domain.KindSite, removal: domain.RemovalTested,
		exists: func(ctx context.Context, ro host.ReadPorts) (bool, error) {
			st, err := ro.Platform.Site(ctx, siteID)
			return st.Exists, err
		},
		apply: map[domain.Effect]func(context.Context, host.Ports) error{
			domain.EffectCreate: func(ctx context.Context, rw host.Ports) error {
				if err := rw.Platform.AllowTraverse(ctx, rw.Home); err != nil {
					return err
				}
				if err := rw.Platform.EditHosts(ctx, []string{siteID}, nil); err != nil {
					return err
				}
				return rw.Platform.WriteSite(ctx, siteID, host.SiteFiles{Conf: []byte("x")})
			},
			domain.EffectDestructive: func(ctx context.Context, rw host.Ports) error {
				if err := rw.Platform.EditHosts(ctx, nil, []string{siteID}); err != nil {
					return err
				}
				return rw.Platform.RemoveSite(ctx, siteID)
			},
		},
	}
}

// TestContratoPlatform prova que o harness vê o que passa pela porta Platform:
// aceita o pacote e a travessia que ficam depois da remoção, e acusa o resto.
func TestContratoPlatform(t *testing.T) {
	install := packageCase().apply[domain.EffectCreate]
	readInstalls := packageCase()
	readInstalls.apply[domain.EffectRead] = install
	createNothing := packageCase()
	delete(createNothing.apply, domain.EffectCreate)
	keepsHost := siteCase()
	keepsHost.apply[domain.EffectDestructive] = func(ctx context.Context, rw host.Ports) error {
		return rw.Platform.RemoveSite(ctx, siteID)
	}
	removalInstalls := serviceCase()
	remove := removalInstalls.apply[domain.EffectDestructive]
	removalInstalls.apply[domain.EffectDestructive] = func(ctx context.Context, rw host.Ports) error {
		if err := install(ctx, rw); err != nil {
			return err
		}
		return remove(ctx, rw)
	}
	cases := []struct {
		name string
		c    portCase
		want string
	}{
		{"pacote", packageCase(), ""},
		{"serviço", serviceCase(), ""},
		{"site", siteCase(), ""},
		{"read_instala", readInstalls, "ação read mudou o fake"},
		{"create_nada", createNothing, "ação create não mudou o fake"},
		{"remoção_deixa_o_nome", keepsHost, "remoção não voltou o fake"},
		{"remoção_instala_outro", removalInstalls, "remoção não voltou o fake"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := tc.c.runContract(t)
			if tc.want == "" && len(rec.msgs) != 0 || tc.want != "" && !rec.failed(tc.want) {
				t.Errorf("falhas = %q, quer %q", rec.msgs, tc.want)
			}
		})
	}
}

// TestContratoPortas prova que o harness preenche todas as portas das duas
// fases, sobre o mesmo host.
func TestContratoPortas(t *testing.T) {
	w, err := newWorld(domain.KindFile)
	must(t, err)
	ro, rw := w.ports(nil)
	if ro.FS == nil || ro.Exec == nil || rw.FS == nil || rw.Exec == nil || rw.Platform == nil || rw.Clock == nil {
		t.Fatalf("porta vazia: %+v %+v", ro, rw)
	}
	must(t, rw.Platform.InstallPackage(context.Background(), "acl"))
	if st, err := ro.Platform.Package(context.Background(), "acl"); err != nil || !st.Installed {
		t.Errorf("a leitura não vê o que a escrita fez: %+v, %v", st, err)
	}
	if ro.Clock == nil || !ro.Clock.Now().Equal(rw.Clock.Now()) || ro.Clock.Now().IsZero() {
		t.Error("as duas fases não têm o mesmo relógio")
	}
	if ro.Data != rw.Data || ro.Home != rw.Home || !path.IsAbs(ro.Data) || !path.IsAbs(ro.Home) {
		t.Errorf("pastas = %q %q, %q %q", ro.Data, rw.Data, ro.Home, rw.Home)
	}
	if _, err := ro.FS.Stat(ro.Home); err != nil {
		t.Errorf("a pasta pessoal não existe: %v", err)
	}
}

// TestPortaDeLeituraEscapa prova que checkPorts acusa cada porta de leitura que
// vira a completa por conversão.
func TestPortaDeLeituraEscapa(t *testing.T) {
	w, err := newWorld(domain.KindFile)
	must(t, err)
	ro, _ := w.ports(nil)
	if rec := (&recTB{TB: t}); !checkPorts(rec, ro) || len(rec.msgs) != 0 {
		t.Errorf("as portas do harness foram recusadas: %q", rec.msgs)
	}
	// O fake completo cabe na porta de leitura: é o engano que se quer pegar.
	platform, files := ro, ro
	platform.Platform = w.platform
	files.FS = w.fs
	for want, bad := range map[string]host.ReadPorts{
		"ReadPlatform implementa host.Platform": platform,
		"ReadOnly implementa host.FS":           files,
	} {
		rec := &recTB{TB: t}
		if checkPorts(rec, bad) || !rec.failed(want) {
			t.Errorf("falhas = %q, sem %q", rec.msgs, want)
		}
	}
}
