package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider/vault"
)

// ignoredProject é um projeto com git e com o .env ignorado.
func (m vaultMachine) ignoredProject(t *testing.T, name, rules string) string {
	t.Helper()
	dir := filepath.Join(m.root, name)
	putFile(t, dir+"/.gitignore", rules)
	m.git(t, dir, "init", "-q")
	return dir
}

func gone(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s existe: %v", name, err)
	}
}

func fails(t *testing.T, err error, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("erro = %v, quer %q", err, part)
		}
	}
}

// No binário: o .env de um projeto virou link, e o outro projeto é aplicado.
func TestBinarioCofreLink(t *testing.T) {
	traps := trapParent(t)
	m := newVaultMachine(t)
	m.mustRefresh(t)
	putFile(t, m.data+"/identity.txt", m.id.String())
	for _, name := range []string{"pa", "pb"} {
		m.register(t, name, "schema = 1\n[project]\nid = \""+name+"\"\n[vault]\nrepo = \""+m.repo+
			"\"\nscope = \"fixture-a\"\n[vault.items.env]\nkind = \"env-file\"\npath = \".env\"\n")
		m.ignoredProject(t, name, ".env\n")
	}
	putFile(t, m.root+"/alheio", "A=alheio\n")
	if err := os.Symlink(m.root+"/alheio", m.root+"/pa/.env"); err != nil {
		t.Fatal(err)
	}
	r := m.result(t, "install")
	if text := strings.Join(r.items, "\n"); !strings.Contains(text, "vault-item/pb/env: aplicado: create") {
		t.Errorf("código %d\n%s", r.code, text)
	}
	if got := fileText(t, m.root+"/pb/.env") + fileText(t, m.root+"/alheio"); got != "A=1\nA=alheio\n" {
		t.Errorf("os dois arquivos = %q", got)
	}
	untouched(t, traps)
}

// swapFS troca o disco logo depois de o applied.json ser gravado.
type swapFS struct {
	host.FS
	swap func()
}

func (f *swapFS) WriteFile(name string, data []byte, mode fs.FileMode) error {
	err := f.FS.WriteFile(name, data, mode)
	if swap := f.swap; swap != nil && filepath.Base(name) == "applied.json" && strings.Contains(string(data), "next") {
		f.swap = nil
		swap()
	}
	return err
}

// A pasta que vira link durante a gravação do applied.json: nada é criado nem
// apagado do outro lado.
func TestCofreLinkNoMeio(t *testing.T) {
	m := newVaultMachine(t)
	m.publishItem(t, "env", "env-file", "sub/funda/.env", "A=1\n")
	m.mustRefresh(t)
	putFile(t, m.data+"/identity.txt", m.id.String())
	dir, out := m.ignoredProject(t, "p", ".env\n"), m.root+"/fora"
	putFile(t, dir+"/sub/x", "")
	putFile(t, out+"/.devstack-77", "de outro")
	ports := m.ports()
	swapped := false
	ports.FS = &swapFS{FS: ports.FS, swap: func() {
		swapped = true
		if err := errors.Join(os.RemoveAll(dir+"/sub"), os.Symlink(out, dir+"/sub")); err != nil {
			t.Error(err)
		}
	}}
	r := envItem(dir, m.repo)
	r.Spec["path"] = "sub/funda/.env"
	fails(t, vault.NewApplier(ports).Apply(t.Context(), domain.Action{Effect: domain.EffectCreate, Resource: r}), "é um link")
	left, err := os.ReadDir(out)
	if !swapped || err != nil || len(left) != 1 || left[0].Name() != ".devstack-77" {
		t.Errorf("trocou %v; do outro lado: %v, %v", swapped, left, err)
	}
}

// sentinelScript é um programa que só marca que rodou.
func sentinelScript(t *testing.T, name, mark string) {
	t.Helper()
	putFile(t, name, "#!/bin/sh\n: > '"+mark+"'\nexit 1\n")
	if err := os.Chmod(name, 0o755); err != nil {
		t.Fatal(err)
	}
}

