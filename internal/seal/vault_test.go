package seal_test

import (
	"bytes"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

func file(path string, mode fs.FileMode, data string) seal.File {
	return seal.File{Path: path, Mode: mode, Data: secret(data)}
}

func content() []seal.Item {
	return []seal.Item{
		{ID: "kit", Kind: "glob", Files: []seal.File{file("certs/b.pem", 0o644, "b"), file("certs/a.pem", 0o600, "\x00\xff\r\n")}},
		{ID: "env", Kind: "env-file", Files: []seal.File{file(".env", 0o600, "APP_KEY="+sentinel+"\n")}},
		{ID: "composer", Kind: "json", Files: []seal.File{file("~/.config/composer/auth.json", 0o600, "{}")}},
		{ID: "npm", Kind: "json", Files: []seal.File{file("~/.config/composer/auth.json", 0o600, "{}")}},
		{ID: "vazio", Kind: "file", Files: []seal.File{file("vazio", 0o664, "")}},
	}
}

func sameItem(a, b seal.Item) bool {
	return a.ID == b.ID && a.Kind == b.Kind && slices.EqualFunc(a.Files, b.Files, func(x, y seal.File) bool {
		return x.Path == y.Path && x.Mode == y.Mode && same(x.Data, y.Data)
	})
}

func encrypt(t *testing.T, items []seal.Item, ps ...person) []byte {
	t.Helper()
	b, err := seal.Encrypt(scope, items, rows(ps...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVaultRecipients(t *testing.T) {
	ps := people(t, "recuperação", "ana", "bia")
	b := encrypt(t, content(), ps...)
	if bytes.Contains(b, []byte(sentinel)) || !bytes.HasPrefix(b, []byte("-----BEGIN AGE ENCRYPTED FILE-----\n")) {
		t.Fatal("o arquivo não é age com armadura")
	}
	want := content()
	slices.SortFunc(want, func(a, b seal.Item) int { return strings.Compare(a.ID, b.ID) })
	for _, p := range ps {
		got, err := seal.Decrypt(b, scope, p.id)
		if err != nil {
			t.Fatalf("%s: %v", p.row.Name, err)
		}
		if !slices.EqualFunc(got, want, sameItem) {
			t.Fatalf("%s: o conteúdo não voltou igual", p.row.Name)
		}
	}
	without := encrypt(t, content(), ps[0], ps[1])
	if _, err := seal.Decrypt(without, scope, ps[1].id); err != nil {
		t.Fatal(err)
	}
	_, err := seal.Decrypt(without, scope, ps[2].id)
	wantErr(t, err, "não está entre os recipients")
}

// O cofre de um projeto não abre no lugar do de outro, mesmo com o nome do
// arquivo trocado no repositório.
func TestVaultScope(t *testing.T) {
	p := people(t, "ana")[0]
	b := encrypt(t, content(), p)
	items, err := seal.Decrypt(b, "fixture-b", p.id)
	wantErr(t, err, `o arquivo é do escopo "fixture-a", e foi aberto como "fixture-b"`)
	if items != nil {
		t.Fatal("devolveu itens junto do erro")
	}
	_, err = seal.Decrypt(b, "Fixture-A", p.id)
	wantErr(t, err, `é do escopo "fixture-a", e foi aberto como "Fixture-A"`)
}

// O JSON é o do ADR 0031, item 2, com os itens em ordem de id qualquer que
// seja a da entrada.
func TestVaultPlaintext(t *testing.T) {
	p := people(t, "ana")[0]
	id, err := age.ParseHybridIdentity(string(p.id.Reveal()))
	if err != nil {
		t.Fatal(err)
	}
	items := []seal.Item{
		{ID: "z", Kind: "file", Files: []seal.File{file("z", 0o640, "zz")}},
		{ID: "b", Kind: "glob"},
		{ID: "a", Kind: "env-file", Files: []seal.File{file(".env", 0o600, "A=1\n")}},
	}
	const want = `{"schema":1,"scope":"fixture-a","items":{"a":{"kind":"env-file","files":[{"path":".env","mode":"0600","data":"QT0xCg=="}]},` +
		`"b":{"kind":"glob","files":[]},"z":{"kind":"file","files":[{"path":"z","mode":"0640","data":"eno="}]}}}`
	for range 2 {
		r, err := age.Decrypt(bytes.NewReader(unarmored(t, encrypt(t, items, p))), id)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(r); err != nil || string(got) != want {
			t.Fatalf("obtido %s (erro %v)\nesperado %s", got, err, want)
		}
		slices.Reverse(items)
	}
}

// Todo corte e toda troca de um byte são erro, e o erro não mostra nada.
func TestVaultTampered(t *testing.T) {
	p := people(t, "ana")[0]
	b := encrypt(t, content(), p)
	// Sem só a última quebra de linha, o arquivo está inteiro.
	for n := range len(b) - 1 {
		_, err := seal.Decrypt(b[:n], scope, p.id)
		wantErr(t, err, "cofre: ")
	}
	for i := range b {
		c := bytes.Clone(b)
		c[i] ^= 1
		_, err := seal.Decrypt(c, scope, p.id)
		wantErr(t, err, "cofre: ")
	}
	_, err := seal.Decrypt(append(bytes.Clone(b), "x"...), scope, p.id)
	wantErr(t, err, "cortado, alterado")
	// Um .env gravado em texto puro no lugar do cofre não vaza pelo erro.
	_, err = seal.Decrypt([]byte("APP_KEY="+sentinel+"\n"), scope, p.id)
	wantErr(t, err, "cortado, alterado")
}

// O age cifra em blocos de 64 KiB com 16 bytes de autenticação: cortar no
// limite exato de um bloco deixa só blocos íntegros, e ainda assim é erro.
func TestVaultCutAtChunk(t *testing.T) {
	const chunk = 64<<10 + 16
	p := people(t, "ana")[0]
	raw := unarmored(t, encrypt(t, []seal.Item{
		{ID: "a", Kind: "file", Files: []seal.File{file("a", 0o600, strings.Repeat(sentinel, 10_000))}},
	}, p))
	mac := bytes.Index(raw, []byte("\n--- "))
	start := mac + 1 + bytes.IndexByte(raw[mac+1:], '\n') + 1 + 16 // o nonce tem 16 bytes
	if len(raw) < start+3*chunk {
		t.Fatal("o conteúdo não passa de três blocos")
	}
	for n := range 4 {
		_, err := seal.Decrypt(armored(t, raw[:start+n*chunk]), scope, p.id)
		wantErr(t, err, "cortado, alterado")
	}
}

func TestVaultTooBig(t *testing.T) {
	p := people(t, "ana")[0]
	big := []seal.Item{{ID: "a", Kind: "file", Files: []seal.File{
		{Path: "a", Mode: 0o600, Data: domain.NewSecret(make([]byte, 5<<20))},
	}}}
	_, err := seal.Encrypt(scope, big, rows(p))
	wantErr(t, err, "bytes")
	_, err = seal.Decrypt(make([]byte, 8<<20+1), scope, p.id)
	wantErr(t, err, "bytes")
}
