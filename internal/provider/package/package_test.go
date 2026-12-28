package pkg_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	pkg "github.com/henryavila/dev-stack/internal/provider/package"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func acl() domain.Resource { return domain.Resource{Kind: domain.KindPackage, ID: "acl"} }

func TestPacote(t *testing.T) {
	ctx, p := context.Background(), testkit.NewPlatform(domain.PlatformLinux)
	observer := pkg.NewObserver(host.ReadPorts{Platform: p.ReadOnly()})
	applier := pkg.NewApplier(host.Ports{Platform: p})
	see := func() domain.State {
		t.Helper()
		st, err := observer.Observe(ctx, acl())
		if err != nil || len(st.Spec) != 0 {
			t.Fatalf("Observe = %+v, %v", st, err)
		}
		return st
	}
	if see().Exists {
		t.Error("ausente disse Exists")
	}
	// Duas vezes dá o mesmo resultado.
	for range 2 {
		if err := applier.Apply(ctx, domain.Action{Effect: domain.EffectCreate, Resource: acl()}); err != nil {
			t.Fatal(err)
		}
		if !see().Exists {
			t.Error("instalado não disse Exists")
		}
	}
}

// "Não consegui ver" e "não consegui instalar" são erro, nunca "não existe".
func TestPacoteErro(t *testing.T) {
	ctx, p, boom := context.Background(), testkit.NewPlatform(domain.PlatformLinux), errors.New("quebrou")
	p.Fail("Package", boom)
	if _, err := pkg.NewObserver(host.ReadPorts{Platform: p.ReadOnly()}).Observe(ctx, acl()); !errors.Is(err, boom) {
		t.Errorf("Observe: %v", err)
	}
	applier := pkg.NewApplier(host.Ports{Platform: p})
	p.Fail("InstallPackage", boom)
	if err := applier.Apply(ctx, domain.Action{Effect: domain.EffectCreate, Resource: acl()}); !errors.Is(err, boom) {
		t.Errorf("create: %v", err)
	}
	for _, e := range []domain.Effect{domain.EffectStart, domain.EffectRewrite, domain.EffectDestructive} {
		if err := applier.Apply(ctx, domain.Action{Effect: e, Resource: acl()}); err == nil {
			t.Errorf("%s: sem erro", e)
		}
	}
	if st, err := p.Package(ctx, "acl"); err != nil || st.Installed {
		t.Errorf("efeito recusado instalou: %+v %v", st, err)
	}
}

// O package não tem atributo: pedido com um é erro, sem instalar.
func TestPacoteComAtributo(t *testing.T) {
	ctx, p := context.Background(), testkit.NewPlatform(domain.PlatformLinux)
	want := acl()
	want.Spec = map[string]string{"version": "1"}
	_, err := pkg.NewObserver(host.ReadPorts{Platform: p.ReadOnly()}).Observe(ctx, want)
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Errorf("Observe: %v", err)
	}
	err = pkg.NewApplier(host.Ports{Platform: p}).Apply(ctx, domain.Action{Effect: domain.EffectCreate, Resource: want})
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Errorf("create: %v", err)
	}
	if st, err := p.Package(ctx, "acl"); err != nil || st.Installed {
		t.Errorf("o pedido recusado instalou: %+v %v", st, err)
	}
}
