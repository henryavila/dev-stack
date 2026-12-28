package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/henryavila/dev-stack/internal/config"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Validate confere o devstack.toml da pasta dir, um item por problema. Não
// escreve nada nem olha o estado.
func Validate(_ context.Context, d ReadDeps, dir string, emit func(domain.Event)) {
	p, ok := loadProject(d, CheckInput{Dir: dir}, emit)
	if !ok {
		return
	}
	// escolha do executor: o project.id vai no rótulo e em data["project"].
	emitItem(emit, domain.Item{
		ID: validateID(mainFile()), State: domain.ItemOK,
		Label: p.ID + ": projeto válido", Data: map[string]string{"project": p.ID},
	})
}

// loadProject lê e confere o projeto, emitindo o que achar. Falso: ele não
// pode ser usado, e ao menos um item fail ou unverified saiu.
func loadProject(d ReadDeps, in CheckInput, emit func(domain.Event)) (config.Project, bool) {
	if err := checkDir(d.FS, in.Dir); err != nil {
		emitValidate(emit, mainFile(), domain.ItemUnverified, err.Error())
		return config.Project{}, false
	}
	files, ok := readFiles(d.FS, in.Dir, emit)
	if !ok {
		return config.Project{}, false
	}
	p, problems := config.Load(config.Input{Dir: in.Dir, Files: files, Profile: in.Profile})
	ok = true
	for _, g := range problems {
		state := domain.ItemWarn
		if !g.Warn {
			state, ok = domain.ItemFail, false
		}
		emitValidate(emit, g.File, state, problemDetail(g))
	}
	if !ok {
		return config.Project{}, false
	}
	return p, checkDevstack(p.Devstack, d.Version, emit)
}

func mainFile() string { return config.Files()[0] }

func validateID(file string) string { return "validate:" + file }

func emitItem(emit func(domain.Event), it domain.Item) {
	emit(domain.Event{Kind: domain.EventItem, Item: it})
}

func emitValidate(emit func(domain.Event), file string, state domain.ItemState, detail string) {
	emitItem(emit, domain.Item{ID: validateID(file), State: state, Detail: detail})
}

func checkDir(fsys host.ReadFS, dir string) error {
	info, err := fsys.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("a pasta %s não existe", dir)
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%s não é uma pasta", dir)
	case !filepath.IsAbs(dir) || dir != filepath.Clean(dir):
		// Os arquivos são achados por Join, que mudaria o caminho pelo texto.
		return fmt.Errorf("o caminho %s não pôde ser resolvido", dir)
	}
	return nil
}

// readFiles lê os arquivos do projeto; o que não existe fica de fora. Falso:
// algum não pôde ser lido.
func readFiles(fsys host.ReadFS, dir string, emit func(domain.Event)) (map[string][]byte, bool) {
	files, ok := map[string][]byte{}, true
	for _, name := range config.Files() {
		data, err := readRegular(fsys, filepath.Join(dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			emitValidate(emit, name, domain.ItemUnverified, err.Error())
			ok = false
		default:
			files[name] = data
		}
	}
	return files, ok
}

// readRegular só lê arquivo comum: um FIFO ou um dispositivo, na pasta de
// outra pessoa, travaria a leitura ou não teria fim.
func readRegular(fsys host.ReadFS, path string) ([]byte, error) {
	info, err := fsys.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s não é um arquivo comum", path)
	}
	return fsys.ReadFile(path)
}

// problemDetail diz a linha e a chave do problema, quando há.
func problemDetail(g config.Problem) string {
	var at []string
	if g.Line > 0 {
		at = append(at, fmt.Sprintf("linha %d", g.Line))
	}
	if g.Key != "" {
		at = append(at, "chave "+g.Key)
	}
	if len(at) == 0 {
		return g.Message
	}
	return strings.Join(at, ", ") + ": " + g.Message
}

// checkDevstack confere project.devstack contra a versão do binário. Falso: a
// versão está fora da faixa.
func checkDevstack(want domain.Range, version string, emit func(domain.Event)) bool {
	if want.String() == "" {
		return true
	}
	// Release é "vX.Y.Z": pseudo-versão, +dirty, -rc e (devel) não passam no
	// ParseVersion.
	v, err := domain.ParseVersion(strings.TrimPrefix(version, "v"))
	switch {
	case err != nil:
		emitValidate(emit, mainFile(), domain.ItemWarn, fmt.Sprintf(
			"chave project.devstack: a versão %q do devstack não é de release; a faixa %s não foi conferida",
			version, want))
		return true
	case !want.Contains(v):
		emitValidate(emit, mainFile(), domain.ItemFail, fmt.Sprintf(
			"chave project.devstack: o projeto pede %s e o devstack é %s", want, version))
		return false
	}
	return true
}
