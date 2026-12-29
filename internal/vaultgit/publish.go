package vaultgit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Ready recusa, antes de qualquer gravação, o clone em que o commit de sealed não
// daria certo ou levaria o que não é dele. first é o repositório sem commit nenhum:
// ali a list ainda é da pessoa, e pode estar solta.
func (g Git) Ready(ctx context.Context, dir, sealed, list string) (first bool, err error) {
	for _, key := range []string{"user.name", "user.email"} {
		if value, _ := g.ask(ctx, dir, "config", "--get", key); value == "" && ctx.Err() == nil {
			return false, fmt.Errorf("%w: o git não sabe quem faz o commit: rode git config --global %s <valor>", domain.ErrNeedsUser, key)
		}
	}
	files := []string{sealed, list}
	if first = g.unborn(ctx, dir); first {
		files = files[:1]
	}
	loose, code := g.ask(ctx, dir, append([]string{"status", "--porcelain", "--untracked-files=all", "--"}, files...)...)
	switch {
	case ctx.Err() != nil:
		return false, ctx.Err()
	case code != 0:
		return false, fmt.Errorf("git status saiu com código %d em %q", code, dir)
	case loose != "":
		return false, Uncommitted(dir, files)
	case first:
		return true, nil
	}
	if ahead, _ := g.ask(ctx, dir, "rev-list", "--count", "@{upstream}..HEAD"); ahead != "0" {
		return false, fmt.Errorf("%w: o cofre tem commit que não foi enviado: rode git push em %q e repita", domain.ErrNeedsUser, dir)
	}
	return false, nil
}

// Uncommitted diz como fazer à mão o commit de files.
func Uncommitted(dir string, files []string) error {
	return fmt.Errorf("%w: há mudança sem commit no cofre: em %q, confira %s, faça git add e git commit só do que quer guardar, "+
		"ou desfaça, e rode git push", domain.ErrNeedsUser, dir, strings.Join(files, " e "))
}

// Commit leva só files: com os caminhos, o resto do índice, que é da pessoa, fica.
func (g Git) Commit(ctx context.Context, dir, message string, files []string) error {
	for _, args := range [][]string{{"add", "--"}, {"commit", "--quiet", "-m", message, "--"}} {
		if _, code := g.ask(ctx, dir, append(args, files...)...); code != 0 {
			return fmt.Errorf("git %s não deu certo (código %d): %w", args[0], code, errors.Join(ctx.Err(), Uncommitted(dir, files)))
		}
	}
	return nil
}

// again é a saída de quem tem um commit que não entra mais no remoto: dois arquivos
// cifrados não se juntam, e a edição ainda está no destino.
func again(dir string) string {
	return fmt.Sprintf("o seu commit está em %q: mova essa pasta para outro lugar, sem apagá-la, e rode devstack vault apply, "+
		"que clona de novo e não troca o que você editou; depois repita o comando que gravou no cofre: "+
		"devstack vault capture, edit, recipients ou rotated", dir)
}

// Push nunca força: o que não foi enviado fica no clone, e o erro diz por quê.
func (g Git) Push(ctx context.Context, dir string) error {
	branch, _ := g.ask(ctx, dir, "symbolic-ref", "--short", "HEAD")
	_, code := g.ask(ctx, dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
	if code == 0 {
		return nil
	}
	there, up := g.ask(ctx, dir, "ls-remote", "origin", "refs/heads/"+branch)
	last, _ := g.ask(ctx, dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	if theirs, _, _ := strings.Cut(there, "\t"); up == 0 && theirs != last {
		return fmt.Errorf("o remoto andou, e nada foi sobrescrito nele: %s", again(dir))
	}
	return errors.Join(ctx.Err(), fmt.Errorf("o commit não foi enviado (código %d) e está em %q: rode git push nela para ver o motivo", code, dir))
}
