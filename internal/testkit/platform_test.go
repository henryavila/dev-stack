package testkit

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

const siteID = "fixture-a.test"

// must falha o teste no primeiro erro.
func must(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

// platformUp devolve um fake com o nginx de pé, como o site pede.
func platformUp(t *testing.T) *Platform {
	t.Helper()
	p := NewPlatform(domain.PlatformLinux)
	must(t, p.InstallService(context.Background(), "nginx"))
	return p
}

// TestPlatformID prova que o id é o que se pediu, nas duas portas.
func TestPlatformID(t *testing.T) {
	for _, id := range []domain.PlatformID{domain.PlatformLinux, domain.PlatformWSL, domain.PlatformMacOS} {
		p := NewPlatform(id)
		got := []domain.PlatformID{p.ID(), p.ReadOnly().ID()}
		if !slices.Equal(got, []domain.PlatformID{id, id}) {
			t.Errorf("ID = %q, quer %q nas duas portas", got, id)
		}
	}
	var zero domain.PlatformID
	mustPanic(t, "id inválido", func() { NewPlatform(zero) })
}

func mustPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: não entrou em pânico", what)
		}
	}()
	fn()
}

func TestPlatformPackage(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	if st, err := p.Package(ctx, "acl"); err != nil || st != (host.PackageState{}) {
		t.Fatalf("antes = %+v, %v", st, err)
	}
	must(t, p.InstallPackage(ctx, "acl"), p.InstallPackage(ctx, "acl"))
	if st, err := p.Package(ctx, "acl"); err != nil || !st.Installed || st.Version == "" {
		t.Errorf("depois = %+v, %v", st, err)
	}
	if st, err := p.Package(ctx, "curl"); err != nil || st.Installed {
		t.Errorf("outro pacote = %+v, %v", st, err)
	}
}

func service(t *testing.T, p host.ReadPlatform, id string) host.ServiceState {
	t.Helper()
	st, err := p.Service(context.Background(), id)
	must(t, err)
	return st
}

// TestPlatformService segue a vida de um serviço: ausente com candidata, de
// pé, parado mas instalado, de pé de novo.
func TestPlatformService(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	before := service(t, p, "redis")
	if before != (host.ServiceState{Candidate: before.Candidate}) {
		t.Errorf("antes = %+v, quer só a candidata", before)
	}
	if _, err := domain.ParseVersion(before.Candidate); err != nil {
		t.Errorf("candidata: %v", err)
	}
	up := host.ServiceState{Installed: true, Enabled: true, Active: true, Version: before.Candidate}
	must(t, p.InstallService(ctx, "redis"))
	if got := service(t, p, "redis"); got != up {
		t.Errorf("instalado = %+v, quer %+v", got, up)
	}
	if service(t, p, "nginx").Installed {
		t.Error("instalar o redis instalou o nginx")
	}
	must(t, p.RemoveService(ctx, "redis"), p.RemoveService(ctx, "redis"))
	down := host.ServiceState{Installed: true, Version: before.Candidate}
	if got := service(t, p, "redis"); got != down {
		t.Errorf("removido = %+v, quer %+v", got, down)
	}
	// O apt não sobe o serviço de um pacote que já estava instalado.
	must(t, p.InstallPackage(ctx, "redis-server"))
	if got := service(t, p, "redis"); got != down {
		t.Errorf("pacote repetido = %+v, quer %+v", got, down)
	}
	must(t, p.StartService(ctx, "redis"))
	if got := service(t, p, "redis"); got != up {
		t.Errorf("iniciado = %+v, quer %+v", got, up)
	}
}

// TestPlatformPacoteDoServico prova que pacote e serviço são a mesma coisa
// vista de dois lados: instalar o pacote já sobe o serviço (ADR 0026, item 7).
func TestPlatformPacoteDoServico(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	must(t, p.InstallPackage(ctx, "nginx"), p.InstallService(ctx, "redis"))
	if st := service(t, p, "nginx"); !st.Installed || !st.Enabled || !st.Active {
		t.Errorf("nginx = %+v", st)
	}
	if st, err := p.Package(ctx, "redis-server"); err != nil || !st.Installed {
		t.Errorf("redis-server = %+v, %v", st, err)
	}
}

func TestPlatformSite(t *testing.T) {
	ctx, p := context.Background(), platformUp(t)
	cert, key := testCert(t)
	if st, err := p.Site(ctx, siteID); err != nil || st.Exists {
		t.Fatalf("antes = %+v, %v", st, err)
	}
	must(t, p.WriteSite(ctx, siteID, host.SiteFiles{Conf: []byte("velho")}))
	must(t, p.WriteSite(ctx, siteID, host.SiteFiles{Conf: []byte("conf"), CertPEM: cert, KeyPEM: key}))
	must(t, p.WriteSite(ctx, "outro.test", host.SiteFiles{Conf: []byte("outro")}))
	want := host.SiteState{Exists: true, Conf: []byte("conf"), CertPEM: cert}
	if st, err := p.Site(ctx, siteID); err != nil || !reflect.DeepEqual(st, want) {
		t.Errorf("gravado = %+v, %v", st, err)
	}
	must(t, p.RemoveSite(ctx, siteID), p.RemoveSite(ctx, siteID))
	if st, err := p.Site(ctx, siteID); err != nil || !reflect.DeepEqual(st, host.SiteState{}) {
		t.Errorf("removido = %+v, %v", st, err)
	}
	if st, err := p.Site(ctx, "outro.test"); err != nil || !st.Exists {
		t.Errorf("o outro site = %+v, %v", st, err)
	}
}