// O config do projeto não escolhe comando para o devstack rodar.
func TestCofreConfigDoProjeto(t *testing.T) {
	m := newVaultMachine(t)
	m.mustRefresh(t)
	mark := m.root + "/rodou"
	sentinelScript(t, m.root+"/hook", mark)
	dir := m.ignoredProject(t, "p", ".env\n")
	m.git(t, dir, "add", "-A")
	m.git(t, dir, "commit", "-qm", "p")
	m.git(t, dir, "config", "core.fsmonitor", m.root+"/hook")
	if err := m.apply(t, envItem(dir, m.repo)); err != nil {
		t.Fatal(err)
	}
	if st, err := m.observe(t, envItem(dir, m.repo)); err != nil || st.Spec[domain.SpecNote] != "" {
		t.Errorf("Observe = %+v, %v", st, err)
	}
	gone(t, mark)
	// O .gitignore que falta no disco e nos objetos seria buscado no remoto.
	blob, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD:.gitignore").Output()
	if err != nil {
		t.Fatal(err)
	}
	m.git(t, dir, "config", "--unset", "core.fsmonitor")
	m.git(t, dir, "update-index", "--skip-worktree", ".gitignore")
	for key, value := range map[string]string{
		"core.repositoryformatversion": "1", "extensions.partialClone": "origin", "remote.origin.promisor": "true",
		"remote.origin.url": "ext::" + m.root + "/hook", "protocol.ext.allow": "always",
	} {
		m.git(t, dir, "config", key, value)
	}
	if err := errors.Join(os.Remove(dir+"/.gitignore"), os.Remove(dir+"/.env"), os.Remove(dir+"/.git/objects/"+string(blob[:2])+"/"+strings.TrimSpace(string(blob[2:])))); err != nil {
		t.Fatal(err)
	}
	if err := m.apply(t, envItem(dir, m.repo)); err == nil {
		t.Error("gravou sem saber se o git ignora")
	}
	gone(t, mark)
}

// Nem o hook que a pessoa pôs para todo repositório roda no clone do cofre.
func TestCofreHooksDaPessoa(t *testing.T) {
	m := newVaultMachine(t)
	mark := m.root + "/rodou"
	for _, hook := range []string{"post-checkout", "post-merge", "reference-transaction", "fsmonitor"} {
		sentinelScript(t, m.root+"/hooks/"+hook, mark)
	}
	putFile(t, m.home+"/.gitconfig", "[core]\n\thooksPath = "+m.root+"/hooks\n\tfsmonitor = "+m.root+"/hooks/fsmonitor\n")
	m.mustRefresh(t)
	gone(t, mark)
	if err := os.Rename(m.home+"/.gitconfig", m.root+"/guardado"); err != nil {
		t.Fatal(err)
	}
	m.publish(t, "A=2\n")
	if err := os.Rename(m.root+"/guardado", m.home+"/.gitconfig"); err != nil {
		t.Fatal(err)
	}
	gone(t, mark)
	m.mustRefresh(t)
	gone(t, mark)
}

// Quem diz se o destino é ignorado é o repositório onde ele cai.
func TestCofreRepositorioAninhado(t *testing.T) {
	m := newVaultMachine(t)
	m.publishItem(t, "env", "env-file", "sub/nova/.env", "A=1\n")
	m.mustRefresh(t)
	dir := m.ignoredProject(t, "p", "sub/\n")
	putFile(t, dir+"/sub/x", "")
	r := envItem(dir, m.repo)
	r.Spec["path"] = "sub/nova/.env"
	if err := m.apply(t, r); err != nil { // sub ainda é do repositório de fora
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir + "/sub/nova"); err != nil {
		t.Fatal(err)
	}
	m.git(t, dir+"/sub", "init", "-q")
	fails(t, m.apply(t, r), ".gitignore")
	gone(t, dir+"/sub/nova")
}

// O remoto que estava vazio, e ganhou outro ramo, é clonado de novo.
func TestCofreRemotoVazio(t *testing.T) {
	m := newVaultMachine(t)
	m.origin = m.root + "/vazio.git"
	m.repo = "file://" + m.origin
	m.git(t, m.root, "init", "-q", "--bare", m.origin)
	m.mustRefresh(t)
	m.mustRefresh(t) // ainda vazio
	clone := m.clone(t)
	m.git(t, m.work, "push", "-q", m.origin, "HEAD:refs/heads/outro")
	m.git(t, m.origin, "symbolic-ref", "HEAD", "refs/heads/outro")
	m.mustRefresh(t)
	if fileText(t, clone+"/fixture-a.age") != fileText(t, m.work+"/fixture-a.age") {
		t.Error("não clonou de novo")
	}
}

