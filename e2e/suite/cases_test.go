//go:build e2e

package suite

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// e2eCase é um caso do e2e. consumers traz os ids de docs/consumers.md que o
// caso prova (ADR 0027); fica vazio no caso que não prova funcionalidade.
type e2eCase struct {
	name      string
	run       func(t *testing.T, env suiteEnv)
	consumers []string
}

// caseEnv diz ao processo filho qual caso rodar.
const caseEnv = "DEVSTACK_E2E_CASE"

func TestSuite(t *testing.T) {
	env, err := checkEnv()
	if err != nil {
		t.Fatal(err)
	}
	cases := casesFor(env.environment)
	if len(cases) == 0 {
		t.Fatalf("ambiente %q sem casos", env.environment)
	}
	runCases(t, "TestSuiteCase", env.environment, cases)
}

// TestSuiteCase é o processo filho do TestSuite: roda um caso só. Fora dele
// não faz nada.
func TestSuiteCase(t *testing.T) {
	name := os.Getenv(caseEnv)
	if name == "" {
		return
	}
	env, err := checkEnv()
	if err != nil {
		t.Fatal(err)
	}
	runNamed(t, env, casesFor(env.environment), name)
}

func runNamed(t *testing.T, env suiteEnv, cases []e2eCase, name string) {
	t.Helper()
	for _, c := range cases {
		if c.name == name {
			t.Run(c.name, func(t *testing.T) { c.run(t, env) })
			return
		}
	}
	t.Fatalf("caso %q não existe", name)
}

// runCases roda cada caso num processo filho, pelo teste child, e escreve no
// stdout a linha de cada um que passou (ADR 0027). O que o caso imprime volta
// pelo t.Log, sempre recuado: não há como imitar a linha, que começa na
// primeira coluna.
func runCases(t *testing.T, child, environment string, cases []e2eCase) {
	t.Helper()
	if err := checkCases(cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		counts := false
		t.Run(c.name, func(t *testing.T) { counts = runCase(t, child, c.name) })
		if !counts || len(c.consumers) == 0 {
			continue
		}
		if _, err := fmt.Printf("caso %s/%s consumidores=%s\n", environment, c.name, strings.Join(c.consumers, ",")); err != nil {
			t.Fatalf("escrever a linha do caso %s: %v", c.name, err)
		}
	}
	fmt.Printf("e2e/suite: ambiente %s: %d casos executados\n", environment, len(cases))
}

// runCase diz se o caso prova algo. O filho só sai com 0 depois das limpezas,
// sem falha nem pânico; o pulado também sai com 0, e aparece na saída, mesmo
// num subteste do caso.
func runCase(t *testing.T, child, name string) bool {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.v", "-test.timeout=5m", "-test.run=^"+child+"$")
	cmd.Env = append(os.Environ(), caseEnv+"="+name)
	cmd.WaitDelay = 10 * time.Second // processo que sobrou com a saída aberta
	raw, err := cmd.CombinedOutput()
	out := string(raw)
	t.Log("\n" + out)
	if err != nil {
		t.Fatalf("o caso falhou: %v", err)
	}
	if !strings.Contains(out, "=== RUN   "+child+"/"+name+"\n") {
		t.Fatalf("o processo filho não rodou o caso")
	}
	return !strings.Contains(out, "--- SKIP: ")
}

// checkCases recusa, antes de rodar, o nome e o id que o check-consumer.sh não
// leria, e o que se repete.
func checkCases(cases []e2eCase) error {
	validName := regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	validID := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	names := map[string]bool{}
	for _, c := range cases {
		if !validName.MatchString(c.name) || names[c.name] {
			return fmt.Errorf("caso %q: nome fora do formato ou repetido", c.name)
		}
		names[c.name] = true
		ids := map[string]bool{}
		for _, id := range c.consumers {
			if !validID.MatchString(id) || ids[id] {
				return fmt.Errorf("caso %s: consumidor %q fora do formato ou repetido", c.name, id)
			}
			ids[id] = true
		}
	}
	return nil
}
