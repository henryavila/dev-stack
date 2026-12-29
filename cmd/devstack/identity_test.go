package main

import (
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// As sentinelas: nenhuma delas pode aparecer em saída nenhuma.
const passSentinel = "senha-sentinela-b7c4"

// quiet roda o binário e confere que a saída não tem a senha nem chave privada.
func (s sandbox) quiet(t *testing.T, secrets []string, args ...string) (int, string) {
	t.Helper()
	code, out, errb := s.run(t, "", args...)
	for _, secret := range append(secrets, passSentinel, "AGE-SECRET-KEY-PQ-1Q") {
		if secret != "" && strings.Contains(out+errb, secret) {
			t.Errorf("%q mostra um segredo: %.200s%.200s", args, out, errb)
		}
	}
	return code, out + errb
}

func mode(t *testing.T, name string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode()
}

// identityBox é uma máquina com a identidade criada pelo binário.
type identityBox struct {
	sandbox
	mine, copied, pass, public, secret string
	private                            []string
}

func newIdentityBox(t *testing.T) identityBox {
	t.Helper()
	s := newSandbox(t)
	b := identityBox{
		sandbox: s, mine: filepath.Join(s.root, "data", "devstack", "identity.txt"),
		copied: filepath.Join(s.root, "copia.age"), pass: filepath.Join(s.root, "senha"),
	}
	putFile(t, b.pass, passSentinel+"\n")

	code, out := s.quiet(t, nil, "identity", "show", "--json")
	if env := envelope(t, out); code != 1 || env.Items[0].State != domain.ItemAction {
		t.Fatalf("show sem identidade: %d %s", code, out)
	}
	noState(t, s)

	code, out = s.quiet(t, nil, "identity", "new", "--out", "copia.age", "--passphrase-file", b.pass, "--json")
	env := envelope(t, out)
	b.public = env.Items[0].Data["public"]
	if code != 0 || env.Command != "identity new" || !strings.HasPrefix(b.public, "age1pq1") {
		t.Fatalf("new: %d %.300s", code, out)
	}
	b.secret = strings.TrimSpace(fileText(t, b.mine))
	b.private = []string{b.secret, b.secret[20:60]}
	return b
}

// O new grava as duas cópias em 0600, e com identidade nada é trocado.
func TestBinarioIdentity(t *testing.T) {
	b := newIdentityBox(t)
	if mode(t, b.mine) != 0o600 || mode(t, b.copied) != 0o600 {
		t.Errorf("modos: %v, %v", mode(t, b.mine), mode(t, b.copied))
	}
	if code, out := b.quiet(t, b.private, "identity", "show"); code != 0 || !strings.Contains(out, b.public) {
		t.Errorf("show: %d %.100s", code, out)
	}
	sealed := fileText(t, b.copied)
	for _, args := range [][]string{
		{"identity", "new", "--out", b.pass + ".nova", "--passphrase-file", b.pass},
		{"identity", "import", b.copied, "--passphrase-file", b.pass},
	} {
		if code, out := b.quiet(t, b.private, args...); code != 1 {
			t.Errorf("%q com identidade: %d %s", args, code, out)
		}
	}
	gone(t, b.pass+".nova")
	if strings.TrimSpace(fileText(t, b.mine)) != b.secret || fileText(t, b.copied) != sealed {
		t.Error("a recusa mudou os arquivos")
	}
}

// Noutra máquina, o import com cada recusa e, no fim, o certo.
func TestBinarioIdentityImport(t *testing.T) {
	b := newIdentityBox(t)
	// Só uma quebra de linha do fim sai: com duas, a senha é outra.
	bare, two, loose := b.pass+".sem", b.pass+".duas", filepath.Join(b.root, "frouxa")
	for name, text := range map[string]string{bare: passSentinel, two: passSentinel + "\n\n", loose: passSentinel} {
		putFile(t, name, text)
	}
	link := filepath.Join(b.root, "atalho")
	if err := errors.Join(os.Symlink(b.copied, link), os.Chmod(loose, 0o644)); err != nil {
		t.Fatal(err)
	}
	second := b.sandbox
	second.env = append(append([]string{}, b.env...), "XDG_DATA_HOME="+b.root+"/data2")
	other := filepath.Join(b.root, "data2", "devstack", "identity.txt")
	for name, c := range map[string]struct{ file, pass, says string }{
		"senha frouxa":     {b.copied, loose, "0600"},
		"senha com sobra":  {b.copied, two, "senha errada"},
		"arquivo frouxo":   {loose, b.pass, "0600"},
		"arquivo por link": {link, b.pass, "0600"},
		"não é identidade": {b.pass, b.pass, "identidade"},
	} {
		code, out := second.quiet(t, b.private, "identity", "import", c.file, "--passphrase-file", c.pass)
		if code != 1 || !strings.Contains(out, c.says) {
			t.Errorf("%s: %d %s", name, code, out)
		}
		gone(t, other)
	}
	code, out := second.quiet(t, b.private, "identity", "import", "copia.age", "--passphrase-file", bare, "--json")
	env := envelope(t, out)
	if code != 0 || env.Items[0].Data["public"] != b.public || strings.Contains(env.Items[0].Detail, b.public) {
		t.Errorf("import: %d %.300s", code, out)
	}
	if strings.TrimSpace(fileText(t, other)) != b.secret || mode(t, other) != 0o600 {
		t.Error("a identidade importada é outra")
	}
	// O CRLF conta como uma quebra de linha.
	crlf := b.pass + ".crlf"
	putFile(t, crlf, passSentinel+"\r\n")
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	if code, out := second.quiet(t, b.private, "identity", "import", b.copied, "--passphrase-file", crlf); code != 0 {
		t.Errorf("import com CRLF: %d %s", code, out)
	}
}

// Erro de uso: nada roda, e a mensagem diz o que falta.
func TestBinarioIdentityUso(t *testing.T) {
	s := newSandbox(t)
	for _, args := range [][]string{
		{"identity"}, {"identity", "new"}, {"identity", "new", "--out="}, {"identity", "new", "--out", "--json"},
		{"identity", "new", "--out", "x", "sobra"}, {"identity", "import"}, {"identity", "import", ""},
		{"identity", "import", "x", "--passphrase-file="}, {"identity", "import", "x", "--out", "y"},
		{"identity", "show", "x"}, {"identity", "show", "--passphrase-file", "x"},
		{"identity", "new", "--out", "x", "--passphrase", passSentinel},
	} {
		code, out, errb := s.run(t, "", args...)
		if code != 2 || out != "" || strings.Count(errb, "uso: devstack") != 1 {
			t.Errorf("%q: %d %q %q", args, code, out, errb)
		}
	}
	noState(t, s)
}

// O binário dá ao identity e ao vault o terminal de verdade, e ao vault e ao install
// o cofre.
func TestIdentityPortas(t *testing.T) {
	for _, c := range commands() {
		if !c.identity && !c.applies && !c.vault {
			continue
		}
		var inv invocation
		if err := prepare(c, providers(), nil, &inv, readEnvironment(testEnv(t))); err != nil {
			t.Fatal(err)
		}
		d, asks := inv.full(), c.identity || c.vault
		if (d.Prompt != nil) != asks || (d.Identity != nil) != asks || (d.Vault != nil) == c.identity {
			t.Errorf("%s: %+v", c.name, d)
		}
	}
}

// flagsHide confere cada flag que o parse de c aceita: o valor que parece outra flag, junto
// ou separado, não se repete, e a mensagem diz de qual flag é o erro.
func (s sandbox) flagsHide(t *testing.T, c command, words []string) {
	t.Helper()
	c.flags(&invocation{}).VisitAll(func(f *flag.Flag) {
		name, value := "--"+f.Name, "-"+passSentinel
		cases := [][]string{{name + "=" + value}, {name, value}}
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); !isBool {
			cases = append(cases, []string{name})
		}
		for i, extra := range cases {
			code, out, errb := s.run(t, "", slices.Concat(words, extra)...)
			said, _, _ := strings.Cut(errb, "\n")
			// Separado de uma flag sem valor, ele é outra flag, que não existe.
			if code != 2 || out != "" || strings.Contains(errb, passSentinel) ||
				!strings.Contains(said, name) && (i != 1 || said != "devstack: flag desconhecida") {
				t.Errorf("%q: %d %q %q", slices.Concat(words, extra), code, out, said)
			}
			if f.Name == "project" && i < 2 && !strings.Contains(said, "./") {
				t.Errorf("não diz como escrever a pasta: %q", said)
			}
		}
	})
}

