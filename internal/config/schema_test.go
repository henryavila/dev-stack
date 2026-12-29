package config

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// update regenera o schema publicado em vez de comparar (só no teste).
var update = flag.Bool("update", false, "regenera docs/schema/devstack-1.schema.json")

const (
	schemaPath = "../../docs/schema/devstack-1.schema.json"
	// versionPattern é o domain.ParseVersion; o TestSchemaVersionPattern
	// confere que os dois concordam.
	//
	// escolha do executor: a faixa de versão não ganha pattern, só texto não
	// vazio; uma expressão que copiasse o ParseRange poderia recusar o que o
	// Load aceita.
	versionPattern = `^[0-9]{1,9}(\.[0-9]{1,9}){0,3}$`
	rangeHelp      = "Faixa de versão: 8.3, 8.3.x, 8, ^8.3, ~8.3.0, >=22, <23 ou >=22 <23. " +
		"O schema só recusa o texto vazio; a sintaxe quem confere é o devstack validate."
)

type keywords = map[string]any

// words são as palavras que o schema leva além das que o tipo dá, por caminho.
// "*" é o nome escolhido no arquivo; a seção de um perfil usa o caminho da base.
func words() map[string]keywords {
	version := keywords{"pattern": versionPattern}
	host := keywords{"pattern": domainPattern}
	span := keywords{"minLength": 1, "description": rangeHelp}
	return map[string]keywords{
		"": {"description": "O .devstack/devstack.toml. Só o devstack validate confere: o limite de 64 KiB; " +
			"e o que um perfil escreve, conferido quando o perfil é pedido (--profile)."},
		"schema": {"const": schemaVersion,
			"description": "Inteiro. 1.0 é recusado, embora o JSON Schema o leia como 1."},
		"project.id":       {"pattern": idPattern},
		"project.devstack": span,
		"apt[]":            {"pattern": aptPattern},
		"runtimes":         {"description": "Nesta versão, só node."},
		"runtimes.*":       span,
		"services":         {"description": "Nesta versão, só redis."},
		"services.*": {"description": "min é obrigatório na base, no prod e no perfil que não herda; " +
			"max não pode ser menor que min."},
		"services.*.min": version,
		"services.*.max": {"pattern": versionPattern, "description": "Inclui tudo que começa por ele. " +
			"Não pode ser menor que min, nem um número que não tenha sucessor com 9 dígitos."},
		"services.*.start": {"enum": startModes(), "description": "demand e manual ainda não são suportados."},
		"sites.*": {"description": "domain, root e template são obrigatórios na base, no prod e no " +
			"perfil que não herda."},
		"sites.*.domain":    host,
		"sites.*.aliases[]": host,
		"sites.*.root": {"pattern": rootPattern(), "description": "Pasta relativa ao projeto. " +
			"Nenhuma pasta do caminho começa por ponto. " +
			"O schema só recusa o .. no começo; um .. no meio que saia do projeto também é erro."},
		"sites.*.template": {"enum": templates()},
		"sites.*.https":    {"enum": httpsModes()},
		"vault":            {"description": "repo é obrigatório na base, no prod e no perfil que não herda."},
		"vault.repo": {"pattern": repoPattern, "description": "dono/nome (do GitHub, sem .git), https:// ou file:///, " +
			"sem usuário nem senha."},
		"vault.scope": {"pattern": `^[^/]+$`, "description": "O padrão é o project.id. Até 128 bytes, sem caractere invisível."},
		"vault.items": {"description": "O nome do item tem até 128 bytes, sem barra nem caractere invisível. " +
			"Cada destino tem um item só; dois json dividem o arquivo com chaves diferentes."},
		"vault.items.*": {"description": "kind e path são obrigatórios na base, no prod e no perfil que não herda."},
		"vault.items.*.kind": {"enum": vaultKinds(),
			"description": "env-token, login e machines ainda não são suportados."},
		"vault.items.*.path": {"minLength": 1, "description": "Relativo ao projeto; só json pode começar por ~/. " +
			"Quem confere é o devstack validate: o que sai do projeto, passa por .git ou .devstack, " +
			"tem # num json ou * fora do último segmento de um glob é erro."},
		"vault.items.*.key":      {"minLength": 1, "description": "Chave do topo do arquivo: obrigatória em json, proibida nos outros."},
		"vault.items.*.except":   {"description": "Chaves que outro dono escreve; só em env-file."},
		"vault.items.*.except[]": {"pattern": envKeyPattern},
		"profiles": {"description": "Um perfil não pode desligar em disable uma seção que ele mesmo declara. " +
			"O perfil com inherit = false tem de declarar tudo que as tabelas dele pedem."},
		"profiles.*.disable[]": {"enum": knownSections()},
		"profiles.*.inherit":   {"description": "true é o padrão; o perfil prod nunca herda."},
	}
}

