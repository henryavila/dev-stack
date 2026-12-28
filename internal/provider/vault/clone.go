package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
)

const (
	cloneLimit = 60 * time.Second
	maxSealed  = 8 << 20 // o do seal: nem lê o que ele recusaria
	github     = "https://github.com/"
)

type vault struct {
	fs   host.FS
	exec host.Exec
	data string
}

// NewVault junta as operações do cofre; o editor é o do capture e do edit.
func NewVault(rw host.Ports, _ []string) provider.Vault {
	return vault{rw.FS, rw.Exec, path.Clean(rw.Data)}
}

// repoURL dá a URL de dono/nome.
func repoURL(repo string) (string, error) {
	if !strings.Contains(repo, "://") && strings.Count(repo, "/") == 1 && !strings.HasPrefix(repo, "-") {
		return github + repo + ".git", nil
	}
	if strings.HasPrefix(repo, "https://") || strings.HasPrefix(repo, "file:///") {
		return repo, nil
	}
	// O valor não sai na mensagem: uma URL recusada pode trazer um token.
	return "", errors.New("cofre: o repositório tem de ser dono/nome, https:// ou file:///")
}

// cloneDir é a pasta do clone. O GitHub não diferencia a caixa; noutro servidor,
// dois nomes que só diferem nela podem ser dois repositórios.
func cloneDir(data, repo string) (string, error) {
	url, err := repoURL(repo)
	if err != nil {
		return "", err
	}
	if lower := strings.ToLower(url); strings.HasPrefix(lower, github) {
		url = strings.TrimSuffix(lower, ".git") + ".git"
	}
	sum := sha256.Sum256([]byte(url))
	return path.Join(data, "vault", hex.EncodeToString(sum[:])[:12]), nil
}

func (v vault) Refresh(ctx context.Context, repo string) error {
	dir, err := cloneDir(v.data, repo)
	if err != nil {
		return err
	}
	if err := v.settle(ctx, dir); err != nil {
		return err
	}
	if _, err = v.fs.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return v.clone(ctx, repo, dir, true)
	}
	if _, err := v.fs.Lstat(dir + "/.git"); err != nil {
		return fmt.Errorf("a pasta %q não é um clone do cofre; apague-a e repita: %w", dir, err)
	}
	if v.empty(ctx, dir) {
		return v.clone(ctx, repo, dir, false)
	}
	pull, err := v.git(ctx, dir, "pull", "--ff-only", "--quiet")
	if err != nil || pull.Code == 0 {
		return err
	}
	return v.stuck(ctx, dir, pull.Code)
}

// stuck diz por que o pull foi recusado. A mensagem do git muda com a versão; os
// códigos e as contagens, não. Nada é apagado: o que há ali pode ser só da pessoa.
func (v vault) stuck(ctx context.Context, dir string, code int) error {
	branch, _ := v.ask(ctx, dir, "symbolic-ref", "--short", "HEAD")
	_, there := v.ask(ctx, dir, "ls-remote", "--exit-code", "origin", "refs/heads/"+branch)
	if branch != "" && there == 2 { // o remoto responde, e não tem o ramo
		return fmt.Errorf("%w: o ramo %s do cofre não existe mais no remoto; o que não foi enviado está em %q: "+
			"guarde o que quiser, apague a pasta e rode devstack install, que clona de novo", domain.ErrNeedsUser, branch, dir)
	}
	count, _ := v.ask(ctx, dir, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if ours, theirs, ok := strings.Cut(count, "\t"); ok && ours != "0" && theirs != "0" {
		return fmt.Errorf("%w: o cofre tem commit que não foi enviado, e o remoto mudou: junte os dois em %q",
			domain.ErrNeedsUser, dir)
	}
	return fmt.Errorf("o cofre não foi atualizado (código %d): rode git pull --ff-only em %q para ver o motivo; "+
		"se a pasta está estragada, apague-a e repita", code, dir)
}

// ask é a saída e o código de um git; -1 é que ele não rodou.
func (v vault) ask(ctx context.Context, dir string, args ...string) (string, int) {
	res, err := v.git(ctx, dir, args...)
	if err != nil {
		return "", -1
	}
	return strings.TrimSpace(string(res.Stdout)), res.Code
}

// empty diz se o clone é o de um remoto vazio, e nada mais: nenhum arquivo, commit,
// ref nem índice. Na dúvida, não é.
func (v vault) empty(ctx context.Context, dir string) bool {
	entries, err := v.fs.ReadDir(dir)
	_, born := v.ask(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
	refs, code := v.ask(ctx, dir, "for-each-ref")
	index, status := v.ask(ctx, dir, "ls-files")
	return err == nil && len(entries) == 1 && born == 1 && refs+index == "" && code == 0 && status == 0
}

// clone nasce com o nome .novo e só ganha o dele completo. Um clone vazio só é
// trocado se o remoto já tem commit e a pasta continua vazia depois do clone.
func (v vault) clone(ctx context.Context, repo, dir string, first bool) error {
	url, _ := repoURL(repo) // o cloneDir já conferiu
	if err := v.fs.MkdirAll(path.Dir(dir), 0o700); err != nil {
		return err
	}
	clean := []string{"rm", "-rf", "--", dir + ".novo"}
	if err := v.must(ctx, dir, clean, gitArgs("clone", "--quiet", "--", url, dir+".novo")); err != nil {
		return err
	}
	if first {
		return v.must(ctx, dir, []string{"mv", "--", dir + ".novo", dir})
	}
	if _, born := v.ask(ctx, dir+".novo", "rev-parse", "--verify", "--quiet", "HEAD"); born != 0 || !v.empty(ctx, dir) {
		return v.must(ctx, dir, clean)
	}
	if err := v.must(ctx, dir, []string{"mv", "--", dir, dir + ".velho"}); err != nil {
		return err
	}
	return v.settle(ctx, dir)
}

// settle termina a troca, também a de um processo que morreu no meio: sem rede. Da
// pasta velha só a .git é apagada: o Remove recusa a que ganhou um arquivo.
func (v vault) settle(ctx context.Context, dir string) error {
	if _, err := v.fs.Lstat(dir + ".velho"); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	calls := [][]string{{"rm", "-rf", "--", dir + ".velho/.git"}}
	if _, err := v.fs.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		calls = [][]string{{"mv", "--", dir + ".novo", dir}, calls[0]}
	}
	if err := v.must(ctx, dir, calls...); err != nil {
		return err
	}
	if err := v.fs.Remove(dir + ".velho"); err != nil {
		return fmt.Errorf("guarde o que há em %q e apague a pasta: %w", dir+".velho", err)
	}
	return nil
}

// must roda na pasta de cima do clone. O erro leva fs.ErrNotExist se não há clone.
func (v vault) must(ctx context.Context, dir string, calls ...[]string) error {
	for _, argv := range calls {
		res, err := v.run(ctx, path.Dir(dir), argv)
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("%s saiu com código %d", argv[0], res.Code)
		}
		if err != nil {
			_, there := v.fs.Lstat(dir)
			return fmt.Errorf("clonar o cofre em %q: %w", dir, errors.Join(err, there))
		}
	}
	return nil
}

