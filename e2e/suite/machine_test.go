//go:build e2e

package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Auxiliares dos casos que instalam. Rodam como o dono, que tem sudo sem senha,
// numa máquina descartável; nenhum serve fora dela.

const (
	siteName = "fixture-a.test"
	siteText = "<p>fixture-a</p>"
	siteConf = "/etc/nginx/sites-enabled/devstack-" + siteName + ".conf"
	siteKey  = "/etc/devstack/sites/" + siteName + ".key"
	siteCert = "/etc/devstack/sites/" + siteName + ".crt"
	caBundle = "/etc/ssl/certs/ca-certificates.crt"

	// installWait é folgado: a primeira instalação baixa o nginx, o redis, o mise
	// e o node.
	installWait = 8 * time.Minute
)

func home() string       { return os.Getenv("HOME") }
func fixtureDir() string { return filepath.Join(home(), "fixture") }

// report é a saída --json de um comando do devstack.
type report struct {
	code int
	doc  envelope
	raw  string
}

// devstack roda um comando com --json e lê a saída.
func devstack(t *testing.T, env suiteEnv, args ...string) report {
	t.Helper()
	code, out, errb := runCmdTimeout(t, installWait, env.binary, append(args, "--json")...)
	return readReport(t, strings.Join(args, " "), code, out, errb)
}

func readReport(t *testing.T, what string, code int, out, errb string) report {
	t.Helper()
	r := report{code: code, raw: "stdout:\n" + out + "\nstderr:\n" + errb}
	if err := json.Unmarshal([]byte(out), &r.doc); err != nil {
		t.Fatalf("%s: código %d, saída não é JSON: %v\n%s", what, code, err, r.raw)
	}
	if int(r.doc.Exit) != code {
		t.Fatalf("%s: o processo saiu %d e o JSON diz %d\n%s", what, code, r.doc.Exit, r.raw)
	}
	return r
}

// mustInstall roda o install, que tem de sair 0.
func mustInstall(t *testing.T, env suiteEnv, when string) report {
	t.Helper()
	r := devstack(t, env, "install")
	if r.code != int(domain.ExitOK) {
		t.Fatalf("install (%s): código %d, quer %d\n%s", when, r.code, domain.ExitOK, r.raw)
	}
	return r
}

// mustSettled confere que mais um install não muda nada: todo recurso ok, com
// changed=false.
func mustSettled(t *testing.T, env suiteEnv) {
	t.Helper()
	r := mustInstall(t, env, "de novo")
	resources := 0
	for _, it := range r.doc.Items {
		if it.State != domain.ItemOK {
			t.Errorf("install de novo: %s em %q: %s", it.ID, it.State, it.Detail)
		}
		if it.ID == "plan" {
			continue
		}
		resources++
		if it.Data["changed"] != "false" {
			t.Errorf("install de novo: %s com changed=%q, quer false", it.ID, it.Data["changed"])
		}
	}
	if resources != 6 {
		t.Errorf("install de novo: %d recursos, quer os 6 da fixture\n%s", resources, r.raw)
	}
}

func must(t *testing.T, name string, args ...string) string {
	t.Helper()
	code, out, errb := runCmdTimeout(t, 5*time.Minute, name, args...)
	if code != 0 {
		t.Fatalf("%s %s: código %d\nstdout %s\nstderr %s", name, strings.Join(args, " "), code, out, errb)
	}
	return out
}
