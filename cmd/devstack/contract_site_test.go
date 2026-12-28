package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider/ca"
	"github.com/henryavila/dev-stack/internal/provider/site"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func localCA() domain.Resource { return domain.Resource{Kind: domain.KindCA, ID: "local"} }

// siteCase é o site de um projeto na pasta pessoal do host do harness.
func siteCase() testkit.Case {
	const id = "a.test"
	const root = "/home/pessoa/app/public"
	sample := domain.Resource{Kind: domain.KindSite, ID: id, Spec: map[string]string{
		"domain": id, "aliases": "www.a.test", "root": root, "template": "static", "https": "redirect",
	}}
	asAsked := func(ctx context.Context, ro host.ReadPorts) error {
		st, err := site.NewObserver(ro).Observe(ctx, sample)
		if err == nil && !maps.Equal(st.Spec, sample.Spec) {
			err = fmt.Errorf("o site não está como o pedido: %v", st.Spec)
		}
		return err
	}
	var repairs []testkit.Repair
	for _, spoil := range []func(ctx context.Context, rw host.Ports) error{
		func(ctx context.Context, rw host.Ports) error {
			return rw.Platform.WriteSite(ctx, id, host.SiteFiles{Conf: []byte("server { listen 80; }")})
		},
		func(_ context.Context, rw host.Ports) error { // faltam 17 dias
			rw.Clock.(*testkit.Clock).Advance(380 * 24 * time.Hour)
			return nil
		},
		func(ctx context.Context, rw host.Ports) error { // outra CA
			return errors.Join(onCA(ctx, rw, domain.EffectDestructive), onCA(ctx, rw, domain.EffectCreate))
		},
		func(ctx context.Context, rw host.Ports) error { return rw.Platform.EditHosts(ctx, nil, []string{id}) },
	} {
		repairs = append(repairs, testkit.Repair{Effect: domain.EffectRewrite, Break: spoil, Check: asAsked})
	}
	return testkit.Case{
		Sample: sample,
		Prepare: func(ctx context.Context, rw host.Ports) error {
			return errors.Join(rw.FS.MkdirAll(root, 0o755), onCA(ctx, rw, domain.EffectCreate))
		},
		Repairs: repairs,
	}
}

func onCA(ctx context.Context, rw host.Ports, e domain.Effect) error {
	return ca.NewApplier(rw).Apply(ctx, domain.Action{Effect: e, Resource: localCA()})
}
