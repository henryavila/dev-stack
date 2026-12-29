package domain_test

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestOrigin(t *testing.T) {
	if domain.OriginCreated != "created" || domain.OriginAdopted != "adopted" {
		t.Errorf("valores = %q e %q, quer created e adopted", domain.OriginCreated, domain.OriginAdopted)
	}
	for _, o := range []domain.Origin{domain.OriginCreated, domain.OriginAdopted} {
		if !o.Valid() {
			t.Errorf("%q é inválido", o)
		}
	}
	checkInvalid(t, domain.Origin.Valid, "removed")
}
