// Package vaultgit é o clone do repositório do cofre: onde fica, como se atualiza e
// o arquivo cifrado que ele tem (ADR 0044). Nada daqui vê segredo aberto.
package vaultgit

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
)

const (
	cloneLimit = 60 * time.Second
	github     = "https://github.com/"
)

// Git roda o git nos clones do cofre.
type Git struct {
	fs   host.FS
	exec host.Exec
	data string
}

// New usa as portas completas: clonar e atualizar gravam.
func New(rw host.Ports) Git { return Git{rw.FS, rw.Exec, path.Clean(rw.Data)} }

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

// Dir é a pasta do clone. O GitHub não diferencia a caixa; noutro servidor,
// dois nomes que só diferem nela podem ser dois repositórios.
func Dir(data, repo string) (string, error) {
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

// Refresh clona ou atualiza. Todo erro sem clone leva fs.ErrNotExist.
func (g Git) Refresh(ctx context.Context, repo string) error {
	dir, err := Dir(g.data, repo)
	if err != nil {
		return errors.Join(err, fs.ErrNotExist) // todo erro sem clone o leva: o app decide por ele
	}
	if _, err = g.fs.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return g.clone(ctx, repo, dir)
	}
	if _, err := g.fs.Lstat(dir + "/.git"); err != nil {
		return fmt.Errorf("a pasta %q não é um clone do cofre; mova-a para outro lugar e repita: %w", dir, errors.Join(err, fs.ErrNotExist))
	}
	pull, err := g.run(ctx, dir, gitArgs("pull", "--ff-only", "--quiet"))
	if err != nil || pull.Code == 0 {
		return err
	}
	return g.stuck(ctx, dir, pull.Code)
}

// stuck diz por que o pull foi recusado. A mensagem do git muda com a versão; os
// códigos e as contagens, não. Nada é apagado: o que há ali pode ser só da pessoa.
func (g Git) stuck(ctx context.Context, dir string, code int) error {
	branch, _ := g.ask(ctx, dir, "symbolic-ref", "--short", "HEAD")
	_, there := g.ask(ctx, dir, "ls-remote", "--exit-code", "origin", "refs/heads/"+branch)
	if branch != "" && there == 2 { // o remoto responde, e não tem o ramo
		if _, any := g.ask(ctx, dir, "ls-remote", "--exit-code", "--heads", "origin"); any == 2 {
			if g.unborn(ctx, dir) {
				return nil // o cofre que ainda vai nascer
			}
			return fmt.Errorf("%w: o remoto do cofre está vazio, e há commit que não foi enviado: confira e rode git push origin HEAD em %q",
				domain.ErrNeedsUser, dir)
		}
		return fmt.Errorf("%w: o ramo %s do cofre não existe no remoto; o que não foi enviado está em %q: "+
			"mova a pasta para outro lugar e rode devstack install, que clona de novo", domain.ErrNeedsUser, branch, dir)
	}
	count, _ := g.ask(ctx, dir, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
	if ours, theirs, ok := strings.Cut(count, "\t"); ok && ours != "0" && theirs != "0" {
		return fmt.Errorf("%w: o cofre tem commit que não foi enviado, e o remoto mudou: %s", domain.ErrNeedsUser, again(dir))
	}
	return fmt.Errorf("o cofre não foi atualizado (código %d): rode git pull --ff-only em %q para ver o motivo; "+
		"se a pasta está estragada, mova-a para outro lugar e repita", code, dir)
}

// ask é a saída e o código de um git; -1 é que ele não rodou.
func (g Git) ask(ctx context.Context, dir string, args ...string) (string, int) {
	res, err := g.run(ctx, dir, gitArgs(args...))
	if err != nil {
		return "", -1
	}
	return strings.TrimSpace(string(res.Stdout)), res.Code
}

// unborn é o clone sem commit nenhum.
func (g Git) unborn(ctx context.Context, dir string) bool {
	_, head := g.ask(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
	return head == 1
}

// clone só dá o nome à pasta depois do fim: um processo morto deixa a .novo, que
// sai na vez seguinte. O erro leva fs.ErrNotExist: não há clone nenhum.
func (g Git) clone(ctx context.Context, repo, dir string) error {
	url, err := repoURL(repo)
	if err != nil {
		return err
	}
	if err := g.fs.MkdirAll(path.Dir(dir), 0o700); err != nil {
		return fmt.Errorf("clonar o cofre em %q: %w", dir, errors.Join(err, fs.ErrNotExist))
	}
	fresh := dir + ".novo"
	for _, argv := range [][]string{
		{"rm", "-rf", "--", fresh},
		gitArgs("clone", "--quiet", "--", url, fresh),
		{"mv", "--", fresh, dir},
	} {
		res, err := g.run(ctx, path.Dir(dir), argv)
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("%s saiu com código %d", argv[0], res.Code)
		}
		if err != nil {
			return fmt.Errorf("clonar o cofre em %q: %w", dir, errors.Join(err, fs.ErrNotExist))
		}
	}
	return nil
}

// gitArgs desliga o que o config da pessoa faria rodar com o conteúdo do cofre:
// hooks e fsmonitor.
func gitArgs(args ...string) []string {
	return append([]string{"git", "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)
}

// run não deixa o git procurar o repositório acima da pasta do cofre: um clone
// estragado faria o pull na pasta pessoal versionada de alguém. A saída do git não
// vai para o erro: a URL que ele mostra pode ter credencial do git config.
func (g Git) run(ctx context.Context, dir string, argv []string) (host.Result, error) {
	return g.exec.Run(ctx, host.Call{Argv: argv, Dir: dir, Limit: cloneLimit, Env: gitEnv(path.Join(g.data, "vault"))})
}

func gitEnv(ceiling string) []string {
	return []string{
		"GIT_TERMINAL_PROMPT=0", "GIT_LITERAL_PATHSPECS=1", "GIT_CEILING_DIRECTORIES=" + ceiling,
	}
}
