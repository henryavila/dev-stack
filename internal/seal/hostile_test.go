package seal_test

import (
	"io/fs"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/seal"
)

// O conteúdo aberto pode ter sido escrito por quem só tem a lista pública:
// cada JSON ruim é recusado, e o erro não mostra o valor (dado em base64 e
// em texto).
func TestDecryptHostileJSON(t *testing.T) {
	p := people(t, "ana")[0]
	to, err := age.ParseHybridRecipient(p.row.Key)
	if err != nil {
		t.Fatal(err)
	}
	const f = `{"path":"a","mode":"0600","data":"QQ=="}`
	item := func(kind, files string) string {
		return `{"schema":1,"scope":"fixture-a","items":{"a":{"kind":"` + kind + `","files":[` + files + `]}}}`
	}
	cases := []struct{ name, plain, want string }{
		{"vazio", "", "JSON"},
		{"não é objeto", `[]`, "JSON"},
		{"não é JSON", sentinel, "JSON"},
		{"lixo depois do fim", item("file", f) + sentinel, "JSON"},
		{"dois documentos", item("file", f) + item("file", f), "JSON"},
		{"valor como nome de campo no topo", `{"schema":1,"scope":"fixture-a","items":{},"` + sentinel + `":1}`, "JSON"},
		{"valor como nome de campo no arquivo", item("file", `{"path":"a","mode":"0600","data":"QQ==","`+sentinel+`":1}`), "JSON"},
		{"valor como id repetido", `{"schema":1,"scope":"fixture-a","items":{"` + sentinel + `":{"kind":"glob","files":[]},"` + sentinel + `":{"kind":"glob","files":[]}}}`, "JSON"},
		{"id enorme sem data", `{"schema":1,"scope":"fixture-a","items":{"` + strings.Repeat("a", 1<<20) + `":{"kind":"file","files":[{"path":"a","mode":"0600"}]}}}`, "item 1: id"},
		{"schema zero", `{"schema":0,"items":{}}`, "lê o 1"},
		{"sem schema", `{"items":{}}`, "schema"},
		{"schema maior", `{"schema":2,"items":{},"novo":"` + sentinel + `"}`, "atualize o devstack"},
		{"schema em texto", `{"schema":"` + sentinel + `","items":{}}`, "JSON"},
		{"schema repetido", `{"schema":2,"schema":1,"items":{}}`, "JSON"},
		{"schema em outra caixa", `{"schema":1,"Schema":1,"items":{}}`, "JSON"},
		{"sem items", `{"schema":1}`, "JSON"},
		{"items nulo", `{"schema":1,"scope":"fixture-a","items":null}`, "JSON"},
		{"campo desconhecido no topo", `{"schema":1,"scope":"fixture-a","items":{},"x":"` + sentinel + `"}`, "JSON"},
		{"campo desconhecido no arquivo", item("file", `{"path":"a","mode":"0600","data":"QQ==","dono":"`+sentinel+`"}`), "JSON"},
		{"id repetido", `{"schema":1,"scope":"fixture-a","items":{"a":{"kind":"glob","files":[]},"a":{"kind":"glob","files":[]}}}`, "JSON"},
		{"campo repetido", item("file", `{"path":"a","path":"b","mode":"0600","data":"QQ=="}`), "JSON"},
		{"base64 inválido", item("file", `{"path":"a","mode":"0600","data":"`+sentinel+`"}`), "JSON"},
		{"data de outro tipo", item("file", `{"path":"a","mode":"0600","data":["`+sentinel+`"]}`), "JSON"},
		{"sem data", item("file", `{"path":"a","mode":"0600"}`), `item "a", arquivo 1: data`},
		{"data nulo", item("file", `{"path":"a","mode":"0600","data":null}`), `item "a", arquivo 1: data`},
		{"UTF-8 inválido", item("file", "{\"path\":\"a\xff\",\"mode\":\"0600\",\"data\":\"QQ==\"}"), "JSON"},
		{"sem kind", `{"schema":1,"scope":"fixture-a","items":{"a":{"files":[]}}}`, `item "a": kind`},
		{"kind do M5", item("login", f), `item "a": kind`},
		{"kind desconhecido", item(sentinel, f), `item "a": kind`},
		{"sem mode", item("file", `{"path":"a","data":"QQ=="}`), `arquivo 1: mode`},
		{"mode em outra base", item("file", `{"path":"a","mode":"0x1f","data":"QQ=="}`), `arquivo 1: mode`},
		{"mode curto", item("file", `{"path":"a","mode":"600","data":"QQ=="}`), `arquivo 1: mode`},
		{"mode com setuid", item("file", `{"path":"a","mode":"4755","data":"QQ=="}`), `arquivo 1: mode`},
		{"mode com sticky", item("file", `{"path":"a","mode":"1700","data":"QQ=="}`), `arquivo 1: mode`},
		{"escrita para outros", item("file", `{"path":"a","mode":"0602","data":"QQ=="}`), `arquivo 1: mode`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items, err := seal.Decrypt(envelope(t, []byte(tc.plain), to), scope, p.id)
			wantErr(t, err, tc.want)
			if items != nil {
				t.Fatal("devolveu itens junto do erro")
			}
		})
	}
	if _, err := seal.Decrypt(envelope(t, []byte(item("file", f)), to), scope, p.id); err != nil {
		t.Fatalf("o caso de base não abre: %v", err)
	}
}

