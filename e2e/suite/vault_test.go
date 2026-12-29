//go:build e2e

package suite

import (
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	vaultProject = "fixture-cofre"
	vaultRef     = "vault-item/" + vaultProject + "/env"
	// vaultOther é o outro escopo do cofre, que o projeto do e2e não usa.
	vaultOther = "outro"

	// vaultSentinel é o segredo do cofre do e2e, inventado. Nunca vai no argv de
	// um comando: o sudo escreve o dele no journal.
	vaultSentinel = "sentinela-7f3a d'agua-9b2c"
	vaultEnv      = "# do time\nAPP_NAME=fixture\nSENHA=\"" + vaultSentinel + "\"\n"
	// vaultEdited é o .env depois que a pessoa mexe na senha.
	vaultEdited = "# do time\nAPP_NAME=fixture\nSENHA=\"" + vaultSentinel + " da pessoa\"\n"
)

// teamVault é o cofre de um time: um repositório local, cifrado para uma pessoa e
// para a chave de recuperação.
type teamVault struct {
	root     string // pasta do caso, que sai no fim
	repo     string // a URL file://
	bare     string // a pasta dele
	env      string // o .env que foi cifrado
	pass     string // arquivo da senha das identidades
	identity string // a identidade cifrada da pessoa, a que viaja
	public   string // a chave pública dela
	recovery string // a identidade cifrada de recuperação

	said *[]string // tudo o que os comandos do caso disseram
}

// caseVaultApply leva o .env do cofre a uma máquina nova, e confere que o install
// respeita o que a pessoa editou, que o vault apply --force volta ao valor do cofre e que
// nada mostra o segredo. Tudo fica na pasta do caso: a fixture da máquina não muda.
func caseVaultApply(t *testing.T, env suiteEnv) {
	t.Helper()
	v := newTeamVault(t, env)
	newMachine(t, v.root, "maquina-nova")
	said := *v.said
	run := func(args ...string) report {
		t.Helper()
		r := devstack(t, env, args...)
		said = append(said, r.raw)
		if r.code != int(domain.ExitOK) {
			t.Fatalf("%q: código %d, quer %d\n%s", args, r.code, domain.ExitOK, r.raw)
		}
		return r
	}

	project := v.bring(t, "", run, func() report { return run("install") })
	dest := filepath.Join(project, ".env")
	mustVaultItem(t, run("install"), domain.ItemOK, "false")

	writeText(t, dest, vaultEdited, 0o600)
	before := stat(t, dest)
	mustVaultItem(t, run("install"), domain.ItemWarn, "false")
	argv := env.command("install")
	code, out, errb := runCmd(t, argv[0], argv[1:]...)
	if code != int(domain.ExitOK) {
		t.Errorf("install sem --json, com o .env editado: código %d, quer %d", code, domain.ExitOK)
	}
	after := stat(t, dest)
	if readText(t, dest) != vaultEdited || !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Error("o install tocou no .env editado à mão")
	}

	run("vault", "apply", "--project", project, "--force")
	must(t, "cmp", v.env, dest)
	if got := stat(t, dest).Mode(); got != 0o600 {
		t.Errorf("o --force deixou o .env com o modo %v, quer 0600", got)
	}

	semSentinela(t, append(said, out, errb, stateText(t), journal(t))...)
}

// bring leva o .env do cofre à máquina em que o caso está: importa a identidade da
// pessoa, monta o projeto, com more no devstack.toml, registra e instala.
func (v teamVault) bring(t *testing.T, more string, run func(...string) report, install func() report) (project string) {
	t.Helper()
	imported := run("identity", "import", v.identity, "--passphrase-file", v.pass)
	if got := imported.item(string(domain.CommandIdentityImport)).Data["public"]; got != v.public {
		t.Fatalf("a identidade importada tem a chave %q, quer a da pessoa, %q", got, v.public)
	}
	project = v.newProject(t, more)
	run("project", "add", project)
	mustVaultItem(t, install(), domain.ItemOK, "true")
	dest := filepath.Join(project, ".env")
	must(t, "cmp", v.env, dest)
	if got := stat(t, dest).Mode(); got != 0o600 {
		t.Errorf("o .env nasceu com o modo %v, quer 0600", got)
	}
	return project
}

func mustVaultItem(t *testing.T, r report, state domain.ItemState, changed string) {
	t.Helper()
	if it := r.item(vaultRef); it.State != state || it.Data["changed"] != changed {
		t.Fatalf("%s em %q com changed=%q, quer %q com %q\n%s", vaultRef, it.State, it.Data["changed"], state, changed, r.raw)
	}
}

// newTeamVault cria as duas identidades, cada uma na máquina dela, e publica o
// cofre com o age e o git da imagem, como quem o monta à mão. Deixa o HOME na
// máquina da pessoa.
func newTeamVault(t *testing.T, env suiteEnv) teamVault {
	t.Helper()
	return newTeamVaultIn(t, env, t.TempDir())
}

