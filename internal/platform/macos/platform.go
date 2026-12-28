// Package macos é o adaptador do Mac, que ainda não é suportado: toda operação
// devolve domain.ErrUnsupportedPlatform (ADR 0009; ADR 0029, item 10).
package macos

import (
	"context"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

type platform struct{}

var _ host.Platform = (*platform)(nil)

func New() host.Platform { return &platform{} }

func (*platform) ID() domain.PlatformID { return domain.PlatformMacOS }

func (*platform) Package(context.Context, string) (host.PackageState, error) {
	return host.PackageState{}, domain.ErrUnsupportedPlatform
}

func (*platform) Service(context.Context, string) (host.ServiceState, error) {
	return host.ServiceState{}, domain.ErrUnsupportedPlatform
}

func (*platform) Site(context.Context, string) (host.SiteState, error) {
	return host.SiteState{}, domain.ErrUnsupportedPlatform
}

// SitePaths não tem como dar erro: nenhum caminho.
func (*platform) SitePaths(string) (cert, key string) { return "", "" }

func (*platform) CATrusted(context.Context, []byte) (bool, error) {
	return false, domain.ErrUnsupportedPlatform
}

func (*platform) Hosts(context.Context) ([]string, error) { return nil, domain.ErrUnsupportedPlatform }

func (*platform) CanTraverse(context.Context, string) (bool, error) {
	return false, domain.ErrUnsupportedPlatform
}

func (*platform) RefreshPackages(context.Context) error { return domain.ErrUnsupportedPlatform }

func (*platform) InstallPackage(context.Context, string) error { return domain.ErrUnsupportedPlatform }

func (*platform) InstallService(context.Context, string) error { return domain.ErrUnsupportedPlatform }

func (*platform) StartService(context.Context, string) error { return domain.ErrUnsupportedPlatform }

func (*platform) RemoveService(context.Context, string) error { return domain.ErrUnsupportedPlatform }

func (*platform) WriteSite(context.Context, string, host.SiteFiles) error {
	return domain.ErrUnsupportedPlatform
}

func (*platform) RemoveSite(context.Context, string) error { return domain.ErrUnsupportedPlatform }

func (*platform) TrustCA(context.Context, []byte) error { return domain.ErrUnsupportedPlatform }

func (*platform) UntrustCA(context.Context, []byte) error { return domain.ErrUnsupportedPlatform }

func (*platform) EditHosts(context.Context, []string, []string) error {
	return domain.ErrUnsupportedPlatform
}

func (*platform) AllowTraverse(context.Context, string) error { return domain.ErrUnsupportedPlatform }
