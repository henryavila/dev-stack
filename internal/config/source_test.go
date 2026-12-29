package config_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/henryavila/dev-stack/internal/config"
	"github.com/henryavila/dev-stack/internal/domain"
)

const minimal = "schema = 1\n[project]\nid = \"a\"\n"

// writers escrevem a faixa em cada fonte; a ordem é a da precedência.
func writers() []struct{ file, format string } {
	return []struct{ file, format string }{
		{"mise.toml", "[tools]\nnode = %q\n"},
		{".tool-versions", "# x\nruby 3\nnodejs %s # y\n"},
		{".nvmrc", "%s\n"},
		{"package.json", `{"name":"a","engines":{"node":%q}}`},
	}
}

// sourced escreve a faixa value na fonte file.
func sourced(file, value string) []byte {
	i := slices.Index(config.Files(), file) - 1
	return fmt.Appendf(nil, writers()[i].format, value)
}

func loadFiles(toml, profile string, files map[string][]byte) (config.Project, []config.Problem) {
	all := map[string][]byte{file: []byte(toml)}
	for k, v := range files {
		all[k] = v
	}
	return config.Load(config.Input{Dir: "/srv/a", Profile: profile, Files: all})
}

// node devolve o pedido de node do projeto; o zero quando não há.
func node(p config.Project) domain.Requirement {
	for _, r := range p.Requirements {
		if r.Resource.Kind == domain.KindTool {
			return r
		}
	}
	return domain.Requirement{}
}

// cites confere o arquivo do problema, se é aviso e os pedaços da mensagem.
func cites(t *testing.T, g config.Problem, name string, warn bool, parts ...string) {
	t.Helper()
	if g.File != name || g.Warn != warn {
		t.Errorf("problema = %+v, quero arquivo %s e aviso %v", g, name, warn)
	}
	for _, part := range parts {
		if !strings.Contains(g.Message, part) {
			t.Errorf("mensagem %q não cita %q", g.Message, part)
		}
	}
}

// TestLoadSourceAlone: cada fonte sozinha vira o pedido de node.
func TestLoadSourceAlone(t *testing.T) {
	for _, w := range writers() {
		t.Run(w.file, func(t *testing.T) {
			p, problems := loadFiles(minimal, "", map[string][]byte{w.file: fmt.Appendf(nil, w.format, "v22")})
			got := node(p)
			want := map[string]string{domain.SpecMin: "22", domain.SpecBelow: "23"}
			if len(problems) != 0 || got.Key != w.file || got.By != "a" || got.Resource.ID != "node" ||
				!reflect.DeepEqual(got.Resource.Spec, want) {
				t.Fatalf("pedido = %+v, problemas = %+v", got, problems)
			}
		})
	}
}

// TestLoadSourcePairs: em cada par, faixas que se cruzam valem a da primeira,
// e faixas que não se cruzam são erro que cita as duas, nos dois sentidos.
func TestLoadSourcePairs(t *testing.T) {
	cases := []struct {
		name, high, low, min, below string
	}{
		{"cruzam, a estreita em cima", "22", ">=20", "22", "23"},
		{"cruzam, a larga em cima", ">=20", "22", "20", ""},
		{"não cruzam, a menor em cima", "20", "22", "", ""},
		{"não cruzam, a maior em cima", "22", "20", "", ""},
	}
	w := writers()
	for i, high := range w {
		for _, low := range w[i+1:] {
			for _, c := range cases {
				t.Run(high.file+" "+low.file+" "+c.name, func(t *testing.T) {
					p, problems := loadFiles(minimal, "", map[string][]byte{
						high.file: fmt.Appendf(nil, high.format, c.high),
						low.file:  fmt.Appendf(nil, low.format, c.low),
					})
					if c.min == "" {
						if len(problems) != 1 || p.ID != "" {
							t.Fatalf("problemas = %+v", problems)
						}
						cites(t, problems[0], high.file, false, high.file, low.file, `"`+c.high+`"`, `"`+c.low+`"`, "não se cruzam")
						return
					}
					got := node(p)
					spec := got.Resource.Spec
					if len(problems) != 0 || got.Key != high.file ||
						spec[domain.SpecMin] != c.min || spec[domain.SpecBelow] != c.below {
						t.Fatalf("pedido = %+v, problemas = %+v", got, problems)
					}
				})
			}
		}
	}
}

