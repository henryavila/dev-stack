package testkit

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

func call(argv ...string) host.Call { return host.Call{Argv: argv, Limit: time.Second} }

// script devolve dois passos: "ls a" e, depois, "ls b" de root numa pasta.
func script() []Step {
	b := call("ls", "b")
	b.Dir, b.Root = "/d", true
	return []Step{
		{Call: call("ls", "a"), Result: host.Result{Stdout: []byte("a")}},
		{Call: b, Result: host.Result{Code: 3}, Err: host.ErrNoRoot},
	}
}

func TestExecRoteiroEmOrdem(t *testing.T) {
	e := NewExec(script())
	ctx := context.Background()
	first := call("ls", "a")
	first.Limit, first.Env, first.Stdin = time.Hour, []string{"X=1"}, []byte("in")
	res, err := e.Run(ctx, first)
	if err != nil || string(res.Stdout) != "a" {
		t.Fatalf("primeiro = %+v, %v", res, err)
	}
	if rest := e.Rest(); !reflect.DeepEqual(rest, script()[1:]) {
		t.Errorf("Rest = %+v, quer o segundo passo", rest)
	}
	second := call("ls", "b")
	second.Dir, second.Root = "/d", true
	res, err = e.Run(ctx, second)
	if !errors.Is(err, host.ErrNoRoot) || res.Code != 3 {
		t.Fatalf("segundo = %+v, %v", res, err)
	}
	if rest := e.Rest(); len(rest) != 0 {
		t.Errorf("Rest = %+v, quer vazio", rest)
	}
}

// TestExecForaDoRoteiro prova que a chamada fora do roteiro é erro com o argv,
// não devolve resultado e não consome o passo.
func TestExecForaDoRoteiro(t *testing.T) {
	dir, root := call("ls", "a"), call("ls", "a")
	dir.Dir, root.Root = "/outra", true
	cases := []struct {
		name  string
		steps []Step
		call  host.Call
		rest  int
	}{
		{"ordem_trocada", script(), call("ls", "b"), 2},
		{"outra_pasta", script(), dir, 2},
		{"outro_root", script(), root, 2},
		{"a_mais", nil, call("ls", "a"), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := NewExec(c.steps)
			res, err := e.Run(context.Background(), c.call)
			if err == nil || !strings.Contains(err.Error(), strings.Join(c.call.Argv, " ")) {
				t.Errorf("erro = %v, quer um com o argv", err)
			}
			if !reflect.DeepEqual(res, host.Result{}) || len(e.Rest()) != c.rest {
				t.Errorf("resultado %+v, sobram %d, quer %d", res, len(e.Rest()), c.rest)
			}
		})
	}
}

func TestExecRecusaAntesDoRoteiro(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	noLimit := call("ls", "a")
	noLimit.Limit = 0
	cases := []struct {
		name string
		ctx  context.Context
		call host.Call
		want error
	}{
		{"sem_limite", context.Background(), noLimit, host.ErrNoLimit},
		{"cancelado", cancelled, call("ls", "a"), context.Canceled},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := NewExec(script())
			if _, err := e.Run(c.ctx, c.call); !errors.Is(err, c.want) {
				t.Errorf("erro = %v, quer %v", err, c.want)
			}
			if len(e.Rest()) != 2 {
				t.Errorf("sobram %d passos, quer 2", len(e.Rest()))
			}
		})
	}
}

func TestReadExec(t *testing.T) {
	decl := []domain.Observation{{Program: "ls", Limit: time.Second}}
	root, noLimit, over := call("ls", "a"), call("cat"), call("ls", "a")
	root.Root, noLimit.Limit, over.Limit = true, 0, 2*time.Second
	cases := []struct {
		name string
		call host.Call
		want error
	}{
		{"sem_limite", noLimit, host.ErrNoLimit},
		{"root", root, host.ErrRootDenied},
		{"nao_declarado", call("cat"), host.ErrUndeclared},
		{"acima_do_limite", over, host.ErrOverLimit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// O passo casa a chamada: quem recusa é a porta, antes do roteiro.
			e := NewExec([]Step{{Call: c.call}})
			if _, err := e.Read(decl).Observe(context.Background(), c.call); !errors.Is(err, c.want) {
				t.Errorf("erro = %v, quer %v", err, c.want)
			}
			if len(e.Rest()) != 1 {
				t.Error("a chamada recusada consumiu o passo")
			}
		})
	}
	t.Run("declarado_segue_o_roteiro", func(t *testing.T) {
		e := NewExec(script())
		res, err := e.Read(decl).Observe(context.Background(), call("ls", "a"))
		if err != nil || string(res.Stdout) != "a" || len(e.Rest()) != 1 {
			t.Errorf("= %+v, %v, sobram %d", res, err, len(e.Rest()))
		}
	})
}

// TestPortaDeLeituraNaoEscala prova que a conversão da porta de leitura para
// as de escrita falha (ADR 0003, item 6).
func TestPortaDeLeituraNaoEscala(t *testing.T) {
	var ro any = NewExec(nil).Read(nil)
	if _, ok := ro.(host.Exec); ok {
		t.Error("Read devolveu um host.Exec")
	}
	if _, ok := ro.(host.FS); ok {
		t.Error("Read devolveu um host.FS")
	}
	var rw any = NewExec(nil)
	if _, ok := rw.(host.ReadExec); ok {
		t.Error("Exec implementa host.ReadExec")
	}
}