func TestPlatformSitePaths(t *testing.T) {
	p := NewPlatform(domain.PlatformLinux)
	cert, key := p.SitePaths(siteID)
	otherCert, otherKey := p.SitePaths("outro.test")
	all := []string{cert, key, otherCert, otherKey}
	slices.Sort(all)
	if len(slices.Compact(all)) != 4 || !strings.HasPrefix(cert, "/") || !strings.HasPrefix(key, "/") {
		t.Errorf("caminhos = %q", all)
	}
	if cert, key := p.SitePaths("../fora"); cert != "" || key != "" {
		t.Errorf("id inválido = %q, %q, quer vazios", cert, key)
	}
}

// TestPlatformCA prova que há um lugar só para a CA: confiar em outra troca, e
// tirar uma que não está lá não mexe na que está.
func TestPlatformCA(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	first, _ := testCert(t)
	second, _ := testCert(t)
	trusted := func(want ...bool) {
		t.Helper()
		for i, c := range [][]byte{first, second} {
			if got, err := p.CATrusted(ctx, c); err != nil || got != want[i] {
				t.Errorf("CATrusted(%d) = %v, %v, quer %v", i, got, err, want[i])
			}
		}
	}
	trusted(false, false)
	must(t, p.TrustCA(ctx, first))
	trusted(true, false)
	must(t, p.TrustCA(ctx, second))
	trusted(false, true)
	must(t, p.UntrustCA(ctx, first))
	trusted(false, true)
	must(t, p.UntrustCA(ctx, second), p.UntrustCA(ctx, second))
	trusted(false, false)
	// O mesmo certificado escrito de outra forma é a mesma CA.
	must(t, p.TrustCA(ctx, bytes.ReplaceAll(slices.Concat([]byte("\n"), first), []byte("\n"), []byte("\r\n"))))
	trusted(true, false)
	must(t, p.UntrustCA(ctx, slices.Concat(first, []byte("\n"))))
	trusted(false, false)
}

func TestPlatformHosts(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	steps := []struct{ add, remove, want []string }{
		{nil, nil, nil},
		{[]string{"b.test", "a.test", "b.test"}, nil, []string{"a.test", "b.test"}},
		{[]string{"c.test"}, []string{"a.test", "nunca.test"}, []string{"b.test", "c.test"}},
		{nil, []string{"b.test", "c.test"}, nil},
	}
	for i, s := range steps {
		must(t, p.EditHosts(ctx, s.add, s.remove))
		got, err := p.Hosts(ctx)
		if err != nil || !slices.Equal(got, s.want) {
			t.Errorf("passo %d: Hosts = %q, %v, quer %q", i, got, err, s.want)
		}
		// Repetir não muda nada: não conta como escrita.
		before := p.snapshot()
		must(t, p.EditHosts(ctx, s.add, s.remove))
		if !before.equal(p.snapshot()) {
			t.Errorf("passo %d: repetir mudou o fake", i)
		}
	}
}

func TestPlatformTraverse(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	must(t, p.AllowTraverse(ctx, "/casa/projeto/"))
	for dir, want := range map[string]bool{
		"/casa/projeto": true, "/casa/projeto/": true, "/casa": false, "/casa/projeto/public": false,
	} {
		if got, err := p.CanTraverse(ctx, dir); err != nil || got != want {
			t.Errorf("CanTraverse(%q) = %v, %v, quer %v", dir, got, err, want)
		}
	}
}

// TestPlatformListas prova que, com as listas vazias, a candidata só aparece
// depois do RefreshPackages, ou da instalação, que também as atualiza.
func TestPlatformListas(t *testing.T) {
	ctx, p := context.Background(), NewPlatform(domain.PlatformLinux)
	want := service(t, p, "redis")
	must(t, p.InstallPackage(ctx, "nginx"))
	p.StaleLists()
	if got := service(t, p, "redis"); got != (host.ServiceState{}) {
		t.Errorf("com as listas vazias = %+v", got)
	}
	if got := service(t, p.ReadOnly(), "nginx"); !got.Installed || got.Version == "" {
		t.Errorf("o instalado não depende das listas: %+v", got)
	}
	boom := errors.New("quebrou")
	p.Fail("RefreshPackages", boom)
	if err := p.RefreshPackages(ctx); !errors.Is(err, boom) || service(t, p, "redis").Candidate != "" {
		t.Errorf("a que falhou = %v, %+v", err, service(t, p, "redis"))
	}
	must(t, p.RefreshPackages(ctx), p.RefreshPackages(ctx))
	if got := service(t, p, "redis"); got != want {
		t.Errorf("depois = %+v, quer %+v", got, want)
	}
	done, cancel := context.WithCancel(ctx)
	cancel()
	if err := p.RefreshPackages(done); !errors.Is(err, context.Canceled) || p.Refreshes() != 3 {
		t.Errorf("cancelada = %v; %d chamadas, quer 3", err, p.Refreshes())
	}
	p.StaleLists()
	must(t, p.InstallPackage(ctx, "acl"))
	if got := service(t, p, "redis"); got != want || p.Refreshes() != 3 {
		t.Errorf("depois de instalar = %+v e %d chamadas", got, p.Refreshes())
	}
}
