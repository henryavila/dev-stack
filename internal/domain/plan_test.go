package domain_test

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestPlan(t *testing.T) {
	a := domain.Action{Effect: domain.EffectCreate, Resource: domain.Resource{Kind: domain.KindPackage, ID: "acl"}}
	p := domain.Plan{Actions: []domain.Action{a}}
	if len(p.Actions) != 1 || p.Actions[0].Resource.Ref().String() != "package/acl" {
		t.Errorf("plano = %+v", p)
	}
}
