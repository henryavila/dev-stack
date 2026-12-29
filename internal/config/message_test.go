package config_test

import (
	"fmt"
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

// Cada faixa de controle de direção do texto sai escapada no erro de TOML.
func TestLoadTOMLErrorBidi(t *testing.T) {
	for _, r := range "\u061c\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069" {
		key := fmt.Sprintf("\"a\\u%04x\" = 1\n", r)
		_, got := load(head + key + key)
		want := fmt.Sprintf(`a\u%04x is already defined`, r)
		if len(got) != 1 || !strings.Contains(got[0].Message, want) || !tame(got[0].Message) {
			t.Errorf("U+%04X: problemas = %#v, quero %q", r, got, want)
		}
	}
}

// O valor citado do devstack.toml é cortado em 100 bytes, sem partir um
// caractere; o motivo sai inteiro.
func TestLoadCitaCortado(t *testing.T) {
	long := strings.Repeat("a", 5000)
	nines := strings.Repeat("9", 5000)
	accented := "a" + strings.Repeat("é", 2500)
	site := func(key, value string) string {
		lines := map[string]string{"domain": `"a.test"`, "root": `"."`, "template": `"static"`}
		lines[key] = value
		out := minimal + "[sites.a]\n"
		for k, v := range lines {
			out += k + " = " + v + "\n"
		}
		return out
	}
	q := func(v string) string { return `"` + v + `"` }
	redis := minimal + "[services.redis]\nmin = "
	for name, c := range map[string]struct{ text, reason string }{
		"apt":            {"apt = [" + q(long+" ") + "]\n" + minimal, "não é um nome de pacote"},
		"acentos":        {"apt = [" + q(accented) + "]\n" + minimal, "não é um nome de pacote"},
		"project.id":     {"schema = 1\n[project]\nid = " + q(long), "não casa com"},
		"devstack":       {minimal + "devstack = " + q(long), "não é um número de até 9 dígitos; fixe a versão no TOML"},
		"node":           {minimal + "[runtimes]\nnode = " + q(">="+long), "fixe a versão no TOML"},
		"min":            {redis + q(long), "não é um número de até 9 dígitos"},
		"max":            {redis + "\"7\"\nmax = " + q(nines), "não é um número de até 9 dígitos"},
		"aspas no valor": {redis + q(long+`\"`+long), "não é um número de até 9 dígitos"},
		"start":          {redis + "\"7\"\nstart = " + q(long), "só aceita boot"},
		"domain":         {site("domain", q(long)), `\.test$`},
		"alias":          {site("aliases", "["+q(long)+"]"), `\.test$`},
		"template":       {site("template", q(long)), "só aceita static"},
		"https":          {site("https", q(long)), "só aceita redirect, both ou off"},
		"root absoluto":  {site("root", q("/"+long)), "tem de ser relativo à pasta do projeto"},
		"root fora":      {site("root", q("../"+long)), "sai do projeto"},
		"root controle":  {site("root", q(long+`\n`)), "tem caractere de controle"},
		"root recusado":  {site("root", q(long+";")), "tem caractere que não vale aqui: nenhum de " + ";{}$\"'\\#`"},
		"disable":        {minimal + "[profiles.dev]\ndisable = [" + q(long) + "]\n", "não é uma seção; são: apt, runtimes"},
	} {
		_, got := load(c.text)
		if len(got) != 1 || !tame(got[0].Message) {
			t.Errorf("%s: problemas = %.2000v", name, got)
			continue
		}
		m := got[0].Message
		if len(m) > 600 || !strings.Contains(m, `..."`) || !strings.Contains(m, c.reason) || strings.Contains(m, `\xc3`) {
			t.Errorf("%s: %d bytes: %.700q", name, len(m), m)
		}
	}
	// O aviso da fonte que diverge, ou que não se lê, também cita o TOML cortado.
	text := minimal + "[runtimes]\nnode = \">=22" + strings.Repeat(" ", 5000) + "<23\"\n"
	for _, nvmrc := range []string{"20\n", "latest\n"} {
		_, got := loadFiles(text, "", map[string][]byte{".nvmrc": []byte(nvmrc)})
		if len(got) != 1 || len(got[0].Message) > 600 || !strings.Contains(got[0].Message, `..." `) {
			t.Errorf("%q: aviso = %.700v", nvmrc, got)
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
