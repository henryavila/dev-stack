package wsl

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

const (
	releaseFile = "/proc/sys/kernel/osrelease"
	hostsFile   = "/etc/hosts"
	// hostsSaved existe enquanto uma gravação do linux no /etc/hosts não foi
	// conferida: o arquivo pode estar cortado.
	hostsSaved = "/etc/devstack/hosts.antes"
)

// Probe diz se o host é o WSL, pelo kernel e sem depender do interop. Sem
// conseguir ler, não é.
func Probe(ro host.ReadFS) bool {
	text, err := ro.ReadFile(releaseFile)
	return err == nil && strings.Contains(strings.ToLower(string(text)), "microsoft") && !inContainer(ro)
}

// inContainer diz se é um container sobre o kernel do WSL, que não tem lado
// Windows. A distro sempre tem a /run/WSL, e a importada de uma imagem traz
// também o /.dockerenv.
func inContainer(ro host.ReadFS) bool {
	exists := func(name string) bool { _, err := ro.Stat(name); return err == nil }
	if exists("/run/WSL") {
		return false
	}
	text, _ := ro.ReadFile("/run/systemd/container")
	kind := strings.TrimSpace(string(text))
	return exists("/run/.containerenv") || exists("/.dockerenv") || (kind != "" && kind != string(domain.PlatformWSL))
}

// Observations declara a única chamada da porta de leitura: o read.ps1, inteiro.
// O programa é o nome; a chamada leva o caminho dele dentro da montagem do disco
// do Windows, e é o cmd que casa os dois, sem o PATH da pessoa.
func Observations() []domain.Observation {
	c := lookCall("")
	return []domain.Observation{{Program: shellName, Prefix: c.Argv[1:], Limit: c.Limit}}
}

// reader é o linux, com a CA e os nomes conferidos também no Windows.
type reader struct {
	host.ReadPlatform // o linux
	run               func(ctx context.Context, c host.Call) (host.Result, error)
	files             host.ReadFS
}

var _ host.ReadPlatform = (*reader)(nil)

// NewRead devolve a porta de leitura sobre a do linux. O p.Exec tem de levar
// Observations().
func NewRead(linux host.ReadPlatform, p host.ReadPorts) host.ReadPlatform {
	return &reader{ReadPlatform: linux, run: p.Exec.Observe, files: p.FS}
}

func (r *reader) ID() domain.PlatformID { return domain.PlatformWSL }

// CATrusted pergunta ao Windows também quando o Linux já disse não: sem
// interop, a resposta é "não sei". Isso não segura toda primeira instalação: sem
// a CA ou o site no disco, o provider responde "não existe" sem chegar aqui, e a
// parte do Linux é feita antes do erro do Windows. Rodar de novo completa.
func (r *reader) CATrusted(ctx context.Context, certPEM []byte) (bool, error) {
	linux, err := r.ReadPlatform.CATrusted(ctx, certPEM)
	if err != nil {
		return false, err
	}
	der, err := certificate(certPEM)
	if err != nil {
		return false, err
	}
	win, err := r.look(ctx)
	if err != nil {
		return false, err
	}
	trusted, err := win.trusts(der)
	return linux && trusted, err
}

// Hosts devolve os nomes do bloco do Windows que também estão certos no Linux, e
// que a unit repõe no próximo início.
func (r *reader) Hosts(ctx context.Context) ([]string, error) {
	local, err := r.localNames(ctx)
	if err != nil {
		return nil, err
	}
	saved, errSaved := r.keeper()
	win, err := r.look(ctx)
	if err = cmp.Or(errSaved, err); err != nil {
		return nil, err
	}
	names, err := win.names()
	var out []string
	for _, name := range names {
		if slices.Contains(local, name) && saved.keeps(name) {
			out = append(out, name)
		}
	}
	return out, err
}

// localNames são os nomes certos no Linux: os do bloco e os de qualquer linha
// que os aponte para cá. O WSL refaz o /etc/hosts a cada início. Sem o túnel de
// DNS, ele copia os nomes do Windows para fora do bloco (ADR 0029, item 8).
func (r *reader) localNames(ctx context.Context) ([]string, error) {
	names, err := r.ReadPlatform.Hosts(ctx)
	if err != nil {
		return nil, err
	}
	// Só o pedido de novo dos nomes conserta o arquivo: vale o que o linux disse.
	if _, err := r.files.Stat(hostsSaved); err == nil {
		return names, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("ler os nomes locais: %w", err)
	}
	text, err := r.files.ReadFile(hostsFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("ler os nomes locais: %w", err)
	}
	for line := range strings.Lines(string(text)) {
		names = append(names, pointed(line)...)
	}
	return names, nil
}

// platform observa como o reader e manda ao linux o que não é do Windows.
type platform struct {
	host.Platform // o linux
	read          *reader
	asked         bool // já pediu administrador: um comando pede uma vez, no máximo
}

var _ host.Platform = (*platform)(nil)

func New(linux host.Platform, p host.Ports) host.Platform {
	return &platform{Platform: linux, read: &reader{ReadPlatform: linux, run: p.Exec.Run, files: p.FS}}
}

func (p *platform) ID() domain.PlatformID { return p.read.ID() }

func (p *platform) CATrusted(ctx context.Context, certPEM []byte) (bool, error) {
	return p.read.CATrusted(ctx, certPEM)
}

func (p *platform) Hosts(ctx context.Context) ([]string, error) { return p.read.Hosts(ctx) }
