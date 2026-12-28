package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	lockName = ".devstack/devstack.lock"
	lockItem = "devstack/version"
	prodTOML = "schema = 1\n[project]\nid = \"fixture-a\"\n[profiles.dev]\n[profiles.prod]\n"
)

func lockOf(version string) string {
	sum := strings.Repeat("0", 64)
	return "schema = 1\n[devstack]\nversion = \"" + version + "\"\n[devstack.sha256]\n" +
		"linux-amd64 = \"" + sum + "\"\nlinux-arm64 = \"" + sum + "\"\n"
}

// Em prod vale a versão exata do lock (D05-54); nos outros perfis ele não é
// exigido.
func TestCheckLock(t *testing.T) {
	empty := wanted{"check", domain.ItemSkip, nil}
	item := func(state domain.ItemState, parts ...string) []wanted {
		return []wanted{{lockItem, state, parts}, empty}
	}
	broken := []wanted{{"validate:" + lockName, domain.ItemFail, []string{"linha 1"}}}
	cases := []struct {
		name, profile, lock, version string
		want                         []wanted
	}{
		{"igual", "prod", lockOf("v0.1.0"), "v0.1.0", item(domain.ItemOK)},
		{"diferente", "prod", lockOf("v0.2.0"), "v0.1.0", item(domain.ItemFail, "v0.2.0", "v0.1.0")},
		{"pseudo-versão não é a do lock", "prod", lockOf("v0.1.0"), "v0.1.0+dirty",
			item(domain.ItemFail, "v0.1.0", "v0.1.0+dirty")},
		{"ausente", "prod", "", "v0.1.0", item(domain.ItemFail, lockName, "v0.1.0")},
		{"ausente e sem versão", "prod", "", "", item(domain.ItemFail, lockName)},
		{"corrompido", "prod", "x\n", "v0.1.0", broken},
		{"corrompido em dev", "dev", "x\n", "v0.1.0", broken},
		{"sem versão", "prod", lockOf("v0.1.0"), "", item(domain.ItemUnverified, "v0.1.0")},
		{"devel", "prod", lockOf("v0.1.0"), "(devel)", item(domain.ItemUnverified, "v0.1.0", "(devel)")},
		{"dev sem lock", "dev", "", "v0.1.0", []wanted{empty}},
		{"dev com outra versão", "dev", lockOf("v0.2.0"), "v0.1.0", []wanted{empty}},
		{"base sem lock", "", "", "v0.1.0", []wanted{empty}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{mainFile: prodTOML}
			if c.lock != "" {
				files[lockName] = c.lock
			}
			d := app.ReadDeps{FS: newWorld(t, files).disk.ReadOnly(), Version: c.version}
			got := runCheck(context.Background(), d, app.CheckInput{Dir: dir, Profile: c.profile})
			check(t, got, c.want...)
			for _, it := range got {
				if it.ID == lockItem && it.State != domain.ItemOK && it.Hint == "" {
					t.Errorf("%+v sem o que fazer", it)
				}
			}
		})
	}
}

// Fora da faixa de project.devstack, o item do lock ainda diz o que fazer.
func TestCheckLockComFaixa(t *testing.T) {
	ranged := strings.Replace(prodTOML, "[profiles.dev]", "devstack = \">=1\"\n[profiles.dev]", 1)
	w := newWorld(t, map[string]string{mainFile: ranged, lockName: lockOf("v1.0.0")})
	d := app.ReadDeps{FS: w.disk.ReadOnly(), Version: "v0.1.0"}
	check(t, runCheck(context.Background(), d, app.CheckInput{Dir: dir, Profile: "prod"}),
		wanted{itemFile, domain.ItemFail, []string{"project.devstack"}},
		wanted{lockItem, domain.ItemFail, []string{"v1.0.0", "v0.1.0"}})
}

// Pasta no lugar do lock: não deu para ver, como no devstack.toml.
func TestCheckLockQueNaoEArquivo(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: prodTOML})
	if err := w.disk.MkdirAll(dir+"/"+lockName, 0o755); err != nil {
		t.Fatal(err)
	}
	d := app.ReadDeps{FS: w.disk.ReadOnly(), Version: "v0.1.0"}
	check(t, runCheck(context.Background(), d, app.CheckInput{Dir: dir, Profile: "prod"}),
		wanted{"validate:" + lockName, domain.ItemUnverified, []string{"arquivo comum"}})
}

// Com recurso no perfil o item do lock sai também, antes dos recursos, e só
// ele basta para o check sair 1.
func TestCheckLockComRecurso(t *testing.T) {
	const withApt = prodTOML + "apt = [\"bash\"]\n"
	w := newWorld(t, map[string]string{mainFile: withApt, lockName: lockOf("v0.2.0")})
	m := newMachine()
	m.set(pkg("bash"))
	d := app.ReadDeps{FS: w.disk.ReadOnly(), Observers: m.observers(), Version: "v0.1.0"}
	got := runCheck(context.Background(), d, app.CheckInput{Dir: dir, Profile: "prod"})
	check(t, got, wanted{lockItem, domain.ItemFail, []string{"v0.2.0", "v0.1.0"}},
		wanted{"package/bash", domain.ItemOK, nil})
	var states []domain.ItemState
	for _, it := range got {
		states = append(states, it.State)
	}
	if code := domain.ExitFor(states); code != domain.ExitFail {
		t.Errorf("código = %d, quer %d", code, domain.ExitFail)
	}
}
