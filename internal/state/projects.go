package state

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

const projectsFile = "projects.json"

// ErrProjectID: o mesmo project.id em outra pasta que não é worktree do mesmo
// repositório (D05-62).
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
		if p.Dir != filepath.Clean(p.Dir) || p.CommonDir != "" && p.CommonDir != filepath.Clean(p.CommonDir) {
			return nil, badFile(path, fmt.Errorf("pasta não normalizada: %q, pasta git comum %q", p.Dir, p.CommonDir))
		}
		if seen[p.Dir] {
			return nil, badFile(path, fmt.Errorf("pasta repetida: %s", p.Dir))
		}
		seen[p.Dir] = true
		out = append(out, p)
	}
	return out, nil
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
// pasta git comum, não apaga a que havia. Falso sem erro: nada mudou.
func register(all []Project, p Project) ([]Project, bool, error) {
	at := slices.IndexFunc(all, func(old Project) bool { return old.Dir == p.Dir })
	if at >= 0 && all[at].ID == p.ID && (p.CommonDir == "" || p.CommonDir == all[at].CommonDir) {
		return all, false, nil
	}
	for i, old := range all {
		if i != at && old.ID == p.ID && (p.CommonDir == "" || old.CommonDir != p.CommonDir) {
			return nil, false, fmt.Errorf("%w: %s está em %s", ErrProjectID, p.ID, old.Dir)
		}
	}
	out := slices.Clone(all)
	if at < 0 {
		return append(out, p), true, nil
	}
	out[at] = p
	return out, true, nil
}
