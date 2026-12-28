package seal_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/seal"
)

func TestRecipientsRoundTrip(t *testing.T) {
	want := rows(people(t, "cofre de papel", "ana", "João")...)
	b, err := seal.FormatRecipients(want)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "schema = 1\n") || strings.Count(string(b), "[[recipient]]") != 3 ||
		strings.Count(string(b), "recovery = true") != 1 || strings.Contains(string(b), "false") {
		t.Fatalf("formato inesperado:\n%s", b)
	}
	got, err := seal.ParseRecipients(b)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("obtido %+v, esperado %+v", got, want)
	}
}

// A mesma lista ruim é recusada ao ler, ao gravar e ao cifrar.
func TestRecipientsRefused(t *testing.T) {
	ps := people(t, "ana", "bia")
	a, b := ps[0].row, ps[1].row
	with := func(f func(r *seal.Recipient)) []seal.Recipient {
		r := b
		f(&r)
		return []seal.Recipient{a, r}
	}
	cases := []struct {
		name, want string
		list       []seal.Recipient
	}{
		{"lista vazia", "recovery", nil},
		{"nenhuma recovery", "recovery: 0", []seal.Recipient{b}},
		{"duas recovery", "recovery: 2", with(func(r *seal.Recipient) { r.Recovery = true })},
		{"nome vazio", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = "" })},
		{"nome só de espaço", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = " " })},
		{"nome com espaço na ponta", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = "ana " })},
		{"nome com escape de terminal", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = "b\x1b[2J" })},
		{"nome com quebra de linha", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = "b\nana" })},
		{"nome com inversão de texto", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = "b\u202eana" })},
		{"nome enorme", "recipient 2: name", with(func(r *seal.Recipient) { r.Name = strings.Repeat("b", 129) })},
		{"nome repetido", "recipient 2: name repetido", with(func(r *seal.Recipient) { r.Name = "ana" })},
		{"chave repetida", "recipient 2: key repetida", with(func(r *seal.Recipient) { r.Key = a.Key })},
		{"chave vazia", "recipient 2: key", with(func(r *seal.Recipient) { r.Key = "" })},
		{"chave que não é age1", "recipient 2: key não é", with(func(r *seal.Recipient) { r.Key = sentinel })},
		{"chave com soma errada", "recipient 2: key", with(func(r *seal.Recipient) { r.Key = a.Key[:len(a.Key)-1] })},
		{"chave de tipo antigo", "recipient 2: key: " + classicError, with(func(r *seal.Recipient) { r.Key = classicKey })},
		{"age1 seguido de lixo", "recipient 2: key não é", with(func(r *seal.Recipient) { r.Key = "age1" + sentinel })},
		{"age1 sozinho", "recipient 2: key não é", with(func(r *seal.Recipient) { r.Key = "age1" })},
		{"clássica com letra de fora", "recipient 2: key não é", with(func(r *seal.Recipient) { r.Key = classicKey[:61] + "b" })},
		{"clássica cortada", "recipient 2: key não é", with(func(r *seal.Recipient) { r.Key = classicKey[:61] })},
		{"chave de plugin", "recipient 2: key não é", with(func(r *seal.Recipient) { r.Key = "age1yubikey1" + sentinel })},
		{"identidade no lugar da chave", "recipient 2: key", with(func(r *seal.Recipient) { r.Key = "AGE-SECRET-KEY-1" + sentinel })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := seal.ParseRecipients(recipientsText(tc.list))
			wantErr(t, err, tc.want)
			_, err = seal.FormatRecipients(tc.list)
			wantErr(t, err, tc.want)
			_, err = seal.Encrypt(scope, nil, tc.list)
			wantErr(t, err, tc.want)
		})
	}
}

// recipientsText monta o arquivo à mão, sem as conferências do pacote. O
// texto entre aspas do JSON com \u vale também no TOML.
func recipientsText(list []seal.Recipient) []byte {
	var b strings.Builder
	b.WriteString("schema = 1\n")
	for _, r := range list {
		name := strings.ReplaceAll(fmt.Sprintf("%q", r.Name), `\x1b`, `\u001b`)
		fmt.Fprintf(&b, "[[recipient]]\nname = %s\nkey = %q\nrecovery = %v\n", name, r.Key, r.Recovery)
	}
	return []byte(b.String())
}