// newTeamVaultIn é o newTeamVault numa pasta que já existe, para o cofre que fica
// depois do caso.
func newTeamVaultIn(t *testing.T, env suiteEnv, root string) teamVault {
	t.Helper()
	bare := filepath.Join(root, "cofre.git")
	v := teamVault{
		root: root, repo: "file://" + bare, bare: bare, env: filepath.Join(root, "env"),
		pass: filepath.Join(root, "senha"), identity: filepath.Join(root, "pessoa.age"),
		recovery: filepath.Join(root, "recuperacao.age"), said: &[]string{},
	}
	writeText(t, v.pass, "senha do e2e\n", 0o600)
	writeText(t, v.env, vaultEnv, 0o600)
	recovery := v.newIdentity(t, env, "recuperacao", v.recovery)
	v.public = v.newIdentity(t, env, "pessoa", v.identity)

	work := filepath.Join(root, "cofre")
	must(t, "git", "init", "-q", "--bare", "-b", "main", bare)
	must(t, "git", "init", "-q", "-b", "main", work)
	writeText(t, filepath.Join(work, "recipients.toml"), "schema = 1\n"+
		"\n[[recipient]]\nname = \"pessoa\"\nkey = \""+v.public+"\"\n"+
		"\n[[recipient]]\nname = \"recuperacao\"\nkey = \""+recovery+"\"\nrecovery = true\n", 0o644)
	plain := filepath.Join(root, "cofre.json")
	for _, scope := range []string{vaultProject, vaultOther} {
		writeText(t, plain, vaultPlain(t, scope), 0o600)
		must(t, "age", "-a", "-r", v.public, "-r", recovery, "-o", filepath.Join(work, scope+".age"), plain)
	}
	if err := os.Remove(plain); err != nil {
		t.Fatal(err)
	}
	must(t, "git", "-C", work, "add", "-A")
	must(t, "git", "-C", work, "-c", "user.name=e2e", "-c", "user.email=e2e@example.com", "commit", "-qm", "cofre")
	must(t, "git", "-C", work, "push", "-q", v.repo, "main")
	return v
}

// vaultPlain é o texto puro do <escopo>.age (ADR 0031, item 2): o .env e um kit de dois
// certificados, que só alguns projetos pedem.
func vaultPlain(t *testing.T, scope string) string {
	t.Helper()
	file := func(path, text string) map[string]string {
		return map[string]string{"path": path, "mode": "0600", "data": base64.StdEncoding.EncodeToString([]byte(text))}
	}
	items := map[string]any{
		"env": map[string]any{"kind": "env-file", "files": []any{file(".env", vaultEnv)}},
		"kit": map[string]any{"kind": "glob", "files": []any{file("certs/a.pem", "a do time\n"), file("certs/b.pem", "b do time\n")}},
	}
	text, err := json.Marshal(map[string]any{"schema": 1, "scope": scope, "items": items})
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// newIdentity cria uma identidade numa máquina só dela e devolve a chave pública.
func (v teamVault) newIdentity(t *testing.T, env suiteEnv, machine, out string) string {
	t.Helper()
	newMachine(t, v.root, machine)
	r := devstack(t, env, "identity", "new", "--out", out, "--passphrase-file", v.pass)
	*v.said = append(*v.said, r.raw)
	public := r.item(string(domain.CommandIdentityNew)).Data["public"]
	if r.code != int(domain.ExitOK) || !strings.HasPrefix(public, "age1pq1") {
		t.Fatalf("identity new: código %d\n%s", r.code, r.raw)
	}
	return public
}

// newMachine troca o HOME e as pastas XDG por outras, vazias, até o fim do caso.
func newMachine(t *testing.T, root, name string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	enterMachine(t, dir)
}

// enterMachine põe o processo do caso na máquina da pasta dir.
func enterMachine(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, ".local", "state"))
}

// newProject é o clone do projeto na pasta pessoal, que só pede o cofre: o .env e os
// itens de more.
func (v teamVault) newProject(t *testing.T, more string) string {
	t.Helper()
	dir := filepath.Join(home(), "projeto")
	writeText(t, filepath.Join(dir, ".gitignore"), ".env\ncerts/\n", 0o644)
	writeText(t, filepath.Join(dir, ".devstack", "devstack.toml"), "schema = 1\n"+
		"\n[project]\nid = \""+vaultProject+"\"\n"+
		"\n[vault]\nrepo = \""+v.repo+"\"\n"+
		"\n[vault.items.env]\nkind = \"env-file\"\npath = \".env\"\n"+more, 0o644)
	must(t, "git", "init", "-q", dir)
	return dir
}

func stat(t *testing.T, name string) os.FileInfo {
	t.Helper()
	info, err := os.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// stateText junta o que o devstack gravou no estado, que tem o journal dele.
func stateText(t *testing.T) string {
	t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(stateDir(), func(name string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			all.WriteString(readText(t, name))
		}
		return err
	})
	if err != nil || !strings.Contains(all.String(), vaultProject) {
		t.Fatalf("o estado não cita o projeto; não prova nada: %v", err)
	}
	return all.String()
}

// journal é o do sistema desde a partida, com todos os campos: o argv de quem
// escreveu está neles.
func journal(t *testing.T) string {
	t.Helper()
	const mark = "marca-do-cofre-e2e"
	must(t, "logger", mark)
	sudo(t, "journalctl", "--sync")
	text := sudo(t, "journalctl", "-b", "--no-pager", "-o", "export")
	if !strings.Contains(text, "MESSAGE="+mark+"\n") {
		t.Fatal("o journal não tem a marca do caso; não prova nada")
	}
	return text
}
