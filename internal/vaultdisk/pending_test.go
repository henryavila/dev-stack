package vaultdisk

import (
	"reflect"
	"testing"
)

// Várias pendências esperam juntas: cada uma com a base em que nasceu, e a que se resolve
// não leva as outras.
func TestPendingVarias(t *testing.T) {
	one := Pending{Sealed: "1", Blob: "b1", Base: "c1", Record: Record{From: "um"}}
	two := Pending{Sealed: "2", Blob: "b2", Base: "c2", Record: Record{From: "dois"}}
	got := Record{From: "x"}.Put(one).Put(two)
	again := one
	again.Base, again.Record = "c9", Record{From: "novo"}
	got = got.Put(again)
	want := []Pending{two, {Sealed: "1", Blob: "b1", Base: "c1", Record: Record{From: "novo"}}}
	if !reflect.DeepEqual(got.Pending, want) || got.From != "x" {
		t.Errorf("esperam %+v", got)
	}
	if got = got.Put(Pending{Sealed: "1", Record: got.At("1")}); got.From != "novo" || !reflect.DeepEqual(got.Pending, []Pending{two}) {
		t.Errorf("chegou uma: %+v", got)
	}
}

// A intenção do que o remoto tem vale também para quem espera, que segue com o que já
// tinha: a queda no meio não deixa dúvida quando o destino a mostra.
func TestFound(t *testing.T) {
	r := Record{Applied: &Version{Sealed: "1", Marks: marks{"A": "1", "B": "1"}}}
	r = r.Put(Pending{Sealed: "2", Blob: "b", Record: Record{Applied: &Version{Sealed: "2", Marks: marks{"A": "1", "B": "2"}}}})
	got := r.Will(Version{Sealed: "3", Marks: marks{"A": "3"}})
	if !reflect.DeepEqual(got.Next.Marks, marks{"A": "3", "B": "1"}) || !reflect.DeepEqual(got.Pending[0].Record.Next.Marks, marks{"A": "3", "B": "2"}) {
		t.Errorf("a intenção não é a de cada um: %+v", got)
	}
	if r.Pending[0].Record.Next != nil {
		t.Error("mudou o registro de antes")
	}
	got = r.Will(Version{Sealed: "3", Marks: marks{"A": "3", "B": "2"}})
	for text, c := range map[string]struct {
		was  marks
		done bool
	}{"ainda não": {marks{"A": "1", "B": "2"}, false}, "chegou ao disco": {marks{"A": "3", "B": "2"}, true}} {
		now := got.Found(c.was)
		for _, r := range []Record{now, now.Pending[0].Record} {
			if (r.Next == nil) != c.done || (r.Applied.Marks["A"] == "3") != c.done {
				t.Errorf("%s: %+v", text, r)
			}
		}
	}
	// O que o destino não acompanhava não prova que a intenção foi aplicada.
	kept := Record{Applied: &Version{Marks: marks{}, Keep: marks{"A": "3"}}, Next: &Version{Marks: marks{"A": "3"}}}
	if now := kept.Found(marks{"A": "meu"}); now.Next == nil {
		t.Errorf("com a edição da pessoa: %+v", now)
	}
}

// O que a versão nova não tem continua no destino, e o que ela tem deixa de ser atraso.
func TestOver(t *testing.T) {
	r := Record{Applied: &Version{Marks: marks{"A": "1", "B": "1"}, Keep: marks{"C": "2", "D": "2"}}}
	got := r.Over(Version{Sealed: "3", Marks: marks{"A": "3", "C": "2"}})
	if want := (&Version{Sealed: "3", Marks: marks{"A": "3", "B": "1", "C": "2"}, Keep: marks{"D": "2"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, quer %+v", got, want)
	}
	if got = r.Over(Version{Marks: marks{"A": "", "D": ""}}); !reflect.DeepEqual(got.full(), marks{"B": "1", "C": "2"}) {
		t.Errorf("saíram o A e o D: %+v", got)
	}
	if got := (Record{}).Over(Version{Sealed: "3"}); got.Sealed != "3" {
		t.Errorf("sem registro: %+v", got)
	}
}
