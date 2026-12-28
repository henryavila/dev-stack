//go:build e2e

package suite

import (
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// caseCheckReadOnly para o redis no meio e o devolve de pé no fim: a máquina
// fica com a fixture instalada.
func caseCheckReadOnly(t *testing.T, env suiteEnv) {
	t.Helper()
	ready(t, env)
	before := portrait(t)
	// Muitos, porque um programa chamado pelo check pode escrever só de vez em
	// quando: o mise limpa o cache dele numa chamada a cada tantas, por sorteio.
	for range 100 {
		r := devstack(t, env, "check", "--project", fixtureDir())
		if r.code != int(domain.ExitOK) {
			t.Fatalf("check com tudo instalado: código %d\n%s", r.code, r.raw)
		}
	}
	mustBeSame(t, "check com tudo de pé", before, portrait(t))

	sudoLater(t, "systemctl", "start", redisUnit)
	sudo(t, "systemctl", "stop", redisUnit)
	stopped := portrait(t)
	if len(missingFrom(before, stopped)) == 0 {
		t.Fatal("o retrato não viu o redis parar; não prova nada")
	}
	before = stopped
	devstack(t, env, "check", "--project", fixtureDir()).mustFail(t, "check com o redis parado", redisRef)
	mustBeSame(t, "check com o redis parado", before, portrait(t))
	if _, out, _ := runCmd(t, "systemctl", "is-active", redisUnit); strings.TrimSpace(out) != "inactive" {
		t.Errorf("depois do check, o redis está %q, quer parado", strings.TrimSpace(out))
	}
}

// portrait é o retrato do host, uma linha por fato: tipo, modo, dono e destino
// de tudo o que há em /etc e na pasta pessoal, o hash dos arquivos, os pacotes e
// as units.
func portrait(t *testing.T) []string {
	t.Helper()
	var lines []string
	add := func(what, out string) {
		for line := range strings.Lines(out) {
			lines = append(lines, what+" "+strings.Join(strings.Fields(line), " "))
		}
	}
	add("arquivo", sudo(t, "find", "/etc", home(), "-printf", `%p %y %m %u:%g %l\n`))
	add("hash", sudo(t, "find", "/etc", home(), "-type", "f", "-exec", "sha256sum", "{}", "+"))
	add("pacote", must(t, "dpkg-query", "-W"))
	add("unit", must(t, "systemctl", "list-units", "--all", "--plain", "--no-legend", "--no-pager"))
	return lines
}

func mustBeSame(t *testing.T, what string, before, after []string) {
	t.Helper()
	if len(before) < 1000 {
		t.Fatalf("%s: o retrato só tem %d linhas; não prova nada", what, len(before))
	}
	gone, added := missingFrom(before, after), missingFrom(after, before)
	if len(gone)+len(added) == 0 {
		return
	}
	t.Errorf("%s mudou o host; sumiram %d linhas e entraram %d:\n- %s\n+ %s", what, len(gone), len(added),
		strings.Join(gone[:min(20, len(gone))], "\n- "), strings.Join(added[:min(20, len(added))], "\n+ "))
}

// missingFrom são as linhas de a que não estão em b.
func missingFrom(a, b []string) []string {
	there := map[string]bool{}
	for _, line := range b {
		there[line] = true
	}
	var out []string
	for _, line := range a {
		if !there[line] {
			out = append(out, line)
		}
	}
	return out
}
