package vaultdisk

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/testkit"
)

func TestCompare(t *testing.T) {
	got := Compare(map[string]string{"A": "1", "B": "1", "C": "1"}, map[string]string{"A": "1", "B": "2", "D": "1"})
	if text := Text(got); text != "B: mudou, C: saiu, D: nova" {
		t.Errorf("diferença = %+v", got)
	}
	if got := Compare(nil, map[string]string{"A": "1"}); Text(got) != "A: nova" {
		t.Errorf("sem nada antes = %+v", got)
	}
}

type marks = map[string]string

// Uma chave em cada lista, e as que não estão em nenhuma.
func TestChoose(t *testing.T) {
	r := Record{
		From: "x", Gone: marks{"foi": "1", "outra": "1"},
		Applied: &Version{From: "x", Marks: marks{"igual": "1", "lá": "1", "aqui": "1", "dois": "1", "tirei": "1", "saiu": "1"}, Keep: marks{"minha": "2"}},
	}
	have := marks{"igual": "1", "lá": "1", "aqui": "9", "dois": "8", "saiu": "1", "foi": "1", "outra": "9", "minha": "7", "nova": "1", "dona": "3"}
	want := marks{"igual": "1", "lá": "2", "aqui": "1", "dois": "2", "tirei": "1", "minha": "2", "chegou": "1", "dona": "4"}
	got := r.Choose(have, want, []string{"dona"})
	if expect := (Choice{
		Theirs: []string{"chegou", "dona", "lá"}, Clash: []string{"dois"}, Doubt: []string{"minha"},
		Gone: []string{"foi", "saiu"}, Back: []string{"outra"}, Out: []string{"tirei"},
	}); !reflect.DeepEqual(got, expect) {
		t.Errorf("escolha = %+v\n   quer %+v", got, expect)
	}
	// Outro cofre não sabe nada disso: o que ele tem de diferente é dúvida, e o que só
	// há aqui é novo.
	got = r.In("y").Choose(have, want, nil)
	if len(got.Gone)+len(got.Back)+len(got.Out)+len(got.Clash) != 0 || !slices.Contains(got.Doubt, "aqui") {
		t.Errorf("de outro cofre = %+v", got)
	}
	// A intenção que não chegou ao destino não é base.
	r = Record{Next: &Version{Marks: marks{"A": "2"}}}
	if got := r.Choose(marks{"A": "1"}, marks{"A": "2"}, nil); !slices.Equal(got.Doubt, []string{"A"}) {
		t.Errorf("só com a intenção = %+v", got)
	}
}

// O que esta máquina aplicou com certeza, chave a chave; "" é a dúvida.
func TestBase(t *testing.T) {
	applied := func(m, keep string) *Version {
		v := &Version{Marks: marks{}, Keep: marks{}}
		if m != "" {
			v.Marks["A"] = m
		}
		if keep != "" {
			v.Keep["A"] = keep
		}
		return v
	}
	for _, c := range []struct {
		name          string
		applied, next *Version
		mine, want    string
	}{
		{"terminou", applied("1", ""), nil, "9", "1"},
		{"apagado depois de terminar", applied("1", ""), nil, "", "1"},
		{"não aceito, e editado", applied("1", "2"), nil, "9", ""},
		{"não aceito, e igual", applied("1", "2"), nil, "2", ""},
		{"não aceito, e de volta ao aplicado", applied("1", "2"), nil, "1", "1"},
		{"o Next está no disco", applied("1", ""), applied("2", ""), "2", "2"},
		{"o Next não chegou", applied("1", ""), applied("2", ""), "1", "1"},
		{"o Next pode ter chegado", applied("1", ""), applied("2", ""), "9", ""},
		{"ausente com o mesmo valor no Next", applied("1", ""), applied("1", ""), "", ""},
		{"editado com o mesmo valor no Next", applied("1", ""), applied("1", ""), "9", "1"},
		{"o Next não aceito está no disco", applied("1", ""), applied("", "2"), "2", ""},
		{"só o Next, ausente", nil, applied("2", ""), "", ""},
	} {
		if got := (Record{Applied: c.applied, Next: c.next}).base("A", c.mine); got != c.want {
			t.Errorf("%s: %q, quer %q", c.name, got, c.want)
		}
	}
}

