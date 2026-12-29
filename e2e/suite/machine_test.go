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
	siteConf = "/etc/nginx/sites-enabled/zz-devstack-" + siteName + ".conf"
	siteKey  = "/etc/devstack/sites/" + siteName + ".key"
	siteCert = "/etc/devstack/sites/" + siteName + ".crt"
	caBundle = "/etc/ssl/certs/ca-certificates.crt"

	redisUnit = "redis-server.service"
	redisRef  = "service/redis"
	siteRef   = "site/" + siteName

	// installWait é folgado: a primeira instalação baixa o nginx, o redis, o mise
	// e o node.
	installWait = 8 * time.Minute
)

func home() string       { return os.Getenv("HOME") }
func fixtureDir() string { return filepath.Join(home(), "fixture") }
func dataDir() string    { return filepath.Join(home(), ".local", "share", "devstack") }
func stateDir() string   { return filepath.Join(home(), ".local", "state", "devstack") }

// report é a saída --json de um comando do devstack.
type report struct {
	code int
	doc  envelope
	raw  string
}

// devstack roda um comando com --json e lê a saída.
func devstack(t *testing.T, env suiteEnv, args ...string) report {
	t.Helper()
	argv := env.command(append(args, "--json")...)
	if env.login { // como o inLoginShell
		argv = append([]string{"setsid", "-w"}, argv...)
	}
	code, out, errb := runCmdTimeout(t, installWait, argv[0], argv[1:]...)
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

func (r report) item(id string) envelopeItem {
	for _, it := range r.doc.Items {
		if it.ID == id {
			return it
		}
	}
	return envelopeItem{}
}

// mustFail confere o código 1 e o item que falhou, e devolve o texto dele.
func (r report) mustFail(t *testing.T, what, id string) string {
	t.Helper()
	it := r.item(id)
	if r.code != int(domain.ExitFail) || it.State != domain.ItemFail {
		t.Fatalf("%s: código %d com %s em %q, quer %d em %q\n%s",
			what, r.code, id, it.State, domain.ExitFail, domain.ItemFail, r.raw)
	}
	return it.Detail
}

// ready deixa a fixture registrada e instalada, com tudo de pé. É por onde
// começa todo caso que a espera: o anterior pode ter parado no meio.
func ready(t *testing.T, env suiteEnv) {
	t.Helper()
	register(t, env)
	mustInstall(t, env, "partida do caso")
}

func register(t *testing.T, env suiteEnv) {
	t.Helper()
	if r := devstack(t, env, "project", "add", fixtureDir()); r.code != int(domain.ExitOK) {
		t.Fatalf("project add: código %d\n%s", r.code, r.raw)
	}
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
	if resources != 7 {
		t.Errorf("install de novo: %d recursos, quer os 7 da fixture\n%s", resources, r.raw)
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

// sudo roda como root o que o caso precisa para preparar ou conferir a máquina.
func sudo(t *testing.T, args ...string) string {
	t.Helper()
	return must(t, "sudo", append([]string{"-n", "--"}, args...)...)
}

// sudoLater é o sudo das limpezas: roda também com o caso já falhado, e uma
// falha dele também falha o caso.
func sudoLater(t *testing.T, args ...string) {
	t.Helper()
	t.Cleanup(func() {
		if code, out, errb := runCmd(t, "sudo", append([]string{"-n", "--"}, args...)...); code != 0 {
			t.Errorf("limpeza %q: código %d, stdout %q, stderr %q", args, code, out, errb)
		}
	})
}

func readText(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeText(t *testing.T, name, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// appendRoot soma uma linha a um arquivo do sistema, como quem o edita à mão.
func appendRoot(t *testing.T, name, line string) {
	t.Helper()
	sudo(t, "sh", "-c", `printf '%s\n' "$1" >> "$2"`, "sh", line, name)
}