// O que se recusa ao abrir se recusa ao cifrar: ninguém grava um cofre que
// os outros não abrem.
func TestItemsRefused(t *testing.T) {
	one := func(kind, path string) []seal.Item {
		return []seal.Item{{ID: "a", Kind: kind, Files: []seal.File{file(path, 0o600, sentinel)}}}
	}
	mode := func(m fs.FileMode) []seal.Item {
		return []seal.Item{{ID: "a", Kind: "file", Files: []seal.File{file("a", m, sentinel)}}}
	}
	named := func(id string) []seal.Item { return []seal.Item{{ID: id, Kind: "glob"}} }
	cases := []struct {
		name, want string
		items      []seal.Item
	}{
		{"id vazio", "item 1: id", named("")},
		{"id com controle", "item 1: id", named("a\x1b[2J")},
		{"id com barra", "item 1: id", named("a/b")},
		{"id com letra que não aparece", "item 1: id", named("a\u3164")},
		{"id com seletor de variação", "item 1: id", named("a\ufe0f")},
		{"path com letra que não aparece", "path", one("file", "a\u3164b")},
		{"id longo", "item 1: id", named(strings.Repeat("a", 129))},
		{"path longo", "path", one("file", strings.Repeat("a", 1025))},
		{"path longo com ~", "path", one("json", "~/"+strings.Repeat("a", 1023))},
		{"kind longo", "kind", one(strings.Repeat("k", 5000), "a")},
		{"path vazio", "path", one("file", "")},
		{"path ponto", "path", one("file", ".")},
		{"path absoluto", "path", one("file", "/etc/passwd")},
		{"path que sai", "path", one("file", "../a")},
		{"path que sai pelo meio", "path", one("glob", "a/../../b")},
		{"path com ponto no meio", "path", one("file", "a/./b")},
		{"path com barra dobrada", "path", one("file", "a//b")},
		{"path com barra no fim", "path", one("file", "a/")},
		{"path com NUL", "path", one("file", "a\x00b")},
		{"path com quebra de linha", "path", one("file", "a\nb")},
		{"path com barra invertida", "path", one("file", `..\a`)},
		{"~ fora do json", "path", one("env-file", "~/.env")},
		{"~ de outra pessoa", "path", one("json", "~ana/a.json")},
		{"~ que sai", "path", one("json", "~/../a.json")},
		{"~ absoluto", "path", one("json", "~//etc/a.json")},
		{"~ sozinho", "path", one("json", "~/")},
		{"path repetido no item", "arquivo 2: path repetido", []seal.Item{{ID: "a", Kind: "glob", Files: []seal.File{file("a", 0o600, "x"), file("a", 0o600, "y")}}}},
		{"path repetido entre itens", "arquivo 1: path repetido", append(one("json", "a"), seal.Item{ID: "b", Kind: "file", Files: []seal.File{file("a", 0o600, "y")}})},
		{"dois arquivos num file", "files", []seal.Item{{ID: "a", Kind: "file", Files: []seal.File{file("a", 0o600, "x"), file("b", 0o600, "y")}}}},
		{"nenhum arquivo num env-file", "files", []seal.Item{{ID: "a", Kind: "env-file"}}},
		{"mode zero", "mode", mode(0)},
		{"mode com setuid do Go", "mode", mode(0o700 | fs.ModeSetuid)},
		{"mode de pasta", "mode", mode(0o700 | fs.ModeDir)},
		{"escrita para outros", "mode", mode(0o666)},
	}
	p := people(t, "ana")[0]
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := seal.Encrypt(scope, tc.items, rows(p))
			wantErr(t, err, tc.want)
		})
	}
	_, err := seal.Encrypt(scope, append(named("a"), named("a")...), rows(p))
	wantErr(t, err, `item "a" repetido`)
}

