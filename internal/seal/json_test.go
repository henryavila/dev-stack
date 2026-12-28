package seal_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

func TestMergeJSON(t *testing.T) {
	const basic = `{"h":{"u":"a","n":12345678901234567890.10}}`
	const basicOut = "{\n    \"h\": {\n      \"u\": \"a\",\n      \"n\": 12345678901234567890.10\n    }\n  }"
	for _, c := range []struct{ name, doc, value, want string }{
		{"destino vazio", "", basic, "{\n  \"k\": " + basicOut + "\n}\n"},
		{"destino só com brancos", " \r\n", `1`, "{\n  \"k\": 1\n}\n"},
		{"objeto vazio", "{}", `[]`, "{\n  \"k\": []\n}"},
		{"troca no lugar, na ordem", `{"z":1,"k":{"velho":1},"a":2}` + "\n", basic, "{\n  \"z\": 1,\n  \"k\": " + basicOut + ",\n  \"a\": 2\n}\n"},
		{"nova no fim", `{"z":1}`, `null`, "{\n  \"z\": 1,\n  \"k\": null\n}"},
		{"número e escape ficam", `{"n":100000000000000000001,"f":1.0E+2,"k":1,"s":"\u00e7\/<\ud83d\ude00"}`, `"\u0041"`, "{\n  \"n\": 100000000000000000001,\n  \"f\": 1.0E+2,\n  \"k\": \"\\u0041\",\n  \"s\": \"\\u00e7\\/<\\ud83d\\ude00\"\n}"},
		{"maiúscula é outra chave", `{"K":1}`, `2`, "{\n  \"K\": 1,\n  \"k\": 2\n}"},
		{"nome escapado é a mesma chave", `{"\u006b":1}`, `2`, "{\n  \"\\u006b\": 2\n}"},
		{"mesmo valor não muda um byte", "{ \"a\":\t1,\r\n\"k\" : [ 1 ] }\r\n", ` [1]`, "{ \"a\":\t1,\r\n\"k\" : [ 1 ] }\r\n"},
		{"a mesma chave mais fundo fica", `{"a":{"k":1}}`, `2`, "{\n  \"a\": {\n    \"k\": 1\n  },\n  \"k\": 2\n}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := seal.MergeJSON(secret(c.doc), "k", secret(c.value))
			if err != nil {
				t.Fatal(err)
			}
			if !holds(got, c.want) {
				t.Fatal("documento errado")
			}
			again, err := seal.MergeJSON(got, "k", secret(c.value))
			if err != nil || !holds(again, c.want) {
				t.Error("a segunda vez mudou o documento")
			}
		})
	}
}

func TestSubtreeJSON(t *testing.T) {
	for _, c := range []struct {
		name, doc, want string
		found           bool
	}{
		{"vazio", "", "", false},
		{"ausente", `{"K":1,"a":{"k":1}}`, "", false},
		{"nulo existe", `{"k":null}`, "null", true},
		{"sem os brancos, o resto igual", "{\"k\" : {\n\t\"b\": [1.0, 100000000000000000001],\r\n \"a\": \"\\u00e7 \\/ x\" } }", `{"b":[1.0,100000000000000000001],"a":"\u00e7 \/ x"}`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, found, err := seal.SubtreeJSON(secret(c.doc), "k")
			if err != nil {
				t.Fatal(err)
			}
			if found != c.found || !holds(got, c.want) {
				t.Error("subárvore errada")
			}
		})
	}
}

func TestJSONRefused(t *testing.T) {
	const s = `"` + sentinel + `"`
	for _, c := range []struct{ name, doc, value, want string }{
		{"lista", `[` + s + `]`, "1", "objeto JSON"},
		{"texto", s, "1", "objeto JSON"},
		{"nulo", `null`, "1", "objeto JSON"},
		{"cortado", `{"a":` + s, "1", "objeto JSON"},
		{"vírgula sobrando", `{"a":` + s + `,}`, "1", "objeto JSON"},
		{"comentário", `{"a":` + s + `} // x`, "1", "objeto JSON"},
		{"dois objetos", `{"a":` + s + `}{}`, "1", "objeto JSON"},
		{"chave repetida", `{"k":1,"k":` + s + `}`, "1", "objeto JSON"},
		{"chave repetida com escape", `{"k":1,"\u006b":` + s + `}`, "1", "objeto JSON"},
		{"chave repetida mais fundo", `{"a":{"b":1,"b":` + s + `}}`, "1", "objeto JSON"},
		{"UTF-8 inválido", "{\"a\":\"" + sentinel + "\xff\"}", "1", "objeto JSON"},
		{"valor vazio", `{}`, "", "valor"},
		{"valor cortado", `{}`, `{"a":` + s, "valor"},
		{"valor que fecha o objeto", `{}`, `1,"x":` + s, "valor"},
		{"valor com chave repetida", `{}`, `{"a":1,"a":` + s + `}`, "valor"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := seal.MergeJSON(secret(c.doc), "k", secret(c.value))
			wantErr(t, err, c.want)
			if len(got.Reveal()) != 0 {
				t.Error("devolveu documento junto do erro")
			}
			if c.want == "valor" {
				return
			}
			_, _, err = seal.SubtreeJSON(secret(c.doc), "k")
			wantErr(t, err, c.want)
		})
	}
	_, err := seal.MergeJSON(secret(`{}`), "\xff", secret("1"))
	wantErr(t, err, "nome")
}

