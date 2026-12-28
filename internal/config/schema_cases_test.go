package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"github.com/henryavila/dev-stack/internal/domain"
)

// check é o validador mínimo: só as palavras que o gerador emite. Palavra que
// ele não conhece é erro do teste, e não um arquivo aceito.
func check(t *testing.T, schema keywords, doc any) error {
	t.Helper()
	for word, want := range schema {
		var err error
		switch word {
		case "$schema", "title", "description", "properties", "additionalProperties", "items":
		case "type":
			err = checkType(want.(string), doc)
		case "required":
			err = checkRequired(want.([]any), doc)
		case "enum":
			if !slices.ContainsFunc(want.([]any), func(v any) bool { return same(v, doc) }) {
				err = fmt.Errorf("%v fora do enum %v", doc, want)
			}
		case "const":
			if !same(want, doc) {
				err = fmt.Errorf("%v diferente de %v", doc, want)
			}
		case "pattern":
			if s, ok := doc.(string); ok && !regexp.MustCompile(want.(string)).MatchString(s) {
				err = fmt.Errorf("%q não casa com %s", s, want)
			}
		case "minLength":
			if s, ok := doc.(string); ok && utf8.RuneCountInString(s) < int(want.(float64)) {
				err = fmt.Errorf("%q é curto demais", s)
			}
		default:
			t.Fatalf("o validador do teste não conhece a palavra %q", word)
		}
		if err != nil {
			return err
		}
	}
	return checkChildren(t, schema, doc)
}

func checkChildren(t *testing.T, schema keywords, doc any) error {
	t.Helper()
	switch v := doc.(type) {
	case []any:
		items, ok := schema["items"].(keywords)
		for i := range v {
			if !ok {
				break
			}
			if err := check(t, items, v[i]); err != nil {
				return fmt.Errorf("[%d]: %w", i, err)
			}
		}
	case map[string]any:
		props, _ := schema["properties"].(keywords)
		for _, name := range slices.Sorted(maps.Keys(v)) {
			s, ok := props[name].(keywords)
			if !ok {
				if schema["additionalProperties"] == false {
					return fmt.Errorf("chave %q a mais", name)
				}
				s, _ = schema["additionalProperties"].(keywords)
			}
			if err := check(t, s, v[name]); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func checkType(want string, doc any) error {
	ok := false
	switch want {
	case "object":
		_, ok = doc.(map[string]any)
	case "array":
		_, ok = doc.([]any)
	case "string":
		_, ok = doc.(string)
	case "boolean":
		_, ok = doc.(bool)
	case "integer":
		// Como no JSON Schema, o número sem parte fracionária é inteiro.
		f, float := doc.(float64)
		_, ok = doc.(int64)
		ok = ok || float && f == math.Trunc(f)
	}
	if !ok {
		return fmt.Errorf("quer %s, veio %T", want, doc)
	}
	return nil
}

func checkRequired(names []any, doc any) error {
	obj, ok := doc.(map[string]any)
	for _, n := range names {
		if _, has := obj[n.(string)]; ok && !has {
			return fmt.Errorf("falta %q", n)
		}
	}
	return nil
}

// same compara o valor do schema lido do arquivo com o do TOML, em que o
// número é int64.
func same(want, got any) bool {
	if n, ok := got.(int64); ok {
		got = float64(n)
	}
	return reflect.DeepEqual(want, got)
}

func published(t *testing.T) keywords {
	t.Helper()
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("ler %s: %v", schemaPath, err)
	}
	var out keywords
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("schema inválido: %v", err)
	}
	return out
}

// judge passa o arquivo pelo schema e pelo Load, na base e em cada perfil que
// ele declara; devolve o que cada um recusa.
func judge(t *testing.T, schema keywords, text string) (bySchema, byLoad error) {
	t.Helper()
	var doc map[string]any
	if err := toml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatalf("o caso não é TOML: %v\n%s", err, text)
	}
	profiles, _ := doc["profiles"].(map[string]any)
	for _, name := range append([]string{""}, slices.Sorted(maps.Keys(profiles))...) {
		_, problems := Load(Input{Dir: "/srv/a", Profile: name, Files: map[string][]byte{mainFile: []byte(text)}})
		for _, p := range problems {
			if !p.Warn && byLoad == nil {
				byLoad = fmt.Errorf("perfil %q, %s: %s", name, p.Key, p.Message)
			}
		}
	}
	return check(t, schema, doc), byLoad
}