// Cinquenta pessoas, com chaves de quase 2 mil caracteres, cabem nos limites
// da lista e do cofre.
func TestFiftyRecipients(t *testing.T) {
	var names []string
	for i := range 50 {
		names = append(names, fmt.Sprintf("pessoa %d", i))
	}
	ps := people(t, names...)
	b, err := seal.FormatRecipients(rows(ps...))
	if err != nil {
		t.Fatal(err)
	}
	list, err := seal.ParseRecipients(b)
	if err != nil || len(list) != 50 {
		t.Fatalf("%d pessoas lidas (erro %v)", len(list), err)
	}
	sealed, err := seal.Encrypt(scope, content(), list)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seal.Decrypt(sealed, scope, ps[49].id); err != nil {
		t.Fatal(err)
	}
	t.Logf("chave: %d; recipients.toml: %d bytes; cofre: %d bytes", len(list[0].Key), len(b), len(sealed))
}

func TestRotationRoundTrip(t *testing.T) {
	for _, want := range [][]seal.Pending{nil, {
		{ID: "fixture-a/env/APP_KEY", Member: "ana", Since: "2026-12-23", Rotated: "2026-12-28"},
		{ID: "fixture-a/kit/certs/a.pem", Member: "João", Since: "2026-12-23"},
	}} {
		b, err := seal.FormatRotation(want)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(b), "[[pending]]") != len(want) || strings.Count(string(b), "rotated") > 1 {
			t.Fatalf("formato inesperado:\n%s", b)
		}
		got, err := seal.ParseRotation(b)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("obtido %+v, esperado %+v", got, want)
		}
	}
}

func TestRotationRefused(t *testing.T) {
	good := seal.Pending{ID: "p/env/A", Member: "ana", Since: "2026-12-23"}
	cases := []struct {
		name, want string
		change     func(p *seal.Pending)
	}{
		{"id sem chave", "pending 1: id", func(p *seal.Pending) { p.ID = "p/env" }},
		{"id com parte vazia", "pending 1: id", func(p *seal.Pending) { p.ID = "p//A" }},
		{"id com controle", "pending 1: id", func(p *seal.Pending) { p.ID = "p/env/A\a" }},
		{"id com escopo longo", "pending 1: id", func(p *seal.Pending) { p.ID = strings.Repeat("a", 129) + "/env/A" }},
		{"id com item longo", "pending 1: id", func(p *seal.Pending) { p.ID = "p/" + strings.Repeat("a", 129) + "/A" }},
		{"id com chave longa", "pending 1: id", func(p *seal.Pending) { p.ID = "p/env/" + strings.Repeat("a", 1025) }},
		{"member longo", "pending 1: member", func(p *seal.Pending) { p.Member = strings.Repeat("a", 129) }},
		{"member vazio", "pending 1: member", func(p *seal.Pending) { p.Member = "" }},
		{"member com controle", "pending 1: member", func(p *seal.Pending) { p.Member = "a\tb" }},
		{"since vazio", "pending 1: since", func(p *seal.Pending) { p.Since = "" }},
		{"since impossível", "pending 1: since", func(p *seal.Pending) { p.Since = "2026-02-30" }},
		{"rotated que não é data", "pending 1: rotated", func(p *seal.Pending) { p.Rotated = "ontem" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := good
			tc.change(&p)
			_, err := seal.FormatRotation([]seal.Pending{p})
			wantErr(t, err, tc.want)
			text := fmt.Sprintf("schema = 1\n[[pending]]\nid = %q\nmember = %q\nsince = %q\nrotated = %q\n",
				strings.ReplaceAll(p.ID, "\a", "\t"), p.Member, p.Since, p.Rotated)
			_, err = seal.ParseRotation([]byte(text))
			wantErr(t, err, tc.want)
		})
	}
}

// O valor de tipo errado sai com o lugar.
func TestTOMLWrongType(t *testing.T) {
	_, err := seal.ParseRecipients([]byte("schema = 1\nrecipient = 1\n"))
	wantErr(t, err, `em "/"`)
	_, err = seal.ParseRotation([]byte("schema = 1\n[[pending]]\nid = [\"" + sentinel + "\"]\n"))
	wantErr(t, err, `em "/pending/0/"`)
}

