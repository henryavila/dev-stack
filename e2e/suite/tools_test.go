//go:build e2e

package suite

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// caseRedis não muda nada: a máquina fica com a fixture instalada.
func caseRedis(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	mustPing(t)
	if got := strings.TrimSpace(must(t, "systemctl", "is-enabled", redisUnit)); got != "enabled" {
		t.Errorf("a unit do redis está %q, quer habilitada para o boot", got)
	}
}

func pingRedis() (string, error) {
	c, err := net.DialTimeout("tcp", "127.0.0.1:6379", 2*time.Second)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if err := c.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return "", err
	}
	if _, err := c.Write([]byte("PING\r\n")); err != nil {
		return "", err
	}
	buf := make([]byte, 64)
	n, err := c.Read(buf)
	return string(buf[:n]), err
}

func mustPing(t *testing.T) {
	t.Helper()
	if got, err := pingRedis(); err != nil || got != "+PONG\r\n" {
		t.Fatalf("PING na 6379: %q, %v", got, err)
	}
}

// caseNodeNewShell deixa a máquina com a fixture instalada; o mise da pessoa,
// que o caso inventa, sai no fim.
func caseNodeNewShell(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	if got := newShell(t, fixtureDir(), "node --version"); !strings.HasPrefix(got, "v22.") {
		t.Fatalf("node --version num shell novo, na fixture: %q, quer a 22", got)
	}
	if got := newShell(t, fixtureDir(), "command -v node"); !strings.HasPrefix(got, dataDir()+"/") {
		t.Errorf("o node do shell novo é %q, quer o do devstack", got)
	}
	personalTool(t)
}

// personalTool põe uma ferramenta própria da pessoa no mise dela, sem rede: um
// node que só diz a versão. Ela continua valendo na pasta que a pede, e a
// fixture continua com a 22.
func personalTool(t *testing.T) {
	t.Helper()
	fake, other := filepath.Join(home(), "node-da-pessoa"), filepath.Join(home(), "outro")
	t.Cleanup(func() {
		for _, dir := range []string{fake, other, filepath.Join(home(), ".local", "share", "mise")} {
			if err := os.RemoveAll(dir); err != nil {
				t.Errorf("limpeza: %v", err)
			}
		}
	})
	writeText(t, filepath.Join(fake, "bin", "node"), "#!/bin/sh\necho v20.0.0-da-pessoa\n", 0o755)
	writeText(t, filepath.Join(other, "mise.toml"), "[tools]\nnode = \"20.0.0\"\n", 0o644)
	newShell(t, home(), "mise link node@20.0.0 "+fake)
	if got := newShell(t, other, "node --version"); got != "v20.0.0-da-pessoa" {
		t.Errorf("a ferramenta da pessoa sumiu: node --version = %q", got)
	}
	if got := newShell(t, fixtureDir(), "node --version"); !strings.HasPrefix(got, "v22.") {
		t.Errorf("com a ferramenta da pessoa, a fixture ficou com o node %q", got)
	}
}

// newShell abre um bash interativo na pasta e devolve a última linha que ele
// escreveu. Sem sessão própria, ele pararia com SIGTTOU ao pegar o terminal.
func newShell(t *testing.T, dir, command string) string {
	t.Helper()
	code, out, errb := runCmdTimeout(t, time.Minute, "setsid", "-w", "env", "-C", dir, "bash", "-ic", command)
	if code != 0 {
		t.Fatalf("bash -ic %q em %s: código %d, stdout %q, stderr %q", command, dir, code, out, errb)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}

// caseMiseCache apaga o arquivo em que o mise guarda a versão nova dele, e o check
// não o refaz. Antes, a mesma chamada sem a variável que o desliga tem de o
// criar: sem isso, o caso não provaria nada. A máquina fica com a fixture
// instalada.
func caseMiseCache(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	root := filepath.Join(dataDir(), "mise")
	dropMiseVersion(t, root)
	must(t, "env", "-u", "CI", "MISE_DATA_DIR="+root, "MISE_CACHE_DIR="+root+"/cache", "MISE_STATE_DIR="+root+"/state",
		"MISE_CONFIG_DIR="+root+"/config", "MISE_NO_CONFIG=1", "MISE_YES=1", "MISE_OFFLINE=1", "MISE_AUTO_INSTALL=0",
		"MISE_CACHE_PRUNE_AGE=0s", filepath.Join(dataDir(), "bin", "mise"), "--version")
	if len(miseVersion(t, root)) == 0 {
		t.Fatal("sem a variável, o mise não gravou o arquivo; não prova nada")
	}
	dropMiseVersion(t, root)

	before := portrait(t)
	if r := devstack(t, env, "check", "--project", fixtureDir()); r.code != int(domain.ExitOK) {
		t.Fatalf("check com tudo instalado: código %d\n%s", r.code, r.raw)
	}
	mustBeSame(t, "check sem a versão nova do mise no cache", before, portrait(t))
	if got := miseVersion(t, root); len(got) != 0 {
		t.Errorf("o check gravou %q", got)
	}
}

// miseVersion são os arquivos da versão nova no cache do mise do devstack.
func miseVersion(t *testing.T, root string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(root, "cache", "latest-version*"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func dropMiseVersion(t *testing.T, root string) {
	t.Helper()
	for _, name := range miseVersion(t, root) {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
}