// TestLoadSourceTOML: o TOML vence; avisa a fonte que recusa versão que ele
// aceita.
func TestLoadSourceTOML(t *testing.T) {
	cases := []struct {
		name, toml, source string
		warn               bool
	}{
		{"igual", "22", "22", false},
		{"mesma faixa escrita de outro jeito", "22", ">=22.0,<23.0", false},
		{"TOML escrito mais comprido", ">=22.0 <23.0", "22", false},
		{"fonte mais larga", "22", ">=18", false},
		{"fonte mais estreita", "22", "22.3.0", true},
		{"TOML aberto", ">=22", "22", true},
		{"não cruzam, TOML maior", "22", "20", true},
		{"não cruzam, TOML menor", "20", "22", true},
	}
	for _, w := range writers() {
		for _, c := range cases {
			t.Run(w.file+" "+c.name, func(t *testing.T) {
				p, problems := loadFiles(minimal+"[runtimes]\nnode = \""+c.toml+"\"\n", "",
					map[string][]byte{w.file: fmt.Appendf(nil, w.format, c.source)})
				if got := node(p); got.Key != "runtimes.node" {
					t.Fatalf("pedido = %+v, problemas = %+v", got, problems)
				}
				if !c.warn {
					if len(problems) != 0 {
						t.Fatalf("problemas = %+v, quero nenhum", problems)
					}
					return
				}
				if len(problems) != 1 {
					t.Fatalf("problemas = %+v, quero um", problems)
				}
				cites(t, problems[0], w.file, true, file, w.file, `"`+c.toml+`"`, `"`+c.source+`"`)
			})
		}
	}
}

// TestLoadSourceUnreadable: o que não se lê é erro quando é a fonte escolhida
// e aviso quando perde para outra fonte ou para o TOML.
func TestLoadSourceUnreadable(t *testing.T) {
	w := writers()
	high, low := w[0], w[3]
	for _, value := range []string{"lts/*", "latest", "20 || 22", ""} {
		bad := func(name, format string) map[string][]byte {
			return map[string][]byte{name: fmt.Appendf(nil, format, value)}
		}
		t.Run("escolhida "+value, func(t *testing.T) {
			files := bad(high.file, high.format)
			files[low.file] = sourced(low.file, "22")
			p, got := loadFiles(minimal, "", files)
			if len(got) != 1 || p.ID != "" {
				t.Fatalf("problemas = %+v", got)
			}
			cites(t, got[0], high.file, false, high.file, fmt.Sprintf("%q", value), "no TOML")
		})
		t.Run("vencida por fonte "+value, func(t *testing.T) {
			files := bad(low.file, low.format)
			files[high.file] = sourced(high.file, "22")
			p, got := loadFiles(minimal, "", files)
			if len(got) != 1 || node(p).Key != high.file {
				t.Fatalf("problemas = %+v", got)
			}
			cites(t, got[0], low.file, true, low.file, fmt.Sprintf("%q", value))
		})
		t.Run("vencida pelo TOML "+value, func(t *testing.T) {
			p, got := loadFiles(minimal+"[runtimes]\nnode = \"22\"\n", "", bad(high.file, high.format))
			if len(got) != 1 || node(p).Key != "runtimes.node" {
				t.Fatalf("problemas = %+v", got)
			}
			cites(t, got[0], high.file, true, high.file, fmt.Sprintf("%q", value), file)
		})
	}
}

// TestLoadSourceSpaces: espaço depois do operador vale nas fontes.
func TestLoadSourceSpaces(t *testing.T) {
	for value, below := range map[string]string{
		">= 22": "", ">=  22 <  25": "25", "^ 22": "23", "~ 22.1.0": "22.2", " >= 22, < 25 ": "25",
	} {
		p, got := loadFiles(minimal, "", map[string][]byte{"package.json": sourced("package.json", value)})
		if spec := node(p).Resource.Spec; len(got) != 0 || spec[domain.SpecBelow] != below || spec[domain.SpecMin] == "" {
			t.Errorf("%q: spec = %v, problemas = %+v", value, spec, got)
		}
	}
	// o que o ParseRange não lê continua erro, com o arquivo.
	for _, value := range []string{"> 22", "<= 22"} {
		_, got := loadFiles(minimal, "", map[string][]byte{"package.json": sourced("package.json", value)})
		if len(got) != 1 {
			t.Fatalf("%q: problemas = %+v", value, got)
		}
		cites(t, got[0], "package.json", false, fmt.Sprintf("%q", value))
	}
}

