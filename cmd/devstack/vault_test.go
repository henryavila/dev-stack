package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider/vault"
)

// vaultMachine é uma máquina com o disco e o git de verdade, dentro do sandbox. O
// cofre é um repositório local; work é a pasta de quem grava nele.
type vaultMachine struct {
	sandbox
	id                       *age.HybridIdentity
	origin, work, data, repo string
}

func newVaultMachine(t *testing.T) vaultMachine {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	s := newSandbox(t)
	s.link(t, "rm", "mv")
	m := vaultMachine{sandbox: s, id: id, origin: s.root + "/cofre.git", work: s.root + "/work", data: s.root + "/data/devstack"}
	m.repo = "file://" + m.origin
	s.git(t, s.root, "init", "-q", "--bare", m.origin)
	s.git(t, s.root, "clone", "-q", m.origin, m.work)
	m.publish(t, "A=1\n")
	return m
}

// other é outra máquina, com outra pasta de dados, o mesmo cofre e a mesma pessoa.
func (m vaultMachine) other() vaultMachine {
	m.data = m.root + "/data2/devstack"
	return m
}

func putFile(t *testing.T, name, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o700), os.WriteFile(name, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func fileText(t *testing.T, name string) string {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// publish grava uma versão nova do cofre no remoto.
func (m vaultMachine) publish(t *testing.T, env string) {
	t.Helper()
	m.publishItem(t, "env", "env-file", ".env", env)
}

func (m vaultMachine) publishItem(t *testing.T, item, kind, path, text string) {
	t.Helper()
	sealed, err := sealItem(m.id, item, kind, path, text)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, m.work+"/fixture-a.age", string(sealed))
	m.git(t, m.work, "add", "-A")
	m.git(t, m.work, "commit", "-qm", "cofre")
	m.git(t, m.work, "push", "-q", "origin", "HEAD")
}

func (m vaultMachine) exec() *real.Exec {
	return real.NewExec(append([]string{"GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C.UTF-8"}, m.env...))
}

func (m vaultMachine) ports() host.Ports {
	return host.Ports{FS: real.NewFS(), Exec: m.exec(), Data: m.data, Home: m.home}
}

func (m vaultMachine) refresh() error {
	return vault.NewVault(m.ports(), nil).Refresh(context.Background(), m.repo)
}

func (m vaultMachine) mustRefresh(t *testing.T) {
	t.Helper()
	if err := m.refresh(); err != nil {
		t.Fatal(err)
	}
}

// clone é a pasta do clone, a única com esse nome.
func (m vaultMachine) clone(t *testing.T) string {
	t.Helper()
	found, err := filepath.Glob(m.data + "/vault/????????????/.git")
	if err != nil || len(found) != 1 {
		t.Fatalf("clones = %q, %v", found, err)
	}
	return filepath.Dir(found[0])
}

func (m vaultMachine) observe(t *testing.T, r domain.Resource) (domain.State, error) {
	t.Helper()
	ro := host.ReadPorts{
		FS: real.NewFS().ReadOnly(), Exec: real.NewReadExec(m.exec(), vault.Describe().Observations), Data: m.data, Home: m.home,
	}
	return vault.NewObserver(ro).Observe(t.Context(), r)
}

func (m vaultMachine) apply(t *testing.T, r domain.Resource) error {
	t.Helper()
	putFile(t, m.data+"/identity.txt", m.id.String())
	return vault.NewApplier(m.ports()).Apply(t.Context(), domain.Action{Effect: domain.EffectCreate, Resource: r})
}

// Clona, atualiza, e sobrevive ao clone cortado e ao remoto que sumiu.
func TestCofreRefresh(t *testing.T) {
	m := newVaultMachine(t)
	putFile(t, m.data+"/vault/lixo", "de outro")
	if err := os.Rename(m.origin, m.origin+".fora"); err != nil {
		t.Fatal(err)
	}
	if err := m.refresh(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("sem remoto e sem clone: %v", err)
	}
	if err := os.Rename(m.origin+".fora", m.origin); err != nil {
		t.Fatal(err)
	}
	m.mustRefresh(t)
	clone := m.clone(t)
	if err := os.RemoveAll(clone); err != nil { // o processo morreu no meio do clone
		t.Fatal(err)
	}
	putFile(t, clone+".novo/.git/objects/pack/tmp_pack", "metade")
	m.mustRefresh(t)
	if _, err := os.Lstat(clone + ".novo"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a .novo ficou: %v", err)
	}
	m.publish(t, "A=2\n")
	m.mustRefresh(t)
	sealed := fileText(t, m.work+"/fixture-a.age")
	if fileText(t, clone+"/fixture-a.age") != sealed {
		t.Error("o pull não trouxe a versão nova")
	}
	if err := os.Rename(m.origin, m.origin+".fora"); err != nil {
		t.Fatal(err)
	}
	if err := m.refresh(); err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, domain.ErrNeedsUser) {
		t.Errorf("sem remoto e com clone: %v", err)
	}
	if fileText(t, clone+"/fixture-a.age") != sealed {
		t.Error("o clone mudou sem o remoto")
	}
}

