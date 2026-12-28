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
		"internal/app/first.go":            "//go:build (linux || darwin || windows) && !gatelint_never\n\npackage app // want `L-PLAT. build constraint`\n\nfunc l() {}\n",
		"internal/app/tag_free.go":         "//go:build !gatelint_never\n\npackage app\n\nfunc j() {}\n",
		"internal/app/my_unix_name.go":     "package app\n\nfunc k() {}\n",
		"internal/host/real/tag.go":        "//go:build !plan9\n\npackage real" + body,
		"internal/host/real/x_linux.go":    "package real\n\nfunc g() {}\n",
		"internal/platform/wsl/x_linux.go": "//go:build linux\n\npackage wsl" + body,
	})
}

// idSrc é um pacote que usa o PlatformID: cada linha com marca é acusada
// quando want não é vazio; as de "passa" só guardam, passam e devolvem.
func idSrc(pkg, want string) string {
	w := ""
	if want != "" {
		w = ` // want "L-PLAT. ` + want + `"`
	}
	return `package ` + pkg + `

import d "example.com/m/internal/domain"

type porta interface{ ID() d.PlatformID }

type guarda struct{ id d.PlatformID }

type Alias = d.PlatformID

func apelido(y, z Alias) {
	_ = y == z` + w + `
}

func compara(p porta, v, x d.PlatformID, s string, a any) {
	_ = v == x` + w + `
	_ = v == d.PlatformLinux` + w + `
	_ = p.ID() != v` + w + `
	_ = (string(p.ID())) == s` + w + `
	_ = s == string(string(v))` + w + `
	_ = d.PlatformID(s) == x` + w + `
	switch p.ID() {` + w + `
	}
	switch string(v) {` + w + `
	}
	switch a {
	case v:` + w + `
	}
	switch s {
	case string(x):` + w + `
	}
}

func passa(p porta, g guarda, a any, m map[d.PlatformID]int) (d.PlatformID, string) {
	g.id = p.ID()
	_ = m[g.id]
	_ = g == guarda{}
	_ = &g.id == nil
	_ = len(string(g.id)) == 0
	switch a.(type) {
	case d.PlatformID:
	}
	return g.id, string(g.id)
}
`
}

// Em internal/domain o valor do tipo é livre, também o constante; literal,
// constante de outro tipo e runtime.GOOS continuam acusados.
const idDomain = `package domain

import "runtime"

type PlatformID string

const PlatformLinux PlatformID = "linux"

const solta = "linux"

type Apelido = PlatformID

const doApelido Apelido = "wsl"

func livre(p PlatformID, s string) {
	_ = p == PlatformLinux
	_ = (PlatformLinux) != p
	_ = string(PlatformLinux) == s
	_ = p == doApelido
	switch p {
	case PlatformLinux, doApelido:
	}
	_ = p == "linux" // want "L-PLAT. ."
	_ = p == PlatformID("linux") // want "L-PLAT. ."
	_ = p == solta // want "L-PLAT. ."
	switch p {
	case "linux": // want "L-PLAT. ."
	}
	_ = runtime.GOOS == s // want "L-PLAT. ."
}
`

const idDomainTest = `package domain_test

import d "example.com/m/internal/domain"

func livre(p d.PlatformID) bool { return p == d.PlatformLinux }
`

func TestPlatID(t *testing.T) {
	checkLint(t, newPlat(fixtureConfig()), map[string]string{
		"internal/domain/platform.go": idDomain,
		"internal/domain/x_test.go":   idDomainTest,
		"internal/app/id.go":          idSrc("app", "."),
		"internal/app/id_test.go":     idSrc("app_test", "."),
		"internal/testkit/id.go":      idSrc("testkit", "."),
		"internal/domain/id/id.go":    idSrc("id", ""),
		"internal/platform/wsl/id.go": idSrc("wsl", ""),
		"gatelint/id.go":              idSrc("main", ""),
		"gatelint/main.go":            "package main\n\nfunc main() {}\n",
	})
}
