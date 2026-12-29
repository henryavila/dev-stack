package app

import (
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/state"
)

// ReadDeps são as dependências dos casos de uso que não mudam o host
// (ADR 0026, item 7).
type ReadDeps struct {
	FS        host.ReadFS
	Git       host.ReadExec // só `git rev-parse`
	Store     *state.Store
	Observers map[domain.ResourceKind]provider.Observer
	Version   string // versão do devstack; "" quando o build não a traz
}

// Deps são as dependências do install, o único caso de uso que aplica.
type Deps struct {
	ReadDeps
	Appliers map[domain.ResourceKind]provider.Applier
}

// gitLimit: a pasta é de outra pessoa e pode estar num disco que não responde.
const gitLimit = 10 * time.Second

// gitCommonDir pergunta a pasta git comum, a mesma em toda worktree.
func gitCommonDir() []string {
	return []string{"rev-parse", "--path-format=absolute", "--git-common-dir"}
}

// GitObservations declara os comandos de git que o app roda (ADR 0003).
func GitObservations() []domain.Observation {
	return []domain.Observation{{Program: "git", Prefix: gitCommonDir(), Limit: gitLimit}}
}