// Learn aprende só o que é igual.
func TestLearn(t *testing.T) {
	v := Version{From: "x", Sealed: "2"}
	r := Record{From: "x", Applied: &Version{From: "x", Sealed: "1", Marks: marks{"A": "1", "B": "1"}}}
	have, want := marks{"A": "2", "B": "9"}, marks{"A": "2", "B": "3"}
	got := r.Learn(v, have, want)
	if got.base("A", "9") != "2" || got.Applied.Sealed != "1" || got.base("B", "9") != "1" || got.Gone["B"] != "3" {
		t.Errorf("parte: %+v", got)
	}
	if got = r.Learn(v, want, want); got.Applied.Sealed != "2" || got.base("B", "9") != "3" {
		t.Errorf("tudo: %+v", got.Applied)
	}
	// A chave que o cofre deixou de ter não impede o resto de estar em dia.
	if got := r.Learn(v, marks{"A": "2", "B": "1"}, marks{"A": "2"}); got.Applied.Sealed != "2" || got.Gone["B"] != "1" || got.Applied.Marks["B"] != "" {
		t.Errorf("com chave retirada: %+v", got)
	}
	if r.Applied.Marks["A"] != "1" || r.Applied.Keep != nil {
		t.Errorf("mudou o de antes: %+v", r.Applied)
	}
	// O registro que só tem a intenção guarda a lembrança dela.
	left := Record{Next: &Version{From: "x", Marks: marks{"A": "2"}}}.Left("x")
	if got := left.Choose(marks{"A": "2"}, nil, nil); left.Known() || !slices.Equal(got.Gone, []string{"A"}) {
		t.Errorf("só a intenção, retirada: %+v, %+v", left, got)
	}
}

// A pendência só é vista do cofre dela, e o resto do registro não muda por causa dela.
func TestPending(t *testing.T) {
	was := Record{From: "x", Gone: marks{"B": "1"}, Applied: &Version{From: "x", Sealed: "1", Marks: marks{"A": "1"}}}
	next := was.At("2").Left("x")
	got := was.Put(Pending{From: "x", Sealed: "2", Blob: "b", Record: next})
	if !reflect.DeepEqual(got.At("2"), next) || !reflect.DeepEqual(got.At("1"), was) || !got.Known() {
		t.Errorf("pendente = %+v", got)
	}
	if got = got.Put(Pending{From: "x", Sealed: "2", Record: next}); !reflect.DeepEqual(got, next) {
		t.Errorf("enviado = %+v", got)
	}
}

// O que o cofre deixou de ter fica lembrado, até ele ter de novo.
func TestDone(t *testing.T) {
	r := Record{}
	for i, step := range []struct{ marks, keep, gone marks }{
		{marks{"A": "1", "B": "1"}, marks{"C": "1"}, marks{}},
		{marks{"A": "1"}, nil, marks{"B": "1", "C": "1"}},
		{marks{"A": "1"}, marks{"B": "2"}, marks{"C": "1"}},
	} {
		r = r.Done(Version{From: "x", Sealed: fmt.Sprint(i), Marks: step.marks, Keep: step.keep})
		if !reflect.DeepEqual(r.Gone, step.gone) || r.Next != nil {
			t.Errorf("passo %d: %+v", i, r)
		}
	}
	if !slices.Equal(r.Past, []string{"0", "1"}) {
		t.Errorf("versões = %q", r.Past)
	}
	left := r.Left("x")
	if left.Known() || !reflect.DeepEqual(left.Gone, marks{"A": "1", "B": "2", "C": "1"}) || left.From != "x" {
		t.Errorf("sem o destino no cofre = %+v", left)
	}
	if again := left.Left("x"); !reflect.DeepEqual(again.Gone, left.Gone) {
		t.Errorf("de novo = %+v", again)
	}
	if other := r.Done(Version{From: "y", Marks: marks{}}); len(other.Gone) != 0 {
		t.Errorf("de outro cofre = %+v", other.Gone)
	}
	for i := range 2 * maxPast {
		r = r.Done(Version{Sealed: fmt.Sprint("v", i)})
	}
	if len(r.Past) != maxPast || r.Past[maxPast-1] != fmt.Sprint("v", 2*maxPast-2) {
		t.Errorf("%d versões, a última %q", len(r.Past), r.Past[len(r.Past)-1])
	}
}

// A lista aceita volta do disco, e só a mudança é notícia.
func TestBookNews(t *testing.T) {
	disk := testkit.NewFS()
	b, err := Read(disk, "/d")
	if err != nil {
		t.Fatal(err)
	}
	ana, bia := Person{"1", "ana", true}, Person{"2", "bia", false}
	if got := b.News("c", []Person{ana, bia}); len(got) != 2 {
		t.Errorf("primeira vez = %+v", got)
	}
	b.Accept("c", []Person{ana, bia})
	b.Targets["/x"] = Record{Gone: marks{"A": "1"}}
	if err := b.Save(disk); err != nil {
		t.Fatal(err)
	}
	if b, err = Read(disk, "/d"); err != nil || b.Targets["/x"].Gone["A"] != "1" {
		t.Fatalf("%+v, %v", b, err)
	}
	if got := b.News("c", []Person{bia, ana}); len(got) != 0 {
		t.Errorf("a mesma lista = %+v", got)
	}
	if got := b.News("outro", []Person{ana}); len(got) != 1 {
		t.Errorf("outro clone = %+v", got)
	}
	if got := b.News("c", []Person{bia}); len(got) != 1 || got[0].Name != "ana" {
		t.Errorf("sem a de recuperação = %+v", got)
	}
	for _, text := range []string{"{", `{"schema":1}`, `{"schema":1,"targets":{},"sobra":1}`, `{"schema":2,"targets":{}}`} {
		if err := disk.WriteFile("/d/applied.json", []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(disk, "/d"); err == nil {
			t.Errorf("leu %s", text)
		}
	}
}
