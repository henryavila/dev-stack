//go:build e2e

package suite

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

// vaultKit é o item que só alguns projetos do caso pedem.
const vaultKit = "\n[vault.items.kit]\nkind = \"glob\"\npath = \"certs/*\"\n"

// desk é uma pessoa na máquina dela: um HOME, com a identidade, e o clone do projeto.
type desk struct {
	t       *testing.T
	env     suiteEnv
	v       teamVault
	home    string
	project string
}

// at senta na máquina name, que já existe e tem identidade. more são os itens que o
// projeto pede além do .env.
func (v teamVault) at(t *testing.T, env suiteEnv, name, more string) desk {
	t.Helper()
	d := desk{t: t, env: env, v: v, home: filepath.Join(v.root, name)}
	enterMachine(t, d.home)
	d.project = v.newProject(t, more)
	return d
}

// fresh é uma máquina nova, em que a pessoa de identity importa a identidade dela.
func (v teamVault) fresh(t *testing.T, env suiteEnv, name, identity, more string) desk {
	t.Helper()
	newMachine(t, v.root, name)
	d := v.at(t, env, name, more)
	d.run(domain.ExitOK, "identity", "import", identity, "--passphrase-file", v.pass)
	return d
}

func (d desk) path(name string) string { return filepath.Join(d.project, name) }

// run roda um comando sem terminal, com --json, e confere o código.
func (d desk) run(want domain.ExitCode, args ...string) report {
	d.t.Helper()
	enterMachine(d.t, d.home)
	return d.heard(want, args, devstack(d.t, d.env, args...))
}

func (d desk) heard(want domain.ExitCode, args []string, r report) report {
	d.t.Helper()
	*d.v.said = append(*d.v.said, r.raw)
	if r.code != int(want) {
		d.t.Fatalf("%.200q em %s: código %d, quer %d\n%s", args, filepath.Base(d.home), r.code, want, r.raw)
	}
	return r
}

// vault é um verbo do cofre no projeto da pessoa.
func (d desk) vault(want domain.ExitCode, args ...string) report {
	d.t.Helper()
	return d.run(want, d.verb(args)...)
}

// plain é o verbo sem --json, que é o que a pessoa lê.
func (d desk) plain(args ...string) {
	d.t.Helper()
	enterMachine(d.t, d.home)
	argv := d.env.command(d.verb(args)...)
	code, out, errb := runCmd(d.t, argv[0], argv[1:]...)
	*d.v.said = append(*d.v.said, out, errb)
	if code != int(domain.ExitOK) || !strings.Contains(out, vaultProject) {
		d.t.Fatalf("%q em texto: código %d\n%s%s", args, code, out, errb)
	}
}

func (d desk) verb(args []string) []string {
	return append(append([]string{"vault"}, args...), "--project", d.project)
}

// typed é o verbo num terminal, o do script(1), em que a pessoa responde sim a tudo e usa
// o editor. A saída vai a arquivo, para o JSON não se misturar com as perguntas.
func (d desk) typed(want domain.ExitCode, editor string, args ...string) report {
	d.t.Helper()
	enterMachine(d.t, d.home)
	d.t.Setenv("EDITOR", editor)
	dir := d.t.TempDir()
	out, errb := filepath.Join(dir, "out"), filepath.Join(dir, "err")
	line := quote(d.env.command(append(d.verb(args), "--json")...)) + " > " + quote([]string{out}) + " 2> " + quote([]string{errb})
	ctx, cancel := context.WithTimeout(d.t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "script", "-qefc", line, "/dev/null")
	keys, err := cmd.StdinPipe()
	if err != nil {
		d.t.Fatal(err)
	}
	screen := &screen{keys: keys}
	cmd.Stdout, cmd.Stderr = screen, screen
	err = cmd.Run()
	*d.v.said = append(*d.v.said, screen.text.String())
	if ctx.Err() != nil || cmd.ProcessState == nil {
		d.t.Fatalf("%.200q no terminal: %v\n%s", args, err, screen.text.String())
	}
	return d.heard(want, args, readReport(d.t, strings.Join(args, " "), cmd.ProcessState.ExitCode(), readText(d.t, out), readText(d.t, errb)))
}

// screen é o terminal: guarda o que aparece e responde sim a cada pergunta.
type screen struct {
	keys io.Writer
	text strings.Builder
	yes  int
}

