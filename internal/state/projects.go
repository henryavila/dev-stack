package state

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

const projectsFile = "projects.json"

// ErrProjectID: o mesmo project.id em outra pasta que existe e não é worktree
// do mesmo repositório (D05-62).
var ErrProjectID = errors.New("project.id já registrado em outra pasta")

// Project é um projeto registrado. A identidade é a pasta mais o ID, e cada
// pasta tem um registro só.
type Project struct {
	ID        string
	Dir       string
	CommonDir string // pasta git comum; "" fora do git
}

type projectRow struct {
	ID        string `json:"id"`
	Dir       string `json:"dir"`
	CommonDir string `json:"common_dir"`
}

type projectsDoc struct {
	Schema   int          `json:"schema"`
	Projects []projectRow `json:"projects"`
}

// validate recusa também texto que o JSON não guarda igual.
func (p Project) validate() error {
	if p.ID == "" || !filepath.IsAbs(p.Dir) {
		return fmt.Errorf("projeto sem id ou sem pasta absoluta: %q em %q", p.ID, p.Dir)
	}
	if !utf8.ValidString(p.ID) || !utf8.ValidString(p.Dir) || !utf8.ValidString(p.CommonDir) {
		return fmt.Errorf("projeto com texto que não é UTF-8: %q em %q", p.ID, p.Dir)
	}
	return nil
}

func (s *Store) readProjects() ([]Project, error) {
	var doc projectsDoc
	found, err := s.read(projectsFile, &doc)
	if err != nil || !found {
		return nil, err
	}
	path := filepath.Join(s.root, projectsFile)
	if doc.Projects == nil {
		return nil, badFile(path, errors.New("falta a lista projects"))
	}
	var out []Project
	seen := map[string]bool{}
	for _, row := range doc.Projects {
		p := Project(row)
		if err := p.validate(); err != nil {
			return nil, badFile(path, err)
		}
		// A Session grava as duas pastas normalizadas; outra forma não é dela.
		// escolha do executor: vale também para a pasta git comum.
		if err := errors.Join(cleanField(p.ID, "dir", p.Dir), cleanField(p.ID, "common_dir", p.CommonDir)); err != nil {
			return nil, badFile(path, err)
		}
		if seen[p.Dir] {
			return nil, badFile(path, fmt.Errorf("pasta repetida: %s", p.Dir))
		}
		seen[p.Dir] = true
		out = append(out, p)
	}
	return out, nil
}

// cleanField diz o que fazer com um valor que só uma edição à mão põe ali.
func cleanField(id, field, value string) error {
	if value == "" || value == filepath.Clean(value) {
		return nil
	}
	return fmt.Errorf("no projeto %q, %s %q não está normalizado; troque por %q nesse arquivo ou apague o registro",
		id, field, value, filepath.Clean(value))
}

func (s *Store) writeProjects(all []Project) error {
	rows := make([]projectRow, 0, len(all))
	for _, p := range all {
		rows = append(rows, projectRow(p))
	}
	return s.write(projectsFile, projectsDoc{Schema: schemaVersion, Projects: rows})
}

// register devolve a lista com p. Uma pasta tem um registro só: com id novo,
// ou com outra pasta git comum, ele troca o que havia, no mesmo lugar; sem
// pasta git comum, não apaga a que havia. Os outros registros do id cuja pasta
// gone diz que sumiu saem; o que sobra tem de ser worktree de p ou ter uma
// pasta git comum que também sumiu. Falso sem erro: nada mudou.
func register(all []Project, p Project, gone func(string) bool) ([]Project, bool, error) {
	at := slices.IndexFunc(all, func(old Project) bool { return old.Dir == p.Dir })
	if at >= 0 && all[at].ID == p.ID && (p.CommonDir == "" || p.CommonDir == all[at].CommonDir) {
		return all, false, nil
	}
	var out []Project
	slot, left := -1, false // o lugar da primeira que saiu; sobrou outra do id
	for i, old := range all {
		switch {
		case i == at:
			slot, at = len(out), len(out)
		case old.ID != p.ID:
		case gone(old.Dir):
			if slot < 0 {
				slot = len(out)
			}
			continue
		// A pasta git que não existe mais é a de um principal movido: o
		// registro fica, e se atualiza quando for registrado de novo.
		case (p.CommonDir == "" || old.CommonDir != p.CommonDir) && (old.CommonDir == "" || !gone(old.CommonDir)):
			return nil, false, fmt.Errorf("%w: %s está em %s", ErrProjectID, p.ID, old.Dir)
		default:
			left = true
		}
		out = append(out, old)
	}
	switch {
	case at >= 0:
		out[at] = p
	// A que sobrou continua a primeira do id, a que vale no install.
	case slot < 0 || left:
		out = append(out, p)
	default:
		out = slices.Insert(out, slot, p)
	}
	return out, true, nil
}

// gone diz se a pasta não existe mais. Só o "não existe" conta: sem permissão
// ou com outro erro, ela fica. Um link pendente, nela ou acima, também: o nome
// está na pasta de cima, e o destino pode ser um disco que não está montado.
func (s *Store) gone(dir string) bool {
	name := "" // o primeiro nome que falta dentro de at
	for at := dir; ; name, at = filepath.Base(at), filepath.Dir(at) {
		_, err := s.fsys.Stat(at)
		if errors.Is(err, fs.ErrNotExist) && at != filepath.Dir(at) {
			continue
		}
		if err != nil || name == "" {
			return false
		}
		entries, err := s.fsys.ReadDir(at)
		return err == nil && !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name })
	}
}
