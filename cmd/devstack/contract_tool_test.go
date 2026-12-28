package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const miseSays = "2026.12.14 linux-x64 (2026-12-14)\n"

// toolCase é o node num host que já tem o mise fixado: sem rede, nada confere
// com o SHA-256 dele. O download é provado nos testes do provider.
func toolCase() testkit.Case {
	step := func(stdout string, args ...string) testkit.Step {
		return testkit.Step{
			Call: host.Call{
				Argv: append([]string{"mise"}, args...), Dir: "/home/pessoa/.local/share/devstack/bin", Limit: time.Minute,
			},
			Result: host.Result{Stdout: []byte(stdout)},
		}
	}
	version := step(miseSays, "--version")
	list := func(rows string) testkit.Step { return step("["+rows+"]", "ls", "--installed", "--json", "node") }
	const node = `{"version":"22.21.1","installed":true}`
	spoil := func(change func(text string) string) func(context.Context, host.Ports) error {
		return func(_ context.Context, rw host.Ports) error {
			name := rw.Home + "/.bashrc"
			text, err := rw.FS.ReadFile(name)
			if err != nil {
				return err
			}
			return rw.FS.WriteFile(name, []byte(change(string(text))), 0o644)
		}
	}
	without := func(text string) string {
		before, _, _ := strings.Cut(text, "# devstack:begin mise")
		return before
	}
	old := func(text string) string { return strings.ReplaceAll(text, "activate bash", "activate fish") }
	installed := []testkit.Step{version, list(node)}
	return testkit.Case{
		Sample: domain.Resource{Kind: domain.KindTool, ID: "node", Spec: map[string]string{
			domain.SpecMin: "22", domain.SpecBelow: "23",
		}},
		Prepare: func(_ context.Context, rw host.Ports) error {
			return errors.Join(
				rw.FS.MkdirAll(rw.Data+"/bin", 0o755),
				rw.FS.WriteFile(rw.Data+"/bin/mise", []byte("mise"), 0o755),
				rw.FS.WriteFile(rw.Home+"/.zshrc", []byte("setopt autocd"), 0o600),
			)
		},
		Script: testkit.Script{
			Absent:  []testkit.Step{version, list("")},
			Create:  []testkit.Step{version, list(""), step("", "install", "node@22")},
			Present: []testkit.Step{version, list(node), step("v22.21.1\n", "exec", "node@22.21.1", "--", "node", "--version")},
		},
		Repairs: []testkit.Repair{
			{Effect: domain.EffectRewrite, Break: spoil(without), Check: activeShells, Script: installed},
			{Effect: domain.EffectRewrite, Break: spoil(old), Check: activeShells, Script: installed},
		},
	}
}

// activeShells confere que os dois arquivos têm a ativação, uma vez.
func activeShells(_ context.Context, ro host.ReadPorts) error {
	for name, shell := range map[string]string{".bashrc": "bash", ".zshrc": "zsh"} {
		text, err := ro.FS.ReadFile(ro.Home + "/" + name)
		if err != nil {
			return err
		}
		line := fmt.Sprintf("eval \"$('%s/bin/mise' activate %s)\"", ro.Data, shell)
		if strings.Count(string(text), line) != 1 || strings.Count(string(text), "# devstack:begin mise\n") != 1 {
			return fmt.Errorf("o %s está sem a ativação: %q", name, text)
		}
	}
	return nil
}
