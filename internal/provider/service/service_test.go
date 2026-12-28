package service_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider/service"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// redis é o pedido; o fake instala o 8.0.5.
func redis(min, below string) domain.Resource {
	spec := map[string]string{domain.SpecRun: "started"}
	if min != "" {
		spec[domain.SpecMin] = min
	}
	if below != "" {
		spec[domain.SpecBelow] = below
	}
	return domain.Resource{Kind: domain.KindService, ID: "redis", Spec: spec}
}

func apply(p host.Platform, e domain.Effect, r domain.Resource) error {
	return service.NewApplier(host.Ports{Platform: p}).Apply(context.Background(), domain.Action{Effect: e, Resource: r})
}

func observe(p *testkit.Platform, r domain.Resource) (domain.State, error) {
	return service.NewObserver(host.ReadPorts{Platform: p.ReadOnly()}).Observe(context.Background(), r)
}

// installed é o redis 8.0.5, de pé ou parado.
func installed(t *testing.T, up bool) *testkit.Platform {
	t.Helper()
	ctx, p := context.Background(), testkit.NewPlatform(domain.PlatformLinux)
	if err := p.InstallService(ctx, "redis"); err != nil {
		t.Fatal(err)
	}
	if !up {
		if err := p.RemoveService(ctx, "redis"); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// O Observe responde nos termos do pedido (ADR 0026, item 5).
func TestServicoObserve(t *testing.T) {
	cases := []struct {
		name string
		up   bool
		want domain.Resource
		spec map[string]string
	}{
		{"na faixa", true, redis("8", "9"), redis("8", "9").Spec},
		{"lado aberto", true, redis("", ""), redis("", "").Spec},
		{"parado", false, redis("8", "9"), map[string]string{domain.SpecMin: "8", domain.SpecBelow: "9"}},
		{"acima", true, redis("", "8"), map[string]string{"version": "8.0.5", domain.SpecRun: "started"}},
		{"abaixo e parado", false, redis("9", ""), map[string]string{"version": "8.0.5"}},
	}
	for _, c := range cases {
		st, err := observe(installed(t, c.up), c.want)
		if err != nil || !st.Exists || !maps.Equal(st.Spec, c.spec) {
			t.Errorf("%s: %+v, %v; quer %v", c.name, st, err, c.spec)
		}
	}
	st, err := observe(testkit.NewPlatform(domain.PlatformLinux), redis("8", "9"))
	if err != nil || st.Exists || len(st.Spec) != 0 {
		t.Errorf("ausente: %+v, %v", st, err)
	}
}

func TestServicoCreate(t *testing.T) {
	p := testkit.NewPlatform(domain.PlatformLinux)
	err := apply(p, domain.EffectCreate, redis("9", ""))
	if err == nil || !strings.Contains(err.Error(), ">=9") || !strings.Contains(err.Error(), "8.0.5") {
		t.Errorf("candidata fora da faixa: %v", err)
	}
	if st, _ := p.Service(context.Background(), "redis"); st.Installed {
		t.Error("a recusa instalou")
	}
	for range 2 {
		if err := apply(p, domain.EffectCreate, redis("8", "9")); err != nil {
			t.Fatal(err)
		}
	}
	if st, _ := p.Service(context.Background(), "redis"); !st.Installed || !st.Enabled || !st.Active {
		t.Errorf("create não subiu: %+v", st)
	}
}

func TestServicoStart(t *testing.T) {
	p := installed(t, false)
	for range 2 {
		if err := apply(p, domain.EffectStart, redis("8", "9")); err != nil {
			t.Fatal(err)
		}
	}
	if st, _ := p.Service(context.Background(), "redis"); !st.Enabled || !st.Active {
		t.Errorf("start não subiu: %+v", st)
	}
}

func TestServicoRewrite(t *testing.T) {
	p := installed(t, false)
	err := apply(p, domain.EffectRewrite, redis("9", ""))
	const want = "a versão instalada (8.0.5) está fora da faixa; o devstack não migra versão"
	if err == nil || !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), ">=9") {
		t.Errorf("rewrite: %v", err)
	}
	if st, _ := p.Service(context.Background(), "redis"); st.Active {
		t.Error("o rewrite recusado mexeu no serviço")
	}
}

// fixed responde sempre o mesmo estado e não aplica nada.
type fixed struct {
	host.Platform
	state host.ServiceState
}

func (f fixed) Service(context.Context, string) (host.ServiceState, error) { return f.state, nil }

// Versão que não se lê é erro, nunca "fora da faixa" nem "dentro".
func TestServicoVersaoIlegivel(t *testing.T) {
	for name, st := range map[string]host.ServiceState{
		"sem candidata":      {},
		"candidata ilegível": {Candidate: "x"},
		"instalada ilegível": {Installed: true, Version: "x"},
	} {
		err := apply(fixed{state: st}, domain.EffectCreate, redis("", ""))
		if err == nil || !strings.Contains(err.Error(), "redis") {
			t.Errorf("%s: %v", name, err)
		}
	}
	p := fixed{state: host.ServiceState{Installed: true, Version: "x"}}
	ro := host.ReadPorts{Platform: p}
	if _, err := service.NewObserver(ro).Observe(context.Background(), redis("8", "")); err == nil {
		t.Error("Observe aceitou a versão ilegível")
	}
}

func TestServicoErro(t *testing.T) {
	boom := errors.New("quebrou")
	p := installed(t, false)
	p.Fail("Service", boom)
	if _, err := observe(p, redis("8", "9")); !errors.Is(err, boom) {
		t.Errorf("Observe: %v", err)
	}
	for _, c := range []struct {
		method string
		effect domain.Effect
	}{
		{"Service", domain.EffectCreate},
		{"InstallService", domain.EffectCreate},
		{"StartService", domain.EffectStart},
		{"Service", domain.EffectRewrite},
		{"RemoveService", domain.EffectDestructive},
	} {
		p.Fail(c.method, boom)
		if err := apply(p, c.effect, redis("8", "9")); !errors.Is(err, boom) {
			t.Errorf("%s com %s falhando: %v", c.effect, c.method, err)
		}
	}
	if err := apply(p, *new(domain.Effect), redis("8", "9")); err == nil {
		t.Error("efeito desconhecido sem erro")
	}
}
