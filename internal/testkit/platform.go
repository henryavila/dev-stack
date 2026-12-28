package testkit

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"sync"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Platform é o fake de host.Platform, em memória, seguro para uso concorrente.
// Imita o adaptador linux do ADR 0028 e recusa o que ele recusa. O id só muda o
// que ID devolve: a plataforma sem suporte se simula com
// Fail(método, domain.ErrUnsupportedPlatform).
//
// O que ele não sabe: se o pacote existe no repositório, se o nginx aceita o
// .conf e se a pasta da travessia existe.
type Platform struct {
	id domain.PlatformID

	mu         sync.Mutex
	state      platformState
	candidates map[string]string // id do serviço -> versão no repositório; "" é nenhuma
	fail       map[string]failure
	calls      []string // métodos chamados, para o harness
	refreshes  int      // chamadas ao RefreshPackages
}

var _ host.Platform = (*Platform)(nil)

// NewPlatform entra em pânico com id inválido. O host começa sem nada.
func NewPlatform(id domain.PlatformID) *Platform {
	if !id.Valid() {
		panic(fmt.Sprintf("testkit: plataforma inválida: %q", id))
	}
	candidates := map[string]string{}
	for service, known := range knownServices() {
		candidates[service] = known.version
	}
	return &Platform{id: id, state: newPlatformState(), candidates: candidates, fail: map[string]failure{}}
}

// failure é o erro de um método, depois de skip usos bons.
type failure struct {
	err  error
	skip int
}

type knownService struct{ pkg, version string }

// knownServices é a tabela fechada do ADR 0028, item 2, com uma versão de
// repositório para cada um.
func knownServices() map[string]knownService {
	return map[string]knownService{
		"redis": {pkg: "redis-server", version: "8.0.5"},
		"nginx": {pkg: "nginx", version: "1.28.0"},
	}
}

// Fail faz o próximo uso do método falhar com err, sem mudar nada; vale também
// pela porta de leitura. Método que não existe ou não devolve erro, e err nulo,
// entram em pânico: o teste acharia que provou a falha.
func (p *Platform) Fail(method string, err error) {
	m, ok := reflect.TypeFor[host.Platform]().MethodByName(method)
	if !ok || m.Type.Out(m.Type.NumOut()-1) != reflect.TypeFor[error]() {
		panic(fmt.Sprintf("testkit: Fail: método sem erro para devolver: %q", method))
	}
	if err == nil {
		panic("testkit: Fail: erro nulo")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fail[method] = failure{err: err}
}

// begin abre toda chamada, já com a trava. A cancelada não gasta o Fail.
func (p *Platform) begin(ctx context.Context, method string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.calls = append(p.calls, method)
	f := p.fail[method]
	if f.skip > 0 {
		f.skip--
		p.fail[method] = f
		return nil
	}
	delete(p.fail, method)
	return f.err
}

func (p *Platform) ID() domain.PlatformID { return p.id }

func (p *Platform) Package(ctx context.Context, name string) (host.PackageState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "Package"), checkPackage(name)); err != nil {
		return host.PackageState{}, err
	}
	version, ok := p.state.packages[name]
	return host.PackageState{Installed: ok, Version: version}, nil
}

// StaleLists deixa vazias as listas de pacotes, como num sistema novo: nenhum
// serviço tem candidata até o RefreshPackages ou uma instalação. Num Case do
// harness, o Prepare a chama: rw.Platform.(*Platform).
func (p *Platform) StaleLists() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state.stale = true
}

// Refreshes conta as chamadas ao RefreshPackages, menos as canceladas.
func (p *Platform) Refreshes() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.refreshes
}

func (p *Platform) RefreshPackages(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ctx.Err() == nil {
		p.refreshes++
	}
	if err := p.begin(ctx, "RefreshPackages"); err != nil {
		return err
	}
	p.state.stale = false
	return nil
}

func (p *Platform) InstallPackage(ctx context.Context, name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "InstallPackage"), checkPackage(name)); err != nil {
		return err
	}
	return p.install(name)
}

// install põe o pacote. O de um serviço, quando entra, já o habilita e sobe
// (ADR 0026, item 7); o que já estava instalado fica como está.
func (p *Platform) install(name string) error {
	if _, ok := p.state.packages[name]; ok {
		return nil
	}
	p.state.stale = false // o real atualiza as listas antes
	version := "1.0"
	for id, known := range knownServices() {
		if known.pkg != name {
			continue
		}
		if version = p.candidates[id]; version == "" {
			return fmt.Errorf("testkit: o pacote %s não tem versão candidata", name)
		}
		p.state.running[id] = true
	}
	p.state.packages[name] = version
	return nil
}

func lookupService(id string) (knownService, error) {
	known, ok := knownServices()[id]
	if !ok {
		return knownService{}, fmt.Errorf("testkit: serviço desconhecido: %q", id)
	}
	return known, nil
}

// Service só dá a candidata do que não está instalado (ADR 0028, item 2).
func (p *Platform) Service(ctx context.Context, id string) (host.ServiceState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	known, err := lookupService(id)
	if err := cmp.Or(p.begin(ctx, "Service"), err); err != nil {
		return host.ServiceState{}, err
	}
	version, ok := p.state.packages[known.pkg]
	if !ok && p.state.stale {
		return host.ServiceState{}, nil
	}
	if !ok {
		return host.ServiceState{Candidate: p.candidates[id]}, nil
	}
	up := p.state.running[id]
	return host.ServiceState{Installed: true, Enabled: up, Active: up, Version: version}, nil
}