// TestLoadSourceShapes: as formas de cada arquivo.
func TestLoadSourceShapes(t *testing.T) {
	cases := []struct {
		name, file, data, min, problem string // sem min nem problem: não é fonte
	}{
		{"package.json inválido", "package.json", "{", "", "JSON"},
		{"package.json sem engines", "package.json", `{"name":"a"}`, "", ""},
		{"package.json sem node", "package.json", `{"engines":{"npm":"1"}}`, "", ""},
		{"package.json null", "package.json", `{"engines":null}`, "", ""},
		{"engines lista", "package.json", `{"engines":["node"]}`, "", "engines"},
		{"node número", "package.json", `{"engines":{"node":22}}`, "", "texto"},
		{"package.json com BOM", "package.json", "\ufeff{\"engines\":{\"node\":\"22\"}}", "22", ""},
		{".nvmrc com comentário", ".nvmrc", "# a\r\nv22 # b\r\n", "22", ""},
		{".nvmrc com duas linhas", ".nvmrc", "22\n20\n", "", "mais de uma"},
		{".nvmrc vazio", ".nvmrc", "", "", `""`},
		{".tool-versions sem node", ".tool-versions", "ruby 3\n", "", ""},
		{".tool-versions com duas versões", ".tool-versions", "node 22 20\n", "", "mais de uma"},
		{".tool-versions repetido", ".tool-versions", "node 22\nnodejs 20\n", "", "mais de uma"},
		{".tool-versions sem versão", ".tool-versions", "node\n", "", `""`},
		{"mise.toml inválido", "mise.toml", "[tools\n", "", "TOML"},
		{"mise.toml sem tools", "mise.toml", "[env]\nA = \"1\"\n", "", ""},
		{"mise.toml sem node", "mise.toml", "[tools]\nruby = \"3\"\n[env]\nA = \"1\"\n", "", ""},
		{"mise.toml nodejs", "mise.toml", "[tools]\nnodejs = \"22\"\n", "22", ""},
		{"mise.toml tabela", "mise.toml", "[tools]\nnode = {version = \"22\"}\n", "22", ""},
		{"mise.toml lista de um", "mise.toml", "[tools]\nnode = [\"22\"]\n", "22", ""},
		{"mise.toml lista de dois", "mise.toml", "[tools]\nnode = [\"22\", \"20\"]\n", "", "mais de uma"},
		{"mise.toml lista vazia", "mise.toml", "[tools]\nnode = []\n", "", "lista de node está vazia"},
		{"mise.toml os dois nomes", "mise.toml", "[tools]\nnode = \"22\"\nnodejs = \"20\"\n", "", "mais de uma"},
		{"mise.toml número", "mise.toml", "[tools]\nnode = 22\n", "", "texto"},
		{"mise.toml tools texto", "mise.toml", "tools = 1\n", "", "TOML"},
		{"valor enorme", ".nvmrc", strings.Repeat("9", 5000), "", "99"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, got := loadFiles(minimal, "", map[string][]byte{c.file: []byte(c.data)})
			if c.problem == "" {
				if len(got) != 0 || node(p).Resource.Spec[domain.SpecMin] != c.min {
					t.Fatalf("pedido = %+v, problemas = %+v", node(p), got)
				}
				return
			}
			if len(got) != 1 || len(got[0].Message) > 400 {
				t.Fatalf("problemas = %+v", got)
			}
			cites(t, got[0], c.file, false, c.file, c.problem)
		})
	}
}

