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
	personalTool(t, env)
}

// personalTool faz a máquina de quem já usava o mise: a ferramenta dela, um node
// que só diz a versão, nasce no mise dela antes de o bloco do devstack existir, e
// só então o install o grava. Ela continua valendo na pasta que a pede, e a
// fixture continua com a 22.
func personalTool(t *testing.T, env suiteEnv) {
	t.Helper()
	fake, other := filepath.Join(home(), "node-da-pessoa"), filepath.Join(home(), "outro")
	mine := filepath.Join(home(), ".local", "share", "mise")
	t.Cleanup(func() {
		for _, dir := range []string{fake, other, mine} {
			if err := os.RemoveAll(dir); err != nil {
				t.Errorf("limpeza: %v", err)
			}
		}
	})
	writeText(t, filepath.Join(fake, "bin", "node"), "#!/bin/sh\necho v20.0.0-da-pessoa\n", 0o755)
	writeText(t, filepath.Join(other, "mise.toml"), "[tools]\nnode = \"20.0.0\"\n", 0o644)
	dropBlock(t)
	// Sem shell e sem variável nenhuma do devstack.
	must(t, "env", "-i", "HOME="+home(), "PATH=/usr/bin:/bin", filepath.Join(dataDir(), "bin", "mise"), "link", "node@20.0.0", fake)
	if _, err := os.Lstat(filepath.Join(mine, "installs", "node", "20.0.0")); err != nil {
		t.Fatalf("a ferramenta não nasceu no mise da pessoa: %v", err)
	}

	if got := mustInstall(t, env, "com o mise da pessoa").item("tool/node").Data["changed"]; got != "true" {
		t.Errorf("sem o bloco no .bashrc, tool/node saiu com changed=%q", got)
	}
	if got := newShell(t, other, "node --version"); got != "v20.0.0-da-pessoa" {
		t.Errorf("a ferramenta da pessoa sumiu: node --version = %q", got)
	}
	if got := newShell(t, fixtureDir(), "node --version"); !strings.HasPrefix(got, "v22.") {
		t.Errorf("com a ferramenta da pessoa, a fixture ficou com o node %q", got)
	}
}

// dropBlock tira o bloco do devstack do .bashrc.
func dropBlock(t *testing.T) {
	t.Helper()
	const begin, end = "# devstack:begin mise\n", "# devstack:end mise\n"
	name := filepath.Join(home(), ".bashrc")
	before, rest, found := strings.Cut(readText(t, name), begin)
	_, after, closed := strings.Cut(rest, end)
	if !found || !closed {
		t.Fatal("o .bashrc não tem o bloco do devstack")
	}
	writeText(t, name, before+after, 0o644)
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
// criar: sem isso, o caso não provaria nada. A outra gravação, a limpeza do
// cache, é por sorteio, em cerca de 1% das chamadas: a falta do
// MISE_CACHE_PRUNE_AGE só cairia aqui por sorte, e quem a pega é o teste de
// unidade TestAmbienteDoMise. A máquina fica com a fixture instalada.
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
