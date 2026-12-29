//go:build e2e

package suite

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	vaultSite     = vaultProject + ".test"
	vaultSiteText = "<p>" + vaultProject + "</p>"

	// O age que monta o cofre do time: o da imagem do container (Containerfile),
	// pela mesma razão. O runner é amd64.
	ageURL = "https://github.com/FiloSottile/age/releases/download/v1.4.0/age-v1.4.0-linux-amd64.tar.gz"
	ageSHA = "63d2f666efd5456eff86c956449ecb322f2b6eb6c5a5af4714ebb318650867cd"
)

// caseVaultSite é o A1-M2: o caminho do a1_m1 num projeto que pede o .env do cofre,
// com a identidade importada: o .env no lugar, o check 0 e o cadeado visto do
// Windows. escolha do executor: a máquina é a que os casos anteriores deixaram, e o
// bootstrap do zero é a prova do a1_m1. O cofre e a identidade são novos, e ficam na pasta pessoal: o
// projeto não sai do registro, e o install seguinte continua achando o cofre.
func caseVaultSite(t *testing.T, env suiteEnv) {
	t.Helper()
	needSite(t, env)
	mustHaveNoVault(t)
	needAge(t)
	me := home()
	root := filepath.Join(me, "cofre-e2e")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	v := newTeamVaultIn(t, env, root)
	enterMachine(t, me) // o newTeamVaultIn deixa o HOME noutra máquina

	writeText(t, filepath.Join(me, "projeto", "public", "index.html"), vaultSiteText+"\n", 0o644)
	before := windowsNow(t)
	run := func(args ...string) report {
		t.Helper()
		r := devstack(t, env, args...)
		if r.code != int(domain.ExitOK) {
			t.Fatalf("%q: código %d, quer %d\n%s", args, r.code, domain.ExitOK, r.raw)
		}
		return r
	}
	site := "\n[sites.main]\ndomain = \"" + vaultSite + "\"\nroot = \"public\"\ntemplate = \"static\"\n"
	project := v.bring(t, site, run, func() report { return mustInstallAtTerminal(t, env, "o projeto com cofre") })
	run("check", "--project", project)
	mustSeeLock(t, vaultSite, vaultSiteText)
	mustNotAsk(t, "o install do projeto com cofre", before, windowsNow(t))
}

// mustHaveNoVault confere a partida: sem ela, o caso não provaria a identidade
// importada nem o cofre clonado.
func mustHaveNoVault(t *testing.T) {
	t.Helper()
	for _, name := range []string{"identity.txt", "vault"} {
		if _, err := os.Lstat(filepath.Join(dataDir(), name)); !os.IsNotExist(err) {
			t.Fatalf("a máquina já tem o %s do cofre: %v", name, err)
		}
	}
}

// needAge põe no PATH do caso o age oficial: a distro não o traz, e o do Ubuntu não
// cifra para a chave do cofre. escolha do executor: o caso o baixa, e o preparo da
// distro, que todos os casos usam, não muda.
func needAge(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	pack := filepath.Join(dir, "age.tar.gz")
	must(t, "curl", "-fsSL", "--retry", "3", "--retry-all-errors", "-o", pack, ageURL)
	if sum, err := fileSHA256(pack); err != nil || sum != ageSHA {
		t.Fatalf("o age baixado tem o SHA-256 %s (%v), quer %s", sum, err, ageSHA)
	}
	must(t, "tar", "-xzf", pack, "--no-same-owner", "--strip-components=1", "-C", dir, "age/age")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
