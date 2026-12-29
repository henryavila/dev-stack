//go:build e2e

package suite

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	vaultProject = "fixture-cofre"
	vaultRef     = "vault-item/" + vaultProject + "/env"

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
	env      string // o .env que foi cifrado
	pass     string // arquivo da senha das identidades
	identity string // a identidade cifrada da pessoa, a que viaja
	public   string // a chave pública dela
}

// caseVaultApply leva o .env do cofre a uma máquina nova, e confere que o install
// respeita o que a pessoa editou e não mostra o segredo. Tudo fica na pasta do
// caso: a fixture da máquina não muda.
//
// Ainda não prova a volta ao valor do cofre: o único jeito de trocar o editado é o
// vault apply --force, que nasce no M2-07.
func caseVaultApply(t *testing.T, env suiteEnv) {
	t.Helper()
	v := newTeamVault(t, env)
	newMachine(t, v.root, "maquina-nova")
	var said []string
	run := func(args ...string) report {
		t.Helper()
		r := devstack(t, env, args...)
		said = append(said, r.raw)
		if r.code != int(domain.ExitOK) {
			t.Fatalf("%q: código %d, quer %d\n%s", args, r.code, domain.ExitOK, r.raw)
		}
		return r
	}

	imported := run("identity", "import", v.identity, "--passphrase-file", v.pass)
	if got := imported.item(string(domain.CommandIdentityImport)).Data["public"]; got != v.public {
		t.Fatalf("a identidade importada tem a chave %q, quer a da pessoa, %q", got, v.public)
	}
	project := v.newProject(t)
	run("project", "add", project)
	mustVaultItem(t, run("install"), domain.ItemOK, "true")
	dest := filepath.Join(project, ".env")
	must(t, "cmp", v.env, dest)
	if got := stat(t, dest).Mode(); got != 0o600 {
		t.Errorf("o .env nasceu com o modo %v, quer 0600", got)
	}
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

	semSentinela(t, append(said, out, errb, stateText(t), journal(t))...)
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
	root := t.TempDir()
	v := teamVault{
		root: root, repo: "file://" + filepath.Join(root, "cofre.git"), env: filepath.Join(root, "env"),
		pass: filepath.Join(root, "senha"), identity: filepath.Join(root, "pessoa.age"),
	}
	writeText(t, v.pass, "senha do e2e\n", 0o600)
	writeText(t, v.env, vaultEnv, 0o600)
	recovery := v.newIdentity(t, env, "recuperacao", filepath.Join(root, "recuperacao.age"))
	v.public = v.newIdentity(t, env, "pessoa", v.identity)

	work := filepath.Join(root, "cofre")
	must(t, "git", "init", "-q", "--bare", "-b", "main", filepath.Join(root, "cofre.git"))
	must(t, "git", "init", "-q", "-b", "main", work)
	writeText(t, filepath.Join(work, "recipients.toml"), "schema = 1\n"+
		"\n[[recipient]]\nname = \"pessoa\"\nkey = \""+v.public+"\"\n"+
		"\n[[recipient]]\nname = \"recuperacao\"\nkey = \""+recovery+"\"\nrecovery = true\n", 0o644)
	plain := filepath.Join(root, "cofre.json")
	writeText(t, plain, vaultPlain(t), 0o600)
	must(t, "age", "-a", "-r", v.public, "-r", recovery, "-o", filepath.Join(work, vaultProject+".age"), plain)
	must(t, "git", "-C", work, "add", "-A")
	must(t, "git", "-C", work, "-c", "user.name=e2e", "-c", "user.email=e2e@example.com", "commit", "-qm", "cofre")
	must(t, "git", "-C", work, "push", "-q", v.repo, "main")
	return v
}

// vaultPlain é o texto puro do <escopo>.age (ADR 0031, item 2).
func vaultPlain(t *testing.T) string {
	t.Helper()
	file := map[string]string{"path": ".env", "mode": "0600", "data": base64.StdEncoding.EncodeToString([]byte(vaultEnv))}
	item := map[string]any{"kind": "env-file", "files": []any{file}}
	text, err := json.Marshal(map[string]any{"schema": 1, "scope": vaultProject, "items": map[string]any{"env": item}})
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
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, ".local", "state"))
}

