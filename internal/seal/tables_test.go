package seal_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/henryavila/dev-stack/internal/seal"
)

// tomlRows são linhas válidas de cada arquivo, como pares chave = valor.
func tomlRows(t *testing.T) (recipients, pending []string) {
	t.Helper()
	for i, p := range people(t, "ana", "bia", "caio") {
		recipients = append(recipients, fmt.Sprintf("name = '%s'\nkey = '%s'\nrecovery = %t", p.row.Name, p.row.Key, i == 0))
		pending = append(pending, fmt.Sprintf("id = 'p/env/%d'\nmember = '%s'\nsince = '2026-12-23'", i, p.row.Name))
	}
	return recipients, pending
}

func inline(row string) string { return "{" + strings.ReplaceAll(row, "\n", ", ") + "}" }

// Ninguém some calado: a chave da lista que não veio de [[…]] não é trocada
// pelas tabelas que vêm depois.
func TestTablesNeverDropped(t *testing.T) {
	recipients, pending := tomlRows(t)
	for name, first := range map[string]func(table, row string) string{
		"tabela simples":  func(table, row string) string { return "[" + table + "]\n" + row },
		"texto":           func(table, _ string) string { return table + " = \"" + sentinel + "\"" },
		"subtabela":       func(table, row string) string { return "[" + table + ".x]\n" + row },
		"lista na linha":  func(table, row string) string { return table + " = [" + inline(row) + "]" },
		"lista vazia":     func(table, _ string) string { return table + " = []" },
		"chave com ponto": func(table, _ string) string { return table + ".x = 1" },
	} {
		t.Run(name, func(t *testing.T) {
			text := "schema = 1\n" + first("recipient", recipients[1]) + "\n[[recipient]]\n" + recipients[0] + "\n"
			_, err := seal.ParseRecipients([]byte(text))
			wantErr(t, err, "recipients.toml: linha ")
			text = "schema = 1\n" + first("pending", pending[1]) + "\n[[pending]]\n" + pending[0] + "\n"
			_, err = seal.ParseRotation([]byte(text))
			wantErr(t, err, "rotation.toml: linha ")
		})
	}
}

// Comentário e linha em branco não contam no limite de linhas da tabela.
func TestTableComments(t *testing.T) {
	_, pending := tomlRows(t)
	notes := strings.Repeat("# nota\n\n  # outra\n \t\n", 50)
	got, err := seal.ParseRotation([]byte(notes + "schema = 1\n" + notes + "[[pending]]\n" + notes + pending[0] + "\n" + notes))
	if err != nil || len(got) != 1 {
		t.Fatalf("%d linhas, erro %v", len(got), err)
	}
}

// O que o seal aceita, lendo uma tabela por vez, o go-toml aceita inteiro e lê
// igual.
func TestTablesMatchWholeFile(t *testing.T) {
	recipients, pending := tomlRows(t)
	compareWhole(t, "recipient", recipients, seal.ParseRecipients)
	compareWhole(t, "pending", pending, seal.ParseRotation)
}

func compareWhole[T comparable](t *testing.T, table string, rows []string, parse func([]byte) ([]T, error)) {
	t.Helper()
	rnd := rand.New(rand.NewPCG(1, 2))
	odd := []string{
		"[T]", "[T.x]", "[[T.x]]", "T = 'x'", "T = []", "T.x = 1", "[schema]", "[[schema]]", "schema = 1", "[x]", "x = 1",
		"x = '''\n[[T]]\n'''", "x = [\n[[T]]\n]", "# [[T]]", "", "[[T]]", "[[T]] x", "\"T\" = 'x'", "['T']",
	}
	heads := []string{"[[T]]\n", "[[T]]\n", "[[T]] # nota\n", "  [[T]]\r\n", "[[ T ]]\n", "[['T']]\n", "[T]\n", "[T.x]\n"}
	accepted, several := 0, 0
	for range 4000 {
		parts := []string{"schema = 1"}
		order := rnd.Perm(len(rows))
		for _, i := range order[:1+rnd.IntN(len(rows))] {
			if rnd.IntN(4) == 0 {
				parts = append(parts, odd[rnd.IntN(len(odd))])
			}
			if rnd.IntN(6) == 0 {
				parts = append(parts, "T = ["+inline(rows[i])+"]")
				continue
			}
			parts = append(parts, heads[rnd.IntN(len(heads))]+rows[i])
		}
		text := []byte(strings.ReplaceAll(strings.Join(parts, "\n")+"\n", "T", table))
		got, err := parse(text)
		if err != nil {
			continue
		}
		accepted++
		if len(got) > 1 {
			several++
		}
		var whole struct{ Recipient, Pending []T }
		if err := toml.Unmarshal(text, &whole); err != nil {
			t.Fatalf("o go-toml recusa o arquivo que o seal aceita:\n%s", text)
		}
		if want := slices.Concat(whole.Recipient, whole.Pending); !slices.Equal(got, want) {
			t.Fatalf("o seal leu %d linhas e o go-toml %d:\n%s", len(got), len(want), text)
		}
	}
	if accepted < 200 || several < 50 {
		t.Fatalf("%s: só %d arquivos aceitos, %d com mais de uma linha", table, accepted, several)
	}
}
