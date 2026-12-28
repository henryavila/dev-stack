package main

import (
	"runtime/debug"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider"
)

// factory junta as três funções de um provider/* (escolha 1, opção B). Não exportado.
type factory struct {
	describe    func() provider.Descriptor
	newObserver func(host.ReadPorts) provider.Observer
	newApplier  func(host.Ports) provider.Applier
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

// observers monta um Observer por tipo. O ReadExec de cada um só roda os
// comandos que o próprio descritor declara (ADR 0003, item 6).
func observers(fs []factory, fsys *real.FS, run *real.Exec) map[domain.ResourceKind]provider.Observer {
	out := make(map[domain.ResourceKind]provider.Observer, len(fs))
	for _, f := range fs {
		d := f.describe()
		out[d.Kind] = f.newObserver(host.ReadPorts{
			FS: fsys.ReadOnly(), Exec: real.NewReadExec(run, d.Observations),
		})
	}
	return out
}

// appliers monta um Applier por tipo, com as portas que escrevem.
func appliers(fs []factory, rw host.Ports) map[domain.ResourceKind]provider.Applier {
	out := make(map[domain.ResourceKind]provider.Applier, len(fs))
	for _, f := range fs {
		out[f.describe().Kind] = f.newApplier(rw)
	}
	return out
}

func providers() []factory {
	return nil
}