// newProject é o clone do projeto na pasta pessoal, que só pede o cofre.
func (v teamVault) newProject(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(home(), "projeto")
	writeText(t, filepath.Join(dir, ".gitignore"), ".env\n", 0o644)
	writeText(t, filepath.Join(dir, ".devstack", "devstack.toml"), "schema = 1\n"+
		"\n[project]\nid = \""+vaultProject+"\"\n"+
		"\n[vault]\nrepo = \""+v.repo+"\"\n"+
		"\n[vault.items.env]\nkind = \"env-file\"\npath = \".env\"\n", 0o644)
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

// semSentinela falha se algum dos textos mostra o segredo do cofre do e2e.
func semSentinela(t *testing.T, textos ...string) {
	t.Helper()
	if strings.Join(textos, "") == "" {
		t.Fatal("não há texto para conferir; não prova nada")
	}
	for i, texto := range textos {
		if form := leakedForm(texto); form != "" {
			t.Errorf("o texto %d de %d mostra o segredo do cofre, em %q", i+1, len(textos), form)
		}
	}
}

// leakedForm procura cada pedaço do segredo, porque o espaço e a aspa mudam com o
// escape de quem o escreve: puro, em hexadecimal, como []byte em decimal e em
// base64, que é como ele está no cofre. O pedaço acha também o texto maior que o
// tem, como o .env inteiro, o do cofre ou o editado.
func leakedForm(text string) string {
	lower := strings.ToLower(text)
	for _, piece := range sentinelPieces() {
		if form := hex.EncodeToString([]byte(piece)); strings.Contains(lower, form) {
			return form
		}
		forms := append(base64Forms(piece), piece, decimalBytes(piece))
		for _, form := range forms {
			if strings.Contains(text, form) {
				return form
			}
		}
	}
	return ""
}

// sentinelPieces são os pedaços do segredo sem espaço nem aspa. O "d" sozinho não
// diz nada.
func sentinelPieces() []string {
	pieces := strings.FieldsFunc(vaultSentinel, func(r rune) bool { return r == ' ' || r == '\'' })
	return slices.DeleteFunc(pieces, func(p string) bool { return len(p) < 2 })
}

// base64Forms são os três jeitos de o pedaço aparecer no base64 de um texto maior,
// conforme o resto por 3 da posição dele. Só ficam os caracteres que não dependem
// dos bytes vizinhos.
func base64Forms(piece string) []string {
	var forms []string
	for before := range 3 {
		all := base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("x", before) + piece))
		forms = append(forms, all[(before*8+5)/6:(before+len(piece))*8/6])
	}
	return forms
}

// decimalBytes é o texto como o fmt escreve um []byte, sem os colchetes.
func decimalBytes(text string) string {
	return strings.Trim(fmt.Sprintf("%d", []byte(text)), "[]")
}

// TestLeakedForm não usa a máquina: confere que o semSentinela veria o segredo em
// cada forma que uma saída lhe daria.
func TestLeakedForm(t *testing.T) {
	quoted, err := json.Marshal(vaultSentinel)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
	leaks := map[string]string{
		"inteiro":            "SENHA=" + vaultSentinel,
		"json":               string(quoted),
		"shell":              strings.ReplaceAll(vaultSentinel, "'", `'\''`),
		"só o fim":           "d'agua-9b2c",
		"só o fim, escapado": `d\u0027agua-9b2c`,
		"só o começo":        "sentinela-7f3a",
		"cofre aberto":       vaultPlain(t),
		"base64 do .env":     encode(vaultEnv),
		"base64 do editado":  encode(vaultEdited),
		"base64 do valor":    encode(vaultSentinel),
		"hex":                hex.EncodeToString([]byte(vaultSentinel)),
		"hex em maiúsculas":  fmt.Sprintf("%X", vaultSentinel),
		"[]byte em decimal":  "[" + decimalBytes(vaultSentinel) + "]",
	}
	// Um pedaço por vez: com os dois, um acharia o que o outro perdeu.
	for _, piece := range sentinelPieces() {
		for before := range 3 {
			leaks[fmt.Sprintf("base64 de %s depois de %d bytes", piece, before)] = encode("SENHA="[:before] + piece + "\" fim")
		}
	}
	for name, text := range leaks {
		if leakedForm(text) == "" {
			t.Errorf("%s: não achou o segredo", name)
		}
	}
	clean := "editado à mão: SENHA: mudou; d'agua " + encode("APP_NAME=fixture") + decimalBytes("APP_NAME")
	if got := leakedForm(clean); got != "" {
		t.Errorf("limpo: achou %q", got)
	}
}
