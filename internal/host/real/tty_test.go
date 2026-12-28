//go:build linux

package real

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func tools(t *testing.T) *Exec {
	t.Helper()
	return NewExec([]string{"PATH=/bin:/usr/bin"})
}

func onTTY(script string) host.Call {
	return host.Call{Argv: []string{"sh", "-c", script}, Limit: 5 * time.Second, TTY: true}
}

// Com TTY o processo lê e escreve no terminal, fica no grupo de quem o criou,
// e a saída não é capturada. O estado que ele deixa é desfeito.
func TestExecTTY(t *testing.T) {
	tty := newPTY(t)
	before := tty.state(t)
	e := tools(t)
	e.tty = tty.slave.Name()
	done := make(chan struct{})
	var res host.Result
	var err error
	go func() {
		defer close(done)
		res, err = e.Run(context.Background(), onTTY(
			`read x; echo "leu $x"; echo erro >&2; read -r _ _ _ _ g _ </proc/$$/stat; echo "grupo $g."; stty -echo`))
	}()
	tty.typing(t, "oi\r")
	for _, want := range []string{"leu oi", "erro", fmt.Sprintf("grupo %d.", syscall.Getpgrp())} {
		tty.until(t, want)
	}
	<-done
	if err != nil || res.Code != 0 || len(res.Stdout)+len(res.Stderr) != 0 {
		t.Errorf("Run = %+v, %v", res, err)
	}
	if after := tty.state(t); !reflect.DeepEqual(after, before) {
		t.Errorf("estado depois = %+v, antes %+v", after, before)
	}
}

// O limite encerra o processo com TTY, que não lidera grupo, também o que
// ignora o SIGTERM.
func TestExecTTYLimite(t *testing.T) {
	for name, script := range map[string]string{"termina": "exec sleep 30", "ignora": "trap '' TERM; exec sleep 30"} {
		t.Run(name, func(t *testing.T) {
			e := tools(t)
			e.tty = newPTY(t).slave.Name()
			plan := defaultPlan()
			plan.grace = 100 * time.Millisecond
			e.run = plan.run
			c := onTTY(script)
			c.Limit = 200 * time.Millisecond
			begin := time.Now()
			if _, err := e.Run(context.Background(), c); !errors.Is(err, host.ErrLimit) {
				t.Errorf("erro = %v", err)
			}
			if took := time.Since(begin); took > 3*time.Second {
				t.Errorf("levou %v", took)
			}
		})
	}
}

// TTY não combina com Stdin nem com Root, e sem terminal nada roda; o falso
// recusa o mesmo, e a porta de leitura recusa o TTY.
func TestExecTTYRecusa(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "rodou")
	call := onTTY("echo x >" + mark)
	stdin, root := call, call
	stdin.Stdin, root.Root = []byte("x"), true
	decl := []domain.Observation{{Program: "sh", Prefix: []string{"-c"}, Limit: call.Limit}}
	e := tools(t)
	e.tty = newPTY(t).slave.Name()
	fake := testkit.NewExec([]testkit.Step{{Call: call}})
	for name, x := range map[string]host.Exec{"fake": fake, "real": e} {
		for _, c := range []host.Call{stdin, root} {
			if _, err := x.Run(context.Background(), c); err == nil {
				t.Errorf("%s aceitou %+v", name, c)
			}
		}
	}
	reads := map[string]host.ReadExec{"fake": fake.Read(decl), "real": NewReadExec(e, decl)}
	for name, x := range reads {
		if _, err := x.Observe(context.Background(), call); !errors.Is(err, host.ErrUndeclared) {
			t.Errorf("leitura %s = %v", name, err)
		}
	}
	plain := call
	plain.TTY = false
	if _, err := fake.Run(context.Background(), plain); err == nil {
		t.Error("o falso casou um passo com TTY com a chamada sem TTY")
	}
	e.tty = filepath.Join(t.TempDir(), "nao-existe")
	if _, err := e.Run(context.Background(), call); err == nil {
		t.Error("rodou sem terminal")
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("um comando recusado rodou")
	}
}
