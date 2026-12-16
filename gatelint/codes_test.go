package main

import (
	"testing"

	"golang.org/x/tools/go/analysis"
)

// Cada lint pelo driver: o que viola sai 1, o que cumpre sai 0 e o pacote
// que não carrega sai 2 (ADR 0024, "Lints do analisador").
func TestEachLintCodes(t *testing.T) {
	c := fixtureConfig()
	cases := []struct {
		a         *analysis.Analyzer
		file      string
		bad, good string
	}{
		{newAP2a(c), "internal/app/a.go", "package app\n\nvar x = 1\n", "package app\n\nconst x = 1\n"},
		{newAP2b(c), "internal/app/a.go", "package app\n\nimport \"os\"\n\nvar _ = os.Getenv(\"X\")\n", "package app\n\nimport \"os\"\n\nfunc A() { _ = os.Args }\n"},
		{newPort(c), "internal/provider/p/a.go", "package p\n\nimport \"path/filepath\"\n\nfunc A() { _, _ = filepath.Abs(\"x\") }\n", "package p\n\nimport \"path/filepath\"\n\nfunc A() { _ = filepath.Join(\"x\") }\n"},
		{newCgo(c), "internal/app/a.go", "package app\n\nimport _ \"unsafe\"\n\n//go:linkname n runtime.nanotime\nfunc n() int64\n", "package app\n\nfunc A() {}\n"},
		{newAP5(c), "internal/app/a.go", "package app\n\nimport \"example.com/m/internal/domain\"\n\nvar _ = domain.Effect(\"read\")\n", "package app\n\nimport \"example.com/m/internal/domain\"\n\nfunc A() domain.Effect { return domain.EffectRead }\n"},
		{newSec(c), "internal/app/a.go", "package app\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/m/internal/domain\"\n)\n\nfunc A(s domain.Secret) { fmt.Println(s) }\n", "package app\n\nimport \"fmt\"\n\nfunc A(s string) { fmt.Println(s) }\n"},
		{newPlat(c), "internal/app/a.go", "package app\n\nimport \"runtime\"\n\nfunc A() bool { return runtime.GOOS == \"linux\" }\n", "package app\n\nimport \"runtime\"\n\nfunc A() int { return runtime.NumCPU() }\n"},
		{newAbs(c), "internal/app/a.go", "package app\n\nconst p = \"/etc/x\"\n", "package app\n\nconst p = \"etc/x\"\n"},
		{newAP14(c), "internal/app/a.go", "package app\n\nconst p = \".local/state\"\n", "package app\n\nconst p = \".local/share\"\n"},
		{newAP13(c), "internal/app/a.go", "package app\n\nimport \"os\"\n\nfunc A() uintptr { return os.Stdout.Fd() }\n", "package app\n\nimport \"os\"\n\nfunc A() uintptr { return os.Stderr.Fd() }\n"},
		{newTxt(c), "internal/app/a_test.go", "package app\n\nimport \"os\"\n\nfunc A() { _, _ = os.ReadFile(\"a.go\") }\n", "package app\n\nimport \"os\"\n\nfunc A() { _, _ = os.ReadFile(\"a.json\") }\n"},
	}
	for _, tc := range cases {
		t.Run(tc.a.Name, func(t *testing.T) {
			if r := runDriver(t, map[string]string{tc.file: tc.bad}, tc.a); r.code != exitFound {
				t.Errorf("viola: código %d, saída %q, erro %q", r.code, r.out, r.err)
			}
			if r := runDriver(t, map[string]string{tc.file: tc.good}, tc.a); r.code != exitOK || r.out != "" {
				t.Errorf("cumpre: código %d, saída %q, erro %q", r.code, r.out, r.err)
			}
			broken := map[string]string{tc.file: tc.bad, "internal/broken/b.go": "package broken\n\nvar _ int = \"x\"\n"}
			if r := runDriver(t, broken, tc.a); r.code != exitIncomplete {
				t.Errorf("quebra: código %d, saída %q, erro %q", r.code, r.out, r.err)
			}
		})
	}
}
