package config_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/config"
)

// bad é um arquivo ruim e os problemas que ele tem de dar, na ordem.
type bad struct {
	name, text string
	want       []problem
}

type problem struct {
	line      int
	key, text string // text é um pedaço da mensagem
}

const siteHead = head + "[sites.app]\n" // a chave do site começa na linha 5

func badTOML() []bad {
	unknown, future, wrong := "chave desconhecida", "ainda não é suportada nesta versão", "tipo errado"
	return []bad{
		{"vazio", "", []problem{{0, "schema", "falta a chave"}}},
		{"schema 2 para na hora", "x = 1\nschema = 2\n[project]\nid = 3\n", []problem{
			{2, "schema", "versão de schema 2; esta versão do devstack lê a 1"},
		}},
		{"schema texto", "\nschema = \"1\"\n", []problem{{2, "schema", wrong}}},
		{"schema que não cabe", "\nschema = 99999999999999999999\n", []problem{{2, "schema", "TOML inválido"}}},
		{"schema tabela", "[schema]\n", []problem{{1, "schema", wrong}}},
		{"sintaxe", "schema = 1\n[project\n", []problem{{2, "", "TOML inválido"}}},
		{"valor cortado no fim", "schema = 1\n\napt =", []problem{{3, "", "TOML inválido"}}},
		{"utf-8 ruim", head + "apt = [\"\xff\"]\n", []problem{{4, "", "TOML inválido"}}},
		{"chave repetida", "schema = 1\n[project]\nid = \"a\"\nid = \"b\"\n", []problem{{4, "project.id", "TOML inválido"}}},
		{"tabela repetida", head + "[project]\n", []problem{{4, "project", "TOML inválido"}}},
		{"tipo errado", "schema = 1\n[project]\nid = 3\n", []problem{{3, "project.id", wrong + ": a chave pede um texto"}}},
		{"tipo errado com CRLF", "schema = 1\r\n[project]\r\nid = 3\r\n", []problem{{3, "project.id", wrong}}},
		{"tipo errado na lista", "schema = 1\napt = [\n\"a\",\n3]\n", []problem{{4, "apt", wrong + ": a chave pede uma lista de textos"}}},
		{"lista dentro da lista", "schema = 1\n\napt = [[\"a\"]]\n", []problem{{3, "apt", wrong}}},
		{"lista dentro da lista, longe da chave", "schema = 1\napt = [ # [\n\"a[\", # [\n\n[\"b\"]]\n", []problem{{5, "apt", wrong}}},
		{"lista em tabela inline", "schema = 1\nsites = {app = {\naliases = [\n[\"a\"]]}}\n", []problem{{4, "sites.app.aliases", wrong}}},
		{"lista no lugar de texto em tabela inline", "schema = 1\nservices = {redis = {\nstart = [1]}}\n", []problem{
			{3, "services.redis.start", wrong + ": a chave pede um texto"},
		}},
		{"inherit texto", "schema = 1\n[profiles.dev]\ninherit = \"x\"\n", []problem{{3, "profiles.dev.inherit", wrong + ": a chave pede true ou false"}}},
		{"tabela no lugar de texto", "schema = 1\n[project]\nid.x.y = 1\n", []problem{{3, "project.id", wrong + ": a chave pede um texto"}}},
		{"repetida em tabela inline", "schema = 1\nsites = {app = {\nroot = \"a\",\nroot = \"b\"}}\n", []problem{{4, "sites.app.root", "TOML inválido"}}},
		{"valor e tabela em tabela inline", "schema = 1\nx = {a = 1,\na.b = 2}\n", []problem{{3, "x.a.b", "TOML inválido"}}},
		{"número que não cabe", head + "x = 99999999999999999999\n", []problem{{4, "project.x", "chave desconhecida"}}},
		{"tipo errado em tabela inline", "schema = 1\nservices = {redis = {\nmin = 7}}\n", []problem{{3, "services.redis.min", wrong}}},
		{"valor no lugar da tabela", "schema = 1\nsites = 3\n", []problem{{2, "sites", wrong + ": a chave pede uma tabela"}}},
		{"lista de tabelas", "schema = 1\n[[sites.app]]\n", []problem{{2, "sites.app", wrong}}},
		{"chaves desconhecidas", head + "nome = 1\n[sites]\n[foo]\nbar = 1\n[[foos]]\n[[foos]]\n", []problem{
			{4, "project.nome", unknown}, {6, "foo", unknown}, {8, "foos", unknown},
		}},
		{"desconhecida em tabela inline", "schema = 1\nservices = {redis = {min = \"7\",\nzed = 1}}\n[project]\nid = \"a\"\n", []problem{
			{3, "services.redis.zed", unknown},
		}},
		{"desconhecida entre aspas", head + "\"a b\" = 1\n", []problem{{4, `project."a b"`, unknown}}},
		{"desconhecida no perfil", head + "[profiles.dev]\nproject = {}\n", []problem{{5, "profiles.dev.project", unknown}}},
		{"maiúscula", "Schema = 1\nschema = 1\n[project]\nID = \"a\"\n", []problem{
			{1, "Schema", "escreva \"schema\""}, {4, "project.ID", "escreva \"id\""},
		}},
		{"seção futura", head + "[php]\nversion = \"8\"\n[php.x]\n[[steps]]\n[[steps]]\n[workers.a]\n[vault]\n[doctor]\n", []problem{
			{4, "php", "a seção php " + future}, {7, "steps", future},
			{9, "workers", future}, {10, "vault", future}, {11, "doctor", future},
		}},
		{"seção futura pontilhada e no perfil", "schema = 1\nphp.a = 1\nphp.b = 2\n[project]\nid = \"a\"\n[profiles.dev.steps]\n", []problem{
			{2, "php", future}, {6, "profiles.dev.steps", future},
		}},
	}
}

