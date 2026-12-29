package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/henryavila/dev-stack/internal/seal"
)

// temporary diz se name é o que um editor deixa ao lado do arquivo que abre: a cópia
// (nome~), a troca do vim, do nano e do kate, e a trava e o salvamento do emacs.
func temporary(name string) bool {
	return slices.ContainsFunc([]string{"*~", ".sw[a-p]", ".*.sw[a-p]", ".*.kate-swp", "#*#", ".#*"}, func(form string) bool {
		ok, _ := path.Match(form, name)
		return ok
	})
}

// passing é o temporário do editor, que não entra no cofre nem trava quem só salvou. Num
// glob que pede nomes assim (*~), é arquivo como os outros. O 4913 é o teste de escrita do
// vim, sempre vazio.
func passing(info fs.FileInfo, pattern string) bool {
	return info.Name() == "4913" && info.Size() == 0 || temporary(info.Name()) && !temporary(pattern)
}

// under são os arquivos e os links de dir e do que há abaixo dela, sem seguir link.
func (d *draft) under(dir string) ([]string, error) {
	entries, err := d.v.fs.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var out []string
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		if !e.IsDir() {
			out = append(out, name)
			continue
		}
		more, below := d.under(name)
		out, err = append(out, more...), errors.Join(err, below)
	}
	return out, err
}

// added são os arquivos que o editor criou no rascunho, por item. O rascunho é apagado no
// fim: o que não entra no cofre é erro com o nome, para não sumir calado.
func (d *draft) added() ([][]seal.File, error) {
	known, globs := map[string]bool{}, map[string]int{}
	for i, p := range d.parts {
		if p.kind == kindGlob {
			globs[d.place(i)] = i
		}
		for j := range p.now {
			known[d.file(i, j)] = true
		}
	}
	names, err := d.under(d.dir)
	if err != nil {
		return nil, err
	}
	out, bad := make([][]seal.File, len(d.parts)), []string(nil)
	for _, name := range names {
		if known[name] {
			continue
		}
		info, err := d.v.fs.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue // o temporário que o editor acabou de apagar
		}
		if err != nil {
			return nil, err
		}
		i, inside := globs[path.Dir(name)]
		var p part
		if inside {
			p = d.parts[i]
		}
		if passing(info, path.Base(p.rel)) {
			continue
		}
		if why := p.unfit(info, inside); why != "" {
			bad = append(bad, strconv.Quote(name)+" "+why)
			continue
		}
		data, err := d.read(name)
		if err != nil {
			return nil, err
		}
		out[i] = append(out[i], seal.File{Path: path.Join(path.Dir(p.path()), info.Name()), Mode: 0o600, Data: data})
	}
	if len(bad) != 0 {
		return nil, fmt.Errorf("o rascunho tem arquivo novo que não entra no cofre: %s", strings.Join(bad, "; "))
	}
	return out, nil
}

// unfit diz por que o arquivo novo não entra em p; "" é que entra. O conteúdo é o diff que
// confere, como na captura.
func (p part) unfit(info fs.FileInfo, inside bool) string {
	name := info.Name()
	switch {
	case !inside:
		return "está fora da pasta de um item glob, e só ali um arquivo novo entra"
	case !info.Mode().IsRegular():
		return "não é um arquivo comum"
	case !p.matches(name):
		return fmt.Sprintf("não casa com %q", p.path())
	case strconv.Quote(name) != `"`+name+`"`:
		return "tem no nome um caractere que não aparece, ou aspas ou barra invertida"
	case info.Size() > maxDraft:
		return fmt.Sprintf("passa de %d bytes", maxDraft)
	}
	return ""
}
