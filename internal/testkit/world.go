package testkit

import (
	"fmt"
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
	worldHome = "/home/pessoa"
	worldData = worldHome + "/.local/share/devstack" // não existe no começo
)

// newWorld monta o host que o provider do tipo encontra. O site chega depois
// dos serviços (plan.Order), com o nginx já de pé.
func newWorld(kind domain.ResourceKind) (world, error) {
	w := world{
		fs:       NewFS(),
		platform: NewPlatform(domain.PlatformLinux),
		clock:    NewClock(time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)),
	}
	if err := w.fs.MkdirAll(worldHome, 0o755); err != nil {
		return world{}, fmt.Errorf("pasta pessoal: %w", err)
	}
	if kind == domain.KindSite {
		w.platform.state.running["nginx"] = true
		w.platform.state.packages["nginx"] = w.platform.candidates["nginx"]
	}
	return w, nil
}

// ports devolve as portas das duas fases. O roteiro do Exec é vazio: todo
// comando declarado dá erro, e nenhum roda.
func (w world) ports(decl []domain.Observation) (host.ReadPorts, host.Ports) {
	ro := host.ReadPorts{
		FS: w.fs.ReadOnly(), Exec: NewExec(nil).Read(decl), Platform: w.platform.ReadOnly(),
		Clock: w.clock, Data: worldData, Home: worldHome,
	}
	rw := host.Ports{
		FS: w.fs, Exec: NewExec(nil), Platform: w.platform,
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
