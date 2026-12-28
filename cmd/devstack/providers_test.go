package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider"
)

const needsTOML = "schema = 1\napt = [\"acl\"]\n[project]\nid = \"fixture-a\"\n[profiles.dev]\napt = [\"zip\"]\n"

// Sem provider registrado, o que o projeto pede sai "não verificado", nunca ok.
func TestBinarioCheck(t *testing.T) {
	s := newSandbox(t)
	s.project(t, "p", needsTOML)
	s.project(t, "nada", goodTOML)
	cases := []struct {
		args []string
		code int
		ids  []string
		last domain.ItemState
	}{
		{[]string{"--project", "p"}, 2, []string{"package/acl"}, domain.ItemUnverified},
		{[]string{"--project", "p", "--profile", "dev"}, 2, []string{"package/acl", "package/zip"}, domain.ItemUnverified},
		{[]string{"--project", "p", "--profile", "outro"}, 1, []string{"validate:.devstack/devstack.toml"}, domain.ItemFail},
		{[]string{"--project", "nada"}, 0, []string{"check"}, domain.ItemSkip},
	}
	for _, c := range cases {
		code, out, errb := s.run(t, "", append([]string{"check", "--json"}, c.args...)...)
		env := envelope(t, out)
		var ids []string
		for _, it := range env.Items {
			ids = append(ids, it.ID)
		}
		if code != c.code || env.Command != "check" || errb != "" ||
			strings.Join(ids, " ") != strings.Join(c.ids, " ") || env.Items[len(ids)-1].State != c.last {
			t.Errorf("%q: %d %s %s", c.args, code, out, errb)
		}
	}
	noState(t, s)
}

// echoObserver roda um comando pela porta que recebeu.
type echoObserver struct {
	ro   host.ReadPorts
	argv []string
}

func (o echoObserver) Observe(ctx context.Context, _ domain.Resource) (domain.State, error) {
	res, err := o.ro.Exec.Observe(ctx, host.Call{Argv: o.argv, Limit: time.Second})
	return domain.State{Exists: err == nil, Spec: map[string]string{"out": string(res.Stdout)}}, err
}

// fakeFactory é um provider que declara só o programa dado e roda argv.
func fakeFactory(k domain.ResourceKind, program string, argv ...string) factory {
	return factory{
		describe: func() provider.Descriptor {
			return provider.Descriptor{Kind: k, Removal: domain.RemovalNever, Observations: []domain.Observation{
				{Program: program, Limit: time.Second},
			}}
		},
		newObserver: func(ro host.ReadPorts) provider.Observer { return echoObserver{ro, argv} },
		// Montar os Observers nunca chama isto.
		newApplier: func(host.Ports) provider.Applier { panic("montou um Applier") },
	}
}

// Cada Observer só roda o que o próprio descritor declara, por portas que não
// escrevem, e o programa da pasta bin do devstack vence o do sistema.
func TestObservers(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, "devstack", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "ls"), []byte("#!/bin/sh\necho do devstack\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := real.NewExec(environment{home: home, dataHome: home, path: os.Getenv("PATH")}.execEnv())
	got := observers([]factory{
		fakeFactory(domain.KindTool, "ls", "ls"),
		fakeFactory(domain.KindPackage, "cat", "ls"),
	}, real.NewFS(), run)
	if len(got) != 2 {
		t.Fatalf("observers = %v", got)
	}
	st, err := got[domain.KindTool].Observe(context.Background(), domain.Resource{})
	if err != nil || st.Spec["out"] != "do devstack\n" {
		t.Errorf("tool: %+v %v", st, err)
	}
	if _, err := got[domain.KindPackage].Observe(context.Background(), domain.Resource{}); !errors.Is(err, host.ErrUndeclared) {
		t.Errorf("package rodou o comando de outro provider: %v", err)
	}
	ro := got[domain.KindTool].(echoObserver).ro
	if _, ok := ro.FS.(host.FS); ok {
		t.Error("o Observer recebeu um FS que escreve")
	}
	if _, ok := ro.Exec.(host.Exec); ok {
		t.Error("o Observer recebeu um Exec completo")
	}
}