func (s *screen) Write(b []byte) (int, error) {
	s.text.Write(b)
	for ; s.yes < strings.Count(s.text.String(), "[s/N] "); s.yes++ {
		if _, err := io.WriteString(s.keys, "s\r"); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}

// starts deixa a máquina em uso: o cofre clonado e aplicado, um autor para os commits, só
// no clone, e a lista de pessoas aceita, num edit que não muda nada.
func (d desk) starts() {
	d.t.Helper()
	d.vault(domain.ExitOK, "apply")
	d.signs()
	d.typed(domain.ExitOK, "true", "edit")
}

func (d desk) signs() {
	d.t.Helper()
	d.git("config", "user.name", "e2e")
	d.git("config", "user.email", "e2e@example.com")
}

// git roda no clone do cofre desta máquina.
func (d desk) git(args ...string) string {
	d.t.Helper()
	found, err := filepath.Glob(filepath.Join(d.home, ".local", "share", "devstack", "vault", "*", ".git"))
	if err != nil || len(found) != 1 {
		d.t.Fatalf("clones do cofre: %q, %v; quer um", found, err)
	}
	return must(d.t, "git", append([]string{"-C", filepath.Dir(found[0])}, args...)...)
}

// refused confere que a captura sem terminal para em what, com o estado state, e não deixa
// nada no cofre: nem no remoto, nem no clone.
func (d desk) refused(state domain.ItemState, what string) {
	d.t.Helper()
	before := d.v.head(d.t)
	it := d.vault(domain.ExitFail, "capture", "--commit", "--push").item(string(domain.CommandVaultCapture))
	if it.State != state || !strings.Contains(it.Detail, what) {
		d.t.Errorf("a captura parou em %q, com %q; quer %q, por causa de %s", it.State, it.Detail, state, what)
	}
	if d.v.head(d.t) != before {
		d.t.Errorf("a captura recusada publicou no cofre")
	}
	if left := d.git("status", "--porcelain") + d.git("log", "--oneline", "@{upstream}..HEAD"); left != "" {
		d.t.Errorf("a captura recusada deixou no clone:\n%s", left)
	}
}

func (d desk) wants(name, want string) {
	d.t.Helper()
	if readText(d.t, d.path(name)) != want { // o valor não vai ao log
		d.t.Errorf("%s: o %s não é o que devia", filepath.Base(d.home), name)
	}
}

// head é o commit do ramo do cofre no remoto.
func (v teamVault) head(t *testing.T) string {
	t.Helper()
	return must(t, "git", "-C", v.bare, "rev-parse", "main")
}

// sealed são os arquivos cifrados do ramo do cofre no remoto.
func (v teamVault) sealed(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, name := range strings.Fields(must(t, "git", "-C", v.bare, "ls-tree", "--name-only", "main")) {
		if strings.HasSuffix(name, ".age") {
			out = append(out, name)
		}
	}
	if len(out) < 2 {
		t.Fatalf("o cofre tem só %q", out)
	}
	return out
}

// opened são os arquivos do ramo do cofre que a identidade da máquina abre, pelo age e
// sem o devstack.
func (v teamVault) opened(t *testing.T, machine string) (out []string) {
	t.Helper()
	identity := filepath.Join(v.root, machine, ".local", "share", "devstack", "identity.txt")
	stat(t, identity)
	for _, name := range v.sealed(t) {
		file := filepath.Join(t.TempDir(), "cifrado")
		writeText(t, file, must(t, "git", "-C", v.bare, "show", "main:"+name), 0o600)
		if code, text, _ := runCmd(t, "age", "-d", "-i", identity, file); code == 0 && strings.Contains(text, `"schema"`) {
			out = append(out, name)
		}
	}
	return out
}

// clean confere que o segredo só está onde devia: em nada que um comando disse, nem no
// journal, nem num objeto git, nem num arquivo fora de allowed. Uma pasta em allowed vale
// por tudo o que há nela.
func (v teamVault) clean(t *testing.T, allowed ...string) {
	t.Helper()
	semSentinela(t, append(*v.said, journal(t))...)
	v.cleanGit(t)
	seen := 0
	err := filepath.WalkDir(os.TempDir(), func(name string, e fs.DirEntry, err error) error {
		if os.IsPermission(err) { // a pasta de um serviço
			return nil
		}
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(name)
		if err != nil && !os.IsPermission(err) {
			return err
		}
		if leakedForm(string(data)) == "" {
			return nil
		}
		seen++
		for _, ok := range allowed {
			if name == ok || strings.HasPrefix(name, ok+"/") {
				return nil
			}
		}
		t.Errorf("o segredo está em %s", name)
		return nil
	})
	if err != nil || seen == 0 {
		t.Errorf("a busca nos arquivos achou %d, nem os que o têm; não prova nada: %v", seen, err)
	}
}

// cleanGit procura o segredo nos objetos de cada repositório do caso, que o git comprime:
// a busca nos arquivos não os lê.
func (v teamVault) cleanGit(t *testing.T) {
	t.Helper()
	mustRefuseUnread(t)
	// O controle: um commit com o segredo, que o reset tirou do ramo.
	control := filepath.Join(t.TempDir(), "controle")
	must(t, "git", "clone", "-q", v.repo, control)
	writeText(t, filepath.Join(control, "segredo"), vaultEnv, 0o600)
	must(t, "git", "-C", control, "add", "segredo")
	must(t, "git", "-C", control, "-c", "user.name=e2e", "-c", "user.email=e2e@example.com", "commit", "-qm", "segredo")
	must(t, "git", "-C", control, "reset", "-q", "--hard", "HEAD~1")
	if leakedForm(gitObjects(t, filepath.Join(control, ".git"))) == "" {
		t.Error("a busca nos objetos git não acha o segredo do controle; não prova nada")
	}

	repos := []string{v.bare}
	err := filepath.WalkDir(v.root, func(name string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() && e.Name() == ".git" {
			repos = append(repos, name)
			return filepath.SkipDir
		}
		return err
	})
	if err != nil || len(repos) < 3 { // o do time, o de quem o montou e o de uma máquina
		t.Errorf("repositórios do caso: %q, %v", repos, err)
	}
	for _, repo := range repos {
		if form := leakedForm(gitObjects(t, repo)); form != "" {
			t.Errorf("um objeto git de %s tem o segredo, em %q", repo, form)
		}
	}
}

// gitObjects são todos os objetos de um repositório, abertos: também os soltos e os que
// nenhuma ref alcança.
func gitObjects(t *testing.T, repo string) string {
	t.Helper()
	all, err := readObjects(t, repo)
	if err != nil {
		t.Fatalf("a busca em %s não viu tudo: %v", repo, err)
	}
	return all
}

// readObjects recusa a leitura incompleta: o git sai 0 quando pula um objeto que não
// consegue ler, e o dá por "missing", com o motivo no stderr.
func readObjects(t *testing.T, repo string) (string, error) {
	t.Helper()
	code, out, errb := runCmdTimeout(t, time.Minute, "git", "--git-dir", repo, "cat-file", "--batch-all-objects", "--batch")
	skipped := regexp.MustCompile(`(?m)^[0-9a-f]{40,64} missing$`).FindString(out)
	if code != 0 || errb != "" || skipped != "" {
		return "", fmt.Errorf("git cat-file: código %d, %q, stderr %q", code, skipped, errb)
	}
	return out, nil
}

// mustRefuseUnread é o controle do readObjects: um objeto em modo 0 e um estragado.
func mustRefuseUnread(t *testing.T) {
	t.Helper()
	repo := t.TempDir()
	must(t, "git", "init", "-q", repo)
	file := filepath.Join(repo, "arquivo")
	writeText(t, file, "um objeto\n", 0o600)
	id := strings.TrimSpace(must(t, "git", "-C", repo, "hash-object", "-w", file))
	dir := filepath.Join(repo, ".git")
	loose := filepath.Join(dir, "objects", id[:2], id[2:])
	chmod := func(mode os.FileMode) {
		if err := os.Chmod(loose, mode); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(what string) {
		if _, err := readObjects(t, dir); err == nil {
			t.Errorf("a busca nos objetos git aceitou um objeto %s; não prova nada", what)
		}
	}
	gitObjects(t, dir) // inteiro, passa
	chmod(0)
	refused("em modo 0")
	chmod(0o600)
	writeText(t, loose, "lixo", 0o600)
	refused("estragado")
}

// backups são as cópias que o apply --force guarda, com o valor antigo.
func (d desk) backups() string {
	return filepath.Join(d.home, ".local", "share", "devstack", "vault", "backup")
}
