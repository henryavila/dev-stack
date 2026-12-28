//go:build e2e

package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// containerDonoCases são os casos do usuário com sudo sem senha (ADR 0028,
// item 4).
func containerDonoCases() []e2eCase {
	return []e2eCase{
		{name: "fixture_validate", run: caseFixtureValidate},
		{name: "site_com_cadeado", run: caseSiteLock, consumers: []string{"app-a-site"}},
	}
}

// caseFixtureValidate confere o que os casos de instalação vão precisar: o
// usuário tem sudo sem senha, e o projeto-fixture é válido e sem aviso. Aviso
// sai como item a mais, como o de um mise.toml que discorda do devstack.toml.
func caseFixtureValidate(t *testing.T, env suiteEnv) {
	t.Helper()
	code, out, errb := runCmd(t, "sudo", "-n", "true")
	if code != 0 {
		t.Fatalf("sudo -n true: código %d, stdout %q, stderr %q", code, out, errb)
	}
	// escolha do executor: o run.sh copia a fixture para $HOME/fixture.
	project := filepath.Join(os.Getenv("HOME"), "fixture")
	code, out, errb = runCmd(t, env.binary, "validate", "--project", project, "--json")
	if code != int(domain.ExitOK) {
		t.Fatalf("validate: código %d, stdout %q, stderr %q", code, out, errb)
	}
	var doc envelope
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("validate: saída não é JSON: %v\n%s", err, out)
	}
	if len(doc.Items) != 1 || doc.Items[0].State != domain.ItemOK || doc.Items[0].Data["project"] != "fixture-a" {
		t.Fatalf("validate: itens = %+v, quer só o projeto fixture-a em %q", doc.Items, domain.ItemOK)
	}
}
