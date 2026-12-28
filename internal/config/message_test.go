package config_test

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// tame diz se a mensagem pode ir para o terminal: UTF-8, sem controle e sem
// inversão de texto.
func tame(message string) bool {
	return utf8.ValidString(message) && !strings.ContainsFunc(message, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	})
}

// O erro de TOML do devstack.toml sai como a biblioteca escreve, inteiro; só o
// controle e a inversão de texto saem escapados.
func TestLoadTOMLErrorText(t *testing.T) {
	long := strings.Repeat("a", 150)
	for name, c := range map[string]struct{ text, want string }{
		"aspas no motivo": {head + "x = \"\"\"a\n", `TOML inválido: multiline basic string not terminated by """`},
		"chave longa":     {head + long + " = 1\n" + long + " = 2\n", long + " is already defined"},
		"inversão":        {head + "\"a\\u202eb\" = 1\n\"a\\u202eb\" = 2\n", `a\u202eb is already defined`},
	} {
		_, got := load(c.text)
		if len(got) != 1 || !strings.Contains(got[0].Message, c.want) || !tame(got[0].Message) {
			t.Errorf("%s: problemas = %#v, quero %q", name, got, c.want)
		}
	}
}

// Os perfis listados saem escapados.
func TestLoadProfileNames(t *testing.T) {
	text := minimal + "[profiles.\"a\\u001b[2J\"]\n[profiles.\"b\\u202e\"]\n[profiles.dev]\n"
	_, got := loadFiles(text, "outro", nil)
	if len(got) != 1 || !tame(got[0].Message) {
		t.Fatalf("problemas = %#v", got)
	}
	cites(t, got[0], file, false, `existem: "a\x1b[2J", "b\u202e", dev`)
}

// A mensagem de uma fonte diz o que falta, sem valor ou tipo do Go.
func TestLoadSourceMessages(t *testing.T) {
	cut := strings.Repeat("a", 99) + "é"
	for name, c := range map[string]struct{ file, data, want string }{
		"tabela sem version": {"mise.toml", "[tools]\nnode = {x = \"1\"}\n", "não tem version"},
		"tools texto":        {"mise.toml", "tools = 'abc'\n", "tools tem de ser uma tabela"},
		"tools lista":        {"mise.toml", "[[tools]]\n", "tools tem de ser uma tabela"},
		"package.json lista": {"package.json", "[1]", "o topo do arquivo tem de ser um objeto"},
		"faixa cortada":      {".nvmrc", cut, `a"...`},
		"valor cortado":      {".nvmrc", cut + "\n1\n", `a..."`},
	} {
		_, got := loadFiles(minimal, "", map[string][]byte{c.file: []byte(c.data)})
		if len(got) != 1 || !tame(got[0].Message) {
			t.Fatalf("%s: problemas = %#v", name, got)
		}
		cites(t, got[0], c.file, false, c.want)
		for _, leak := range []string{"<nil>", "map[", "interface", "Go value", "struct", `\xc3`} {
			if strings.Contains(got[0].Message, leak) {
				t.Errorf("%s: mensagem %q traz %q", name, got[0].Message, leak)
			}
		}
	}
}

// A linha de node sem versão no .tool-versions não é uma segunda versão.
func TestLoadToolVersionsBare(t *testing.T) {
	for _, data := range []string{"node 22\nnodejs\n", "nodejs\nnode 22\n"} {
		p, got := loadFiles(minimal, "", map[string][]byte{".tool-versions": []byte(data)})
		if len(got) != 0 || node(p).Resource.Spec["min"] != "22" {
			t.Errorf("%q: pedido = %+v, problemas = %+v", data, node(p), got)
		}
	}
}
