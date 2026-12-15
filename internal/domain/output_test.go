package domain_test

import (
	"reflect"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// textOnly devolve os caminhos dos campos de t que não são texto nem
// vocabulário (ADR 0023, "Itens e eventos"; ADR 0004, item 3). Aceita string
// (vocabulário de domain tem base string), map[string]string e struct cujos
// campos, todos exportados, cumprem a mesma regra. Um campo não exportado é
// recusado: é ali que um tipo opaco, como o Secret, guardaria o valor.
func textOnly(t reflect.Type, path string) []string {
	switch t.Kind() {
	case reflect.String:
		return nil
	case reflect.Map:
		if t.Key().Kind() == reflect.String && t.Elem().Kind() == reflect.String {
			return nil
		}
	case reflect.Struct:
		var bad []string
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() {
				bad = append(bad, path+"."+f.Name+" (não exportado)")
				continue
			}
			bad = append(bad, textOnly(f.Type, path+"."+f.Name)...)
		}
		return bad
	default:
	}
	return []string{path + " (" + t.String() + ")"}
}

func TestItemEEventSoTexto(t *testing.T) {
	for _, v := range []any{domain.Item{}, domain.Event{}} {
		typ := reflect.TypeOf(v)
		if bad := textOnly(typ, typ.Name()); len(bad) > 0 {
			t.Errorf("%s tem campo que não é texto nem vocabulário: %q", typ.Name(), bad)
		}
	}
}

// TestTextOnlyRecusa prova que o verificador acusa o que tem de acusar.
func TestTextOnlyRecusa(t *testing.T) {
	type opaco struct{ v []byte }
	type comOpaco struct{ S opaco }
	type comBytes struct{ B []byte }
	type comMapa struct{ D map[string]any }
	type textoOculto struct{ s string }
	cases := []any{
		opaco{v: []byte("x")},
		comOpaco{S: opaco{v: nil}},
		comBytes{B: nil},
		comMapa{D: nil},
		textoOculto{s: ""},
		0,
	}
	for _, v := range cases {
		typ := reflect.TypeOf(v)
		if bad := textOnly(typ, typ.Name()); len(bad) == 0 {
			t.Errorf("%s passou, quer recusa", typ)
		}
	}
}
