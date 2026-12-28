package main

import (
	"runtime/debug"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/host"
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

func providers() []factory {
	return nil
}
