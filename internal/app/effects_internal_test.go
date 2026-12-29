package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/state"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func TestEfeitosPorComando(t *testing.T) {
	type allowed struct{ read, create, start, rewrite, destructive bool }
	cases := []struct {
		command domain.Command
		want    allowed
	}{
		{domain.CommandInstall, allowed{read: true, create: true, start: true, rewrite: true, destructive: false}},
		{domain.CommandCheck, allowed{read: true}},
		{domain.CommandValidate, allowed{}},
	}
	for _, c := range cases {
		may := func(e domain.Effect) bool {
			return allow(c.command, domain.Action{Effect: e, Resource: domain.Resource{Kind: domain.KindFile, ID: "x"}}) == nil
		}
		got := allowed{
			may(domain.EffectRead), may(domain.EffectCreate), may(domain.EffectStart),
			may(domain.EffectRewrite), may(domain.EffectDestructive),
		}
		if got != c.want {
			t.Errorf("%s: %+v, quer %+v", c.command, got, c.want)
		}
	}
	var zero domain.Action
	if err := allow(domain.CommandInstall, zero); !errors.Is(err, domain.ErrInvalidEffect) {
		t.Errorf("efeito zero: %v", err)
	}
}

type applierFunc func(domain.Action) error

func (f applierFunc) Apply(_ context.Context, a domain.Action) error { return f(a) }

// O plan nunca devolve destructive; se devolver, nada é aplicado nem gravado.
func TestInstallRecusaEfeitoForaDoConjunto(t *testing.T) {
	disk := testkit.NewFS()
	store := state.New("/state/devstack", disk, testkit.NewLock(), testkit.NewClock(time.Unix(1, 0)))
	session, err := store.Lock(context.Background(), domain.CommandInstall)
	if err != nil {
		t.Fatal(err)
	}
	in := installer{session: session, d: Deps{Appliers: map[domain.ResourceKind]provider.Applier{
		domain.KindFile: applierFunc(func(a domain.Action) error {
			t.Errorf("aplicou %+v", a)
			return nil
		}),
	}}}
	a := domain.Action{Effect: domain.EffectDestructive, Resource: domain.Resource{Kind: domain.KindFile, ID: "x"}}
	if it := in.apply(context.Background(), a); it.State != domain.ItemFail || !strings.Contains(it.Detail, "destructive") {
		t.Errorf("item = %+v", it)
	}
	if _, err := disk.Stat("/state/devstack/journal.json"); err == nil {
		t.Error("a ação recusada entrou no journal")
	}
}

// Um id ou valor com quebra de linha não forja uma linha do plano.
func TestPlanoUmaLinhaPorAcao(t *testing.T) {
	evil := domain.Resource{Kind: domain.KindSite, ID: "a\nok tudo", Spec: map[string]string{"root": "/p\ncreate package/x"}}
	node := domain.Resource{Kind: domain.KindTool, ID: "node", Spec: map[string]string{"min": "22"}}
	p := domain.Plan{Actions: []domain.Action{
		{Effect: domain.EffectCreate, Resource: evil}, {Effect: domain.EffectRewrite, Resource: node},
	}}
	it := planItem(p, map[domain.Ref]domain.State{node.Ref(): {Exists: true, Spec: map[string]string{"version": "20\n1"}}})
	want := `create "site/a\nok tudo": pedido: root="/p\ncreate package/x"; não existe` + "\n" +
		`rewrite tool/node: pedido: min="22"; no host: version="20\n1"`
	if it.Detail != want {
		t.Errorf("plano = %q, quer %q", it.Detail, want)
	}
}
