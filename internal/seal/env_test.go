package seal_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

func parseEnv(t *testing.T, text string) seal.Env {
	t.Helper()
	e, err := seal.ParseEnv(secret(text))
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func holds(s domain.Secret, want string) bool { return string(s.Reveal()) == want }

func TestEnvRead(t *testing.T) {
	const bom = "\xef\xbb\xbf"
	for _, c := range []struct {
		name, text string
		want       []string // chave, valor, chave, valor…
	}{
		{"vazio", "", nil},
		{"só comentário e linha em branco", "# A=1\n\n \t\n  # b", nil},
		{"sem quebra final", "A=1", []string{"A", "1"}},
		{"CRLF", "A=1\r\nB=2 # b\r\n", []string{"A", "1", "B", "2"}},
		{"CR solto termina a linha", "A=1\rB=2\r\r\nC=3", []string{"A", "1", "B", "2", "C", "3"}},
		{"CR solto no comentário", "# a\rB=2", []string{"B", "2"}},
		{"BOM", bom + "A=1\n", []string{"A", "1"}},
		{"export com brancos", " \texport \t A=1\nexport=2\nexported=3\n", []string{"A", "1", "export", "2", "exported", "3"}},
		{"valor com igual", "A=b=c==\n", []string{"A", "b=c=="}},
		{"valor vazio", "A=\nB= \t\nC= # c\nD=\"\"\nE=''\n", []string{"A", "", "B", "", "C", "", "D", "", "E", ""}},
		{"cerquilha", "A=x#y\nB=x #y\nC=\"x #y\"\nD='x #y' # d\nE=#e\n", []string{"A", "x#y", "B", "x", "C", "x #y", "D", "x #y", "E", "#e"}},
		{"escapes", `A="a\"b\\c\$d\ne\tf" # "x"` + "\n" + `B="\\n"` + "\n", []string{"A", "a\"b\\c$d\ne\\tf", "B", `\n`}},
		{"aspas simples sem escape", `A='a\nb"\$c\'` + "\n", []string{"A", `a\nb"\$c\`}},
		{"sem aspas é literal", "A=it's\nB=a\\nb\nC=${A}$b\n", []string{"A", "it's", "B", `a\nb`, "C", "${A}$b"}},
		{"várias linhas", "A=\"l1\n# l2\n\nB=3\"\nB=2\n", []string{"A", "l1\n# l2\n\nB=3", "B", "2"}},
		{"várias linhas em CRLF e CR", "A=\"l1\r\nl2\rl3\"\r\nB=2", []string{"A", "l1\nl2\nl3", "B", "2"}},
		{"NUL e UTF-8 inválido", "# \x00\xff\nA=\"\xff\x00\"\n", []string{"A", "\xff\x00"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := parseEnv(t, c.text)
			if !holds(e.Bytes(), c.text) {
				t.Fatal("a ida e volta mudou bytes")
			}
			var keys []string
			for i := 0; i < len(c.want); i += 2 {
				keys = append(keys, c.want[i])
				if v, ok := e.Get(c.want[i]); !ok || !holds(v, c.want[i+1]) {
					t.Errorf("valor errado em %s", c.want[i])
				}
			}
			if !slices.Equal(e.Keys(), keys) {
				t.Errorf("chaves = %q", e.Keys())
			}
			if _, ok := e.Get("AUSENTE"); ok {
				t.Error("achou chave que não há")
			}
			if _, ok := e.Get(""); ok {
				t.Error("achou a chave vazia")
			}
		})
	}
}

func TestEnvInvalid(t *testing.T) {
	const s = sentinel
	for _, c := range []struct {
		name, text string
		line       int
	}{
		{"sem igual", "A=1\n\n" + s + "\n", 3},
		{"sem chave", "=" + s, 1},
		{"chave com número na frente", "1A=" + s, 1},
		{"chave com hífen", "A-B=" + s, 1},
		{"branco antes do igual", "A =" + s, 1},
		{"branco depois do igual", "A= " + s, 1},
		{"export sem chave", "export " + s, 1},
		{"BOM fora do começo", "A=1\n\xef\xbb\xbfB=" + s, 2},
		{"NUL solto", "\x00" + s, 1},
		{"texto depois do valor", "A=1 " + s, 1},
		{"texto depois das aspas", `A="1"` + s, 1},
		{"cerquilha colada nas aspas", `A="1"#` + s, 1},
		{"aspas duplas sem fim", "A=1\r\nB=\"" + s + "\n\n", 2},
		{"aspas duplas com o fim escapado", `A="` + s + `\"`, 1},
		{"aspas simples sem fim", "A='" + s, 1},
		{"aspas simples em duas linhas", "A='" + s + "\n'\n", 1},
		{"repetida depois de várias linhas", "A=\"1\r\n2\r3\n4\"\nB=2\nexport A=" + s, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, err := seal.ParseEnv(secret(c.text))
			wantErr(t, err, fmt.Sprintf("linha %d:", c.line))
			if len(e.Keys()) != 0 || len(e.Bytes().Reveal()) != 0 {
				t.Error("devolveu linhas junto do erro")
			}
		})
	}
}

// Set muda só o valor: o resto da linha e as outras linhas ficam.
func TestEnvSet(t *testing.T) {
	for _, c := range []struct{ name, text, value, want string }{
		{"exemplo do cartão", "A=1 # um", "x y", `A="x y" # um`},
		{"arquivo vazio", "", "1", "A=1\n"},
		{"chave nova", "B=2\n", "1", "B=2\nA=1\n"},
		{"chave nova sem quebra final", "B=2", "1", "B=2\nA=1\n"},
		{"chave nova em CRLF", "B=2\r\nC=3", "1", "B=2\r\nC=3\r\nA=1\r\n"},
		{"chave nova depois do comentário", "# fim", "1", "# fim\nA=1\n"},
		{"export, comentário e CRLF", "#\xff\r\n export\t A='x'\t#  'c'\r\nB=\"2\"\r\n", "y", "#\xff\r\n export\t A=y\t#  'c'\r\nB=\"2\"\r\n"},
		{"valor vazio com comentário", "A= # um\n", "1", "A=1 # um\n"},
		{"para o vazio", "A=1 # um\n", "", "A= # um\n"},
		{"de várias linhas para uma", "A=\"1\n2\" # c\nB=2", "3", "A=3 # c\nB=2"},
		{"mesmo valor simples", "A=\"1\"\n", "1", "A=\"1\"\n"},
		{"mesmo valor que cada um lê de um jeito", "A=a#b\n", "a#b", "A=\"a#b\"\n"},
		{"BOM", "\xef\xbb\xbfA=1", "2", "\xef\xbb\xbfA=2"},
		{"quebra no fim e comentário", "A=1 # c\nB=2\n", "x\n", "A=\"x\n\"\n # c\nB=2\n"},
		{"quebra no fim e brancos", "A=1  \r\nB=2\r\n", "x\n", "A=\"x\n\"\r\n  \r\nB=2\r\n"},
		{"quebra no fim, comentário na última linha", "B=2\r\nA=1 # c", "x\n", "B=2\r\nA=\"x\n\"\r\n # c"},
		{"quebra no fim sem comentário", "A=1\n", "x\n", "A=\"x\n\"\n"},
		{"igual e aspas no comentário", "A=\"1 2\" # x=\"\n", "3", "A=\"3\" # x=\"\n"},
		{"mesmo valor, igual e aspas no comentário", "A=3 # x=\"\n", "3", "A=\"3\" # x=\"\n"},
		{"igual e aspas no comentário, com cifrão", "A=\"1 2\" # x=\"\n", "$", "A=\"\\$\" # x=\"\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := parseEnv(t, c.text)
			got, err := e.Set("A", secret(c.value))
			if err != nil {
				t.Fatal(err)
			}
			if !holds(got.Bytes(), c.want) {
				t.Error("bytes errados depois do Set")
			}
			if v, ok := got.Get("A"); !ok || !holds(v, c.value) {
				t.Error("o Get não vê o valor novo")
			}
			if !holds(e.Bytes(), c.text) {
				t.Error("o Set mudou o Env de origem")
			}
		})
	}
}

func TestEnvSetRefused(t *testing.T) {
	e := parseEnv(t, "A=1\n")
	for _, c := range []struct{ name, key, value, want string }{
		{"chave vazia", "", sentinel, "nome de chave"},
		{"chave com igual", "A=B", sentinel, "nome de chave"},
		{"chave com quebra", "A\nB", sentinel, "nome de chave"},
		{"chave com número na frente", "1A", sentinel, "nome de chave"},
		{"NUL", "A", sentinel + "\x00", "A: "},
		{"CR", "A", sentinel + "\r\n", "A: "},
		{"crase com aspas simples", "A", sentinel + "'`id`", "A: "},
		{"última linha só de barras", "A", sentinel + "\n\\\\", "A: "},
		{"grande demais", "A", strings.Repeat("a", 256<<10), "limite"},
		{"crase com quebra de linha", "A", sentinel + "\n`id`", "A: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := e.Set(c.key, secret(c.value))
			wantErr(t, err, c.want)
			if len(got.Keys()) != 0 {
				t.Error("devolveu linhas junto do erro")
			}
		})
	}
}

