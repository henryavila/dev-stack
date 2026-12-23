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
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type suiteEnv struct {
	binary      string
	sha256      string
	environment string
	diskFull    string
}

type e2eCase struct {
	name string
	run  func(t *testing.T, env suiteEnv)
}

func TestMain(m *testing.M) {
	env, err := checkEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "e2e/suite: %v\n", err)
		os.Exit(1)
	}
	if len(casesFor(env.environment)) == 0 {
		fmt.Fprintf(os.Stderr, "e2e/suite: ambiente %q sem casos; nada rodou\n", env.environment)
		os.Exit(2)
	}
	os.Exit(m.Run())
}

func checkEnv() (suiteEnv, error) {
	env := suiteEnv{
		binary:      os.Getenv("DEVSTACK_BINARY"),
		sha256:      os.Getenv("DEVSTACK_SHA256"),
		environment: os.Getenv("DEVSTACK_E2E_ENV"),
		diskFull:    os.Getenv("DEVSTACK_E2E_DISK_FULL"),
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
	validEnv := map[string]bool{"container": true, "wsl": true}
	if !validEnv[env.environment] {
		return suiteEnv{}, fmt.Errorf("DEVSTACK_E2E_ENV inválido: %q", env.environment)
	}
	if env.diskFull == "" {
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

func casesFor(environment string) []e2eCase {
	byEnv := map[string]func() []e2eCase{
		"container": containerCases,
		"wsl":       wslCases,
	}
	if cases, ok := byEnv[environment]; ok {
		return cases()
	}
	return nil
}

func TestSuite(t *testing.T) {
	env, err := checkEnv()
	if err != nil {
		t.Fatal(err)
	}
	cases := casesFor(env.environment)
	if len(cases) == 0 {
		t.Fatalf("ambiente %q sem casos", env.environment)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, env)
		})
	}
	fmt.Printf("e2e/suite: ambiente %s: %d casos executados\n", env.environment, len(cases))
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
