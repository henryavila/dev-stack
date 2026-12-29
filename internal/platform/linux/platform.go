// Package linux é o adaptador da base Ubuntu: apt, dpkg, systemd e os caminhos
// do sistema (ADR 0009; ADR 0028, item 2).
package linux

import (
	"context"
	"sync"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Limites das chamadas (ADR 0010, D05-68).
const (
	queryLimit   = 10 * time.Second // dpkg-query, systemctl show, ss e getfacl
	policyLimit  = 30 * time.Second // apt-cache monta o cache quando ele falta
	aptLimit     = 10 * time.Minute // ADR 0028, item 2
	serviceLimit = 3 * time.Minute  // o systemd dá 90 s à unit, por padrão
	fileLimit    = 30 * time.Second // cada passo da gravação como root, setfacl e nginx -t
	trustLimit   = 3 * time.Minute  // update-ca-certificates, com os hooks dos pacotes
)

// reader é a metade que observa. Não tem método que mude o host.
type reader struct {
	observe func(ctx context.Context, c host.Call) (host.Result, error)
	files   host.ReadFS
}

var _ host.ReadPlatform = (*reader)(nil)

// NewRead devolve a porta de leitura. O p.Exec tem de levar Observations().
func NewRead(p host.ReadPorts) host.ReadPlatform {
	return &reader{observe: p.Exec.Observe, files: p.FS}
}

// platform observa como o reader e aplica, sempre por Call.Root.
type platform struct {
	reader
	fs   host.FS
	exec host.Exec
	data string // Ports.Data

	clock host.Clock
	pause func(time.Duration) // time.Sleep; os testes o trocam

	mu      sync.Mutex // um apt, ou uma gravação no sistema, por vez
	updated bool       // o apt-get update desta execução já rodou
}

var _ host.Platform = (*platform)(nil)

func New(p host.Ports) host.Platform {
	return newPlatform(p)
}

func newPlatform(p host.Ports) *platform {
	return &platform{reader: reader{observe: p.Exec.Run, files: p.FS}, fs: p.FS, exec: p.Exec, data: p.Data,
		clock: p.Clock, pause: time.Sleep}
}

// Observations declara todo comando que a porta de leitura roda.
func Observations() []domain.Observation {
	decl := []domain.Observation{declare(packageCall("")), declare(policyCall("")), declare(aclCall(""))}
	for _, s := range services() {
		c := unitCall(s.unit)
		decl = append(decl, domain.Observation{Program: c.Argv[0], Prefix: c.Argv[1:], Limit: c.Limit})
	}
	return decl
}

// declare tira o último argumento, que não vira opção: o nome do pacote vem
// depois do "--", e a pasta é um caminho absoluto.
func declare(c host.Call) domain.Observation {
	return domain.Observation{Program: c.Argv[0], Prefix: c.Argv[1 : len(c.Argv)-1], Limit: c.Limit}
}

// Probe diz se o host é Linux. Também diz sim no WSL: o cmd pergunta antes ao
// adaptador wsl (ADR 0023).
func Probe(_ host.ReadFS, goos string) bool {
	return goos == string(domain.PlatformLinux)
}

func (r *reader) ID() domain.PlatformID { return domain.PlatformLinux }
