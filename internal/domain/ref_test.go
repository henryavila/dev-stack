package domain_test

import (
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

func TestRef(t *testing.T) {
	r := domain.Resource{Kind: domain.KindService, ID: "redis", Spec: map[string]string{"a": "b"}}
	want := domain.Ref{Kind: domain.KindService, ID: "redis"}
	if got := r.Ref(); got != want {
		t.Errorf("Ref() = %+v, quer %+v", got, want)
	}
	if got := r.Ref().String(); got != "service/redis" {
		t.Errorf("String() = %q, quer service/redis", got)
	}
}
