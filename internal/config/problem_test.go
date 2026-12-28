package config_test

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
		{"schema 0", "schema = 0\n", []problem{{1, "schema", "versão de schema 0"}}},
		{"schema texto", "\nschema = \"1\"\n", []problem{{2, "schema", wrong}}},
		{"schema que não cabe", "\nschema = 99999999999999999999\n", []problem{{2, "schema", "TOML inválido"}}},
		{"schema tabela", "[schema]\n", []problem{{1, "schema", wrong}}},
		{"sintaxe", "schema = 1\n[project\n", []problem{{2, "", "TOML inválido"}}},
		{"valor cortado no fim", "schema = 1\n\napt =", []problem{{3, "", "TOML inválido"}}},
		{"utf-8 ruim", head + "apt = [\"\xff\"]\n", []problem{{4, "", "TOML inválido"}}},
		{"chave repetida", "schema = 1\n[project]\nid = \"a\"\nid = \"b\"\n", []problem{{4, "project.id", "TOML inválido"}}},
		{"tabela repetida", head + "[project]\n", []problem{{4, "project", "TOML inválido"}}},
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
		{"seção futura", head + "[php]\nversion = \"8\"\n[php.x]\n[[steps]]\n[[steps]]\n[workers.a]\n[doctor]\n", []problem{
			{4, "php", "a seção php " + future}, {7, "steps", future},
			{9, "workers", future}, {10, "doctor", future},
		}},
		{"seção futura pontilhada e no perfil", "schema = 1\nphp.a = 1\nphp.b = 2\n[project]\nid = \"a\"\n[profiles.dev.steps]\n", []problem{
			{2, "php", future}, {6, "profiles.dev.steps", future},
		}},
	}
}