// Compact e Indent mudam o slice no lugar: nem o Secret nem os bytes de quem
// chamou podem mudar.
func TestJSONKeepsCallerBytes(t *testing.T) {
	const docText, valueText = "{ \"a\" : 1 , \"k\" : [ 1 , 2 ] }\n", " { \"b\" : [ 3 , 4 ] } "
	docBytes, valueBytes := []byte(docText), []byte(valueText)
	doc, value := domain.NewSecret(docBytes), domain.NewSecret(valueBytes)
	if _, _, err := seal.SubtreeJSON(doc, "k"); err != nil {
		t.Fatal(err)
	}
	if !holds(doc, docText) {
		t.Error("o SubtreeJSON mudou o documento de quem chamou")
	}
	if _, err := seal.MergeJSON(doc, "k", value); err != nil {
		t.Fatal(err)
	}
	if !holds(doc, docText) || string(docBytes) != docText {
		t.Error("o MergeJSON mudou o documento de quem chamou")
	}
	if !holds(value, valueText) || string(valueBytes) != valueText {
		t.Error("o MergeJSON mudou o valor de quem chamou")
	}
}

// O erro do jsontext cita o nome da chave: nem ele nem o texto dele saem.
func TestJSONErrorsAreFixed(t *testing.T) {
	const docError = "json: o documento não é um objeto JSON válido, sem chave repetida"
	const valueError = "json: o nome da chave ou o valor não é JSON válido, sem chave repetida"
	const twice = `{"` + sentinel + `":1,"` + sentinel + `":2}`
	check := func(name string, err error, want string) {
		t.Helper()
		if err == nil || err.Error() != want || errors.Unwrap(err) != nil {
			t.Errorf("%s: o erro não é o texto fixo", name)
		}
	}
	for name, bad := range map[string]string{
		"repetida": twice, "repetida no fundo": `{"a":` + twice + `}`, "cortado": `{"` + sentinel + `":`,
		"letra solta": `{"` + sentinel + `":x}`, "fundo demais": `{"a":` + strings.Repeat("[", 10001) + strings.Repeat("]", 10001) + `}`,
	} {
		_, _, err := seal.SubtreeJSON(secret(bad), "k")
		check(name+", subárvore", err, docError)
		_, err = seal.MergeJSON(secret(bad), "k", secret("1"))
		check(name+", documento", err, docError)
		_, err = seal.MergeJSON(secret("{}"), "k", secret(bad))
		check(name+", valor", err, valueError)
	}
	_, err := seal.MergeJSON(secret("{}"), sentinel+"\xff", secret("1"))
	check("nome", err, valueError)
	// O valor cabe sozinho, mas dentro do documento passa do fundo que se lê.
	_, err = seal.MergeJSON(secret("{}"), "k", secret(strings.Repeat("[", 10000)+strings.Repeat("]", 10000)))
	check("fundo demais ao juntar", err, "json: não consegui gravar o documento")
}

func TestFingerprint(t *testing.T) {
	// RFC 4231, caso 2.
	const want = "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if got := seal.Fingerprint(secret("Jefe"), secret("what do ya want for nothing?")); got != want {
		t.Fatalf("impressão = %s", got)
	}
	seen := map[string]bool{}
	for _, p := range [][2]string{{"ab", "c"}, {"a", "bc"}, {"abc", ""}, {"", "abc"}, {"c", "ab"}} {
		seen[seal.Fingerprint(secret(p[0]), secret(p[1]))] = true
	}
	if len(seen) != 5 {
		t.Error("pares diferentes com a mesma impressão")
	}
	for _, c := range []struct {
		b    string
		same bool
	}{{want, true}, {want[:63], false}, {want + "0", false}, {"6" + want[1:], false}, {want[:63] + "4", false}, {"", false}} {
		if seal.SameFingerprint(want, c.b) != c.same {
			t.Errorf("comparação com %q: esperado %v", c.b, c.same)
		}
	}
}
