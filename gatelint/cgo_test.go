package main

import (
	"encoding/binary"
	"strings"
	"testing"
)

const cgoSrc = "package app\n\n// int one(void) { return 1; }\nimport \"C\"\n\nfunc One() int { return int(C.one()) }\n"

// elfSyso é um objeto ELF mínimo, que o go aceita como .syso.
func elfSyso() string {
	h := make([]byte, 64)
	copy(h, "\x7fELF\x02\x01\x01")
	binary.LittleEndian.PutUint16(h[16:], 2)  // ET_EXEC
	binary.LittleEndian.PutUint16(h[18:], 62) // x86-64
	binary.LittleEndian.PutUint32(h[20:], 1)
	binary.LittleEndian.PutUint16(h[52:], 64)
	return string(h)
}

func cgoCase(t *testing.T, cgo string, files map[string]string) result {
	t.Helper()
	t.Setenv("CGO_ENABLED", cgo)
	return runDriver(t, files, newCgo(fixtureConfig()))
}

func wantLines(t *testing.T, r result, code int, lines ...string) {
	t.Helper()
	if r.code != code {
		t.Fatalf("código %d, quero %d\nsaída:\n%s\nerro:\n%s", r.code, code, r.out, r.err)
	}
	for _, l := range lines {
		if !strings.Contains(r.out, l) {
			t.Errorf("falta %q na saída:\n%s", l, r.out)
		}
	}
	if got := strings.Count(r.out, "\n"); got != len(lines) {
		t.Errorf("%d linhas, quero %d:\n%s", got, len(lines), r.out)
	}
}

func cgoFixture() map[string]string {
	return map[string]string{
		"internal/app/a.go":          "package app\n\nfunc A() {}\n",
		"internal/app/c.go":          cgoSrc,
		"internal/onlycgo/o.go":      strings.Replace(cgoSrc, "package app", "package onlycgo", 1),
		"internal/plan9/p.go":        "package plan9\n\nfunc P() {}\n",
		"internal/plan9/c.go":        "//go:build plan9\n\n" + strings.Replace(cgoSrc, "package app", "package plan9", 1),
		"gatelint/main.go":           "package main\n\nfunc main() {}\n",
		"gatelint/c.go":              strings.Replace(cgoSrc, "package app", "package main", 1),
		"internal/app/testdata/c.go": cgoSrc,
	}
}

func TestCgoOn(t *testing.T) {
	r := cgoCase(t, "1", cgoFixture())
	wantLines(t, r, exitFound,
		"internal/app/a.go:1:1: [L-CGO] pacote com cgo",
		"internal/onlycgo/o.go:1:1: [L-CGO] pacote com cgo",
		"internal/plan9/c.go:6:8: [L-CGO] import \"C\"")
}

func TestCgoOff(t *testing.T) {
	r := cgoCase(t, "0", cgoFixture())
	wantLines(t, r, exitFound,
		"internal/app/c.go:4:8: [L-CGO] import \"C\"",
		"internal/onlycgo/o.go:4:8: [L-CGO] import \"C\" num pacote que o build da vez não carrega",
		"internal/plan9/c.go:6:8: [L-CGO] import \"C\"")
}

func TestCgoForeignSources(t *testing.T) {
	files := map[string]string{
		"internal/asm/a.go":       "package asm\n\nfunc A() {}\n",
		"internal/asm/a_amd64.s":  "#include \"textflag.h\"\n",
		"internal/asm/r.syso":     elfSyso(),
		"internal/link/l.go":      "package link\n\nimport _ \"unsafe\"\n\n//go:linkname now runtime.nanotime\nfunc now() int64\n",
		"internal/link/l_test.go": "package link\n\nimport _ \"unsafe\"\n\n//go:linkname now2 runtime.nanotime\nfunc now2() int64\n",
		"internal/link/empty.s":   "",
		"gatelint/main.go":        "package main\n\nimport _ \"unsafe\"\n\n//go:linkname now runtime.nanotime\nfunc now() int64\n\nfunc main() {}\n",
		"gatelint/empty.s":        "",
		"gatelint/r.syso":         elfSyso(),
	}
	for _, cgo := range []string{"0", "1"} {
		r := cgoCase(t, cgo, files)
		wantLines(t, r, exitFound,
			"internal/asm/a_amd64.s:1:1: [L-CGO] arquivo de fonte que não é Go",
			"internal/asm/r.syso:1:1: [L-CGO] arquivo de fonte que não é Go",
			"internal/link/empty.s:1:1: [L-CGO] arquivo de fonte que não é Go",
			"internal/link/l.go:5:1: [L-CGO] diretiva //go:linkname",
			"internal/link/l_test.go:5:1: [L-CGO] diretiva //go:linkname")
	}
}

// O .c sem cgo: com o cgo ligado, o go recusa o pacote e a carga falha
// (2, falha fechado); com ele desligado, o go/packages não relata o .c, e a
// varredura das pastas o acha (1).
func TestCgoCFile(t *testing.T) {
	files := map[string]string{
		"internal/cfile/f.go": "package cfile\n\nfunc F() {}\n",
		"internal/cfile/x.c":  "int x;\n",
	}
	r := cgoCase(t, "1", files)
	if r.code != exitIncomplete || !strings.Contains(r.err, "C source files not allowed") || r.out != "" {
		t.Errorf("cgo ligado: código %d, saída %q, erro %q", r.code, r.out, r.err)
	}
	wantLines(t, cgoCase(t, "0", files), exitFound, "internal/cfile/x.c:1:1: [L-CGO] arquivo de fonte que não é Go")
}
