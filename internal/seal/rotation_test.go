package seal

import (
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Uma rotação por chave do .env e uma por arquivo do resto. O .env que não se lê vale pelo
// arquivo, e o que a pessoa já devia não se repete.
func TestOwe(t *testing.T) {
	file := func(path, text string) File { return File{Path: path, Data: domain.NewSecret([]byte(text))} }
	items := []Item{
		{ID: "env", Kind: "env-file", Files: []File{file(".env", "A=1\nB=2\n")}},
		{ID: "ruim", Kind: "env-file", Files: []File{file(".env.x", "isto não é env\n")}},
		{ID: "certs", Kind: "glob", Files: []File{file("c/a.pem", "A=1"), file("c/b.pem", "x")}},
	}
	was := []Pending{
		{ID: "s/env/A", Member: "bia", Since: "2026-01-01"},
		{ID: "s/env/B", Member: "bia", Since: "2026-01-01", Rotated: "2026-01-02"},
		{ID: "s/env/A", Member: "ana", Since: "2026-01-01"},
	}
	all := slices.Clone(was)
	owed := Owe(&all, "s", items, "bia", "2026-02-02")
	want := []Pending{
		{ID: "s/env/A", Member: "bia", Since: "2026-01-01"},
		{ID: "s/env/B", Member: "bia", Since: "2026-02-02"},
		{ID: "s/ruim/.env.x", Member: "bia", Since: "2026-02-02"},
		{ID: "s/certs/c/a.pem", Member: "bia", Since: "2026-02-02"},
		{ID: "s/certs/c/b.pem", Member: "bia", Since: "2026-02-02"},
	}
	if !slices.Equal(owed, want) {
		t.Errorf("deve %+v", owed)
	}
	if !slices.Equal(all, append(was, want[1:]...)) {
		t.Errorf("todas = %+v", all)
	}
}

// Só a barra no fim faz prefixo, e a feita fica com a data dela.
func TestRotate(t *testing.T) {
	for id, want := range map[string][]string{
		"s/env/A": {"hoje", "", "antes"}, "s/env/": {"hoje", "hoje", "antes"}, "s/env": nil, "s/e": nil, "s/x/": nil,
		"s/env/C": {"", "", "antes"},
	} {
		rows := []Pending{{ID: "s/env/A"}, {ID: "s/env/AB"}, {ID: "s/env/C", Rotated: "antes"}}
		if found := Rotate(rows, id, "hoje"); found != (want != nil) {
			t.Errorf("%q: achou = %v", id, found)
		}
		for i, date := range want {
			if rows[i].Rotated != date {
				t.Errorf("%q: %+v", id, rows)
			}
		}
	}
}
