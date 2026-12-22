package testkit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
)

// FixtureCase é o provider de teste do hello do D07, do tipo KindFile: cria e
// remove o arquivo do caminho Spec["path"], com o conteúdo Spec["content"].
func FixtureCase() Case {
	return Case{
		Describe: func() provider.Descriptor {
			return provider.Descriptor{Kind: domain.KindFile, Removal: domain.RemovalTested}
		},
		NewObserver: func(ro host.ReadPorts) provider.Observer {
			return fileObserver{fs: ro.FS}
		},
		NewApplier: func(rw host.Ports) provider.Applier {
			return fileApplier{fs: rw.FS}
		},
		Sample: domain.Resource{
			Kind: domain.KindFile,
			ID:   "fixture",
			Spec: map[string]string{"path": "devstack-fixture/hello.txt", "content": "hello\n"},
		},
	}
}

type fileObserver struct {
	fs host.ReadFS
}

func (o fileObserver) Observe(_ context.Context, r domain.Resource) (domain.State, error) {
	data, err := o.fs.ReadFile(r.Spec["path"])
	if errors.Is(err, fs.ErrNotExist) {
		return domain.State{Exists: false}, nil
	}
	if err != nil {
		return domain.State{}, err
	}
	return domain.State{
		Exists: true,
		Spec:   map[string]string{"path": r.Spec["path"], "content": string(data)},
	}, nil
}

type fileApplier struct {
	fs host.FS
}

func (a fileApplier) Apply(_ context.Context, act domain.Action) error {
	if err := act.Validate(); err != nil {
		return err
	}
	path := act.Resource.Spec["path"]
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate, domain.EffectRewrite:
		return a.fs.WriteFile(path, []byte(act.Resource.Spec["content"]), 0o644)
	case domain.EffectDestructive:
		return a.fs.Remove(path)
	default:
		return fmt.Errorf("testkit: efeito não suportado: %q", act.Effect)
	}
}