func badValues() []bad {
	site := func(k, v string) string {
		keys := map[string]string{"domain": `"a.test"`, "root": `"."`, "template": `"static"`, "https": `"off"`}
		keys[k] = v
		text := siteHead
		for _, k := range []string{"domain", "root", "template", "https"} {
			text += k + " = " + keys[k] + "\n"
		}
		return text
	}
	redis := head + "[services.redis]\n"
	return []bad{
		{"sem project", "schema = 1\n", []problem{{0, "project.id", "falta a chave"}}},
		{"sem project.id", "schema = 1\n[project]\n", []problem{{2, "project.id", "falta a chave"}}},
		{"project.id com quebra no fim", "schema = 1\n[project]\nid = \"a\\n\"\n", []problem{{3, "project.id", "não casa"}}},
		{"project.id longo", "schema = 1\n[project]\nid = \"" + strings.Repeat("a", 41) + "\"\n", []problem{{3, "project.id", "não casa"}}},
		{"devstack vazio", head + "devstack = \"\"\n", []problem{{4, "project.devstack", "faixa vazia"}}},
		{"devstack ruim", head + "devstack = \">= 0.1\"\n", []problem{{4, "project.devstack", "fixe a versão"}}},
		{"apt com opção", "schema = 1\napt = [\n\"acl\",\n\"-y\",\n\"\"]\n[project]\nid = \"a\"\n", []problem{
			{4, "apt", "nome de pacote"}, {5, "apt", "nome de pacote"},
		}},
		{"node vazio", head + "[runtimes]\nnode = \"\"\n", []problem{{5, "runtimes.node", "faixa vazia"}}},
		{"node com ||", head + "[runtimes]\nnode = \"20 || 22\"\n", []problem{{5, "runtimes.node", "fixe a versão"}}},
		{"outro runtime", head + "[runtimes]\npython = \"3\"\n", []problem{{5, "runtimes.python", "só aceita node"}}},
		{"outro serviço", head + "[services.mysql]\nmin = \"8\"\n", []problem{{4, "services.mysql", "só aceita redis"}}},
		{"sem min", redis + "max = \"8\"\n", []problem{{4, "services.redis.min", "falta a chave"}}},
		{"min com operador", redis + "min = \">=7\"\n", []problem{{5, "services.redis.min", "não é um número"}}},
		{"min vazio", redis + "min = \"\"\n", []problem{{5, "services.redis.min", "não é um número"}}},
		{"max com operador", redis + "min = \"7\"\nmax = \"^8\"\n", []problem{{6, "services.redis.max", "não é um número"}}},
		{"max sem teto", redis + "min = \"7\"\nmax = \"999999999\"\n", []problem{{6, "services.redis.max", "passa de"}}},
		{"max menor que min", redis + "min = \"8\"\nmax = \"7\"\n", []problem{{6, "services.redis.max", "faixa vazia"}}},
		{"start demand", redis + "min = \"7\"\nstart = \"demand\"\n", []problem{{6, "services.redis.start", "ainda não suportado nesta versão"}}},
		{"start manual", redis + "min = \"7\"\nstart = \"manual\"\n", []problem{{6, "services.redis.start", "ainda não suportado nesta versão"}}},
		{"start outro", redis + "min = \"7\"\nstart = \"x\"\n", []problem{{6, "services.redis.start", "só aceita boot"}}},
		{"site vazio", siteHead, []problem{
			{4, "sites.app.domain", "falta a chave"}, {4, "sites.app.root", "falta a chave"}, {4, "sites.app.template", "falta a chave"},
		}},
		{"domínio fora de .test", site("domain", `"a.com"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"domínio com injeção", site("domain", `"a.test\n"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"alias ruim", site("https", "\"off\"\naliases = [\n\"b.test\",\n\"B.test\"]"), []problem{{11, "sites.app.aliases", "não casa"}}},
		{"root sai do projeto", site("root", `"../x"`), []problem{{6, "sites.app.root", "sai do projeto"}}},
		{"root sai por dentro", site("root", `"a/../../x"`), []problem{{6, "sites.app.root", "sai do projeto"}}},
		{"root absoluto", site("root", `"/x"`), []problem{{6, "sites.app.root", "relativo"}}},
		{"root vazio", site("root", `""`), []problem{{6, "sites.app.root", "vazio"}}},
		{"root com controle", site("root", `"a\u0000"`), []problem{{6, "sites.app.root", "controle"}}},
		{"template", site("template", `"php"`), []problem{{7, "sites.app.template", "só aceita static"}}},
		{"https", site("https", `"on"`), []problem{{8, "sites.app.https", "só aceita redirect, both ou off"}}},
		{"erros juntos, de leitura e de valor", "schema = 1\nzed = 1\n[project]\nid = \"A\"\n[services.redis]\nmin = \"x\"\n", []problem{
			{2, "zed", "chave desconhecida"}, {4, "project.id", "não casa"}, {6, "services.redis.min", "não é um número"},
		}},
	}
}

func TestLoadProblems(t *testing.T) {
	for _, c := range append(badTOML(), badValues()...) {
		t.Run(c.name, func(t *testing.T) {
			p, got := load(c.text)
			if !reflect.DeepEqual(p, config.Project{}) {
				t.Errorf("projeto = %+v, quero o zero", p)
			}
			if len(got) != len(c.want) {
				t.Fatalf("problemas = %+v, quero %+v", got, c.want)
			}
			for i, w := range c.want {
				g := got[i]
				if g.File != file || g.Line != w.line || g.Key != w.key || g.Warn || !strings.Contains(g.Message, w.text) {
					t.Errorf("problema %d = %+v, quero %+v", i, g, w)
				}
			}
		})
	}
}

// TestLoadDeep: chave pontilhada ou tabela inline funda não estoura memória
// nem pilha.
func TestLoadDeep(t *testing.T) {
	cases := map[string]string{
		"pontilhada":                   strings.Repeat("a.", 20000) + "a = 1\n",
		"inline":                       "a = " + strings.Repeat("{a = ", 9000) + "1" + strings.Repeat("}", 9000) + "\n",
		"lista":                        "apt = " + strings.Repeat("[", 9000) + strings.Repeat("]", 9000) + "\n",
		"além do limite da biblioteca": "a = " + strings.Repeat("[", 200000),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			_, problems := load("schema = 1\n" + text)
			if len(problems) == 0 || problems[len(problems)-1].Line != 2 {
				t.Fatalf("problemas = %d, quero o último na linha 2", len(problems))
			}
			if key := problems[len(problems)-1].Key; strings.Count(key, ".") > 7 {
				t.Errorf("a chave tem %d bytes, quero o caminho cortado em 8 partes", len(key))
			}
		})
	}
}

func FuzzLoad(f *testing.F) {
	f.Add([]byte(example))
	for _, c := range append(badTOML(), badValues()...) {
		f.Add([]byte(c.text))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		p, problems := load(string(data))
		if (len(problems) == 0) != (p.ID != "") {
			t.Fatalf("projeto %+v com problemas %+v", p, problems)
		}
		lines := bytes.Count(data, []byte("\n")) + 1
		for _, g := range problems {
			if g.File != file || g.Message == "" || g.Line < 0 || g.Line > lines {
				t.Fatalf("problema %+v num arquivo de %d linhas", g, lines)
			}
		}
		for _, r := range p.Requirements {
			if !r.Resource.Kind.Valid() || r.Resource.ID == "" || r.By != p.ID || r.Key == "" {
				t.Fatalf("pedido %+v", r)
			}
		}
	})
}
