package main

import "testing"

// envSrc lê o ambiente pelas funções do L-AP2b; want vira o comentário de
// cada linha.
func envSrc(pkg, want string) string {
	w := ""
	if want != "" {
		w = ` // want "L-AP2b. ` + want + `"`
	}
	return `package ` + pkg + `

import "os"

func env() {
	_ = os.Getenv("X")` + w + `
	_, _ = os.UserHomeDir()` + w + `
	_, _ = os.UserConfigDir()` + w + `
	_, _ = os.UserCacheDir()` + w + `
	_ = os.TempDir()` + w + `
	_, _ = os.LookupEnv("X")` + w + `
	_ = os.Environ()` + w + `
	f := os.Getenv` + w + `
	_ = f
}
`
}

func execSrc(pkg, want string) string {
	w := ""
	if want != "" {
		w = ` // want "L-AP2b. ` + want + `"`
	}
	return `package ` + pkg + `

import (
	"context"
	"os/exec"
)

func run() {
	_, _ = exec.LookPath("git")` + w + `
	_ = exec.Command("git")` + w + `
	_ = exec.CommandContext(context.Background(), "git")` + w + `
}
`
}

func TestAP2b(t *testing.T) {
	checkLint(t, newAP2b(fixtureConfig()), map[string]string{
		"internal/plan/env.go":       envSrc("plan", "os."),
		"cmd/devstack/env.go":        envSrc("main", ""),
		"cmd/devstack/main.go":       "package main\n\nfunc main() {}\n",
		"internal/config/env.go":     envSrc("config", ""),
		"internal/plan/env_test.go":  envSrc("plan_test", ""),
		"internal/app/exec.go":       execSrc("app", "os/exec."),
		"cmd/devstack/exec.go":       execSrc("main", "os/exec."),
		"internal/config/exec.go":    execSrc("config", "os/exec."),
		"internal/host/real/exec.go": execSrc("real", ""),
		"e2e/run_test.go":            execSrc("e2e", ""),
		"internal/host/real/env.go":  envSrc("real", "os."),
	})
}
