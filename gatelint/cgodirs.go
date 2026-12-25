package main

import (
	"fmt"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

// tree é o que a carga viu das pastas: os arquivos que algum pacote
// relatou, as pastas com pacote e as pastas de pacote com erro.
type tree struct {
	base   string
	known  map[string]bool
	loaded map[string]bool
	broken map[string]bool
}

func newTree(c config, roots, good []*packages.Package) tree {
	t := tree{known: map[string]bool{}, loaded: map[string]bool{}, broken: map[string]bool{}}
	ok := map[*packages.Package]bool{}
	for _, p := range good {
		ok[p] = true
	}
	for _, p := range roots {
		if p.Module != nil && p.Module.Main && p.Module.Path == c.module {
			t.base = p.Module.Dir
		}
		for _, files := range [][]string{p.GoFiles, p.IgnoredFiles, p.OtherFiles} {
			for _, f := range files {
				t.known[f] = true
				t.loaded[filepath.Dir(f)] = true
				if !ok[p] {
					t.broken[filepath.Dir(f)] = true
				}
			}
		}
	}
	return t
}

// cgoDirs é a parte do L-CGO que o checker não vê. Com o cgo desligado, um
// pacote só com arquivos cgo some do ./... e não chega a nenhum Pass, e o
// go/packages nem relata um .c ou .h. Em cada pasta de internal/ e cmd/, o
// import "C" de um .go de pasta sem pacote e o arquivo de fonte que não é
// Go e que nenhum pacote relatou viram achado. A pasta de pacote com erro
// fica de fora: ali só o erro sai. O go ignora testdata/ e as pastas que
// começam com "." ou "_", e um go.mod abre outro módulo: elas também.
func cgoDirs(c config, roots, good []*packages.Package) ([]string, error) {
	t := newTree(c, roots, good)
	if t.base == "" {
		return nil, nil
	}
	var lines []string
	fset := token.NewFileSet()
	for _, top := range []string{"internal", "cmd"} {
		root := filepath.Join(t.base, top)
		if _, err := os.Stat(root); err != nil {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			if path != root && skipDir(path, d.Name()) {
				return filepath.SkipDir
			}
			if t.broken[path] {
				return nil
			}
			more, err := t.cgoDir(fset, path)
			lines = append(lines, more...)
			return err
		})
		if err != nil {
			return lines, err
		}
	}
	return lines, nil
}

func skipDir(path, name string) bool {
	if name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	_, err := os.Stat(filepath.Join(path, "go.mod"))
	return err == nil
}

// cgoDir confere uma pasta: o import "C" dos .go, se nenhum pacote a
// carregou, e o arquivo de fonte que não é Go que nenhum pacote relatou.
func (t tree) cgoDir(fset *token.FileSet, dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, e := range entries {
		name := filepath.Join(dir, e.Name())
		switch {
		case e.IsDir() || t.known[name]:
		case strings.HasSuffix(e.Name(), ".go"):
			if t.loaded[dir] {
				continue
			}
			pos, hit, err := importsC(fset, name)
			if err != nil {
				return lines, err
			}
			if hit {
				lines = append(lines, fmt.Sprintf("%s:%d:%d: [L-CGO] import \"C\" num pacote que o build da vez não carrega: o produto não usa cgo",
					relName(t.base, pos.Filename), pos.Line, pos.Column))
			}
		case nonGoSource(e.Name()):
			lines = append(lines, fmt.Sprintf("%s:1:1: [L-CGO] arquivo de fonte que não é Go no pacote", relName(t.base, name)))
		}
	}
	return lines, nil
}

// nonGoSource: as extensões de fonte que não é Go que o go build conhece.
func nonGoSource(name string) bool {
	return set(".c", ".h", ".cc", ".cpp", ".cxx", ".hh", ".hpp", ".hxx", ".m", ".s", ".S",
		".sx", ".f", ".F", ".for", ".f90", ".swig", ".swigcxx", ".syso")[filepath.Ext(name)]
}