// TestLoadSourceSize: 64 KiB, e 1 MiB no package.json.
func TestLoadSourceSize(t *testing.T) {
	for _, w := range writers() {
		limit := 64 * 1024
		if w.file == "package.json" {
			limit = 1024 * 1024
		}
		body := fmt.Sprintf(w.format, "22")
		comment := "\n#"
		if w.file == "package.json" {
			comment = " "
		}
		fits := body + comment + strings.Repeat(" ", limit-len(body)-len(comment))
		if p, got := loadFiles(minimal, "", map[string][]byte{w.file: []byte(fits)}); len(got) != 0 || node(p).Key != w.file {
			t.Errorf("%s no limite: problemas = %+v", w.file, got)
		}
		_, got := loadFiles(minimal, "", map[string][]byte{w.file: []byte(fits + " ")})
		if len(got) != 1 {
			t.Fatalf("%s acima do limite: problemas = %+v", w.file, got)
		}
		cites(t, got[0], w.file, false, w.file, fmt.Sprintf("o limite é %d", limit))
	}
}

// TestLoadSourceOrder: os problemas saem na ordem dos arquivos.
func TestLoadSourceOrder(t *testing.T) {
	_, got := loadFiles("schema = 1\n\n[project]\nid = \"A\"\n", "", map[string][]byte{
		"package.json": []byte("{"), ".nvmrc": []byte("latest"),
	})
	var names []string
	for _, g := range got {
		names = append(names, g.File)
	}
	if strings.Join(names, " ") != file+" .nvmrc package.json" {
		t.Fatalf("problemas = %+v", got)
	}
}

// TestLoadSourceCites: a mensagem traz o valor achado, cortado e sem caractere
// de controle cru, que iria para o terminal.
func TestLoadSourceCites(t *testing.T) {
	cases := []struct{ name, file, data, want string }{
		{".tool-versions duas versões", ".tool-versions", "node 22 20\n", `"22 20"`},
		{".tool-versions duas linhas", ".tool-versions", "node 22\nnodejs 20\n", `"22 20"`},
		{".nvmrc duas linhas", ".nvmrc", "22\n20\n", `"22 20"`},
		{".nvmrc com escape", ".nvmrc", "22\n\x1b[2J\n", `\x1b[2J`},
		{"mise.toml lista", "mise.toml", "[tools]\nnode = ['22', '20']\n", `"[22 20]"`},
		{"mise.toml dois nomes", "mise.toml", "[tools]\nnode = '22'\nnodejs = '20'\n", `"[22 20]"`},
		{"mise.toml número", "mise.toml", "[tools]\nnode = 22.5\n", `"22.5"`},
		{"mise.toml valor enorme", "mise.toml", "[tools]\nnode = ['" + strings.Repeat("9", 5000) + "', '1']\n", `999..."`},
		{"mise.toml chave com escape", "mise.toml", "\"a\\u001b\" = 1\n\"a\\u001b\" = 2\n", `a\x1b`},
		{"engines lista", "package.json", `{"engines":["n4"]}`, `[\"n4\"]`},
		{"engines.node número", "package.json", `{"engines":{"node":22.5}}`, `"22.5"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := loadFiles(minimal, "", map[string][]byte{c.file: []byte(c.data)})
			if len(got) != 1 || len(got[0].Message) > 400 || strings.ContainsFunc(got[0].Message, unicode.IsControl) {
				t.Fatalf("problemas = %+v", got)
			}
			cites(t, got[0], c.file, false, c.want)
		})
	}
}

// TestLoadSourceFarPair: o par que não se cruza pode não ser de vizinhas.
func TestLoadSourceFarPair(t *testing.T) {
	_, got := loadFiles(minimal, "", map[string][]byte{
		"mise.toml": sourced("mise.toml", "22"), ".nvmrc": sourced(".nvmrc", ">=18"),
		"package.json": sourced("package.json", "20"),
	})
	if len(got) != 1 {
		t.Fatalf("problemas = %+v", got)
	}
	cites(t, got[0], "mise.toml", false, "mise.toml", "package.json", `"22"`, `"20"`)
}

// TestLoadSourceBadTOML: com runtimes.node inválido, só o erro dele sai; não há
// com o que comparar as fontes.
func TestLoadSourceBadTOML(t *testing.T) {
	_, got := loadFiles(minimal+"[runtimes]\nnode = \"20 || 22\"\n", "",
		map[string][]byte{".nvmrc": sourced(".nvmrc", "22")})
	if len(got) != 1 || got[0].Key != "runtimes.node" {
		t.Fatalf("problemas = %+v", got)
	}
}
