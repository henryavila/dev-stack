//go:build e2e

package suite

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// e2eCase é um caso do e2e. consumers traz os ids de docs/consumers.md que o
// caso prova (ADR 0027); fica vazio no caso que não prova funcionalidade.
type e2eCase struct {
	name      string
	run       func(t *testing.T, env suiteEnv)
	consumers []string
	limit     time.Duration // zero é o caseLimit
}

func (c e2eCase) deadline() time.Duration {
	if c.limit > 0 {
		return c.limit
	}
	return caseLimit
}

// caseEnv diz ao processo filho qual caso rodar.
const caseEnv = "DEVSTACK_E2E_CASE"

func TestSuite(t *testing.T) {
	env, err := checkEnv()
	if err != nil {
		t.Fatal(err)
	}
	cases := casesFor(env)
	if len(cases) == 0 {
		t.Fatalf("ambiente %q sem casos", env.environment)
	}
	runCases(t, caseRunner{child: "TestSuiteCase", wait: 10 * time.Second}, env.environment, cases)
}

// caseRunner roda um caso num processo filho: child é o teste que o filho
// roda, e wait, quanto esperar, depois que ele sai, por um processo que sobrou
// com a saída aberta. Passado o prazo, o caso falha.
type caseRunner struct {
	child string
	wait  time.Duration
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
	runNamed(t, env, casesFor(env), name)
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

// runCases roda cada caso num processo filho, pelo caseRunner, e escreve no
// stdout a linha de cada um que passou (ADR 0027). O que o caso imprime volta
// pelo t.Output, sempre recuado: não há como imitar a linha, que começa na
// primeira coluna.
func runCases(t *testing.T, r caseRunner, environment string, cases []e2eCase) {
	t.Helper()
	if err := checkCases(cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		counts := false
		t.Run(c.name, func(t *testing.T) { counts = r.run(t, c.name, c.deadline()) })
		if !counts || len(c.consumers) == 0 {
			continue
		}
		if _, err := fmt.Printf("caso %s/%s consumidores=%s\n", environment, c.name, strings.Join(c.consumers, ",")); err != nil {
			t.Fatalf("escrever a linha do caso %s: %v", c.name, err)
		}
	}
	fmt.Printf("e2e/suite: ambiente %s: %d casos executados\n", environment, len(cases))
}

// run diz se o caso prova algo. O filho só sai com 0 depois das limpezas, sem
// falha nem pânico: o -test.paniconexit0 troca o os.Exit(0) no meio do caso por
// pânico. O pulado também sai com 0, e aparece na saída, mesmo num subteste.
func (r caseRunner) run(t *testing.T, name string, limit time.Duration) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.v", "-test.paniconexit0", "-test.run=^"+r.child+"$")
	// O SIGQUIT faz o filho mostrar onde estava parado.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGQUIT) }
	cmd.Env = append(os.Environ(), caseEnv+"="+name)
	cmd.WaitDelay = r.wait
	// A saída volta enquanto o caso roda: o job cortado no meio dele a deixa no
	// log. O t.Output recua cada linha, como o t.Log.
	var raw bytes.Buffer
	both := io.MultiWriter(&raw, t.Output())
	cmd.Stdout, cmd.Stderr = both, both
	err := cmd.Run()
	out := raw.String()
	if err != nil {
		t.Fatalf("o caso falhou: %v", err)
	}
	if !strings.Contains(out, "=== RUN   "+r.child+"/"+name+"\n") {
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
