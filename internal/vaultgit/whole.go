package vaultgit

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Clean é a pasta do clone de repo. Recusa o que tem algo por gravar, em qualquer arquivo, ou por enviar: quem
// recifra tudo levaria a metade de um comando interrompido, ou deixaria com a lista velha
// o .age que alguém apagou.
func (g Git) Clean(ctx context.Context, repo string) (string, error) {
	dir, err := Dir(g.data, repo)
	if err != nil {
		return "", err
	}
	if g.unborn(ctx, dir) {
		return "", fmt.Errorf("%w: o cofre ainda não tem commit nenhum: rode devstack vault capture, que o cria", domain.ErrNeedsUser)
	}
	loose, code := g.ask(ctx, dir, "status", "--porcelain", "--untracked-files=all")
	if loose != "" && code == 0 {
		return "", fmt.Errorf("%w: há mudança sem commit no cofre, sua ou de um comando interrompido: %s", domain.ErrNeedsUser, aside(dir))
	}
	_, err = g.Ready(ctx, dir, ".", ".") // quem faz o commit, o status que falhou e o que falta enviar
	return dir, err
}

// aside guarda também o índice e o arquivo novo, que o git checkout deixaria; nada se perde.
// escolha do executor: o cartão dizia git checkout.
func aside(dir string) string {
	return fmt.Sprintf("rode git -C %q stash push --include-untracked e repita", dir)
}

// Cloned é a pasta do clone que existe; sem ele, o erro é fs.ErrNotExist.
func Cloned(fsys host.ReadFS, data, repo string) (string, error) {
	dir, err := Dir(data, repo)
	if err == nil {
		_, err = fsys.Lstat(dir)
	}
	return dir, err
}

// Scopes são os escopos que o clone tem.
func Scopes(fsys host.ReadFS, dir string) (out []string, err error) {
	entries, err := fsys.ReadDir(dir)
	for _, e := range entries {
		if scope, ok := strings.CutSuffix(e.Name(), ".age"); ok {
			out = append(out, scope)
		}
	}
	return out, err
}

// Save grava files, já cifrados ou públicos, e devolve os nomes deles, para o Commit.
func (g Git) Save(ctx context.Context, files []Source) (names []string, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, f := range files { // daqui em diante o sinal não para: a metade é pior
		if err := g.fs.WriteFile(f.File, f.Sealed, 0o600); err != nil {
			return nil, fmt.Errorf("%w: o cofre pode ter ficado pela metade no clone, e nada foi enviado: %s", err, aside(f.Dir))
		}
		names = append(names, path.Base(f.File))
	}
	return names, nil
}
