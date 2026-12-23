package testkit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

func TestReadExec(t *testing.T) {
	r := readExec{decl: []domain.Observation{{Program: "ls", Limit: time.Second}}}
	ctx := context.Background()
	cases := []struct {
		name string
		call host.Call
		want error
	}{
		{"sem_limite", host.Call{Argv: []string{"cat"}}, host.ErrNoLimit},
		{"nao_declarado", host.Call{Argv: []string{"cat"}, Limit: time.Second}, host.ErrUndeclared},
		{"acima_do_limite", host.Call{Argv: []string{"ls"}, Limit: 2 * time.Second}, host.ErrOverLimit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := r.Observe(ctx, c.call); !errors.Is(err, c.want) {
				t.Errorf("erro = %v, quer %v", err, c.want)
			}
		})
	}
	t.Run("declarado_sem_resposta", func(t *testing.T) {
		_, err := r.Observe(ctx, host.Call{Argv: []string{"ls"}, Limit: time.Second})
		if err == nil {
			t.Fatal("erro nil, quer erro de comando sem resposta")
		}
		for _, sentinel := range []error{host.ErrNoLimit, host.ErrUndeclared, host.ErrOverLimit} {
			if errors.Is(err, sentinel) {
				t.Errorf("erro = %v, não devia casar %v", err, sentinel)
			}
		}
	})
}

func TestReadExecNaoEExec(t *testing.T) {
	var _ host.ReadExec = readExec{}
	var _ host.Exec = refuseExec{}
	var x any = readExec{}
	if _, ok := x.(host.Exec); ok {
		t.Error("readExec implementa host.Exec")
	}
	var y any = refuseExec{}
	if _, ok := y.(host.ReadExec); ok {
		t.Error("refuseExec implementa host.ReadExec")
	}
	if _, err := (refuseExec{}).Run(context.Background(), host.Call{Argv: []string{"ls"}, Limit: time.Second}); err == nil {
		t.Error("refuseExec.Run devolveu nil")
	}
}