// O commit local que não foi enviado só atrapalha quando o remoto também andou.
func TestCofreDivergencia(t *testing.T) {
	m := newVaultMachine(t)
	m.mustRefresh(t)
	clone := m.clone(t)
	putFile(t, clone+"/local", "1")
	m.git(t, clone, "add", "-A")
	m.git(t, clone, "commit", "-qm", "local")
	m.mustRefresh(t)
	m.publish(t, "A=2\n")
	if err := m.refresh(); !errors.Is(err, domain.ErrNeedsUser) || !strings.Contains(err.Error(), clone) {
		t.Errorf("divergência: %v", err)
	}
	if fileText(t, clone+"/local") != "1" {
		t.Error("o commit local sumiu")
	}
}

// A pasta que não é um clone não faz o git atualizar o repositório de cima, que
// pode ser a pasta pessoal versionada de alguém.
func TestCofrePastaQueNaoEClone(t *testing.T) {
	for _, broken := range []string{"/lixo", "/.git/lixo"} {
		m := newVaultMachine(t)
		m.mustRefresh(t)
		clone := m.clone(t)
		if err := os.RemoveAll(m.data); err != nil {
			t.Fatal(err)
		}
		m.git(t, m.root, "clone", "-q", m.origin, m.data)
		before := fileText(t, m.data+"/fixture-a.age")
		m.publish(t, "A=2\n")
		putFile(t, clone+broken, "x")
		// Sem a .git não há clone nenhum; com ela estragada, o git é que falha.
		if err := m.refresh(); err == nil || errors.Is(err, fs.ErrNotExist) != (broken == "/lixo") {
			t.Errorf("%s: %v", broken, err)
		}
		if fileText(t, m.data+"/fixture-a.age") != before {
			t.Errorf("%s: atualizou o repositório de cima", broken)
		}
	}
}

// Duas máquinas com o mesmo cofre: cada uma tem o seu registro e a sua chave, e só
// muda quando atualiza o clone dela.
func TestCofreDuasMaquinas(t *testing.T) {
	a := newVaultMachine(t)
	b := a.other()
	where := map[string]string{a.data: a.root + "/pa", b.data: a.root + "/pb"}
	item := func(m vaultMachine) domain.Resource { return envItem(where[m.data], m.repo) }
	sees := func(m vaultMachine, want string) {
		t.Helper()
		st, err := m.observe(t, item(m))
		if got := st.Spec["source"] + st.Spec[domain.SpecNote]; err != nil || !st.Exists || got != want {
			t.Errorf("%s: %+v, %v, quer %q", m.data, st, err, want)
		}
	}
	for _, m := range []vaultMachine{a, b} {
		putFile(t, where[m.data]+"/.gitignore", ".env\n")
		m.git(t, where[m.data], "init", "-q")
		m.mustRefresh(t)
		if err := m.apply(t, item(m)); err != nil {
			t.Fatal(err)
		}
		sees(m, "")
	}
	if fileText(t, a.data+"/vault/hmac.key") == fileText(t, b.data+"/vault/hmac.key") {
		t.Error("as duas máquinas têm a mesma chave")
	}
	putFile(t, where[b.data]+"/.env", "A=meu\n")
	a.publish(t, "A=2\n")
	a.mustRefresh(t)
	sees(a, "mudou")
	sees(b, "editado à mão: A: mudou")
	b.mustRefresh(t)
	sees(b, "editado à mão: A: mudou")
	if err := errors.Join(a.apply(t, item(a)), b.apply(t, item(b))); err == nil || strings.Contains(err.Error(), "meu") {
		t.Errorf("o editado: %v", err)
	}
	sees(a, "")
	if got := fileText(t, where[a.data]+"/.env") + fileText(t, where[b.data]+"/.env"); got != "A=2\nA=meu\n" {
		t.Errorf("os dois .env = %q", got)
	}
}

