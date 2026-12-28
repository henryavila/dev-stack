package testkit

import (
	"context"
	"errors"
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
}

// worldState é tudo o que uma ação pode mudar nele.
type worldState struct {
	files    map[string]file
	platform platformState
}

const (
	worldHome  = "/home/pessoa"
	worldRC    = worldHome + "/.bashrc"               // de outro; o provider pode acrescentar um bloco
	worldZshRC = worldHome + "/.zshrc"                // só existe se o Prepare o puser
	worldData  = worldHome + "/.local/share/devstack" // não existe no começo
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

// newWorld monta o host que o provider do exemplo encontra: a pasta pessoal,
// com o .bashrc de alguém, e os vizinhos. O site acha o nginx de pé, porque chega depois dos serviços
// (plan.Order).
func newWorld(sample domain.Resource) (world, error) {
	w := world{
		fs:       NewFS(),
		platform: NewPlatform(domain.PlatformLinux),
		clock:    NewClock(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)),
	}
	ctx, n := context.Background(), neighborsOf(sample)
	// O site do vizinho entra por baixo da porta: com o nginx de exemplo, ele
	// está no disco e o nginx ainda não.
	w.platform.state.sites[n.domain] = host.SiteFiles{Conf: []byte("de outro projeto")}
	return w, errors.Join(
		w.fs.MkdirAll(worldHome, 0o755),
		w.fs.WriteFile(n.file, []byte("de outro projeto"), 0o600),
		// Sem quebra de linha no fim: quem acrescenta sem olhar cola na última.
		w.fs.WriteFile(worldRC, []byte("export EDITOR=vi\nalias ll='ls -l'"), 0o644),
		w.platform.EditHosts(ctx, []string{n.domain}, nil),
		w.platform.InstallService(ctx, n.service),
		w.platform.InstallPackage(ctx, n.pkg),
	)
}

// ports devolve as portas das duas fases, com os comandos do roteiro.
func (w world) ports(decl []domain.Observation, exec *Exec) (host.ReadPorts, host.Ports) {
	ro := host.ReadPorts{
		FS: w.fs.ReadOnly(), Exec: exec.Read(decl), Platform: w.platform.ReadOnly(),
		Clock: w.clock, Data: worldData, Home: worldHome,
	}
	rw := host.Ports{
		FS: w.fs, Exec: exec, Platform: w.platform,
		Clock: w.clock, Data: worldData, Home: worldHome, Prompt: NewPrompt(),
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
// toleram o pacote e a travessia que o create pôs, e as listas de pacotes que
// ele atualizou: a porta não tem como tirar nenhum dos três, e a remoção de um
// serviço ou de um site os deixa (ADR 0028).
func restoredWorld(start, created, end worldState) bool {
	want := start.platform.clone()
	want.packages, want.open = created.platform.packages, created.platform.open
	want.stale = created.platform.stale
	return restored(start.files, created.files, end.files) && end.platform.equal(want)
}
