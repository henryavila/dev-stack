//go:build e2e

package suite

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	linesEnv    = "DEVSTACK_E2E_LINES"
	forgedLine  = "caso container/forjado consumidores=app-a-redis"
	lineOfAfter = "caso container/depois consumidores=app-a-redis"

	grandchildMark = "PID do neto: "
)

// lineScenario é uma lista de casos que roda num processo filho. O caso
// "depois", que passa, vem sempre no fim da lista.
type lineScenario struct {
	name  string
	run   func(t *testing.T, env suiteEnv)
	ids   []string
	lines []string
	fails bool
	child string // teste do processo filho; vazio é o TestLinesCase
	limit time.Duration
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
		{name: "sai_com_zero", ids: redis, lines: only, fails: true, run: func(t *testing.T, _ suiteEnv) {
			t.Error("falha")
			os.Exit(0)
		}},
		{name: "filho_nao_roda", ids: redis, run: pass, fails: true, child: "TestQueNaoExiste"},
		{name: "neto_segura_a_saida", ids: redis, lines: only, fails: true, run: leaveGrandchild},
		{name: "forja", ids: []string{"app-a-site"}, run: forgeLine,
			lines: []string{"caso container/forja consumidores=app-a-site", lineOfAfter}},
		{name: "fala_e_espera", ids: redis, run: speakTwice,
			lines: []string{"caso container/fala_e_espera consumidores=app-a-redis", lineOfAfter}},
		// Estoura o prazo dele, e não o da suíte: o seguinte ainda roda.
		{name: "passa_do_prazo", ids: redis, lines: only, fails: true, limit: 500 * time.Millisecond,
			run: func(*testing.T, suiteEnv) { time.Sleep(20 * time.Second) }},
		{name: "id_com_caixa", run: pass, ids: []string{"App_A"}, fails: true},
		{name: "id_com_quebra", run: pass, ids: []string{"app-a\n" + forgedLine}, fails: true},
		{name: "id_vazio", run: pass, ids: []string{""}, fails: true},
		{name: "id_repetido", run: pass, ids: []string{"app-a-redis", "app-a-redis"}, fails: true},
		{name: "nome com espaço", run: pass, ids: redis, fails: true},
		{name: "depois", run: pass, ids: redis, fails: true},
	}
}

const streamPause = 2 * time.Second

// speakTwice é o caso que ainda roda depois de escrever.
func speakTwice(*testing.T, suiteEnv) {
	fmt.Println("primeira fala")
	time.Sleep(streamPause)
	fmt.Println("segunda fala")
}

// TestCaseStreams confere que a saída do caso aparece enquanto ele roda, e não
// só no fim: do job cortado, é o que sobra.
func TestCaseStreams(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.v", "-test.run=^TestCaseLinesChild$")
	cmd.Env = append(os.Environ(), linesEnv+"=fala_e_espera")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	seen := map[string]time.Time{}
	for scan := bufio.NewScanner(pipe); scan.Scan(); {
		seen[strings.TrimSpace(scan.Text())] = time.Now()
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	first, second := seen["primeira fala"], seen["segunda fala"]
	if first.IsZero() || second.IsZero() || second.Sub(first) < streamPause/2 {
		t.Errorf("a primeira fala chegou %s antes da segunda, quer perto de %s", second.Sub(first), streamPause)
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

// leaveGrandchild deixa um processo com a saída do caso aberta. Ele acaba
// sozinho em 6 s, mesmo que o teste não o encerre.
func leaveGrandchild(t *testing.T, _ suiteEnv) {
	t.Helper()
	cmd := exec.Command("sleep", "6")
	cmd.Stdout = os.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatalf("sleep: %v", err)
	}
	fmt.Printf("%s%d\n", grandchildMark, cmd.Process.Pid)
}

// killGrandchild encerra o processo do leaveGrandchild, pelo PID na saída.
func killGrandchild(t *testing.T, out string) {
	t.Helper()
	_, rest, found := strings.Cut(out, grandchildMark)
	if !found {
		return
	}
	line, _, _ := strings.Cut(rest, "\n")
	pid, err := strconv.Atoi(line)
	if err != nil {
		t.Fatalf("PID do neto: %v", err)
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		t.Fatalf("achar o neto %d: %v", pid, err)
	}
	if err := p.Kill(); err != nil {
		t.Errorf("o neto %d já tinha acabado: o caso esperou por ele (%v)", pid, err)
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
			killGrandchild(t, all)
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
	name := os.Getenv(linesEnv)
	if name == "" {
		return
	}
	s, cases := scenarioCases(t, name)
	r := caseRunner{child: s.child, wait: 500 * time.Millisecond}
	if r.child == "" {
		r.child = "TestLinesCase"
	}
	runCases(t, r, "container", cases)
}

// TestLinesCase faz o papel do TestSuiteCase para os casos do cenário.
func TestLinesCase(t *testing.T) {
	scenario, name := os.Getenv(linesEnv), os.Getenv(caseEnv)
	if scenario != "" && name != "" {
		_, cases := scenarioCases(t, scenario)
		runNamed(t, suiteEnv{}, cases, name)
	}
}

func scenarioCases(t *testing.T, name string) (lineScenario, []e2eCase) {
	t.Helper()
	after := e2eCase{name: "depois", run: func(*testing.T, suiteEnv) {}, consumers: []string{"app-a-redis"}}
	for _, s := range lineScenarios() {
		if s.name == name {
			return s, []e2eCase{{name: s.name, run: s.run, consumers: s.ids, limit: s.limit}, after}
		}
	}
	t.Fatalf("cenário %q não existe", name)
	return lineScenario{}, nil
}