// O envelope TOML é o mesmo nos dois arquivos.
func TestTOMLRefused(t *testing.T) {
	cases := []struct{ name, text, want string }{
		{"vazio", "", "schema"},
		{"schema maior", "schema = 2\nnovidade = 1\n", "atualize o devstack"},
		{"schema zero", "schema = 0\n", "lê o 1"},
		{"schema de outro tipo", "schema = \"1\"\n", "schema"},
		{"schema em lista", "schema = [1]\n", "schema"},
		{"chave desconhecida", "schema = 1\n\n" + sentinel + " = 1\n", `em "/"`},
		{"TOML inválido", "schema = 1\n" + sentinel + "\n", "linha 2"},
		{"valor como chave repetida", "schema = 1\n" + sentinel + " = 1\n" + sentinel + " = 2\n", "linha 3"},
		{"valor como tabela repetida", "schema = 1\n[" + sentinel + "]\n[" + sentinel + "]\n", "linha 3"},
		{"valor como chave de um nan", "schema = 1\n" + sentinel + ".a = nan\n", "TOML"},
		{"chave enorme de um nan", "schema = 1\n" + strings.Repeat("a", 3000) + ".a = nan\n", "TOML"},
		{"linhas demais com cabeçalho falso numa string", "schema = 1\n" + strings.Repeat("a = '''\n[[recipient]]\n[[pending]]\n'''\n", 200), "TOML inválido"},
		{"linha longa", "schema = 1\na = \"" + strings.Repeat("x", 8<<10) + "\"\n", "linha 2"},
		{"erro na segunda tabela", "schema = 1\n[[recipient]]\n[[pending]]\n[[recipient]]\n[[pending]]\nx x\n", "linha 6"},
		{"linhas demais", "schema = 1\n" + strings.Repeat("a = 1\n", 200), "linha 21"},
		{"linhas demais em tabelas estranhas", "schema = 1\n" + strings.Repeat("[["+sentinel+"]]\n", 200), "linha 21"},
		{"grande demais", "schema = 1\n#" + strings.Repeat("#\n", 4<<20), "bytes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := seal.ParseRecipients([]byte(tc.text))
			wantErr(t, err, "recipients.toml: ")
			wantErr(t, err, tc.want)
			_, err = seal.ParseRotation([]byte(tc.text))
			wantErr(t, err, "rotation.toml: ")
			wantErr(t, err, tc.want)
		})
	}
	_, err := seal.ParseRecipients([]byte("schema = 1\n[[recipient]]\nname = \"a\"\n" + "senha = \"" + sentinel + "\"\n"))
	wantErr(t, err, `"/recipient/0/"`)
	_, err = seal.ParseRecipients([]byte("schema = 1\n[[recipient]]\nname = \"a\"\nNAME = \"b\"\n"))
	wantErr(t, err, `"/recipient/0/"`)
	for _, text := range map[string]string{
		"chave desconhecida na linha": "[[recipient]]\n" + sentinel + " = 1\n",
		"chave repetida na linha":     "[[recipient]]\n" + sentinel + " = 1\n" + sentinel + " = 2\n",
		"tipo errado":                 "[[recipient]]\nrecovery = \"" + sentinel + "\"\n",
	} {
		_, err := seal.ParseRecipients([]byte("schema = 1\n" + text))
		wantErr(t, err, "recipients.toml: ")
		_, err = seal.ParseRotation([]byte("schema = 1\n" + strings.ReplaceAll(text, "recipient", "pending")))
		wantErr(t, err, "rotation.toml: ")
	}
	// O que não se consegue ler de volta também não se grava.
	big := slices.Repeat([]seal.Pending{{ID: "p/env/" + strings.Repeat("A", 900), Member: "ana", Since: "2026-12-23"}}, 9000)
	_, err = seal.FormatRotation(big)
	wantErr(t, err, "bytes")
}

// O maior arquivo previsto: 20 projetos, 50 chaves e 30 saídas.
func TestRotationLarge(t *testing.T) {
	var want []seal.Pending
	for i := range 30_000 {
		want = append(want, seal.Pending{
			ID:     fmt.Sprintf("projeto-%d/env/SERVICO_EXTERNO_CHAVE_%d", i%20, i/20%50),
			Member: fmt.Sprintf("pessoa que saiu %d", i/1000), Since: "2026-12-23", Rotated: "2026-12-28",
		})
	}
	b, err := seal.FormatRotation(want)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got, err := seal.ParseRotation(b)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("não voltou igual (erro %v)", err)
	}
	t.Logf("%d linhas, %d bytes, lidos em %s", len(got), len(b), time.Since(start))
}

// Todo path que o Encrypt aceita cabe num id de rotação, com o maior escopo e
// o maior id de item.
func TestRotationFitsPath(t *testing.T) {
	long, path := strings.Repeat("s", 128), "~/"+strings.Repeat("p", 1022)
	items := []seal.Item{{ID: long, Kind: "json", Files: []seal.File{file(path, 0o600, "{}")}}}
	if _, err := seal.Encrypt(long, items, rows(people(t, "ana")...)); err != nil {
		t.Fatal(err)
	}
	b, err := seal.FormatRotation([]seal.Pending{{ID: long + "/" + long + "/" + path, Member: long, Since: "2026-12-23"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seal.ParseRotation(b); err != nil {
		t.Fatal(err)
	}
}
