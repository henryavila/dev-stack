package domain_test

import (
	"reflect"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// secretPaths devolve os caminhos, a partir de t, em que o tipo Secret
// aparece: como campo (exportado ou não), em qualquer profundidade, e dentro
// de ponteiro, slice, array, mapa (chave ou valor) e canal. seen corta tipos
// recursivos. Lê só os tipos, nunca o fonte (AP-11).
func secretPaths(t reflect.Type, path string, seen map[reflect.Type]bool) []string {
	if t == reflect.TypeFor[domain.Secret]() {
		return []string{path}
	}
	if seen[t] {
		return nil
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
		return secretPaths(t.Elem(), path+"[]", seen)
	case reflect.Map:
		return append(secretPaths(t.Key(), path+"{chave}", seen),
			secretPaths(t.Elem(), path+"{valor}", seen)...)
	case reflect.Struct:
		var found []string
		for i := range t.NumField() {
			f := t.Field(i)
			found = append(found, secretPaths(f.Type, path+"."+f.Name, seen)...)
		}
		return found
	default:
		return nil
	}
}

// TestItemEEventSemSecret: um Secret não cabe em Item nem em Event por tipo
// (ADR 0023, "Itens e eventos"; ADR 0004, item 3).
func TestItemEEventSemSecret(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[domain.Item](), reflect.TypeFor[domain.Event]()} {
		if found := secretPaths(typ, typ.Name(), map[reflect.Type]bool{}); len(found) > 0 {
			t.Errorf("%s tem Secret em %q", typ.Name(), found)
		}
	}
}

// TestSecretPathsAcha prova que o percorredor acha o Secret em cada forma que
// o TestItemEEventSemSecret promete cobrir, e que não acusa o que não o tem.
func TestSecretPathsAcha(t *testing.T) {
	type aninhado struct{ S domain.Secret }
	type naoExportado struct{ s domain.Secret }
	type recursivo struct {
		Next *recursivo
		S    domain.Secret
	}
	type limpo struct {
		Next *limpo
		M    map[string][]string
	}
	cases := []struct {
		typ  reflect.Type
		want bool
	}{
		{reflect.TypeFor[domain.Secret](), true},
		{reflect.TypeFor[*domain.Secret](), true},
		{reflect.TypeFor[[]domain.Secret](), true},
		{reflect.TypeFor[[2]domain.Secret](), true},
		{reflect.TypeFor[map[string]domain.Secret](), true},
		{reflect.TypeFor[map[domain.Secret]string](), true},
		{reflect.TypeFor[chan domain.Secret](), true},
		{reflect.TypeFor[aninhado](), true},
		{reflect.TypeFor[[]*aninhado](), true},
		{reflect.TypeFor[naoExportado](), true},
		{reflect.TypeFor[recursivo](), true},
		{reflect.TypeFor[limpo](), false},
		{reflect.TypeFor[domain.Item](), false},
	}
	for _, c := range cases {
		found := secretPaths(c.typ, c.typ.String(), map[reflect.Type]bool{})
		if got := len(found) > 0; got != c.want {
			t.Errorf("%s: achou %q, quer achar %v", c.typ, found, c.want)
		}
	}
	_ = naoExportado{s: domain.Secret{}}
}
