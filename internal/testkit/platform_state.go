package testkit

import (
	"bytes"
	"context"
	"maps"
	"reflect"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// platformState é o que muda no host pela porta Platform, um mapa por área. A
// chave ausente é o recurso ausente.
type platformState struct {
	packages map[string]string // nome -> versão
	running  map[string]bool   // serviço habilitado e de pé
	sites    map[string]host.SiteFiles
	ca       []byte // o certificado, em DER; nil: nenhuma
	hosts    map[string]bool
	open     map[string]bool // pasta que o servidor web atravessa
	stale    bool            // as listas de pacotes estão vazias
}

func newPlatformState() platformState {
	return platformState{
		packages: map[string]string{}, running: map[string]bool{}, sites: map[string]host.SiteFiles{},
		hosts: map[string]bool{}, open: map[string]bool{},
	}
}

func cloneFiles(f host.SiteFiles) host.SiteFiles {
	return host.SiteFiles{
		Conf: bytes.Clone(f.Conf), CertPEM: bytes.Clone(f.CertPEM), KeyPEM: bytes.Clone(f.KeyPEM),
	}
}

func (s platformState) clone() platformState {
	out := platformState{
		packages: maps.Clone(s.packages), running: maps.Clone(s.running), sites: map[string]host.SiteFiles{},
		ca: bytes.Clone(s.ca), hosts: maps.Clone(s.hosts), open: maps.Clone(s.open),
		stale: s.stale,
	}
	for id, f := range s.sites {
		out.sites[id] = cloneFiles(f)
	}
	return out
}

func (s platformState) equal(o platformState) bool {
	return reflect.DeepEqual(s, o)
}

func (p *Platform) snapshot() platformState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state.clone()
}

// ReadOnly devolve a porta de leitura sobre o mesmo estado. O tipo dela não tem
// método de escrita: não vira host.Platform por conversão.
func (p *Platform) ReadOnly() host.ReadPlatform {
	return readPlatform{p: p}
}

type readPlatform struct {
	p *Platform
}

func (r readPlatform) ID() domain.PlatformID { return r.p.ID() }

func (r readPlatform) Package(ctx context.Context, name string) (host.PackageState, error) {
	return r.p.Package(ctx, name)
}

func (r readPlatform) Service(ctx context.Context, id string) (host.ServiceState, error) {
	return r.p.Service(ctx, id)
}

func (r readPlatform) Site(ctx context.Context, id string) (host.SiteState, error) {
	return r.p.Site(ctx, id)
}

func (r readPlatform) SitePaths(id string) (cert, key string) { return r.p.SitePaths(id) }

func (r readPlatform) CATrusted(ctx context.Context, certPEM []byte) (bool, error) {
	return r.p.CATrusted(ctx, certPEM)
}

func (r readPlatform) Hosts(ctx context.Context) ([]string, error) { return r.p.Hosts(ctx) }

func (r readPlatform) CanTraverse(ctx context.Context, dir string) (bool, error) {
	return r.p.CanTraverse(ctx, dir)
}
