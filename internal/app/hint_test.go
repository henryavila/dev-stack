package app_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// A dica manda o repair quando um registro vivo do mesmo id guarda uma pasta
// git comum que não existe mais; nos outros casos, manda trocar o id.
func TestProjectAddDicaDoRepair(t *testing.T) {
	row := func(id, dir, common string) string {
		return fmt.Sprintf(`{"id":%q,"dir":%q,"common_dir":%q}`, id, dir, common)
	}
	live := row("fixture-a", "/wt", "/tem/.git")
	moved := row("fixture-a", "/wt", "/sumiu/.git")
	cases := map[string]struct {
		rows   []string
		repair bool
	}{
		"principal_movido":   {[]string{moved}, true},
		"pasta_git_presente": {[]string{live}, false},
		"registro_sem_git":   {[]string{row("fixture-a", "/wt", "")}, false},
		"a_sumida_nao_barra": {[]string{row("fixture-a", "/morta", "/sumiu/.git"), live}, false},
		"de_outro_id":        {[]string{row("fixture-b", "/wt2", "/sumiu/.git"), live}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, map[string]string{mainFile: valid})
			for _, at := range []string{"/wt", "/wt2", "/tem/.git", "/novo/.git", stateRoot} {
				if err := w.disk.MkdirAll(at, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			doc := `{"schema":1,"projects":[` + strings.Join(c.rows, ",") + `]}`
			if err := w.disk.WriteFile(stateRoot+"/projects.json", []byte(doc), 0o600); err != nil {
				t.Fatal(err)
			}
			got := add(w.deps(git(dir, 0, "/novo/.git\n", "")), dir)
			check(t, got, wanted{"project/fixture-a", domain.ItemFail, []string{"já registrado"}})
			if repair := strings.Contains(got[0].Hint, "git worktree repair"); repair != c.repair {
				t.Errorf("dica = %q, quer repair = %v", got[0].Hint, c.repair)
			}
		})
	}
}
