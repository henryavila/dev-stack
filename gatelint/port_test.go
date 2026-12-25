package main

import "testing"

func portSrc(pkg, want string) string {
	w := ""
	if want != "" {
		w = ` // want "L-PORT. ` + want + `"`
	}
	return `package ` + pkg + `

import (
	htmpl "html/template"
	"io/fs"
	"path/filepath"
	"text/template"
)

func read(ro fs.FS, t *template.Template) {
	_ = filepath.WalkDir(".", nil)` + w + `
	_, _ = filepath.Glob("*")` + w + `
	_, _ = filepath.Abs("x")` + w + `
	_, _ = filepath.EvalSymlinks("x")` + w + `
	_, _ = template.ParseFiles("x")` + w + `
	_, _ = htmpl.ParseFiles("x")` + w + `
	_, _ = t.ParseGlob("*")` + w + `
	f := filepath.Walk` + w + `
	_ = f
	_ = filepath.Join("a", "b")
	_ = filepath.Clean("a")
	_ = fs.WalkDir(ro, ".", nil)
	_, _ = template.ParseFS(ro, "*")
}
`
}

func TestPort(t *testing.T) {
	checkLint(t, newPort(fixtureConfig()), map[string]string{
		"internal/provider/pkgtool/read.go":      portSrc("pkgtool", "."),
		"internal/provider/pkgtool/read_test.go": portSrc("pkgtool_test", "."),
		"internal/platform/wsl/probe.go":         portSrc("wsl", "."),
		"internal/app/read.go":                   portSrc("app", ""),
	})
}