const (
	minimal  = "schema = 1\n[project]\nid = \"a\"\n"
	siteKeys = "domain = \"a.test\"\nroot = \".\"\ntemplate = \"static\"\n"
	aSite    = minimal + "[sites.app]\n" + siteKeys
)

// siteWith é o site válido com a chave key trocada pelo valor TOML value.
func siteWith(key, value string) string {
	keys := map[string]string{"domain": `"a.test"`, "root": `"."`, "template": `"static"`}
	keys[key] = value
	text := minimal + "[sites.app]\n"
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		text += k + " = " + keys[k] + "\n"
	}
	return text
}

func TestSchemaAndLoadAccept(t *testing.T) {
	schema := published(t)
	for name, text := range map[string]string{
		"mínimo": minimal,
		"tudo": minimal + "devstack = \">=0.1 <1\"\n[runtimes]\nnode = \"^22\"\n" +
			"[services.redis]\nmin = \"7\"\nmax = \"8.0\"\nstart = \"boot\"\n" +
			"[sites.app]\n" + siteKeys + "aliases = [\"b.test\", \"x-1.b.test\"]\nhttps = \"both\"\n",
		"apt":                "apt = [\"acl\", \"g++\", \"python3.12\", \"acl\"]\n" + minimal,
		"perfil que herda":   aSite + "[profiles.dev.sites.app]\nhttps = \"off\"\n[profiles.dev.services]\n",
		"prod completo":      minimal + "[profiles.prod]\ninherit = false\n[profiles.prod.sites.app]\n" + siteKeys,
		"perfil desliga":     aSite + "[profiles.dev]\ndisable = [\"sites\", \"workers\"]\n",
		"root com pontos":    siteWith("root", `"..x/.y/..."`),
		"root que volta":     siteWith("root", `"x/../public/"`),
		"root com espaço":    siteWith("root", `"a b/ç"`),
		"tabelas inline":     "services = {redis = {min = \"7\"}}\n" + minimal,
		"runtimes vazio":     minimal + "[runtimes]\n[sites]\n[profiles]\n",
		"project pontilhado": "schema = 1\nproject.id = \"a\"\n",
		"aliases vazio":      aSite + "aliases = []\n",
	} {
		if bySchema, byLoad := judge(t, schema, text); bySchema != nil || byLoad != nil {
			t.Errorf("%s: schema = %v, Load = %v", name, bySchema, byLoad)
		}
	}
}

func TestSchemaAndLoadRefuse(t *testing.T) {
	schema := published(t)
	redis := minimal + "[services.redis]\nmin = \"7\"\n"
	cases := map[string]string{
		"sem schema": "[project]\nid = \"a\"\n", "schema 2": "schema = 2\n[project]\nid = \"a\"\n",
		"schema texto": "schema = \"1\"\n[project]\nid = \"a\"\n", "sem project": "schema = 1\n",
		"sem id": "schema = 1\n[project]\n", "id maiúsculo": "schema = 1\n[project]\nid = \"A\"\n",
		"id com quebra":  "schema = 1\n[project]\nid = \"a\\n\"\n",
		"devstack vazio": minimal + "devstack = \"\"\n", "node vazio": minimal + "[runtimes]\nnode = \"\"\n",
		"node número": minimal + "[runtimes]\nnode = 22\n", "outro runtime": minimal + "[runtimes]\npython = \"3\"\n",
		"apt opção": "apt = [\"-y\"]\n" + minimal, "apt texto": "apt = \"acl\"\n" + minimal,
		"chave a mais": minimal + "nome = 1\n", "caixa errada": minimal + "Devstack = \"1\"\n",
		"seção futura": minimal + "[php]\n", "seção futura no perfil": minimal + "[profiles.dev.steps]\n",
		"outro serviço":   minimal + "[services.mysql]\nmin = \"8\"\n",
		"sem min":         minimal + "[services.redis]\n",
		"min operador":    minimal + "[services.redis]\nmin = \">=7\"\n",
		"max operador":    redis + "max = \"^8\"\n",
		"start demand":    redis + "start = \"demand\"\n",
		"sem domain":      minimal + "[sites.app]\nroot = \".\"\ntemplate = \"static\"\n",
		"domínio .com":    siteWith("domain", `"a.com"`),
		"alias ruim":      aSite + "aliases = [\"B.test\"]\n",
		"https on":        aSite + "https = \"on\"\n",
		"template php":    siteWith("template", `"php"`),
		"prod herda":      minimal + "[profiles.prod]\ninherit = true\n",
		"prod sem domain": minimal + "[profiles.prod.sites.app]\nroot = \".\"\ntemplate = \"static\"\n",
		"prod sem min":    redis + "[profiles.prod.services.redis]\n",
		"inherit texto":   minimal + "[profiles.dev]\ninherit = \"x\"\n",
		"disable project": minimal + "[profiles.dev]\ndisable = [\"project\"]\n",
		"perfil apt ruim": minimal + "[profiles.dev]\napt = [\"nginx-\"]\n",
		"perfil https":    aSite + "[profiles.dev.sites.app]\nhttps = \"on\"\n",
		"perfil project":  minimal + "[profiles.dev.project]\nid = \"b\"\n",
	}
	for _, root := range []string{
		`""`, `"/x"`, `".."`, `"../x"`, `"a;b"`, `"a/{"`, `"}"`, `"$x"`, `'"'`, `"'"`, `'a\b'`,
		`"a#"`, "\"`\"", `"a\u0000"`, `"a/\u009f"`, `"\n"`,
	} {
		cases["root "+root] = siteWith("root", root)
	}
	for name, text := range cases {
		if bySchema, byLoad := judge(t, schema, text); bySchema == nil || byLoad == nil {
			t.Errorf("%s: os dois têm de recusar; schema = %v, Load = %v", name, bySchema, byLoad)
		}
	}
}

