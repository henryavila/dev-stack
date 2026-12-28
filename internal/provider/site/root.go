package site

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// under diz se name está abaixo de dir.
func under(name, dir string) bool { return strings.HasPrefix(name, strings.TrimSuffix(dir, "/")+"/") }

// folders são as pastas que o servidor web atravessa até a raiz, de cima para
// baixo. Dentro da pasta pessoal, começam nela, e o devstack pode abri-las; fora,
// começam na raiz do disco, e ele só confere.
// escolha do executor: o ADR 0028 só fala da raiz dentro da pasta pessoal.
func folders(home, root string) (dirs []string, ours bool) {
	ours = under(root, home)
	for dir := root; dir != "/" && (!ours || dir != home); dir = path.Dir(dir) {
		dirs = append(dirs, dir)
	}
	if ours {
		dirs = append(dirs, home)
	}
	slices.Reverse(dirs)
	return dirs, ours
}

// checkRoot diz por que a raiz não pode ser servida; "" é que pode. Garante só que
// não há link no caminho até a raiz, ela inclusive. O link de dentro da raiz não
// é olhado: o nginx o segue, e há projeto que serve arquivos assim, por um link.
func checkRoot(fsys host.ReadFS, home, root string) (why string, err error) {
	if root == home || under(home, root) {
		return "é a pasta pessoal inteira, ou está acima dela", nil
	}
	dirs, ours := folders(home, root)
	if ours {
		dirs = dirs[1:] // a pasta pessoal é o que a pessoa configurou
	}
	for _, dir := range dirs {
		entries, err := fsys.ReadDir(path.Dir(dir))
		if err != nil {
			return "", fmt.Errorf("olhar a raiz do site: %w", err)
		}
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == path.Base(dir) })
		switch {
		case i < 0:
			return fmt.Sprintf("a pasta %q não existe: crie-a, ou rode o build do projeto, e repita", dir), nil
		case entries[i].Type()&fs.ModeSymlink != 0:
			return fmt.Sprintf("%q é um link: use o caminho verdadeiro da pasta", dir), nil
		case !entries[i].IsDir():
			return fmt.Sprintf("%q não é uma pasta", dir), nil
		}
	}
	return "", nil
}

// closed são as pastas que o servidor web não atravessa.
func closed(ctx context.Context, p host.ReadPlatform, dirs []string) ([]string, error) {
	var out []string
	for _, dir := range dirs {
		open, err := p.CanTraverse(ctx, dir)
		if err != nil {
			return nil, err
		}
		if !open {
			out = append(out, dir)
		}
	}
	return out, nil
}

// openRoot abre só as pastas que faltam, uma a uma.
func openRoot(ctx context.Context, p host.Platform, home, root string) error {
	dirs, ours := folders(home, root)
	shut, err := closed(ctx, p, dirs)
	if err != nil {
		return err
	}
	if !ours && len(shut) != 0 {
		return fmt.Errorf("o servidor web não entra em %q, e o devstack só muda permissão dentro da pasta pessoal: "+
			"libere a pasta ou mude o projeto de lugar", shut[0])
	}
	for _, dir := range shut {
		if err := p.AllowTraverse(ctx, dir); err != nil {
			return err
		}
	}
	return nil
}
