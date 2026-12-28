package linux

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/henryavila/dev-stack/internal/host"
)

func TestClean(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"vazio", " \n\t\r\n", ""},
		{"linhas", "W: um\r\n\nE:\tdois\n", "W: um | E: dois"},
		{"cor", "\x1b[1;31mE:\x1b[0m erro", "E: erro"},
		{"controle", "a\x00\x07\x1b]0;t\x07b\u009b\u007f", "a]0;tb"},
		{"direcao", "a\u202eb\u2066c\u200bd\u2028e", "abcde"},
		{"utf8_quebrado", "a\xffb", "a?b"},
	}
	for _, c := range cases {
		if got := clean(c.in); got != c.want {
			t.Errorf("%s: clean = %q, quer %q", c.name, got, c.want)
		}
	}
	got := clean(strings.Repeat("ç", 9000) + "\nE: o motivo")
	if n := utf8.RuneCountInString(got); n != maxOutput+1 || !strings.HasSuffix(got, "E: o motivo") {
		t.Errorf("%d caracteres, terminando em %q", n, got[len(got)-12:])
	}
}

func TestFailure(t *testing.T) {
	c := root(queryLimit, "ss")
	if err := failure("x", c, host.Result{Stderr: []byte("aviso")}, nil); err != nil {
		t.Errorf("código 0: %v", err)
	}
	// O sudo que não roda o comando traz o código, o stderr e o erro.
	base := errors.New("o comando de root não rodou")
	err := failure("x", c, host.Result{Code: 127, Stderr: []byte("env: 'ss': No such file\n")}, base)
	checkErr(t, err, "x: o comando de root não rodou: env: 'ss': No such file")
	if !errors.Is(err, base) {
		t.Errorf("erro = %v, sem a causa", err)
	}
	// Sem stderr, vale o stdout.
	checkErr(t, failure("x", c, host.Result{Code: 3, Stdout: []byte("motivo")}, nil), "x: código 3: motivo")
}