// Para o JSON Schema 1.0 é o inteiro 1; o devstack o recusa, e a descrição
// avisa.
func TestSchemaFloatVersion(t *testing.T) {
	schema := published(t)
	bySchema, byLoad := judge(t, schema, strings.Replace(minimal, "schema = 1", "schema = 1.0", 1))
	if bySchema != nil || byLoad == nil {
		t.Errorf("schema = %v, Load = %v; quero só o Load recusando", bySchema, byLoad)
	}
	props, _ := schema["properties"].(keywords)
	word, _ := props["schema"].(keywords)
	if text, _ := word["description"].(string); !strings.Contains(text, "1.0 é recusado") {
		t.Errorf("descrição de schema = %q", text)
	}
}

// TestSchemaCrossRules: o que o schema não alcança o Load recusa, e a
// descrição do lugar diz.
func TestSchemaCrossRules(t *testing.T) {
	schema := published(t)
	redis := minimal + "[services.redis]\nmin = \"8\"\n"
	incomplete := "[profiles.dev]\ninherit = false\n"
	for _, c := range []struct{ name, text, at, says string }{
		{"tamanho", minimal + "#" + strings.Repeat("x", maxFile), "", "64 KiB"},
		{"max menor", redis + "max = \"7\"\n", "services.*.max", "menor que min"},
		{"max sem sucessor", redis + "max = \"999999999\"\n", "services.*.max", "sucessor"},
		{"faixa ruim", minimal + "[runtimes]\nnode = \"20 || 22\"\n", "runtimes.*", "quem confere"},
		{"root sai pelo meio", siteWith("root", `"a/../../x"`), "sites.*.root", "no meio"},
		{"desliga o que declara", minimal + "[profiles.dev]\ndisable = [\"apt\"]\napt = []\n", "profiles", "disable"},
		{"site incompleto sem herdar", minimal + incomplete + "[profiles.dev.sites.a]\n", "sites.*", "não herda"},
		{"site incompleto no perfil", minimal + "[profiles.dev.sites.a]\n", "", "quando o perfil é pedido"},
		{"serviço incompleto sem herdar", minimal + incomplete + "[profiles.dev.services.redis]\n", "services.*", "não herda"},
	} {
		bySchema, byLoad := judge(t, schema, c.text)
		if bySchema != nil || byLoad == nil {
			t.Errorf("%s: quero só o Load recusando; schema = %v, Load = %v", c.name, bySchema, byLoad)
		}
		if got, _ := words()[c.at]["description"].(string); !strings.Contains(got, c.says) {
			t.Errorf("%s: a descrição de %q é %q, quero %q", c.name, c.at, got, c.says)
		}
	}
}

