package testkit

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// world é o host de mentira em que o harness roda um provider.
type world struct {
	fs       *FS
	platform *Platform
	clock    *Clock
	others   neighbors
}

// worldState é tudo o que uma ação pode mudar nele.
type worldState struct {
	files    map[string]file
	platform platformState
}

const (
	worldHome = "/home/pessoa"
	worldData = worldHome + "/.local/share/devstack" // não existe no começo
)

// neighbors são as coisas de outro projeto que já estão no host.
type neighbors struct {
	domain  string // nome no hosts e site
	service string // de pé
	pkg     string // instalado, além do pacote do serviço
	file    string // na pasta pessoal
}

// neighborsOf escolhe nomes que o exemplo não usa.
func neighborsOf(r domain.Resource) neighbors {
	name := "vizinho"
	for mentions(r, name) {
		name += "2"
	}
	n := neighbors{domain: name + ".test", service: "nginx", pkg: name, file: worldHome + "/" + name + ".txt"}
	if r.ID == n.service {
		n.service = "redis"
	}
	return n
}

func mentions(r domain.Resource, name string) bool {
	for _, v := range r.Spec {
		if strings.Contains(v, name) {
			return true
		}
	}
	return strings.Contains(r.ID, name)
}

// newWorld monta o host que o provider do exemplo encontra: a pasta pessoal e
// os vizinhos. O site acha o nginx de pé, porque chega depois dos serviços
// (plan.Order).
func newWorld(sample domain.Resource) (world, error) {
	w := world{
		fs:       NewFS(),
		platform: NewPlatform(domain.PlatformLinux),
		clock:    NewClock(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)),
		others:   neighborsOf(sample),
	}
	ctx, n := context.Background(), w.others
	// O site do vizinho entra por baixo da porta: com o nginx de exemplo, ele
	// está no disco e o nginx ainda não.
	w.platform.state.sites[n.domain] = host.SiteFiles{Conf: []byte("de outro projeto")}
	return w, errors.Join(
		w.fs.MkdirAll(worldHome, 0o755),
		w.fs.WriteFile(n.file, []byte("de outro projeto"), 0o600),
		w.platform.EditHosts(ctx, []string{n.domain}, nil),
		w.platform.InstallService(ctx, n.service),
		w.platform.InstallPackage(ctx, n.pkg),
	)
}

// touched diz qual vizinho mudou entre a e b; "" é nenhum.
func (n neighbors) touched(a, b worldState) string {
	service := knownServices()[n.service].pkg
	switch {
	case a.platform.hosts[n.domain] != b.platform.hosts[n.domain]:
		return "hosts"
	case !reflect.DeepEqual(a.platform.sites[n.domain], b.platform.sites[n.domain]):
		return "site"
	case a.platform.running[n.service] != b.platform.running[n.service]:
		return "serviço"
	case a.platform.packages[n.pkg] != b.platform.packages[n.pkg],
		a.platform.packages[service] != b.platform.packages[service]:
		return "pacote"
	case !reflect.DeepEqual(a.files[n.file], b.files[n.file]):
		return "arquivo"
	default:
		return ""
	}
}

// ports devolve as portas das duas fases, com os comandos do roteiro.
func (w world) ports(decl []domain.Observation, exec *Exec) (host.ReadPorts, host.Ports) {
	ro := host.ReadPorts{
		FS: w.fs.ReadOnly(), Exec: exec.Read(decl), Platform: w.platform.ReadOnly(),
		Clock: w.clock, Data: worldData, Home: worldHome,
	}
	rw := host.Ports{
		FS: w.fs, Exec: exec, Platform: w.platform,
		Clock: w.clock, Data: worldData, Home: worldHome,
	}
	return ro, rw
}

func (w world) snapshot() worldState {
	return worldState{files: w.fs.snapshot(), platform: w.platform.snapshot()}
}

func (s worldState) equal(o worldState) bool {
	return equal(s.files, o.files) && s.platform.equal(o.platform)
}

// restoredWorld diz se end voltou a start. Além das pastas (restored), só se
// toleram o pacote e a travessia que o create pôs: a porta não tem como tirar
// nenhum dos dois, e a remoção de um serviço ou de um site os deixa (ADR 0028).
func restoredWorld(start, created, end worldState) bool {
	want := start.platform.clone()
	want.packages, want.open = created.platform.packages, created.platform.open
	return restored(start.files, created.files, end.files) && end.platform.equal(want)
}