func TestMergeEnv(t *testing.T) {
	const dst = "# topo\nexport A='velho' # a\nMAIL=meu\nSO_MEU=1\nIGUAL=\"x\"\nHASH=a#b\nREF=x"
	const src = "HASH=\"a#b\"\nIGUAL=x\nexport\tNOVA='n' # do cofre\nREF=\"${A}\"\nA=\"l1\nl2\"\nMAIL=outro\nFORA=1\nPAR=\"x\n${A}\"\n"
	const want = "# topo\nexport A=\"l1\nl2\" # a\nMAIL=meu\nSO_MEU=1\nIGUAL=\"x\"\nHASH=\"a#b\"\nREF=\"${A}\"\nexport\tNOVA='n'\nPAR=\"x\n${A}\"\n"
	d, s := parseEnv(t, dst), parseEnv(t, src)
	got, err := seal.MergeEnv(d, s, []string{"MAIL", "FORA", "AUSENTE"})
	if err != nil {
		t.Fatal(err)
	}
	if !holds(got.Bytes(), want) {
		t.Fatal("bytes errados depois da junção")
	}
	again, err := seal.MergeEnv(got, s, []string{"MAIL", "FORA"})
	if err != nil || !holds(again.Bytes(), want) {
		t.Error("a segunda junção mudou o arquivo")
	}
	if !holds(d.Bytes(), dst) || !holds(s.Bytes(), src) {
		t.Error("a junção mudou a origem")
	}
	same, err := seal.MergeEnv(d, seal.Env{}, nil)
	if err != nil || !holds(same.Bytes(), dst) {
		t.Error("juntar nada mudou o arquivo")
	}
}

