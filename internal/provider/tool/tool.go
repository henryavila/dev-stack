// Package tool é o provider do tipo tool: um runtime instalado pelo mise, que o
// próprio devstack baixa e ativa no shell da pessoa (ADR 0001; ADR 0028, item 3).
package tool

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// O que o Observe devolve no lugar da faixa, para o plano dizer o motivo do rewrite.
const (
	attrMise  = "mise"
	attrShell = "shell"
)

// Describe declara os comandos que só olham. Não remove: a versão pode servir a
// outro projeto, e o bloco, à pessoa.
func Describe() provider.Descriptor {
	return provider.Descriptor{Kind: domain.KindTool, Removal: domain.RemovalNever, Observations: []domain.Observation{
		{Program: program, Prefix: []string{"--version"}, Limit: lookLimit},
		{Program: program, Prefix: []string{"ls", "--installed", "--json", nodeID}, Limit: lookLimit},
		{Program: program, Prefix: []string{"exec"}, Limit: lookLimit},
	}}
}

type observer struct{ driver }

// NewObserver observa pelas portas de leitura.
func NewObserver(ro host.ReadPorts) provider.Observer {
	return observer{driver{ro.FS, ro.Exec.Observe, ro.Data, ro.Home, pinned(runtime.GOARCH)}}
}

// Observe só devolve o pedido com o mise fixado no lugar, uma versão que cabe e
// roda, e o bloco nos arquivos do shell. Senão, diz o que está diferente. O pedido
// que o Apply recusaria é erro já aqui, antes de o install mudar qualquer coisa.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	want, err := parseAsk(r)
	if err != nil {
		return domain.State{}, err
	}
	_, refused := want.toInstall()
	rcs, err := o.rcFiles()
	if err != nil {
		return domain.State{}, err
	}
	found, ok, err := o.installed(ctx)
	if err != nil {
		return domain.State{}, err
	}
	if !ok {
		if err := errors.Join(o.rel.supported(), refused); err != nil || found == "" {
			return domain.State{}, err
		}
		return differs(attrMise, found), nil
	}
	all, err := o.versions(ctx)
	if err != nil {
		return domain.State{}, err
	}
	best, fits := newest(all, want)
	if !fits {
		if refused != nil || len(all) == 0 {
			return domain.State{}, refused
		}
		return differs(attrVersion, best.String()), nil
	}
	if err := o.runs(ctx, best); err != nil {
		return domain.State{}, err
	}
	for _, f := range rcs {
		if f.next != f.text {
			return differs(attrShell, "sem o bloco do mise em "+f.path), nil
		}
	}
	return domain.State{Exists: true, Spec: maps.Clone(r.Spec)}, nil
}

func differs(attr, value string) domain.State {
	return domain.State{Exists: true, Spec: map[string]string{attr: value}}
}

type applier struct {
	rw host.Ports
	driver
}

// NewApplier aplica pelas portas completas.
func NewApplier(rw host.Ports) provider.Applier {
	return applier{rw, driver{rw.FS, rw.Exec.Run, rw.Data, rw.Home, pinned(runtime.GOARCH)}}
}

// Apply instala o que falta; repetir não muda nada.
func (a applier) Apply(ctx context.Context, act domain.Action) error {
	want, err := parseAsk(act.Resource)
	if err != nil {
		return err
	}
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate, domain.EffectRewrite:
		return a.settle(ctx, want)
	default:
		return fmt.Errorf("o provider tool não aplica o efeito %q", act.Effect)
	}
}

// settle recusa o arquivo do shell antes de baixar. Ele muda por último, e é
// lido de novo: a instalação leva minutos.
func (a applier) settle(ctx context.Context, want ask) error {
	if _, err := a.rcToWrite(); err != nil {
		return err
	}
	if err := a.placeMise(ctx); err != nil {
		return err
	}
	all, err := a.versions(ctx)
	if err != nil {
		return err
	}
	if _, fits := newest(all, want); !fits {
		version, err := want.toInstall()
		if err != nil {
			return err
		}
		if _, err := a.output(ctx, a.call(installLimit, "install", nodeID+"@"+version)); err != nil {
			return err
		}
	}
	return a.activate(ctx)
}

// placeMise põe o mise fixado no lugar, por renomeação: um mise em uso continua
// com o arquivo antigo, e uma queda deixa só o temporário, que sai na vez seguinte.
func (a applier) placeMise(ctx context.Context) error {
	dir := binFolder(a.data)
	if err := sweep(a.rw.FS, dir, func([]byte) bool { return true }); err != nil {
		return err
	}
	if _, ok, err := a.installed(ctx); ok || err != nil {
		return err
	}
	binary, err := a.download(ctx)
	if err != nil {
		return err
	}
	if err := a.rw.FS.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return a.rw.FS.WriteFile(misePath(a.data), binary, 0o755)
}
