package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/config"
)

const lockFile = ".devstack/devstack.lock"

func lockText(version string) string {
	sum := strings.Repeat("a1", 32)
	return "schema = 1\n\n[devstack]\nversion = \"" + version + "\"\n\n[devstack.sha256]\n" +
		"linux-amd64 = \"" + sum + "\"\nlinux-arm64 = \"" + sum + "\"\n"
}

func loadLock(lock string) (config.Project, []config.Problem) {
	return config.Load(config.Input{
		Dir: "/srv/a", Files: map[string][]byte{file: []byte(minimal), lockFile: []byte(lock)},
	})
}

// A tabela comum com o fetch.sh está no cmd/devstack; aqui, o que o Load
// entrega.
func TestLoadLock(t *testing.T) {
	for name, text := range map[string]string{
		"forma do ADR":  lockText("v1.2.3"),
		"outra seção":   lockText("v1.2.3") + "[runtimes]\nnode = \"24\"\n# nota\n",
		"seção no meio": strings.Replace(lockText("v1.2.3"), "[devstack.sha256]", "[[x.y]]\nz = 1\n[devstack.sha256]", 1),
		"sem quebra":    strings.TrimSuffix(lockText("v1.2.3"), "\n"),
	} {
		p, problems := loadLock(text)
		if len(problems) != 0 || p.Lock.Version != "v1.2.3" {
			t.Errorf("%s: lock %+v, problemas %+v", name, p.Lock, problems)
		}
	}
	if p := mustLoad(t, minimal); p.Lock != (config.Lock{}) {
		t.Errorf("sem lock = %+v", p.Lock)
	}
}

func TestLoadLockProblems(t *testing.T) {
	good := lockText("v1.2.3")
	cases := []struct {
		name, text, want string
		line             int
	}{
		{"vazio", "", "incompleto", 0},
		{"chave desconhecida em devstack", strings.Replace(good, "\n\n[devstack.sha256]", "\nsegredo = 1\n\n[devstack.sha256]", 1), "[devstack.sha256]", 5},
		{"chave desconhecida em sha256", good + "segredo = 1\n", "o fim do arquivo", 9},
		{"versão sem v", lockText("1.2.3"), "v1.2.3", 4},
		{"hash em maiúsculas", strings.Replace(good, "a1", "A1", 1), "SHA-256", 7},
		{"schema 2", strings.Replace(good, "schema = 1", "schema = 2", 1), "schema = 1", 1},
		{"texto em várias linhas", good + "[x]\ny = '''\n", "numa linha só", 10},
		{"nome de devstack recuado", good + " [devstack]\n", "outra seção", 9},
		{"grande demais", good + "[x]\n" + strings.Repeat("#\n", 40000), "64 KiB", 0},
	}
	for _, c := range cases {
		p, problems := loadLock(c.text)
		if p.ID != "" || len(problems) != 1 || problems[0].Warn || problems[0].File != lockFile ||
			problems[0].Line != c.line || !strings.Contains(problems[0].Message, c.want) ||
			strings.Contains(problems[0].Message, "segredo") {
			t.Errorf("%s: problemas %+v, quero %q na linha %d", c.name, problems, c.want, c.line)
		}
	}
}

// O erro do lock não esconde os do devstack.toml, que saem antes.
func TestLoadLockWithTOMLProblems(t *testing.T) {
	_, problems := config.Load(config.Input{
		Dir: "/srv/a", Files: map[string][]byte{file: []byte(minimal + "nada = 1\n"), lockFile: []byte("x\n")},
	})
	var files []string
	for _, g := range problems {
		files = append(files, g.File)
	}
	if !slices.Equal(files, []string{file, lockFile}) {
		t.Errorf("arquivos = %q", files)
	}
}

// O teto é de 64 KiB inclusive.
func TestLoadLockSizeLimit(t *testing.T) {
	text := lockText("v1.2.3") + "[x]\n"
	text += strings.Repeat("#", 64*1024-len(text))
	if p, problems := loadLock(text); len(problems) != 0 || p.Lock.Version != "v1.2.3" {
		t.Errorf("64 KiB: lock %+v, problemas %+v", p.Lock, problems)
	}
	if _, problems := loadLock(text + "#"); len(problems) != 1 || !strings.Contains(problems[0].Message, "64 KiB") {
		t.Errorf("64 KiB e um byte: problemas %+v", problems)
	}
}