func (v vault) git(ctx context.Context, dir string, args ...string) (host.Result, error) {
	return v.run(ctx, dir, gitArgs(args...))
}

// gitArgs desliga o que o config da pessoa faria rodar com o conteúdo do cofre:
// hooks e fsmonitor.
func gitArgs(args ...string) []string {
	return append([]string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)
}

// run não deixa o git procurar o repositório acima da pasta do cofre: um clone
// estragado faria o pull na pasta pessoal versionada de alguém. A saída do git não
// vai para o erro: a URL que ele mostra pode ter credencial do git config.
func (v vault) run(ctx context.Context, dir string, argv []string) (host.Result, error) {
	return v.exec.Run(ctx, host.Call{Argv: argv, Dir: dir, Limit: cloneLimit, Env: []string{
		"GIT_TERMINAL_PROMPT=0", "GIT_CEILING_DIRECTORIES=" + path.Join(v.data, "vault"),
	}})
}

// source é o <escopo>.age do clone. Com why, ele não está lá.
type source struct {
	sealed []byte
	dir    string // o clone
	sum    string // SHA-256
	why    string
}

func (r reader) source(a ask) (source, error) {
	dir, err := cloneDir(r.data, a.repo)
	if err != nil {
		return source{}, err
	}
	if _, err := r.fs.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return source{why: "cofre não clonado"}, nil
	}
	name := path.Join(dir, a.scope+".age")
	info, err := r.fs.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return source{why: fmt.Sprintf("o cofre não tem o escopo %q", a.scope)}, nil
	}
	if err != nil {
		return source{}, err
	}
	// O repositório pode trazer um link, até para um arquivo que não tem fim.
	if !info.Mode().IsRegular() || info.Size() > maxSealed {
		return source{why: fmt.Sprintf("%q não é um arquivo comum de até %d bytes: conserte-o no repositório do cofre", name, maxSealed)}, nil
	}
	sealed, err := r.fs.ReadFile(name)
	sum := sha256.Sum256(sealed)
	return source{sealed: sealed, dir: dir, sum: hex.EncodeToString(sum[:])}, err
}

// open abre o cofre e devolve os arquivos do item, que têm de ser os que o
// devstack.toml declara: o age não diz quem cifrou.
func (r reader) open(a ask, s source) ([]seal.File, error) {
	if s.why != "" {
		return nil, errors.New(s.why)
	}
	id, err := r.fs.ReadFile(path.Join(r.data, "identity.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: falta a identidade do cofre nesta máquina: rode devstack identity import", domain.ErrNeedsUser)
	}
	if err != nil {
		return nil, err
	}
	items, err := seal.Decrypt(s.sealed, a.scope, domain.NewSecret(id))
	if err != nil {
		return nil, fmt.Errorf("%w; se o arquivo %s.age está estragado, apague a pasta %q e repita: ela é clonada de novo", err, a.scope, s.dir)
	}
	for _, it := range items {
		if it.ID == a.item {
			return it.Files, a.declared(it)
		}
	}
	return nil, fmt.Errorf("o cofre não tem o item %q no escopo %q", a.item, a.scope)
}

func (a ask) declared(it seal.Item) error {
	if it.Kind != a.kind {
		return fmt.Errorf("o item %q é %s no cofre e %s no devstack.toml", a.item, it.Kind, a.kind)
	}
	if len(it.Files) == 0 {
		return fmt.Errorf("o item %q não tem arquivo nenhum no cofre", a.item)
	}
	seen := map[string]bool{}
	for _, f := range it.Files {
		ok := f.Path == a.path()
		if a.kind == kindGlob {
			folder, name := path.Split(f.Path)
			want, _ := path.Split(a.rel)
			ok = folder == want && a.matches(name)
		}
		if !ok {
			return fmt.Errorf("o item %q traz %q, que não é o %q do devstack.toml", a.item, f.Path, a.path())
		}
		if seen[fold(f.Path)] {
			return fmt.Errorf("o item %q traz %q em duas caixas", a.item, f.Path)
		}
		seen[fold(f.Path)] = true
	}
	return nil
}

// path é o destino como está no devstack.toml.
func (a ask) path() string {
	if a.home {
		return "~/" + a.rel
	}
	return a.rel
}
