package app_test

import (
	"context"
	"errors"
	"maps"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
)

// machine é o provider de mentira de todos os tipos: um mapa do que há no
// host, com um gancho por chamada.
type machine struct {
	has       map[domain.Ref]domain.State
	calls     []string // "observe tool/node"
	onObserve func(ctx context.Context, r domain.Ref) error
}

func newMachine() *machine { return &machine{has: map[domain.Ref]domain.State{}} }

func (m *machine) set(r domain.Resource) {
	m.has[r.Ref()] = domain.State{Exists: true, Spec: maps.Clone(r.Spec)}
}

// machineObserver não tem Apply: é o que o check recebe.
type machineObserver struct{ m *machine }

func (o machineObserver) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	o.m.calls = append(o.m.calls, "observe "+r.Ref().String())
	if o.m.onObserve != nil {
		if err := o.m.onObserve(ctx, r.Ref()); err != nil {
			return domain.State{}, err
		}
	}
	return o.m.has[r.Ref()], nil
}

func (m *machine) observers() map[domain.ResourceKind]provider.Observer {
	out := map[domain.ResourceKind]provider.Observer{}
	for _, k := range domain.ResourceKinds() {
		out[k] = machineObserver{m}
	}
	return out
}

// failAt devolve um gancho que falha no recurso dado.
func failAt(id, message string) func(context.Context, domain.Ref) error {
	return func(_ context.Context, r domain.Ref) error {
		if r.String() == id {
			return errors.New(message)
		}
		return nil
	}
}

func tool(id string) domain.Resource {
	return domain.Resource{Kind: domain.KindTool, ID: id, Spec: map[string]string{
		domain.SpecMin: "22", domain.SpecBelow: "23",
	}}
}

func pkg(id string) domain.Resource { return domain.Resource{Kind: domain.KindPackage, ID: id} }

func runCheck(ctx context.Context, d app.ReadDeps, in app.CheckInput) []domain.Item {
	return items(func(emit func(domain.Event)) { app.Check(ctx, d, in, emit) })
}
