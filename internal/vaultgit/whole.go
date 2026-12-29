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
	return fmt.Sprintf("rode git -C %q stash push --include-untracked e repita; se algo ali era seu, git stash pop, na mesma pasta, o devolve depois", dir)
}

// Proposals são os ramos do remoto, fora o do clone, que têm algum .age: depois de recifrar,
// nenhum deles é igual ao daqui. O que já foi juntado não traz mais nada e fica fora; o que o
// clone não consegue ler entra.
func (g Git) Proposals(ctx context.Context, dir string) (out []string, err error) {
	git := asking(ctx, g.exec.Run, dir, &err)
	ours := "refs/heads/" + strings.TrimSpace(git("symbolic-ref", "--short", "HEAD"))
	for line := range strings.Lines(git("ls-remote", "--heads", "origin")) {
		tip, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if _, merged := g.ask(ctx, dir, "merge-base", "--is-ancestor", tip, "HEAD"); name == ours || merged == 0 {
			continue
		}
		// Sem o -z, o git põe entre aspas o nome com acento.
		if files, code := g.ask(ctx, dir, "ls-tree", "-z", "--name-only", tip); code != 0 || strings.Contains(files+"\x00", ".age\x00") {
			out = append(out, strings.TrimPrefix(name, "refs/heads/"))
		}
	}
	return out, err
}

// Written é o que file era em cada commit que gravou o name que o clone tem.
func (g Git) Written(ctx context.Context, dir, name, file string) (out []string, err error) {
	git := asking(ctx, g.exec.Run, dir, &err)
	blob := strings.TrimSpace(git("hash-object", "--path="+name, "--", name))
	for _, at := range strings.Fields(git("log", "--format=%H", "--full-history", "HEAD", "--remotes=origin", "--", name)) {
		if there, _ := g.ask(ctx, dir, "rev-parse", "--verify", "--quiet", at+":"+name); there == blob {
			text, _ := g.ask(ctx, dir, "cat-file", "blob", at+":"+file)
			out = append(out, text)
		}
	}
	return out, err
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