// badTypes são os valores de tipo errado e as repetições em tabela inline, em
// que a biblioteca erra a linha ou a chave.
func badTypes() []bad {
	wrong := "tipo errado"
	return []bad{
		{"tipo errado", "schema = 1\n[project]\nid = 3\n", []problem{{3, "project.id", wrong + ": a chave pede um texto"}}},
		{"tipo errado com CRLF", "schema = 1\r\n[project]\r\nid = 3\r\n", []problem{{3, "project.id", wrong}}},
		{"tipo errado na lista", "schema = 1\napt = [\n\"a\",\n3]\n", []problem{{4, "apt", wrong + ": a chave pede uma lista de textos"}}},
		{"lista dentro da lista", "schema = 1\n\napt = [[\"a\"]]\n", []problem{{3, "apt", wrong}}},
		{"lista dentro da lista, longe da chave", "schema = 1\napt = [ # [\n\"a[\", # [\n\n[\"b\"]]\n", []problem{{5, "apt", wrong}}},
		{"lista em tabela inline", "schema = 1\nsites = {app = {\naliases = [\n[\"a\"]]}}\n", []problem{{4, "sites.app.aliases", wrong}}},
		{"lista no lugar de texto em tabela inline", "schema = 1\nservices = {redis = {\nstart = [1]}}\n", []problem{
			{3, "services.redis.start", wrong + ": a chave pede um texto"},
		}},
		{"true ou false certo antes do erro", "schema = 1\n[profiles.dev]\ninherit = false\napt = \"x\"\n", []problem{{4, "profiles.dev.apt", wrong + ": a chave pede uma lista de textos"}}},
		{"inherit texto", "schema = 1\n[profiles.dev]\ninherit = \"x\"\n", []problem{{3, "profiles.dev.inherit", wrong + ": a chave pede true ou false"}}},
		{"tabela no lugar de lista", head + "\n[apt]\n# x\npackages = [\"acl\"]\n", []problem{{5, "apt", wrong + ": a chave pede uma lista de textos"}}},
		{"tabela vazia no lugar de lista", head + "[apt]\n", []problem{{4, "apt", wrong + ": a chave pede uma lista de textos"}}},
		{"lista de tabelas no lugar de lista", head + "[[apt]]\nx = 1\n", []problem{{4, "apt", wrong + ": a chave pede uma lista de textos"}}},
		{"pontilhada no lugar de texto, em tabela inline", "schema = 1\nproject = {\nid.x = 1}\n", []problem{{3, "project.id", wrong + ": a chave pede um texto"}}},
		{"subtabela vazia de lista", head + "[apt.x]\n", []problem{{4, "apt", wrong + ": a chave pede uma lista de textos"}}},
		{"caixa e tipo errados no project", "schema = 1\n[project]\nID = 3\n", []problem{{3, "project.ID", wrong + ": a chave pede um texto"}}},
		{"caixa e tipo errados na raiz", "schema = 1\nApt = 3\n", []problem{{2, "Apt", wrong + ": a chave pede uma lista de textos"}}},
		{"caixa e tipo errados no serviço", head + "[services.redis]\nMin = 7\n", []problem{{5, "services.redis.Min", wrong + ": a chave pede um texto"}}},
		{"caixa errada na tabela e na chave", "schema = 1\n[Project]\nID = \"a\"\n", []problem{
			{2, "Project", "escreva \"project\""}, {3, "Project.ID", "escreva \"id\""},
		}},
		{"tabela no lugar de texto", "schema = 1\n[project]\nid.x.y = 1\n", []problem{{3, "project.id", wrong + ": a chave pede um texto"}}},
		{"repetida em tabela inline", "schema = 1\nsites = {app = {\nroot = \"a\",\nroot = \"b\"}}\n", []problem{{4, "sites.app.root", "TOML inválido"}}},
		{"valor e tabela em tabela inline", "schema = 1\nx = {a = 1,\na.b = 2}\n", []problem{{3, "x.a.b", "TOML inválido"}}},
		{"número que não cabe", head + "x = 99999999999999999999\n", []problem{{4, "project.x", "chave desconhecida"}}},
		{"tipo errado em tabela inline", "schema = 1\nservices = {redis = {\nmin = 7}}\n", []problem{{3, "services.redis.min", wrong}}},
		{"valor no lugar da tabela", "schema = 1\nsites = 3\n", []problem{{2, "sites", wrong + ": a chave pede uma tabela"}}},
		{"lista de tabelas", "schema = 1\n[[sites.app]]\n", []problem{{2, "sites.app", wrong}}},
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
		{"domínio curinga", site("domain", `"*.a.test"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"domínio com ; no primeiro rótulo", site("domain", `"a;b.test"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"domínio com rótulo vazio", site("domain", `"a..test"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"rótulo do meio começa com hífen", site("domain", `"a.-b.test"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"rótulo do meio termina com hífen", site("domain", `"a.b-.test"`), []problem{{5, "sites.app.domain", "não casa"}}},
		{"alias ruim", site("https", "\"off\"\naliases = [\n\"b.test\",\n\"B.test\"]"), []problem{{11, "sites.app.aliases", "não casa"}}},
		{"root sai do projeto", site("root", `"../x"`), []problem{{6, "sites.app.root", "sai do projeto"}}},
		{"root sai por dentro", site("root", `"a/../../x"`), []problem{{6, "sites.app.root", "sai do projeto"}}},
		{"root pai", site("root", `".."`), []problem{{6, "sites.app.root", "sai do projeto"}}},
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
	for _, c := range slices.Concat(badTOML(), badTypes(), badValues(), badVault(), badVaultPaths()) {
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
		"além do limite da biblioteca": "a = " + strings.Repeat("[", 60000),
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

// TestLoadAptName: o apt lê "nome-" como remover, "nome=1" como versão,
// "nome/x" e "nome:x" como origem, "nome^" como tarefa e curinga como busca.
func TestLoadAptName(t *testing.T) {
	names := func(n string) string { return "schema = 1\n\napt = ['" + n + "']\n[project]\nid = \"a\"\n" }
	for _, n := range []string{"g++", "libstdc++6", "libc6-dev", "python3.12", "memtest86+", "7zip", "gh"} {
		if p := mustLoad(t, names(n)); p.Requirements[0].Resource.ID != n {
			t.Errorf("pacote = %+v, quero %q", p.Requirements, n)
		}
	}
	for _, n := range []string{
		"nginx-", "-nginx", "-y", "--", "g++-", "nginx=1", "nginx=", "nginx/stable", "./x.deb", "nginx:i386",
		"nginx*", "ngin?", "nginx^", "^nginx", "a b", "nginx ", " nginx", "+a", ".a", "a.", "Nginx", "a", "",
	} {
		_, got := load(names(n))
		if len(got) != 1 || got[0].Line != 3 || got[0].Key != "apt" || !strings.Contains(got[0].Message, "nome de pacote") {
			t.Errorf("apt = [%q]: problemas = %+v", n, got)
		}
	}
}

// TestLoadRootChars: o que tem sentido na configuração do nginx não passa.
func TestLoadRootChars(t *testing.T) {
	for _, ch := range []string{";", "{", "}", "$", "\"", "'", "\\", "#", "`"} {
		root := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace("pub" + ch + "lic")
		_, got := load(siteHead + "domain = \"a.test\"\ntemplate = \"static\"\n\nroot = \"" + root + "\"\n")
		if len(got) != 1 || got[0].Line != 8 || got[0].Key != "sites.app.root" || !strings.Contains(got[0].Message, "caractere") {
			t.Errorf("root com %s: problemas = %+v", ch, got)
		}
	}
}

// TestLoadRootHidden: a pasta oculta guarda o que não é para servir, como o .git.
func TestLoadRootHidden(t *testing.T) {
	for _, root := range []string{".git", "public/.x", ".x/public", "./.git", "a/../.git", "a//.git/", "a/.git/../public", "..x", "..."} {
		_, got := load(siteHead + "domain = \"a.test\"\ntemplate = \"static\"\n\nroot = \"" + root + "\"\n")
		if len(got) != 1 || got[0].Line != 8 || got[0].Key != "sites.app.root" || !strings.Contains(got[0].Message, "pasta oculta") {
			t.Errorf("root = %q: problemas = %+v", root, got)
		}
	}
}

func TestLoadSizeLimit(t *testing.T) {
	const limit = 64 * 1024
	fits := head + "#" + strings.Repeat("x", limit-len(head)-1)
	mustLoad(t, fits)
	_, got := load(fits + "x")
	if len(got) != 1 || got[0].File != file || !strings.Contains(got[0].Message, "65537 bytes; o limite é 65536") {
		t.Fatalf("problemas = %+v", got)
	}
}

// TestLoadManyUnknown: a biblioteca gasta o quadrado do número de chaves
// desconhecidas. Com muitas, saem as primeiras e a conta das outras, e os
// outros erros continuam a sair.
func TestLoadManyUnknown(t *testing.T) {
	lines := func(format string, n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, format+"\n", i)
		}
		return b.String()
	}
	cases := []struct {
		name, text string
		problems   int // sem contar o do project.id
		rest       string
	}{
		{"no limite", lines("x%d = 1", 100), 100, ""},
		{"uma a mais", lines("x%d = 1", 101), 101, "mais 1 chaves"},
		{"chaves", lines("x%d=1", 7000), 101, "mais 6900 chaves"},
		{"tabelas", lines("[x%d]", 7000), 101, "mais 6900 chaves"},
		{"seção futura por último", lines("x%d = 1", 200) + "[php]\nx = 1\n", 101, "mais 101 chaves"},
		{"tabela repetida", lines("[[x]] #%d", 5000), 1, ""},
		{"subtabelas de uma só", lines("[x.a%d]", 5000), 1, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			start := time.Now()
			_, got := load("schema = 1\nproject.id = \"A\"\n" + c.text)
			// 10 s, e não 2: com -race e a máquina carregada o caso certo
			// passou de 2 s.
			if d := time.Since(start); d > 10*time.Second {
				t.Errorf("levou %v", d)
			}
			if len(got) != c.problems+1 || got[0].Key != "project.id" || got[1].Line != 3 {
				t.Fatalf("problemas = %d, os primeiros %+v", len(got), got[:min(len(got), 3)])
			}
			last := got[len(got)-1]
			if c.rest != "" && (last.Line != 103 || !strings.Contains(last.Message, c.rest)) {
				t.Errorf("último = %+v, quero %q na linha 103", last, c.rest)
			}
		})
	}
}

func FuzzLoad(f *testing.F) {
	add := func(toml []byte) { f.Add(toml, []byte{}, []byte{}, []byte{}, []byte{}, "") }
	add([]byte(example))
	add([]byte(vaultExample))
	for _, c := range slices.Concat(badTOML(), badTypes(), badValues(), badVault(), badVaultPaths()) {
		add([]byte(c.text))
	}
	f.Add([]byte(layered+"[profiles.prod]\napt = ['acl']\n"), []byte{}, []byte{}, []byte{}, []byte{}, "prod")
	f.Add([]byte(layered), []byte("[tools]\nnode = ['22']\n"), []byte("node 22\n"), []byte("lts/*"),
		[]byte(`{"engines":{"node":">= 20"}}`), "dev")
	f.Add([]byte(minimal), []byte("[tools]\nnode = '22'\n"), []byte{}, []byte("lts/*"), []byte{}, "")
	f.Fuzz(func(t *testing.T, data, mise, tools, nvmrc, pkg []byte, profile string) {
		files := map[string][]byte{file: data}
		for i, content := range [][]byte{mise, tools, nvmrc, pkg} {
			if len(content) > 0 {
				files[config.Files()[i+1]] = content
			}
		}
		p, problems := config.Load(config.Input{Dir: "/srv/a", Profile: profile, Files: files})
		failed := slices.ContainsFunc(problems, func(g config.Problem) bool { return !g.Warn })
		if failed == (p.ID != "") {
			t.Fatalf("projeto %+v com problemas %+v", p, problems)
		}
		for _, g := range problems {
			lines := bytes.Count(files[g.File], []byte("\n")) + 1
			if !slices.Contains(config.Files(), g.File) || g.Message == "" || g.Line < 0 || g.Line > lines {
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

// TestLoadControlChars: o erro de TOML traz o nome da chave, e o caractere de
// controle dele não chega cru ao terminal.
func TestLoadControlChars(t *testing.T) {
	const twice = "\"a\\u001b[2J\" = 1\n\"a\\u001b[2J\" = 2\n"
	for name, text := range map[string]string{
		"chave repetida":            head + twice,
		"repetida antes do schema":  twice + head,
		"repetida em tabela inline": "schema = 1\nx = {" + strings.ReplaceAll(strings.TrimSpace(twice), "\n", ", ") + "}\n",
	} {
		_, got := load(text)
		if len(got) != 1 || !strings.Contains(got[0].Message, "TOML inválido") ||
			!strings.Contains(got[0].Message, `\x1b`) || strings.ContainsRune(got[0].Message, '\x1b') {
			t.Errorf("%s: problemas = %#v", name, got)
		}
	}
}
