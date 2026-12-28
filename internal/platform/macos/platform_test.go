package macos

import (
	"context"
	"errors"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

func TestTudoSemSuporte(t *testing.T) {
	ctx, p := context.Background(), New()
	second := func(_ any, err error) error { return err }
	for name, err := range map[string]error{
		"Package":         second(p.Package(ctx, "acl")),
		"Service":         second(p.Service(ctx, "nginx")),
		"Site":            second(p.Site(ctx, "a.test")),
		"CATrusted":       second(p.CATrusted(ctx, nil)),
		"Hosts":           second(p.Hosts(ctx)),
		"CanTraverse":     second(p.CanTraverse(ctx, "/")),
		"RefreshPackages": p.RefreshPackages(ctx),
		"InstallPackage":  p.InstallPackage(ctx, "acl"),
		"InstallService":  p.InstallService(ctx, "nginx"),
		"StartService":    p.StartService(ctx, "nginx"),
		"RemoveService":   p.RemoveService(ctx, "nginx"),
		"WriteSite":       p.WriteSite(ctx, "a.test", host.SiteFiles{}),
		"RemoveSite":      p.RemoveSite(ctx, "a.test"),
		"TrustCA":         p.TrustCA(ctx, nil),
		"UntrustCA":       p.UntrustCA(ctx, nil),
		"EditHosts":       p.EditHosts(ctx, nil, nil),
		"AllowTraverse":   p.AllowTraverse(ctx, "/"),
	} {
		if !errors.Is(err, domain.ErrUnsupportedPlatform) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if cert, key := p.SitePaths("a.test"); p.ID() != domain.PlatformMacOS || cert != "" || key != "" {
		t.Errorf("%q %q %q", p.ID(), cert, key)
	}
}
