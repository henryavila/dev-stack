package plan_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/plan"
)

type spec = map[string]string

func res(kind domain.ResourceKind, id string) domain.Resource {
	return domain.Resource{Kind: kind, ID: id}
}

func TestOrder(t *testing.T) {
	// Um recurso de cada tipo do vocabulário: tipo novo sem posto muda a
	// lista e derruba o teste.
	var in []domain.Resource
	for _, k := range domain.ResourceKinds() {
		in = append(in, res(k, "b"), res(k, "a"))
	}
	ranked := []domain.ResourceKind{
		domain.KindPackage, domain.KindCA, domain.KindTool, domain.KindPHP,
		domain.KindService, domain.KindVaultItem, domain.KindFile,
		domain.KindSite, domain.KindWorker, domain.KindStep,
	}
	var want []domain.Resource
	for _, k := range ranked {
		want = append(want, res(k, "a"), res(k, "b"))
	}
	before := slices.Clone(in)
	if got := plan.Order(in); !reflect.DeepEqual(got, want) {
		t.Errorf("Order = %v, quero %v", got, want)
	}
	if !reflect.DeepEqual(in, before) {
		t.Errorf("Order mudou a entrada: %v", in)
	}
}

func TestFor(t *testing.T) {
	want := domain.Resource{Kind: domain.KindService, ID: "redis", Spec: spec{
		domain.SpecRun: "started", domain.SpecMin: "7", "extra": "",
	}}
	seen := func(run, low string, more ...string) domain.State {
		s := spec{domain.SpecRun: run, domain.SpecMin: low, "extra": ""}
		for _, k := range more {
			s[k] = "x"
		}
		return domain.State{Exists: true, Spec: s}
	}
	for name, c := range map[string]struct {
		got    domain.State
		effect domain.Effect // ausente: nada a fazer
	}{
		"não existe":              {got: domain.State{}, effect: domain.EffectCreate},
		"não existe, mas igual":   {got: domain.State{Spec: want.Spec}, effect: domain.EffectCreate},
		"igual":                   {got: seen("started", "7")},
		"chave a mais no visto":   {got: seen("started", "7", "version")},
		"só run":                  {got: seen("stopped", "7"), effect: domain.EffectStart},
		"só run, ausente":         {got: domain.State{Exists: true, Spec: spec{domain.SpecMin: "7", "extra": ""}}, effect: domain.EffectStart},
		"outra chave":             {got: seen("started", "6"), effect: domain.EffectRewrite},
		"run e outra":             {got: seen("stopped", "6"), effect: domain.EffectRewrite},
		"chave vazia que falta":   {got: domain.State{Exists: true, Spec: spec{domain.SpecRun: "started", domain.SpecMin: "7"}}, effect: domain.EffectRewrite},
		"existe sem nada à vista": {got: domain.State{Exists: true}, effect: domain.EffectRewrite},
	} {
		t.Run(name, func(t *testing.T) {
			var action domain.Action
			if c.effect.Valid() {
				action = domain.Action{Effect: c.effect, Resource: want}
			}
			// repete: a ordem de um mapa muda a cada volta.
			for range 20 {
				got, ok := plan.For(want, c.got)
				if ok != c.effect.Valid() || !reflect.DeepEqual(got, action) {
					t.Fatalf("For = %v, %v; quero %v", got, ok, action)
				}
			}
		})
	}
}

func TestBuild(t *testing.T) {
	done := res(domain.KindPackage, "acl")
	ca := res(domain.KindCA, "local")
	site := res(domain.KindSite, "a.test")
	in := []domain.Resource{site, done, ca}
	seen := map[domain.Ref]domain.State{done.Ref(): {Exists: true}, ca.Ref(): {}, site.Ref(): {}}

	got, err := plan.Build(in, seen)
	want := domain.Plan{Actions: []domain.Action{
		{Effect: domain.EffectCreate, Resource: ca},
		{Effect: domain.EffectCreate, Resource: site},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Build = %v, %v; quero %v", got, err, want)
	}

	delete(seen, done.Ref())
	got, err = plan.Build(in, seen)
	if err == nil || !strings.Contains(err.Error(), "package/acl") || got.Actions != nil {
		t.Errorf("Build sem estado = %v, %v; quero erro com package/acl e plano vazio", got, err)
	}
}
