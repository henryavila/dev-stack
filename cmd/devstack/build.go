package main

import (
	"context"
	"runtime/debug"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider"
	pkg "github.com/henryavila/dev-stack/internal/provider/package"
	"github.com/henryavila/dev-stack/internal/provider/service"
)

// factory junta as três funções de um provider/* (escolha 1, opção B). Não exportado.
type factory struct {
	describe    func() provider.Descriptor
	newObserver func(host.ReadPorts) provider.Observer
	newApplier  func(host.Ports) provider.Applier
	platform    bool // fala com a Platform: sem adaptador, não é montado
}

// adapter é o adaptador de plataforma escolhido (ADR 0009). O ReadExec dele sai
// da declaração dele, separado do de cada provider (ADR 0028, item 2).
type adapter struct {
	observations []domain.Observation
	read         func(host.ReadPorts) host.ReadPlatform
	write        func(host.Ports) host.Platform
}

// platformAdapter escolhe o adaptador do host; nil é plataforma não suportada.
// escolha do executor: não há adaptador enquanto internal/platform/linux não
// existe; a escolha pelo linux.Probe entra aqui com ele.
func platformAdapter() *adapter { return nil }

// unsupported fica no lugar do provider de plataforma sem adaptador (D05-87):
// o recurso sai "não verificado", e nada é aplicado.
type unsupported struct{}

func (unsupported) Observe(context.Context, domain.Resource) (domain.State, error) {
	return domain.State{}, domain.ErrUnsupportedPlatform
}

func (unsupported) Apply(context.Context, domain.Action) error { return domain.ErrUnsupportedPlatform }

func buildInfo() app.BuildInfo {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return app.BuildInfo{}
	}
	b := app.BuildInfo{Known: true, Version: bi.Main.Version}
	for _, s := range bi.Settings {
		if s.Key == "vcs.revision" {
			b.Revision = s.Value
		}
	}
	return b
}

// observers monta um Observer por tipo, sobre as portas comuns de base. O
// ReadExec de cada um só roda os comandos que o próprio descritor declara
// (ADR 0003, item 6).
func observers(fs []factory, base host.ReadPorts, run *real.Exec, ad *adapter) map[domain.ResourceKind]provider.Observer {
	if ad != nil {
		own := base
		own.Exec = real.NewReadExec(run, ad.observations)
		base.Platform = ad.read(own)
	}
	out := make(map[domain.ResourceKind]provider.Observer, len(fs))
	for _, f := range fs {
		d := f.describe()
		if f.platform && ad == nil {
			out[d.Kind] = unsupported{}
			continue
		}
		ports := base
		ports.Exec = real.NewReadExec(run, d.Observations)
		out[d.Kind] = f.newObserver(ports)
	}
	return out
}

// appliers monta um Applier por tipo, com as portas que escrevem.
func appliers(fs []factory, rw host.Ports, ad *adapter) map[domain.ResourceKind]provider.Applier {
	if ad != nil {
		rw.Platform = ad.write(rw)
	}
	out := make(map[domain.ResourceKind]provider.Applier, len(fs))
	for _, f := range fs {
		if f.platform && ad == nil {
			out[f.describe().Kind] = unsupported{}
			continue
		}
		out[f.describe().Kind] = f.newApplier(rw)
	}
	return out
}

func providers() []factory {
	return []factory{
		{describe: pkg.Describe, newObserver: pkg.NewObserver, newApplier: pkg.NewApplier, platform: true},
		{describe: service.Describe, newObserver: service.NewObserver, newApplier: service.NewApplier, platform: true},
	}
}
