package main

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// samples é o exemplo de cada tipo com provider, com o que o harness precisa
// além das três funções dele.
func samples() map[domain.ResourceKind]testkit.Case {
	return map[domain.ResourceKind]testkit.Case{
		domain.KindPackage: {Sample: domain.Resource{Kind: domain.KindPackage, ID: "acl"}},
		domain.KindService: {
			Sample: domain.Resource{Kind: domain.KindService, ID: "redis", Spec: map[string]string{
				domain.SpecMin: "8", domain.SpecBelow: "9", domain.SpecRun: "started",
			}},
			// O sistema novo, em que a candidata só aparece com as listas atualizadas.
			Prepare: func(_ context.Context, rw host.Ports) error {
				rw.Platform.(*testkit.Platform).StaleLists()
				return nil
			},
			Repairs: []testkit.Repair{{
				Effect: domain.EffectStart,
				Break:  func(ctx context.Context, rw host.Ports) error { return rw.Platform.RemoveService(ctx, "redis") },
				Check: func(ctx context.Context, ro host.ReadPorts) error {
					st, err := ro.Platform.Service(ctx, "redis")
					if err == nil && (!st.Enabled || !st.Active) {
						err = errors.New("parado")
					}
					return err
				},
			}},
		},
		domain.KindCA:   {Sample: localCA()},
		domain.KindSite: siteCase(),
		domain.KindTool: toolCase(),

		domain.KindVaultItem: vaultCase(),
	}
}

// pending são os tipos sem provider. Só encolhe: o tipo que ganha provider sai daqui (ADR 0023, escolha 3).
func pending() []domain.ResourceKind {
	return []domain.ResourceKind{
		domain.KindPHP, domain.KindWorker, domain.KindFile, domain.KindStep,
	}
}

// casesFrom converte o registro em casos do harness; provider sem exemplo é erro.
func casesFrom(fs []factory, ex map[domain.ResourceKind]testkit.Case) ([]testkit.Case, error) {
	cases := make([]testkit.Case, 0, len(fs))
	for _, f := range fs {
		k := f.describe().Kind
		c, ok := ex[k]
		if !ok {
			return nil, fmt.Errorf("provider %q sem recurso de exemplo em samples()", k)
		}
		c.Describe, c.NewObserver, c.NewApplier = f.describe, f.newObserver, f.newApplier
		cases = append(cases, c)
	}
	return cases, nil
}

func TestContract(t *testing.T) {
	cases, err := casesFrom(providers(), samples())
	if err != nil {
		t.Fatal(err)
	}
	testkit.Contract(t, cases, pending())
}

func TestContractSemExemplo(t *testing.T) {
	var fake factory
	fake.describe = func() provider.Descriptor {
		return provider.Descriptor{Kind: domain.KindFile, Removal: domain.RemovalNever}
	}
	if _, err := casesFrom([]factory{fake}, samples()); err == nil {
		t.Error("casesFrom aceitou provider sem exemplo em samples()")
	}
}
