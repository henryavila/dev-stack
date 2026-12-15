package main

import "testing"

func TestAbs(t *testing.T) {
	src := func(pkg, want string) string {
		return `package ` + pkg + `

func paths() []string {
	return []string{
		"/etc/hosts",` + want + `
		"/usr",` + want + `
		"/opt/x",` + want + `
		"/etcetera",
		"/home/x",
		"etc/hosts",
	}
}
`
	}
	w := ` // want "L-ABS. caminho absoluto"`
	checkLint(t, newAbs(fixtureConfig()), map[string]string{
		"internal/app/abs.go":          src("app", w),
		"internal/app/abs_test.go":     "package app\n\nvar _ = \"/etc/hosts\"\n",
		"internal/platform/wsl/abs.go": src("wsl", ""),
		"gatelint/abs.go":              src("main", ""),
		"gatelint/main.go":             "package main\n\nfunc main() {}\n",
	})
}

func TestAP14(t *testing.T) {
	src := func(pkg, want string) string {
		return `package ` + pkg + `

const state = "/x/.local/state/devstack"` + want + `

const other = ".local/share"
`
	}
	w := ` // want "L-AP14. caminho do estado"`
	checkLint(t, newAP14(fixtureConfig()), map[string]string{
		"internal/app/state.go":      src("app", w),
		"internal/app/state_test.go": "package app\n\nconst testState = \".local/state\"\n",
		"internal/state/state.go":    src("state", ""),
		"cmd/devstack/state.go":      src("main", ""),
		"cmd/devstack/main.go":       "package main\n\nfunc main() {}\n",
		"gatelint/state.go":          src("main", ""),
		"gatelint/main.go":           "package main\n\nfunc main() {}\n",
	})
}

func TestAP13(t *testing.T) {
	checkLint(t, newAP13(fixtureConfig()), map[string]string{
		"internal/ui/tty.go": `package ui

import "os"

func tty() {
	_ = os.Stdout.Fd()   // want "L-AP13. TTY testado no stdout"
	_, _ = os.Stdout.Stat() // want "L-AP13"
	_ = os.Stderr.Fd()
	_, _ = os.Stdin.Stat()
}
`,
		"internal/ui/tty_test.go": `package ui

import "os"

func probe() { _ = os.Stdout.Fd() }
`,
	})
}

func TestTxt(t *testing.T) {
	checkLint(t, newTxt(fixtureConfig()), map[string]string{
		"internal/app/src_test.go": `package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestSrc(t *testing.T) {
	_, _ = os.ReadFile("app.go")                              // want "L-TXT. teste que lê arquivo-fonte"
	_, _ = os.Open(filepath.Join("..", "..", "scripts", "gate.sh")) // want "L-TXT"
	_, _ = os.OpenFile("x.go", os.O_RDONLY, 0)                // want "L-TXT"
	_, _ = fs.ReadFile(os.DirFS("."), "app.go")               // want "L-TXT"
	_, _ = os.ReadFile("testdata/golden.json")
	_, _ = os.ReadFile(filepath.Join(t.TempDir(), "out.txt"))
}
`,
		"internal/app/src.go": `package app

import "os"

func src() { _, _ = os.ReadFile("app.go") }
`,
	})
}