// O ramo que sumiu do remoto: sem nada só daqui, clona de novo; com commit,
// arquivo ou stash, quem decide é a pessoa.
func TestCofreRamoSumiu(t *testing.T) {
	for name, c := range map[string]struct {
		mine func(m vaultMachine, clone string)
		kept string
	}{
		"nada": {func(vaultMachine, string) {}, ""},
		"commit": {func(m vaultMachine, clone string) {
			putFile(t, clone+"/local", "1")
			m.git(t, clone, "add", "-A")
			m.git(t, clone, "commit", "-qm", "local")
		}, "/local"},
		"arquivo": {func(_ vaultMachine, clone string) { putFile(t, clone+"/local", "1") }, "/local"},
		"stash": {func(m vaultMachine, clone string) {
			putFile(t, clone+"/fixture-a.age", "1")
			m.git(t, clone, "stash", "-q")
		}, "/.git/refs/stash"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newVaultMachine(t)
			m.mustRefresh(t)
			clone := m.clone(t)
			c.mine(m, clone)
			m.git(t, m.work, "checkout", "-qb", "outro")
			m.publish(t, "A=2\n")
			m.git(t, m.origin, "symbolic-ref", "HEAD", "refs/heads/outro")
			m.git(t, m.origin, "update-ref", "-d", "refs/heads/main")
			for range 2 {
				err := m.refresh()
				if c.kept == "" {
					if err != nil || fileText(t, clone+"/fixture-a.age") != fileText(t, m.work+"/fixture-a.age") {
						t.Errorf("não clonou de novo: %v", err)
					}
					continue
				}
				if !errors.Is(err, domain.ErrNeedsUser) {
					t.Errorf("erro = %v", err)
				}
				fails(t, err, clone)
				if _, err := os.Lstat(clone + c.kept); err != nil {
					t.Error(err)
				}
			}
			gone(t, clone+".novo")
		})
	}
}

// Os outros erros dizem a pasta e o que fazer: o pull e o .age cortado.
func TestCofreErroDizAPasta(t *testing.T) {
	m := newVaultMachine(t)
	m.mustRefresh(t)
	clone, dir := m.clone(t), m.ignoredProject(t, "p", ".env\n")
	age := fileText(t, clone+"/fixture-a.age")
	for _, broken := range []string{age[:len(age)/2], "", strings.Replace(age, "AGE", "XXX", 1)} {
		putFile(t, clone+"/fixture-a.age", broken)
		fails(t, m.apply(t, envItem(dir, m.repo)), clone, "apague a pasta")
		gone(t, dir+"/.env")
	}
	putFile(t, clone+"/fixture-a.age", age)
	if err := os.Rename(m.origin, m.origin+".fora"); err != nil {
		t.Fatal(err)
	}
	fails(t, m.refresh(), clone, "git pull")
}

// O git nunca pergunta usuário nem senha, e só a pessoa entra na pasta do clone.
func TestCofreSemPergunta(t *testing.T) {
	m := newVaultMachine(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	log := m.root + "/chamadas"
	m.program(t, "git", "printf '%s\\n' \"$GIT_TERMINAL_PROMPT $*\" >> '"+log+"'\nexec '"+git+"' \"$@\"\n")
	m.mustRefresh(t)
	m.mustRefresh(t)
	if info, err := os.Stat(m.data + "/vault"); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("Data/vault: %v, %v", info, err)
	}
	calls := strings.Split(strings.TrimSpace(fileText(t, log)), "\n")
	if len(calls) != 2 || !strings.Contains(calls[0], " clone ") || !strings.Contains(calls[1], " pull ") {
		t.Errorf("chamadas = %q", calls)
	}
	for _, call := range calls {
		if !strings.HasPrefix(call, "0 ") {
			t.Errorf("sem GIT_TERMINAL_PROMPT=0: %q", call)
		}
	}
}