// rootPattern é o checker.root no que uma expressão regular alcança: não vazio,
// relativo, sem ".." como primeira parte, sem pasta oculta e sem os caracteres
// recusados. As sintaxes do Go e do JavaScript leem igual o que ele usa.
func rootPattern() string {
	bad := strings.ReplaceAll(rootRefused, `\`, `\\`) + `\x00-\x1f\x7f-\x9f`
	name := `[^./` + bad + `][^/` + bad + `]*`
	return `^(\.|` + name + `)(/(\.\.?|` + name + `)?)*$`
}

// closed são os mapas cujas chaves o formato fecha.
func closed() map[string][]string {
	return map[string][]string{"runtimes": runtimeNames(), "services": serviceNames()}
}

// required diz as chaves obrigatórias da tabela; full é a que não herda nada:
// a base e o prod.
func required(at string, full bool) []string {
	switch {
	case at == "":
		return []string{"schema", "project"}
	case at == "project":
		return []string{"id"}
	case full && at == "services.*":
		return []string{"min"}
	case full && at == "vault":
		return []string{"repo"}
	case full && at == "vault.items.*":
		return []string{"kind", "path"}
	case full && at == "sites.*":
		return []string{"domain", "root", "template"}
	}
	return nil
}

type generator struct {
	words  map[string]keywords
	closed map[string][]string
}

// of gera o schema do tipo que está no caminho at.
func (g generator) of(t reflect.Type, at string, full bool) (keywords, error) {
	var out keywords
	var err error
	switch t.Kind() {
	case reflect.Pointer:
		return g.of(t.Elem(), at, full)
	case reflect.String:
		out = keywords{"type": "string"}
	case reflect.Bool:
		out = keywords{"type": "boolean"}
	case reflect.Int64:
		out = keywords{"type": "integer"}
	case reflect.Slice:
		var items keywords
		items, err = g.of(t.Elem(), at+"[]", full)
		out = keywords{"type": "array", "items": items}
	case reflect.Map:
		out, err = g.table(t.Elem(), at, full)
	case reflect.Struct:
		out, err = g.object(t, at, full)
	default:
		return nil, fmt.Errorf("tipo sem schema em %q: %s", at, t)
	}
	if err != nil {
		return nil, err
	}
	for k, v := range g.words[at] {
		out[k] = v
	}
	return out, nil
}

// table é o mapa: de chaves livres ou, se fechado, um objeto com cada uma.
func (g generator) table(elem reflect.Type, at string, full bool) (keywords, error) {
	if at == "profiles" {
		return g.profiles(elem)
	}
	value, err := g.of(elem, at+".*", full)
	names, ok := g.closed[at]
	if err != nil || !ok {
		return keywords{"type": "object", "additionalProperties": value}, err
	}
	props := keywords{}
	for _, n := range names {
		props[n] = value
	}
	return keywords{"type": "object", "properties": props, "additionalProperties": false}, nil
}

// profiles separa o prod, que não herda (D05-57), dos outros perfis.
func (g generator) profiles(elem reflect.Type) (keywords, error) {
	other, err := g.of(elem, "profiles.*", false)
	if err != nil {
		return nil, err
	}
	prod, err := g.of(elem, "profiles.*", true)
	if err != nil {
		return nil, err
	}
	if props, ok := prod["properties"].(keywords); ok {
		if inherit, ok := props["inherit"].(keywords); ok {
			inherit["const"] = false
		}
	}
	return keywords{"type": "object", "properties": keywords{prodProfile: prod}, "additionalProperties": other}, nil
}

func (g generator) object(t reflect.Type, at string, full bool) (keywords, error) {
	props := keywords{}
	for _, f := range reflect.VisibleFields(t) {
		name, ok := f.Tag.Lookup("toml")
		if !ok {
			if f.Anonymous {
				continue // os campos dela já vêm no VisibleFields
			}
			return nil, fmt.Errorf("campo sem tag toml: %s.%s", t, f.Name)
		}
		path := strings.TrimPrefix(at+"."+name, ".")
		path = strings.TrimPrefix(path, "profiles.*.")
		if name == "inherit" || name == "disable" {
			path = at + "." + name
		}
		s, err := g.of(f.Type, path, full)
		if err != nil {
			return nil, err
		}
		props[name] = s
	}
	out := keywords{"type": "object", "properties": props, "additionalProperties": false}
	if names := required(at, full); names != nil {
		out["required"] = names
	}
	return out, nil
}

func buildSchema(t *testing.T) []byte {
	t.Helper()
	s, err := generator{words(), closed()}.of(reflect.TypeFor[document](), "", true)
	if err != nil {
		t.Fatal(err)
	}
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["title"] = "devstack.toml, schema 1"
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	return out.Bytes()
}

func TestSchema(t *testing.T) {
	got := buildSchema(t)
	if *update {
		if err := os.WriteFile(schemaPath, got, 0o644); err != nil {
			t.Fatalf("gravar %s: %v", schemaPath, err)
		}
		return
	}
	want, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("ler %s: %v; rode go test ./internal/config -run TestSchema -update", schemaPath, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("schema do arquivo difere do gerado; rode go test ./internal/config -run TestSchema -update")
	}
}

// TestSchemaFollowsTypes: o campo novo aparece no schema, e o que o gerador não
// traduz derruba o teste com o nome.
func TestSchemaFollowsTypes(t *testing.T) {
	type table struct {
		Old string  `toml:"old"`
		New *string `toml:"novo"`
	}
	s, err := generator{}.of(reflect.TypeFor[table](), "x", false)
	if err != nil {
		t.Fatal(err)
	}
	props, _ := s["properties"].(keywords)
	if _, ok := props["novo"]; !ok || len(props) != 2 || s["additionalProperties"] != false {
		t.Errorf("schema = %v", s)
	}
	type float struct {
		X float64 `toml:"x"`
	}
	type untagged struct{ Solto string }
	for typ, want := range map[reflect.Type]string{
		reflect.TypeFor[float]():                     "float64",
		reflect.TypeFor[map[string][]chan int]():     "chan int",
		reflect.TypeFor[untagged]():                  "untagged.Solto",
		reflect.TypeFor[map[string]map[string]any](): "interface",
	} {
		if _, err := (generator{}).of(typ, "x", false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: erro = %v, quero o nome %q", typ, err, want)
		}
	}
}

// TestSchemaWords: nenhuma palavra fica presa a um caminho que o formato não
// tem mais.
func TestSchemaWords(t *testing.T) {
	for at := range words() {
		path := strings.FieldsFunc(strings.ReplaceAll(at, "[]", ""), func(r rune) bool { return r == '.' })
		if _, ok := typeAt(path); !ok {
			t.Errorf("caminho %q não existe no formato", at)
		}
	}
	for at, names := range closed() {
		if _, ok := typeAt([]string{at}); !ok || len(names) == 0 || slices.Contains(names, "") {
			t.Errorf("mapa fechado %q = %q", at, names)
		}
	}
}
