//go:build e2e

package suite

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// caseVaultRemove tira uma pessoa do cofre, que tem três identidades: ela deixa de abrir
// todos os arquivos, também o que uma proposta dela traz de volta, e o status só sai 0
// depois da última rotação (A10, parte 1).
func caseVaultRemove(t *testing.T, env suiteEnv) {
	t.Helper()
	v := newTeamVault(t, env)
	admin := v.at(t, env, "pessoa", "")
	admin.starts()
	file := filepath.Join(v.root, "bia.age")
	public := v.newIdentity(t, env, "bia", file)
	admin.vault(domain.ExitOK, "recipients", "add", "bia", public, "--commit", "--push")
	all := v.sealed(t)
	mustOpen(t, v, all, "pessoa", "recuperacao", "bia")
	bia := v.at(t, env, "bia", "")
	bia.proposes()

	r := admin.vault(domain.ExitOK, "recipients", "remove", "bia", "--commit", "--push")
	if r.item("proposal/proposta").State != domain.ItemWarn {
		t.Errorf("o remove não avisa da proposta aberta\n%s", r.raw)
	}
	owed := []string{vaultProject + "/env/APP_NAME", vaultProject + "/env/SENHA", vaultProject + "/kit/certs/a.pem", vaultProject + "/kit/certs/b.pem",
		vaultOther + "/env/APP_NAME", vaultOther + "/env/SENHA", vaultOther + "/kit/certs/a.pem", vaultOther + "/kit/certs/b.pem"}
	mustOwe(t, r, owed)
	mustOwe(t, admin.vault(domain.ExitFail, "status"), owed)
	mustOpen(t, v, all, "pessoa", "recuperacao")
	mustOpen(t, v, nil, "bia")

	v.merges(t)
	mustOpen(t, v, []string{vaultProject + ".age"}, "bia")
	r = admin.vault(domain.ExitOK, "recipients", "replace", "pessoa", "--commit", "--push")
	if it := r.item("rotation/" + vaultProject + "/env/NOVA"); it.State != domain.ItemWarn {
		t.Errorf("o replace não lista a rotação do que a proposta trouxe\n%s", r.raw)
	}
	mustOpen(t, v, all, "pessoa", "recuperacao")
	mustOpen(t, v, nil, "bia")
	out := v.fresh(t, env, "bia-de-novo", file, "")
	out.vault(domain.ExitFail, "apply")
	mustBeAbsent(t, out.path(".env"))

	mustOwe(t, admin.vault(domain.ExitFail, "status"), append(owed, vaultProject+"/env/NOVA"))
	for _, id := range []string{vaultOther + "/", vaultProject + "/kit/", vaultProject + "/env/APP_NAME", vaultProject + "/env/SENHA", vaultProject + "/env/NOVA"} {
		admin.vault(domain.ExitFail, "status")
		admin.vault(domain.ExitOK, "rotated", id, "--commit", "--push")
	}
	mustOwe(t, admin.vault(domain.ExitOK, "status"), nil)
	v.clean(t, v.env, admin.path(".env"), bia.path(".env"))
}

// proposes põe uma chave nova num ramo de proposta do cofre, e volta o clone ao remoto.
func (d desk) proposes() {
	d.t.Helper()
	d.starts()
	writeText(d.t, d.path(".env"), vaultEnv+vaultLine("NOVA", "da proposta"), 0o600)
	d.vault(domain.ExitOK, "capture", "--commit")
	d.git("push", "-q", "origin", "HEAD:refs/heads/proposta")
	d.git("reset", "-q", "--hard", "@{upstream}")
}

// merges junta a proposta ao ramo do cofre, com o arquivo dela, como quem resolve o
// conflito pelo lado que traz a mudança.
func (v teamVault) merges(t *testing.T) {
	t.Helper()
	work := filepath.Join(v.root, "juncao")
	must(t, "git", "clone", "-q", v.repo, work)
	git := func(args ...string) {
		t.Helper()
		must(t, "git", append([]string{"-C", work, "-c", "user.name=e2e", "-c", "user.email=e2e@example.com"}, args...)...)
	}
	git("merge", "-q", "-s", "ours", "--no-commit", "origin/proposta")
	git("checkout", "-q", "origin/proposta", "--", vaultProject+".age")
	git("commit", "-qm", "junta a proposta")
	git("push", "-q", "origin", "main")
}

// mustOpen confere que cada máquina abre os arquivos want do cofre, e nenhum outro.
func mustOpen(t *testing.T, v teamVault, want []string, machines ...string) {
	t.Helper()
	for _, name := range machines {
		if got := v.opened(t, name); !slices.Equal(got, want) {
			t.Fatalf("%s abre %q do cofre, quer %q", name, got, want)
		}
	}
}

// mustOwe confere as rotações que um comando lista, nem mais nem menos.
func mustOwe(t *testing.T, r report, want []string) {
	t.Helper()
	var got []string
	for _, it := range r.doc.Items {
		if id, ok := strings.CutPrefix(it.ID, "rotation/"); ok {
			got = append(got, id)
		}
	}
	slices.Sort(got)
	if want = slices.Sorted(slices.Values(want)); !slices.Equal(got, want) {
		t.Fatalf("rotações %q, quer %q\n%s", got, want, r.raw)
	}
}

func mustBeAbsent(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s existe: %v", name, err)
	}
}

// caseVaultRecovery é a pessoa que perdeu a identidade: numa máquina nova, com uma
// identidade nova, a chave de recuperação a põe de volta na lista (A12).
func caseVaultRecovery(t *testing.T, env suiteEnv) {
	t.Helper()
	v := newTeamVault(t, env)
	public := v.newIdentity(t, env, "nova", filepath.Join(v.root, "nova.age"))
	d := v.at(t, env, "nova", "")
	d.vault(domain.ExitFail, "apply")
	mustBeAbsent(t, d.path(".env"))
	mustOpen(t, v, nil, "nova")

	d.signs()
	d.typed(domain.ExitOK, "true", "recipients", "replace", "pessoa", public,
		"--identity", v.recovery, "--passphrase-file", v.pass, "--commit", "--push")
	mustOpen(t, v, v.sealed(t), "nova", "recuperacao")
	mustOpen(t, v, nil, "pessoa")
	if got := d.vault(domain.ExitOK, "recipients", "list").item("recipient/pessoa").Data["key"]; got != public {
		t.Errorf("a pessoa está na lista com a chave %.20q, quer a nova", got)
	}
	d.run(domain.ExitOK, "project", "add", d.project)
	mustVaultItem(t, d.run(domain.ExitOK, "install"), domain.ItemOK, "true")
	must(t, "cmp", v.env, d.path(".env"))
	v.clean(t, v.env, d.path(".env"))
}
