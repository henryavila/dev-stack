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

func (f fixed) RefreshPackages(context.Context) error { return nil }

// renewed é o host em que as listas novas trazem outra candidata.
type renewed struct {
	host.Platform
	candidate, fresh string
	installed        bool
}

func (r *renewed) Service(context.Context, string) (host.ServiceState, error) {
	return host.ServiceState{Candidate: r.candidate}, nil
}

func (r *renewed) RefreshPackages(context.Context) error {
	r.candidate = r.fresh
	return nil
}

func (r *renewed) InstallService(context.Context, string) error {
	r.installed = true
	return nil
}

// Quem decide é a candidata das listas novas, não a que estava no host.
func TestServicoListasNovas(t *testing.T) {
	for _, c := range []struct {
		name, before, after, refusal string
	}{
		{"vazia e depois na faixa", "", "8.0.5", ""},
		{"velha e depois na faixa", "7.0.15", "8.0.5", ""},
		{"na faixa e depois fora", "8.0.5", "9.0.1", "9.0.1"},
		{"vazia outra vez", "", "", "o repositório do sistema não tem o pacote"},
	} {
		p := &renewed{candidate: c.before, fresh: c.after}
		err := apply(p, domain.EffectCreate, redis("8", "9"))
		if refused := err != nil; refused != (c.refusal != "") || p.installed == refused ||
			refused && !strings.Contains(err.Error(), c.refusal) {
			t.Errorf("%s: instalou %v, %v; quer a recusa %q", c.name, p.installed, err, c.refusal)
		}
	}
}

// Num sistema novo as listas estão vazias: observar não é erro nem as atualiza,
// e o create as atualiza uma vez. Com o serviço instalado, não há o que baixar.
func TestServicoListasVazias(t *testing.T) {
	p := testkit.NewPlatform(domain.PlatformLinux)
	p.StaleLists()
	if st, err := observe(p, redis("8", "9")); err != nil || st.Exists || p.Refreshes() != 0 {
		t.Errorf("Observe: %+v, %v, %d atualizações", st, err, p.Refreshes())
	}
	boom := errors.New("sem rede")
	p.Fail("RefreshPackages", boom)
	if err := apply(p, domain.EffectCreate, redis("8", "9")); !errors.Is(err, boom) {
		t.Errorf("create sem rede: %v", err)
	}
	if st, _ := p.Service(context.Background(), "redis"); st.Installed {
		t.Error("instalou sem as listas novas")
	}
	before := p.Refreshes()
	for range 2 {
		if err := apply(p, domain.EffectCreate, redis("8", "9")); err != nil {
			t.Fatal(err)
		}
	}
	if got := p.Refreshes() - before; got != 1 {
		t.Errorf("%d atualizações em dois create, quer 1", got)
	}
}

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

// with é o pedido de redis com um atributo a mais.
func with(r domain.Resource, key, value string) domain.Resource {
	r.Spec[key] = value
	return r
}

// A versão exata vale como a faixa: o pedido volta quando ela bate.
func TestServicoVersaoExata(t *testing.T) {
	exact := func(v string) domain.Resource { return with(redis("", ""), "version", v) }
	for asked, seen := range map[string]string{"8.0.5": "8.0.5", "8.0.4": "8.0.5"} {
		st, err := observe(installed(t, true), exact(asked))
		if err != nil || !maps.Equal(st.Spec, exact(seen).Spec) {
			t.Errorf("pedida %s: %+v, %v", asked, st, err)
		}
	}
	p := testkit.NewPlatform(domain.PlatformLinux)
	if err := apply(p, domain.EffectCreate, exact("8.0.4")); err == nil || !strings.Contains(err.Error(), "=8.0.4") {
		t.Errorf("create de outra versão: %v", err)
	}
	if err := apply(p, domain.EffectCreate, exact("8.0.5")); err != nil {
		t.Errorf("create da versão exata: %v", err)
	}
}

// O que o provider não sabe conferir é erro, antes de tocar na plataforma.
func TestServicoPedidoDesconhecido(t *testing.T) {
	for key, value := range map[string]string{"porta": "1", domain.SpecRun: "stopped", "version": "x"} {
		p, want := installed(t, false), with(redis("8", "9"), key, value)
		if _, err := observe(p, want); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("Observe com %s=%s: %v", key, value, err)
		}
		for _, e := range []domain.Effect{domain.EffectCreate, domain.EffectStart, domain.EffectDestructive} {
			if err := apply(p, e, want); err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("%s com %s=%s: %v", e, key, value, err)
			}
		}
		if st, _ := p.Service(context.Background(), "redis"); st.Active {
			t.Errorf("%s=%s: o pedido recusado subiu o serviço", key, value)
		}
	}
}

// O Observe não muda o pedido que recebeu.
func TestServicoObserveNaoMudaOPedido(t *testing.T) {
	for _, want := range []domain.Resource{redis("9", ""), redis("8", "9")} {
		before := maps.Clone(want.Spec)
		if _, err := observe(installed(t, false), want); err != nil || !maps.Equal(want.Spec, before) {
			t.Errorf("pedido = %v, era %v (%v)", want.Spec, before, err)
		}
	}
}
