package provider_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
)

// methods devolve os nomes dos métodos de um tipo de interface, ordenados.
func methods(t reflect.Type) []string {
	names := make([]string, t.NumMethod())
	for i := range names {
		names[i] = t.Method(i).Name
	}
	slices.Sort(names)
	return names
}

// TestObserverSemApply prova que quem observa não aplica (ADR 0003, itens 2,
// 5 e 6; D05-37).
func TestObserverSemApply(t *testing.T) {
	observer := reflect.TypeFor[provider.Observer]()
	applier := reflect.TypeFor[provider.Applier]()
	if got, want := methods(observer), []string{"Observe"}; !slices.Equal(got, want) {
		t.Errorf("Observer tem %q, quer %q", got, want)
	}
	if got, want := methods(applier), []string{"Apply"}; !slices.Equal(got, want) {
		t.Errorf("Applier tem %q, quer %q", got, want)
	}
	if observer.Implements(applier) {
		t.Error("Observer implementa Applier")
	}
}

// TestDescriptorCampos prova que o Descriptor diz o tipo, a remoção e a
// declaração de observação sem portas.
func TestDescriptorCampos(t *testing.T) {
	tp := reflect.TypeFor[provider.Descriptor]()
	got := make(map[string]reflect.Type, tp.NumField())
	for i := range tp.NumField() {
		f := tp.Field(i)
		got[f.Name] = f.Type
	}
	want := map[string]reflect.Type{
		"Kind":         reflect.TypeFor[domain.ResourceKind](),
		"Removal":      reflect.TypeFor[domain.Removal](),
		"Observations": reflect.TypeFor[[]domain.Observation](),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Descriptor = %v, quer %v", got, want)
	}
}
