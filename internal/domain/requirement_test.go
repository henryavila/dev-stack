package domain_test

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestRequirement(t *testing.T) {
	r := domain.Requirement{
		Resource: domain.Resource{Kind: domain.KindService, ID: "redis"},
		By:       "fixture-a",
		Key:      "services.redis",
	}
	if r.Resource.Ref().String() != "service/redis" || r.By != "fixture-a" || r.Key != "services.redis" {
		t.Errorf("pedido = %+v", r)
	}
	// As chaves de Spec que o resolve e o plan tratam à parte (ADR 0026).
	keys := [3]string{domain.SpecMin, domain.SpecBelow, domain.SpecRun}
	if want := [3]string{"min", "below", "run"}; keys != want {
		t.Errorf("chaves = %q, quer %q", keys, want)
	}
}
