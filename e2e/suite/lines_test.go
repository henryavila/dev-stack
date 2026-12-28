//go:build e2e

package suite

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	linesEnv    = "DEVSTACK_E2E_LINES"
	forgedLine  = "caso container/forjado consumidores=app-a-redis"
	lineOfAfter = "caso container/depois consumidores=app-a-redis"
)

// lineScenario é uma lista de casos que roda num processo filho. O caso
// "depois", que passa, vem sempre no fim da lista.
type lineScenario struct {
	name  string
	run   func(t *testing.T, env suiteEnv)
	ids   []string
	lines []string
	fails bool
}

func lineScenarios() []lineScenario {
	pass := func(*testing.T, suiteEnv) {}
	redis := []string{"app-a-redis"}
	only := []string{lineOfAfter}
	return []lineScenario{
		{name: "passa", run: pass, ids: []string{"app-a-redis", "app-a-site"},
			lines: []string{"caso container/passa consumidores=app-a-redis,app-a-site", lineOfAfter}},
		{name: "sem_consumidor", run: pass, lines: only},
		{name: "falha", run: func(t *testing.T, _ suiteEnv) { t.Error("falha") }, ids: redis, lines: only, fails: true},
		{name: "subteste_falha", ids: redis, lines: only, fails: true, run: func(t *testing.T, _ suiteEnv) {
			t.Run("dentro", func(t *testing.T) { t.Error("falha") })
		}},
		{name: "limpeza_falha", ids: redis, lines: only, fails: true, run: func(t *testing.T, _ suiteEnv) {
			t.Cleanup(func() { t.Error("falha na limpeza") })
		}},
		{name: "pulado", ids: redis, lines: only, run: func(*testing.T, suiteEnv) {
			fmt.Print("sem quebra--- SKIP: TestLinesCase/pulado/dentro (0.00s)\n") // o que o pacote testing escreve
		}},
		{name: "panico", ids: redis, lines: only, fails: true, run: func(*testing.T, suiteEnv) { panic("de propósito") }},
		{name: "panico_na_limpeza", ids: redis, lines: only, fails: true, run: func(t *testing.T, _ suiteEnv) {
			t.Cleanup(func() { panic("de propósito") })
		}},
		{name: "paralelo_falha", ids: redis, lines: only, fails: true, run: func(t *testing.T, _ suiteEnv) {
			t.Parallel()
			t.Error("falha")
		}},
		{name: "forja", ids: []string{"app-a-site"}, run: forgeLine,
			lines: []string{"caso container/forja consumidores=app-a-site", lineOfAfter}},
		{name: "id_com_caixa", run: pass, ids: []string{"App_A"}, fails: true},
		{name: "id_com_quebra", run: pass, ids: []string{"app-a\n" + forgedLine}, fails: true},
		{name: "id_vazio", run: pass, ids: []string{""}, fails: true},
		{name: "id_repetido", run: pass, ids: []string{"app-a-redis", "app-a-redis"}, fails: true},
		{name: "nome com espaço", run: pass, ids: redis, fails: true},
		{name: "depois", run: pass, ids: redis, fails: true},
	}
}

// forgeLine escreve a linha por todo caminho que um caso usa sem querer.
func forgeLine(t *testing.T, _ suiteEnv) {
	t.Helper()
	fmt.Println(forgedLine)
	t.Log("\n" + forgedLine)
	cmd := exec.Command("echo", forgedLine)
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("echo: %v", err)
	}
}

// TestCaseLines roda cada cenário num processo filho, porque o caso que falha
// derruba a suíte dele, e lê o stdout.
func TestCaseLines(t *testing.T) {
	if os.Getenv(linesEnv) != "" {
		t.Fatalf("%s é só do processo filho", linesEnv)
	}
	for _, s := range lineScenarios() {
		t.Run(s.name, func(t *testing.T) {
			lines, all, err := runScenario(t, s.name)
			if (err != nil) != s.fails {
				t.Errorf("erro do filho = %v, quer falha = %v\n%s", err, s.fails, all)
			}
			if !slices.Equal(lines, s.lines) {
				t.Errorf("linhas = %q, quer %q\n%s", lines, s.lines, all)
			}
		})
	}
}

func runScenario(t *testing.T, name string) ([]string, string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.v", "-test.run=^TestCaseLinesChild$")
	cmd.Env = append(os.Environ(), linesEnv+"="+name)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if !strings.Contains(out.String(), "=== RUN   TestCaseLinesChild") {
		t.Fatalf("o filho não rodou: %v\n%s", err, errb.String())
	}
	var lines []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "caso ") {
			lines = append(lines, line)
		}
	}
	return lines, out.String() + errb.String(), err
}

// TestCaseLinesChild é a suíte do cenário, no processo filho do TestCaseLines;
// fora dele não faz nada.
func TestCaseLinesChild(t *testing.T) {
	if name := os.Getenv(linesEnv); name != "" {
		runCases(t, "TestLinesCase", "container", scenarioCases(t, name))
	}
}

// TestLinesCase faz o papel do TestSuiteCase para os casos do cenário.
func TestLinesCase(t *testing.T) {
	scenario, name := os.Getenv(linesEnv), os.Getenv(caseEnv)
	if scenario != "" && name != "" {
		runNamed(t, suiteEnv{}, scenarioCases(t, scenario), name)
	}
}

func scenarioCases(t *testing.T, name string) []e2eCase {
	t.Helper()
	after := e2eCase{name: "depois", run: func(*testing.T, suiteEnv) {}, consumers: []string{"app-a-redis"}}
	for _, s := range lineScenarios() {
		if s.name == name {
			return []e2eCase{{name: s.name, run: s.run, consumers: s.ids}, after}
		}
	}
	t.Fatalf("cenário %q não existe", name)
	return nil
}
