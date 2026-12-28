package state

import (
	"errors"
	"fmt"
	"path/filepath"
	"unicode/utf8"
)

const projectsFile = "projects.json"

// ErrProjectID: o mesmo project.id em outra pasta que não é worktree do mesmo
// repositório (D05-62).
var ErrProjectID = errors.New("project.id já registrado em outra pasta")

// Project é um projeto registrado. A identidade é a pasta mais o ID.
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
	for _, row := range doc.Projects {
		p := Project(row)
		if err := p.validate(); err != nil {
			return nil, badFile(path, err)
		}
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

// admit diz se p é um registro novo. Falso sem erro: já está registrado.
func admit(all []Project, p Project) (bool, error) {
	var other *Project
	for _, old := range all {
		if old.ID != p.ID {
			continue
		}
		if old.Dir == p.Dir {
			return false, nil
		}
		if p.CommonDir == "" || old.CommonDir != p.CommonDir {
			other = &old
		}
	}
	if other != nil {
		return false, fmt.Errorf("%w: %s está em %s", ErrProjectID, p.ID, other.Dir)
	}
	return true, nil
}