// O fmt imprime campo não exportado por reflexão: as linhas não podem sair.
func TestEnvMasked(t *testing.T) {
	e := parseEnv(t, "# "+sentinel+"\nA="+sentinel+" # "+sentinel+"\n")
	for _, v := range []any{e, &e} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			out := fmt.Sprintf(verb, v)
			for _, leak := range []string{sentinel, fmt.Sprintf("%x", sentinel), strings.Trim(fmt.Sprintf("%d", []byte(sentinel)), "[]")} {
				if strings.Contains(out, leak) {
					t.Errorf("%s mostra o valor", verb)
				}
			}
		}
	}
}

func FuzzEnv(f *testing.F) {
	for _, s := range []string{"", "A=1", "\xef\xbb\xbfexport \t A='x' # c\r\nB=\"1\n2\\\"\"\r", "A=\"\x00\xff\"\n#\x00", "A=\"x", "A=a#b\n\nB= # c"} {
		for _, v := range []string{"", "x y", "it's $a", "l1\nl2\"", "\\", "a`b", "x=\"y", "a\n", "a\n\\", "\n\""} {
			f.Add([]byte(s), []byte(v))
		}
	}
	f.Fuzz(func(t *testing.T, text, value []byte) {
		e, err := seal.ParseEnv(domain.NewSecret(text))
		if err != nil {
			return
		}
		if !bytes.Equal(e.Bytes().Reveal(), text) {
			t.Fatal("a ida e volta mudou bytes")
		}
		if inert, err := e.Inert(); err == nil {
			for _, k := range e.Keys() {
				a, _ := e.Get(k)
				if b, ok := inert.Get(k); !ok || !bytes.Equal(a.Reveal(), b.Reveal()) {
					t.Fatal("o Inert mudou um valor")
				}
			}
			if again, err := inert.Inert(); err != nil || !bytes.Equal(again.Bytes().Reveal(), inert.Bytes().Reveal()) {
				t.Fatal("o Inert deixou valor ativo")
			}
		}
		for _, key := range append(e.Keys(), "NOVA_CHAVE") {
			set, err := e.Set(key, domain.NewSecret(value))
			if err != nil {
				return
			}
			back, err := seal.ParseEnv(set.Bytes())
			if err != nil {
				t.Fatal("o Set gravou um arquivo que o leitor recusa")
			}
			if v, ok := back.Get(key); !ok || !bytes.Equal(v.Reveal(), value) {
				t.Fatal("o valor gravado é lido de outro jeito")
			}
			for _, k := range e.Keys() {
				a, _ := e.Get(k)
				if b, ok := back.Get(k); k != key && (!ok || !bytes.Equal(a.Reveal(), b.Reveal())) {
					t.Fatal("o Set mudou outra chave")
				}
			}
		}
		for _, tail := range []string{"", "  ", " # um", " # x=\"", " # \"x\""} {
			set, err := parseEnv(t, "KEY=1"+tail+"\nB=2\n").Set("KEY", domain.NewSecret(value))
			for version, read := range phpReaders() {
				if err != nil {
					break
				}
				if got, ok := read(string(set.Bytes().Reveal())); !ok || got["KEY"] != string(value) || got["B"] != "2" {
					t.Fatalf("o phpdotenv %s lê outro valor", version)
				}
			}
		}
	})
}