// O escopo que veio no arquivo, com o resto certo.
func TestDecryptHostileScope(t *testing.T) {
	p := people(t, "ana")[0]
	to, err := age.ParseHybridRecipient(p.row.Key)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, plain, want string }{
		{"sem escopo", `{"schema":1,"items":{}}`, "scope"},
		{"escopo vazio", `{"schema":1,"scope":"","items":{}}`, "scope"},
		{"escopo nulo", `{"schema":1,"scope":null,"items":{}}`, "scope"},
		{"escopo com controle", `{"schema":1,"scope":"a\u001b[2J","items":{}}`, "scope"},
		{"escopo com barra", `{"schema":1,"scope":"a/b","items":{}}`, "scope"},
		{"escopo enorme", `{"schema":1,"scope":"` + strings.Repeat("a", 1<<20) + `","items":{}}`, "scope"},
		{"escopo de outro projeto", `{"schema":1,"scope":"fixture-b","items":{}}`, `é do escopo "fixture-b", e foi aberto como "fixture-a"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			items, err := seal.Decrypt(envelope(t, []byte(c.plain), to), scope, p.id)
			wantErr(t, err, c.want)
			if items != nil {
				t.Fatal("devolveu itens junto do erro")
			}
		})
	}
}

// Os erros que citam nomes cabem em 1 KiB com os maiores nomes que passam,
// feitos do caractere que as aspas dobram.
func TestErrorSize(t *testing.T) {
	p := people(t, "ana")[0]
	long, other := strings.Repeat(`"`, 128), strings.Repeat(`\`, 128)
	_, err := seal.Encrypt(scope, []seal.Item{{ID: long, Kind: "glob"}, {ID: long, Kind: "glob"}}, rows(p))
	wantErr(t, err, "repetido")
	_, err = seal.Encrypt(scope, []seal.Item{{ID: long, Kind: "file", Files: []seal.File{file("a", 0o666, "")}}}, rows(p))
	wantErr(t, err, "mode")
	b, err := seal.Encrypt(long, nil, rows(p))
	if err != nil {
		t.Fatal(err)
	}
	_, err = seal.Decrypt(b, other, p.id)
	wantErr(t, err, "e foi aberto como")
}

// O escopo de quem chama passa pela mesma régua.
func TestScopeRefused(t *testing.T) {
	p := people(t, "ana")[0]
	b, err := seal.Encrypt(scope, nil, rows(p))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"", " a", "a/b", "a\x1b[2J", "a\xff", strings.Repeat("a", 129), strings.Repeat("a", 1<<20)} {
		_, err := seal.Encrypt(s, nil, rows(p))
		wantErr(t, err, "scope")
		_, err = seal.Decrypt(b, s, p.id)
		wantErr(t, err, "scope")
	}
}

// Os caminhos hostis de novo, agora vindos de um arquivo já cifrado: o
// Decrypt não confia em quem cifrou.
func TestDecryptHostilePath(t *testing.T) {
	p := people(t, "ana")[0]
	to, err := age.ParseHybridRecipient(p.row.Key)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "/etc/passwd", "../a", "a/../../b", `a\u0000b`, `..\\a`, "~/a", strings.Repeat("a", 2000)} {
		plain := `{"schema":1,"scope":"fixture-a","items":{"a":{"kind":"file","files":[{"path":"` + path + `","mode":"0600","data":"QQ=="}]}}}`
		_, err := seal.Decrypt(envelope(t, []byte(plain), to), scope, p.id)
		wantErr(t, err, `item "a", arquivo 1: path`)
	}
	repeated := `{"path":"a","mode":"0600","data":"QQ=="}`
	plain := `{"schema":1,"scope":"fixture-a","items":{"a":{"kind":"glob","files":[` + repeated + `,` + repeated + `]}}}`
	_, err = seal.Decrypt(envelope(t, []byte(plain), to), scope, p.id)
	wantErr(t, err, "path repetido")
}