// O check-ignore de verdade: ignorado, não ignorado, já rastreado e fora do git.
func TestCofreCheckIgnore(t *testing.T) {
	m := newVaultMachine(t)
	m.mustRefresh(t)
	for name, c := range map[string]struct {
		rules         string
		git, tracked  bool
		refused, note string
	}{
		"ignorado":  {rules: ".env\n", git: true},
		"exposto":   {rules: "outro\n", git: true, refused: ".gitignore"},
		"rastreado": {rules: ".env\n", git: true, tracked: true, refused: ".gitignore"},
		"fora":      {rules: "", note: "fora do git"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(m.root, "p-"+name)
			putFile(t, dir+"/.gitignore", c.rules)
			if c.git {
				m.git(t, dir, "init", "-q")
			}
			if c.tracked {
				putFile(t, dir+"/.env", "A=0\n")
				m.git(t, dir, "add", "-f", ".env")
				if err := os.Remove(dir + "/.env"); err != nil {
					t.Fatal(err)
				}
			}
			err := m.apply(t, envItem(dir, m.repo))
			if c.refused != "" {
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Errorf("erro = %v", err)
				}
				if _, err := os.Lstat(dir + "/.env"); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("gravou: %v", err)
				}
				return
			}
			st, seen := m.observe(t, envItem(dir, m.repo))
			if err != nil || seen != nil || !st.Exists || !strings.Contains(st.Spec[domain.SpecNote], c.note) || (c.note == "") != (st.Spec[domain.SpecNote] == "") {
				t.Errorf("%v; %+v, %v", err, st, seen)
			}
			if info, err := os.Stat(dir + "/.env"); err != nil || info.Mode() != 0o600 {
				t.Errorf("modo: %v, %v", info, err)
			}
		})
	}
}

// O HOME que é um link, ou passa por um, é o que a pessoa configurou, e vale. Da
// pasta pessoal para baixo, o link é recusado.
func TestCofreHomePorLink(t *testing.T) {
	for name, home := range map[string]string{"o HOME é link": "/lar", "a pasta de cima é link": "/casas/home"} {
		t.Run(name, func(t *testing.T) {
			m := newVaultMachine(t)
			if err := errors.Join(os.Symlink(m.home, m.root+"/lar"), os.Symlink(m.root, m.root+"/casas")); err != nil {
				t.Fatal(err)
			}
			physical := m.home
			m.home = m.root + home
			m.publishItem(t, "tokens", "json", "~/.config/app/auth.json", `"t1"`)
			m.mustRefresh(t)
			r := domain.Resource{Kind: domain.KindVaultItem, ID: "~/.config/app/auth.json#k", Spec: map[string]string{
				"kind": "json", "path": "~/.config/app/auth.json", "key": "k", "item": "tokens", "repo": m.repo, "scope": "fixture-a",
			}}
			if err := m.apply(t, r); err != nil {
				t.Fatal(err)
			}
			if st, err := m.observe(t, r); err != nil || !st.Exists || st.Spec["path"] != r.Spec["path"] || st.Spec[domain.SpecNote] != "" {
				t.Errorf("Observe = %+v, %v", st, err)
			}
			if got := fileText(t, physical+"/.config/app/auth.json"); !strings.Contains(got, `"k": "t1"`) {
				t.Errorf("auth.json = %q", got)
			}
			if err := errors.Join(os.RemoveAll(physical+"/.config"), os.Mkdir(m.root+"/fora", 0o700), os.Symlink(m.root+"/fora", physical+"/.config")); err != nil {
				t.Fatal(err)
			}
			if err := m.apply(t, r); err == nil || !strings.Contains(err.Error(), "é um link") {
				t.Errorf("atravessou o link: %v", err)
			}
			if left, err := os.ReadDir(m.root + "/fora"); err != nil || len(left) != 0 {
				t.Errorf("gravou fora: %v, %v", left, err)
			}
		})
	}
}