// Nenhum verbo de identity nem de vault repete o que sobra na linha: pode ser a senha.
// Também não a que parece uma flag, ou o valor de uma.
func TestBinarioNaoRepeteArgumento(t *testing.T) {
	s := newSandbox(t)
	verbs := 0
	for _, c := range commands() {
		words := strings.Fields(string(c.name))
		if words[0] != "identity" && words[0] != "vault" {
			continue
		}
		verbs++
		if c.arg != "" {
			words = append(words, "x")
		}
		for range c.args {
			words = append(words, "x")
		}
		if c.out {
			words = append(words, "--out", "y")
		}
		extras := [][]string{{"-" + passSentinel}, {"---" + passSentinel}}
		s.flagsHide(t, c, words)
		if !c.many { // no rotated, o que vem a mais é outro id
			extras = append(extras, []string{passSentinel}, []string{"--", "-" + passSentinel}, []string{"y", passSentinel})
		}
		for _, extra := range extras {
			for _, js := range [][]string{nil, {"--json"}} {
				args := slices.Concat(words, js, extra)
				code, out, errb := s.run(t, "", args...)
				if code != 2 || out != "" || strings.Contains(errb, passSentinel) || strings.Count(errb, "uso: devstack") != 1 {
					t.Errorf("%q: %d %q %.200q", args, code, out, errb)
				}
			}
		}
	}
	if verbs < 12 {
		t.Errorf("só %d verbos", verbs)
	}
	noState(t, s)
}
