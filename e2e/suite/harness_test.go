//go:build e2e

// Package suite é a suíte do e2e: roda compilada dentro do ambiente, que a
// cria e destrói (ADR 0025). O contrato de entrada vem do ambiente.
package suite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	// O job e2e-linux tem 20 min (.github/workflows/e2e.yml): sobram 8 para as
	// ferramentas, a imagem, a compilação e a rodada sem sudo, que leva segundos.
	suiteLimit = 12 * time.Minute
	caseLimit  = 10 * time.Minute
)

type suiteEnv struct {
	binary      string
	sha256      string
	environment string
	diskFull    string
	half        string // só no windows: a metade antes ou depois do wsl --shutdown
}

// envSpec é o que muda de um ambiente para o outro.
type envSpec struct {
	cases    func(half string) []e2eCase
	lock     func() error // antes de tudo; nil onde nada muda a máquina
	limit    func(half string) time.Duration
	diskFull bool // a DEVSTACK_E2E_DISK_FULL é obrigatória
}

// specFor devolve false para um ambiente que não existe.
func specFor(environment string) (envSpec, bool) {
	inside := func(cases func() []e2eCase) envSpec {
		return envSpec{
			cases:    func(string) []e2eCase { return cases() },
			limit:    func(string) time.Duration { return suiteLimit },
			diskFull: true,
		}
	}
	spec, ok := map[string]envSpec{
		"container":      inside(containerCases),
		"container-dono": inside(containerDonoCases),
		"wsl":            inside(wslCases),
		"windows":        {cases: windowsCases, lock: windowsLock, limit: windowsLimit},
	}[environment]
	return spec, ok
}

func TestMain(m *testing.M) {
	env, err := checkEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "e2e/suite: %v\n", err)
		if errors.Is(err, errLocked) {
			os.Exit(2)
		}
		os.Exit(1)
	}
	if len(casesFor(env)) == 0 {
		fmt.Fprintf(os.Stderr, "e2e/suite: ambiente %q sem casos; nada rodou\n", env.environment)
		os.Exit(2)
	}
	// O padrão do go test são 10 min para a suíte inteira, e a dona baixa pacotes
	// em vários casos. O prazo de cada caso é o do caseRunner.
	flag.Parse()
	spec, _ := specFor(env.environment) // o checkEnv já recusou o que não existe
	limit := spec.limit(env.half)
	if err := flag.Set("test.timeout", limit.String()); err != nil {
		fmt.Fprintf(os.Stderr, "e2e/suite: %v\n", err)
		os.Exit(2)
	}
	os.Exit(m.Run())
}

// checkEnv confere a trava do windows antes de tudo. O TestMain o chama em todo
// processo, também no filho de cada caso: não há caso que rode sem ela.
func checkEnv() (suiteEnv, error) {
	spec, known := specFor(os.Getenv("DEVSTACK_E2E_ENV"))
	if spec.lock != nil {
		if err := spec.lock(); err != nil {
			return suiteEnv{}, err
		}
	}
	env := suiteEnv{
		binary:      os.Getenv("DEVSTACK_BINARY"),
		sha256:      os.Getenv("DEVSTACK_SHA256"),
		environment: os.Getenv("DEVSTACK_E2E_ENV"),
		diskFull:    os.Getenv("DEVSTACK_E2E_DISK_FULL"),
		half:        os.Getenv(halfEnv),
	}
	if env.binary == "" {
		return suiteEnv{}, errors.New("variável obrigatória vazia: DEVSTACK_BINARY")
	}
	if env.sha256 == "" {
		return suiteEnv{}, errors.New("variável obrigatória vazia: DEVSTACK_SHA256")
	}
	if env.environment == "" {
		return suiteEnv{}, errors.New("variável obrigatória vazia: DEVSTACK_E2E_ENV")
	}
	if !known {
		return suiteEnv{}, fmt.Errorf("DEVSTACK_E2E_ENV inválido: %q", env.environment)
	}
	if env.diskFull == "" && spec.diskFull {
		return suiteEnv{}, errors.New("variável obrigatória vazia: DEVSTACK_E2E_DISK_FULL")
	}
	got, err := fileSHA256(env.binary)
	if err != nil {
		return suiteEnv{}, fmt.Errorf("ler binário sob teste: %w", err)
	}
	if !strings.EqualFold(got, env.sha256) {
		return suiteEnv{}, fmt.Errorf("SHA-256 do binário não bate: obtido %s, esperado %s", got, env.sha256)
	}
	return env, nil
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func casesFor(env suiteEnv) []e2eCase {
	spec, ok := specFor(env.environment)
	if !ok {
		return nil
	}
	return spec.cases(env.half)
}

func runCmd(t *testing.T, name string, args ...string) (int, string, string) {
	t.Helper()
	return runCmdTimeout(t, 0, name, args...)
}

func runCmdTimeout(t *testing.T, limit time.Duration, name string, args ...string) (int, string, string) {
	t.Helper()
	ctx := context.Background()
	cancel := func() {}
	if limit > 0 {
		ctx, cancel = context.WithTimeout(ctx, limit)
	}
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("executar %s: prazo de %s esgotado", name, limit)
	}
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("executar %s: %v", name, err)
		}
		code = exitErr.ExitCode()
	}
	return code, out.String(), errb.String()
}

func entryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ler pasta %s: %v", dir, err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}
