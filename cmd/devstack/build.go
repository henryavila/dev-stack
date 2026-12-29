package main

import (
	"context"
	"runtime/debug"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/platform/linux"
	"github.com/henryavila/dev-stack/internal/platform/wsl"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/provider/ca"
	pkg "github.com/henryavila/dev-stack/internal/provider/package"
	"github.com/henryavila/dev-stack/internal/provider/service"
	"github.com/henryavila/dev-stack/internal/provider/site"
	"github.com/henryavila/dev-stack/internal/provider/tool"
	"github.com/henryavila/dev-stack/internal/provider/vault"
)

// factory junta as três funções de um provider/* (escolha 1, opção B). Não exportado.
type factory struct {
	describe    func() provider.Descriptor
	newObserver func(host.ReadPorts) provider.Observer
	newApplier  func(host.Ports) provider.Applier
}

// adapter é o adaptador de plataforma escolhido (ADR 0009). O ReadExec dele sai
// da declaração dele, separado do de cada provider (ADR 0028, item 2).
type adapter struct {
	observations []domain.Observation
	read         func(host.ReadPorts) host.ReadPlatform
	write        func(host.Ports) host.Platform
	windows      *windowsSide // nil fora do WSL
}

// windowsSide é o adaptador wsl, montado sobre o linux do adapter (ADR 0029).
type windowsSide struct {
	exec  *windowsExec
	read  func(host.ReadPlatform, host.ReadPorts) host.ReadPlatform
	write func(host.Platform, host.Ports) host.Platform
}

// platformAdapter pergunta à sonda de cada adaptador e devolve o do host; nil é
// plataforma não suportada. O wsl vem antes: o kernel dele também é Linux. O Mac
// fica sem adaptador: o macos.New recusaria uma operação por vez, e o comando
// tem de parar antes de qualquer efeito (ADR 0009, D05-87).
func platformAdapter(ro host.ReadFS, goos string) *adapter {
	if !linux.Probe(ro, goos) {
		return nil
	}
	ad := &adapter{observations: linux.Observations(), read: linux.NewRead, write: linux.New}
	if wsl.Probe(ro) {
		ad.windows = &windowsSide{exec: newWindowsExec(wsl.Observations()), read: wsl.NewRead, write: wsl.New}
	}
	return ad
}

// readPlatform monta a porta que observa. O exec dela não é o de provider nenhum.
func (ad *adapter) readPlatform(base host.ReadPorts, run *real.Exec) host.ReadPlatform {
	base.Exec = real.NewReadExec(run, ad.observations)
	p := ad.read(base)
	if ad.windows != nil {
		base.Exec = ad.windows.exec
		p = ad.windows.read(p, base)
	}
	return p
}

// writePorts completa rw com a Platform. No WSL, todo comando dos Appliers faz
// esquecer o que se leu do Windows.
func (ad *adapter) writePorts(rw host.Ports) host.Ports {
	if ad.windows != nil {
		rw.Exec = forgetful{rw.Exec, ad.windows.exec}
	}
	rw.Platform = ad.write(rw)
	if ad.windows != nil {
		rw.Platform = ad.windows.write(rw.Platform, rw)
	}
	return rw
}

// unsupported fica no lugar do comando que precisa do adaptador quando não há
// um: nada é lido, travado nem aplicado (ADR 0028, D05-87).
func unsupported(name domain.Command) func(context.Context, invocation, func(domain.Event)) {
	return func(_ context.Context, _ invocation, emit func(domain.Event)) {
		emit(domain.Event{Kind: domain.EventItem, Item: domain.Item{
			ID: string(name), State: domain.ItemUnverified, Detail: domain.ErrUnsupportedPlatform.Error(),
		}})
	}
}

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
// (ADR 0003, item 6). Sem adaptador não há Platform, e nenhum comando que chega
// a observar roda.
func observers(fs []factory, base host.ReadPorts, run *real.Exec, ad *adapter) map[domain.ResourceKind]provider.Observer {
	if ad != nil {
		base.Platform = ad.readPlatform(base, run)
	}
	out := make(map[domain.ResourceKind]provider.Observer, len(fs))
	for _, f := range fs {
		d := f.describe()
		ports := base
		ports.Exec = real.NewReadExec(run, d.Observations)
		out[d.Kind] = f.newObserver(ports)
	}
	return out
}

// appliers monta um Applier por tipo, com as portas que escrevem.
func appliers(fs []factory, rw host.Ports, ad *adapter) map[domain.ResourceKind]provider.Applier {
	if ad != nil {
		rw = ad.writePorts(rw)
	}
	out := make(map[domain.ResourceKind]provider.Applier, len(fs))
	for _, f := range fs {
		out[f.describe().Kind] = f.newApplier(rw)
	}
	return out
}

func providers() []factory {
	return []factory{
		{describe: pkg.Describe, newObserver: pkg.NewObserver, newApplier: pkg.NewApplier},
		{describe: service.Describe, newObserver: service.NewObserver, newApplier: service.NewApplier},
		{describe: ca.Describe, newObserver: ca.NewObserver, newApplier: ca.NewApplier},
		{describe: site.Describe, newObserver: site.NewObserver, newApplier: site.NewApplier},
		{describe: tool.Describe, newObserver: tool.NewObserver, newApplier: tool.NewApplier},
		{describe: vault.Describe, newObserver: vault.NewObserver, newApplier: vault.NewApplier},
	}
}
