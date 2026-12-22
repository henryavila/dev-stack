package main

import (
	"fmt"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// samples é a tabela de recursos de exemplo, um por tipo com provider. Vazia no D06.
func samples() map[domain.ResourceKind]domain.Resource {
	return map[domain.ResourceKind]domain.Resource{}
}

// pending são os tipos sem provider. Só encolhe: o tipo que ganha provider sai daqui (ADR 0023, escolha 3).
func pending() []domain.ResourceKind {
	return []domain.ResourceKind{
		domain.KindPackage, domain.KindTool, domain.KindPHP, domain.KindService, domain.KindWorker,
		domain.KindSite, domain.KindCA, domain.KindFile, domain.KindVaultItem, domain.KindStep,
	}
}

// casesFrom converte o registro em casos do harness; provider sem exemplo é erro.
func casesFrom(fs []factory, ex map[domain.ResourceKind]domain.Resource) ([]testkit.Case, error) {
	cases := make([]testkit.Case, 0, len(fs))
	for _, f := range fs {
		k := f.describe().Kind
		sample, ok := ex[k]
		if !ok {
			return nil, fmt.Errorf("provider %q sem recurso de exemplo em samples()", k)
		}
		cases = append(cases, testkit.Case{
			Describe:    f.describe,
			NewObserver: f.newObserver,
			NewApplier:  f.newApplier,
			Sample:      sample,
		})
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