// enums acha cada enum do schema, pelo caminho.
func enums(s any, at string, out map[string][]any) {
	m, ok := s.(keywords)
	if !ok {
		return
	}
	if list, ok := m["enum"].([]any); ok {
		out[at] = list
	}
	for k, v := range m {
		switch k {
		case "properties":
			for name, p := range v.(keywords) {
				enums(p, at+"."+name, out)
			}
		case "items":
			enums(v, at+"[]", out)
		case "additionalProperties":
			enums(v, at+".*", out)
		}
	}
}

// TestSchemaEnums: cada valor de enum passa pelos dois, e um de fora é
// recusado pelos dois. Enum novo sem arquivo aqui é erro.
func TestSchemaEnums(t *testing.T) {
	schema := published(t)
	files := map[string]func(string) string{
		"services.redis.start": func(v string) string { return minimal + "[services.redis]\nmin = \"7\"\nstart = " + v },
		"sites.*.template":     func(v string) string { return siteWith("template", v) },
		"sites.*.https":        func(v string) string { return aSite + "https = " + v },
		"profiles.*.disable[]": func(v string) string { return minimal + "[profiles.dev]\ndisable = [" + v + "]" },
	}
	found := map[string][]any{}
	enums(schema, "", found)
	seen := map[string]bool{}
	for at, list := range found {
		key := strings.Replace(strings.TrimPrefix(at, "."), "profiles.prod.", "", 1)
		key = strings.TrimPrefix(key, "profiles.*.")
		if strings.HasSuffix(key, "disable[]") {
			key = "profiles.*.disable[]"
		}
		file, ok := files[key]
		if !ok {
			t.Errorf("enum em %q sem arquivo de teste", at)
			continue
		}
		seen[key] = true
		for _, v := range list {
			if bySchema, byLoad := judge(t, schema, file(fmt.Sprintf("%q", v))); bySchema != nil || byLoad != nil {
				t.Errorf("%s = %v: schema = %v, Load = %v", key, v, bySchema, byLoad)
			}
		}
		if bySchema, byLoad := judge(t, schema, file(`"zzz"`)); bySchema == nil || byLoad == nil {
			t.Errorf("%s = zzz: schema = %v, Load = %v", key, bySchema, byLoad)
		}
	}
	if len(seen) != len(files) {
		t.Errorf("enums achados = %v, quero os %d", slices.Sorted(maps.Keys(seen)), len(files))
	}
}

// TestSchemaRootPattern: o padrão do root só aceita o que o Load aceita, menos
// o ".." no meio, e não recusa nada que o Load aceita.
func TestSchemaRootPattern(t *testing.T) {
	re := regexp.MustCompile(rootPattern())
	accepts := func(root string) bool {
		c := &checker{}
		c.root(root, []string{"sites", "a", "root"})
		return len(c.problems) == 0
	}
	// O ".." que o padrão não vê é o que vem depois da primeira parte.
	later := regexp.MustCompile(`/\.\.(/|$)`)
	words := []string{""}
	alphabet := []string{".", "..", "/", "a", ";", "\n", " "}
	for range 4 {
		var next []string
		for _, w := range words {
			for _, a := range alphabet {
				next = append(next, w+a)
			}
		}
		words = append(words, next...)
	}
	for r := range rune(0x3000) {
		words = append(words, "a"+string(r), string(r), "."+string(r), ".."+string(r))
	}
	for _, w := range words {
		got, want := re.MatchString(w), accepts(w)
		if got != want && (!got || !later.MatchString(w)) {
			t.Fatalf("root %q: padrão = %v, Load = %v", w, got, want)
		}
	}
}

func TestSchemaVersionPattern(t *testing.T) {
	re := regexp.MustCompile(versionPattern)
	for _, v := range []string{
		"", "8", "8.0", "8.0.5", "1.2.3.4", "1.2.3.4.5", "999999999", "1000000000", "0.000000001", "08",
		"v8", "8.", ".8", "8..0", "8 ", " 8", "8\n", "8.x", ">=8", "^8", "-1", "+1", "１",
	} {
		_, err := domain.ParseVersion(v)
		if got := re.MatchString(v); got != (err == nil) {
			t.Errorf("versão %q: padrão = %v, ParseVersion = %v", v, got, err)
		}
	}
}
