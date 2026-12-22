package app

import "github.com/henryavila/dev-stack/internal/domain"

// BuildInfo é o que o cmd leu de runtime/debug.ReadBuildInfo (D05-102).
type BuildInfo struct {
	Known    bool   // falso se o binário não trouxe a informação de build
	Version  string // Main.Version do módulo
	Revision string // a configuração vcs.revision; vazia se o build não a trouxe
}

// Version emite o item do version (ADR 0006, item 8; D05-43).
func Version(b BuildInfo, emit func(domain.Event)) {
	item := versionItem(b)
	emit(domain.Event{Kind: domain.EventItem, Item: item})
}

// versionItem monta o item do version a partir do BuildInfo.
func versionItem(b BuildInfo) domain.Item {
	if !b.Known {
		return domain.Item{
			ID:     "version",
			State:  domain.ItemUnverified,
			Label:  "devstack",
			Detail: "build sem informação de versão",
		}
	}
	data := map[string]string{"version": b.Version}
	if b.Revision != "" {
		data["revision"] = b.Revision
	}
	return domain.Item{
		ID:    "version",
		State: domain.ItemOK,
		Label: "devstack " + b.Version,
		Data:  data,
	}
}
