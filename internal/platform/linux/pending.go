package linux

import (
	"context"
	"errors"

	"github.com/henryavila/dev-stack/internal/host"
)

// errPending é a resposta das áreas de site, CA, hosts e travessia.
func errPending() error {
	return errors.New("ainda não implementado (M1-22)")
}

func (r *reader) Site(context.Context, string) (host.SiteState, error) {
	return host.SiteState{}, errPending()
}

// SitePaths não tem erro para devolver: vazio, como para um id inválido.
func (r *reader) SitePaths(string) (cert, key string) { return "", "" }

func (r *reader) CATrusted(context.Context, []byte) (bool, error) { return false, errPending() }

func (r *reader) Hosts(context.Context) ([]string, error) { return nil, errPending() }

func (r *reader) CanTraverse(context.Context, string) (bool, error) { return false, errPending() }

func (p *platform) WriteSite(context.Context, string, host.SiteFiles) error { return errPending() }

func (p *platform) RemoveSite(context.Context, string) error { return errPending() }

func (p *platform) TrustCA(context.Context, []byte) error { return errPending() }

func (p *platform) UntrustCA(context.Context, []byte) error { return errPending() }

func (p *platform) EditHosts(context.Context, []string, []string) error { return errPending() }

func (p *platform) AllowTraverse(context.Context, string) error { return errPending() }