func (p *Platform) InstallService(ctx context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	known, err := lookupService(id)
	if err := cmp.Or(p.begin(ctx, "InstallService"), err); err != nil {
		return err
	}
	if err := p.install(known.pkg); err != nil {
		return err
	}
	p.state.running[id] = true
	return nil
}

func (p *Platform) StartService(ctx context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "StartService"), p.installed(id)); err != nil {
		return err
	}
	p.state.running[id] = true
	return nil
}

func (p *Platform) RemoveService(ctx context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "RemoveService"), p.installed(id)); err != nil {
		return err
	}
	delete(p.state.running, id)
	return nil
}

// installed recusa o serviço que não está instalado.
// escolha do executor: o ADR 0028 não diz o que RemoveService faz sem o
// serviço; o systemctl recusa a unit que não existe.
func (p *Platform) installed(id string) error {
	known, err := lookupService(id)
	if err != nil {
		return err
	}
	if _, ok := p.state.packages[known.pkg]; !ok {
		return fmt.Errorf("testkit: o serviço %s não está instalado", id)
	}
	return nil
}

func (p *Platform) Site(ctx context.Context, id string) (host.SiteState, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "Site"), checkDomain(id)); err != nil {
		return host.SiteState{}, err
	}
	f, ok := p.state.sites[id]
	return host.SiteState{Exists: ok, Conf: bytes.Clone(f.Conf), CertPEM: bytes.Clone(f.CertPEM)}, nil
}

// SitePaths dá caminhos vazios para um id que não é domínio.
// escolha do executor: a assinatura do ADR 0028 não tem erro para devolver.
func (p *Platform) SitePaths(id string) (cert, key string) {
	if checkDomain(id) != nil {
		return "", ""
	}
	return "/devstack-fake/sites/" + id + ".crt", "/devstack-fake/sites/" + id + ".key"
}

func (p *Platform) WriteSite(ctx context.Context, id string, f host.SiteFiles) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "WriteSite"), checkDomain(id), checkFiles(f)); err != nil {
		return err
	}
	// O real roda nginx -t e recarrega: sem o nginx de pé, falha.
	if !p.state.running["nginx"] {
		return errors.New("testkit: o nginx não está de pé")
	}
	p.state.sites[id] = cloneFiles(f)
	return nil
}

// RemoveSite não exige que o site exista: a remoção interrompida no meio tem de
// poder repetir.
// escolha do executor: o ADR 0028 não diz, nem se o nginx precisa estar de pé.
func (p *Platform) RemoveSite(ctx context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "RemoveSite"), checkDomain(id)); err != nil {
		return err
	}
	delete(p.state.sites, id)
	return nil
}

func (p *Platform) CATrusted(ctx context.Context, certPEM []byte) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	cert, err := checkCA(certPEM)
	if err := cmp.Or(p.begin(ctx, "CATrusted"), err); err != nil {
		return false, err
	}
	return bytes.Equal(p.state.ca, cert.Raw), nil
}

// TrustCA troca a CA anterior: o arquivo do real é um só.
func (p *Platform) TrustCA(ctx context.Context, certPEM []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	cert, err := checkCA(certPEM)
	if err := cmp.Or(p.begin(ctx, "TrustCA"), err, checkSigner(cert)); err != nil {
		return err
	}
	p.state.ca = bytes.Clone(cert.Raw)
	return nil
}

// UntrustCA não toca na CA que está lá quando ela é outra.
// escolha do executor: o ADR 0028 não diz; o pedido já está cumprido.
func (p *Platform) UntrustCA(ctx context.Context, certPEM []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	cert, err := checkCA(certPEM)
	if err := cmp.Or(p.begin(ctx, "UntrustCA"), err); err != nil {
		return err
	}
	if bytes.Equal(p.state.ca, cert.Raw) {
		p.state.ca = nil
	}
	return nil
}

// Hosts devolve os nomes em ordem.
func (p *Platform) Hosts(ctx context.Context) ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.begin(ctx, "Hosts"); err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(p.state.hosts)), nil
}

func (p *Platform) EditHosts(ctx context.Context, add, remove []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.begin(ctx, "EditHosts"); err != nil {
		return err
	}
	for _, name := range slices.Concat(add, remove) {
		if err := checkDomain(name); err != nil {
			return err
		}
		if slices.Contains(add, name) && slices.Contains(remove, name) {
			return fmt.Errorf("testkit: %s está para somar e para tirar", name)
		}
	}
	for _, name := range add {
		p.state.hosts[name] = true
	}
	for _, name := range remove {
		delete(p.state.hosts, name)
	}
	return nil
}

// CanTraverse só é verdadeiro depois de AllowTraverse: no fake, toda pasta
// começa fechada.
func (p *Platform) CanTraverse(ctx context.Context, dir string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "CanTraverse"), checkDir(dir)); err != nil {
		return false, err
	}
	return p.state.open[path.Clean(dir)], nil
}

func (p *Platform) AllowTraverse(ctx context.Context, dir string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := cmp.Or(p.begin(ctx, "AllowTraverse"), checkDir(dir)); err != nil {
		return err
	}
	p.state.open[path.Clean(dir)] = true
	return nil
}
