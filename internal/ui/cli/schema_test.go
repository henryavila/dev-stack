package cli_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

// update regenera o schema publicado em vez de comparar (só no teste).
var update = flag.Bool("update", false, "regenera docs/schema/output-1.schema.json")

const schemaPath = "../../../docs/schema/output-1.schema.json"

// schemaFor gera o schema JSON de um tipo Go por reflexão. Cobre o que o
// schema 1 usa: string, inteiro, lista, mapa de string e struct com tags json.
func schemaFor(t reflect.Type) map[string]any {
	switch t {
	case reflect.TypeFor[domain.ItemState]():
		return map[string]any{"type": "string", "enum": stateEnum()}
	case reflect.TypeFor[domain.ExitCode]():
		return map[string]any{"type": "integer", "enum": exitEnum()}
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Int:
		return map[string]any{"type": "integer"}
	case reflect.Slice:
		return map[string]any{"type": "array", "items": schemaFor(t.Elem())}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": schemaFor(t.Elem())}
	case reflect.Struct:
		return objectSchema(t)
	default:
		panic("tipo sem schema no schema 1: " + t.String())
	}
}

func stateEnum() []any {
	var out []any
	for _, s := range domain.ItemStates() {
		out = append(out, string(s))
	}
	return out
}

func exitEnum() []any {
	return []any{int(domain.ExitOK), int(domain.ExitFail), int(domain.ExitIncomplete)}
}

func objectSchema(t reflect.Type) map[string]any {
	props := map[string]any{}
	var required []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		if name == "schema" {
			props[name] = map[string]any{"type": "integer", "const": 1}
		} else {
			props[name] = schemaFor(f.Type)
		}
		if !strings.Contains(opts, "omitempty") {
			required = append(required, name)
		}
	}
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func buildSchema() map[string]any {
	s := schemaFor(reflect.TypeFor[cli.Envelope]())
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["title"] = "devstack, saída schema 1"
	return s
}

func TestSchema(t *testing.T) {
	got, err := json.MarshalIndent(buildSchema(), "", "  ")
	if err != nil {
		t.Fatalf("MarshalIndent: %v", err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile(schemaPath, got, 0o644); err != nil {
			t.Fatalf("gravar %s: %v", schemaPath, err)
		}
		return
	}
	want, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("ler %s: %v; rode go test ./internal/ui/cli -run TestSchema -update", schemaPath, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("schema do arquivo difere do gerado; rode go test ./internal/ui/cli -run TestSchema -update")
	}
}

func TestSchemaValidaGolden(t *testing.T) {
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("ler %s: %v", schemaPath, err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("schema inválido: %v", err)
	}
	valid := []string{
		`{"schema":1,"command":"version","exit":0,"items":[{"id":"version","state":"ok","label":"devstack v0.0.0","data":{"version":"v0.0.0"}}]}`,
		`{"schema":1,"command":"version","exit":2,"items":[]}`,
	}
	for _, g := range valid {
		var doc any
		if err := json.Unmarshal([]byte(g), &doc); err != nil {
			t.Fatalf("golden inválido: %v", err)
		}
		if err := validate(schema, doc); err != nil {
			t.Errorf("golden %s não valida: %v", g, err)
		}
	}
	invalid := []string{
		`{"schema":1,"command":"version","exit":0}`,
		`{"schema":1,"command":"version","exit":0,"items":[{"id":"x","state":"talvez"}]}`,
	}
	for _, g := range invalid {
		var doc any
		if err := json.Unmarshal([]byte(g), &doc); err != nil {
			t.Fatalf("golden inválido: %v", err)
		}
		if err := validate(schema, doc); err == nil {
			t.Errorf("golden %s validou, quer recusa", g)
		}
	}
}

// validate é o validador mínimo do schema: só as palavras que o schema 1 usa
// (type, required, properties, additionalProperties, items, enum e const).
func validate(schema map[string]any, doc any) error {
	if err := validateType(schema, doc); err != nil {
		return err
	}
	if err := validateEnum(schema, doc); err != nil {
		return err
	}
	return validateConst(schema, doc)
}

func validateType(schema map[string]any, doc any) error {
	switch schema["type"] {
	case "object":
		return validateObject(schema, doc)
	case "array":
		return validateArray(schema, doc)
	case "string":
		if _, ok := doc.(string); !ok {
			return fmt.Errorf("quer string, veio %T", doc)
		}
	case "integer":
		if !isInteger(doc) {
			return fmt.Errorf("quer inteiro, veio %v", doc)
		}
	}
	return nil
}

func validateObject(schema map[string]any, doc any) error {
	obj, ok := doc.(map[string]any)
	if !ok {
		return fmt.Errorf("quer objeto, veio %T", doc)
	}
	for _, name := range names(schema["required"]) {
		if _, has := obj[name]; !has {
			return fmt.Errorf("falta a propriedade obrigatória %q", name)
		}
	}
	props, _ := schema["properties"].(map[string]any)
	for name, value := range obj {
		if s, ok := props[name].(map[string]any); ok {
			if err := validate(s, value); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			continue
		}
		if extra, ok := schema["additionalProperties"].(map[string]any); ok {
			if err := validate(extra, value); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

func validateArray(schema map[string]any, doc any) error {
	arr, ok := doc.([]any)
	if !ok {
		return fmt.Errorf("quer lista, veio %T", doc)
	}
	items, _ := schema["items"].(map[string]any)
	for i, v := range arr {
		if items == nil {
			continue
		}
		if err := validate(items, v); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}
	return nil
}

func validateEnum(schema map[string]any, doc any) error {
	list, ok := schema["enum"].([]any)
	if !ok {
		return nil
	}
	for _, want := range list {
		if sameValue(want, doc) {
			return nil
		}
	}
	return fmt.Errorf("%v fora do enum %v", doc, list)
}

func validateConst(schema map[string]any, doc any) error {
	want, ok := schema["const"]
	if !ok {
		return nil
	}
	if !sameValue(want, doc) {
		return fmt.Errorf("%v diferente da constante %v", doc, want)
	}
	return nil
}

// sameValue compara o valor do schema com o que veio do json.Unmarshal: número
// chega como float64.
func sameValue(want, got any) bool {
	switch w := want.(type) {
	case string:
		g, ok := got.(string)
		return ok && g == w
	case int:
		g, ok := got.(float64)
		return ok && g == float64(w)
	case float64:
		g, ok := got.(float64)
		return ok && g == w
	}
	return false
}

func isInteger(v any) bool {
	f, ok := v.(float64)
	return ok && f == math.Trunc(f)
}

// names lê uma lista de nomes do schema em memória ([]string) ou do arquivo
// decodificado ([]any).
func names(v any) []string {
	switch list := v.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, e := range list {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
