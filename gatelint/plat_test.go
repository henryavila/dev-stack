package main

import "testing"

func goosSrc(pkg, want string) string {
	w := ""
	if want != "" {
		w = ` // want "L-PLAT. ` + want + `"`
	}
	return `package ` + pkg + `

import "runtime"

func plat() {
	_ = runtime.GOOS == "linux"` + w + `
	_ = "darwin" != runtime.GOOS` + w + `
	_ = runtime.GOOS < "windows"` + w + `
	_ = runtime.GOOS >= "windows"` + w + `
	_ = runtime.GOOS + "x"
	switch runtime.GOOS {` + w + `
	case "windows":` + w + `
	}
	_ = runtime.GOARCH == "amd64"
}
`
}

func TestPlatCompare(t *testing.T) {
	checkLint(t, newPlat(fixtureConfig()), map[string]string{
		"internal/app/plat.go":          goosSrc("app", "."),
		"internal/app/plat_test.go":     goosSrc("app_test", "."),
		"internal/domain/plat.go":       goosSrc("domain", "."),
		"internal/host/real/plat.go":    goosSrc("real", "."),
		"internal/platform/wsl/plat.go": goosSrc("wsl", ""),
		"gatelint/plat.go":              goosSrc("main", ""),
		"gatelint/main.go":              "package main\n\nfunc main() {}\n",
	})
}

// O (b) olha a linha de build e o nome do arquivo. O arquivo de outro GOOS
// fica fora do build da vez e não chega ao Pass: cada caso usa o GOOS em
// que o arquivo entra, e o gate roda nos três.
func TestPlatFile(t *testing.T) {
	body := "\n\nfunc f() {}\n"
	checkLint(t, newPlat(fixtureConfig()), map[string]string{
		"internal/app/tag.go":              "//go:build linux || darwin || windows\n\npackage app // want `L-PLAT. build constraint`" + body,
		"internal/app/neg.go":              "//go:build !plan9\n\npackage app // want `L-PLAT. build constraint`\n\nfunc g() {}\n",
		"internal/app/x_linux.go":          "package app // want `L-PLAT. sufixo de GOOS`\n\nfunc h() {}\n",
		"internal/app/y_linux_amd64.go":    "package app // want `L-PLAT. sufixo de GOOS`\n\nfunc i() {}\n",
		"internal/app/tag_free.go":         "//go:build !gatelint_never\n\npackage app\n\nfunc j() {}\n",
		"internal/app/my_unix_name.go":     "package app\n\nfunc k() {}\n",
		"internal/host/real/tag.go":        "//go:build !plan9\n\npackage real" + body,
		"internal/host/real/x_linux.go":    "package real\n\nfunc g() {}\n",
		"internal/platform/wsl/x_linux.go": "//go:build linux\n\npackage wsl" + body,
	})
}
