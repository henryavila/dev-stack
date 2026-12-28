package seal_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// nodeRead lê como o dotenv 16 do Node: a expressão regular do lib/main.js.
func nodeRead(text string) map[string]string {
	line := regexp.MustCompile("(?m)^\\s*(?:export\\s+)?([\\w.-]+)(?:\\s*=\\s*?|:\\s+?)(\\s*'(?:\\\\'|[^'])*'|\\s*\"(?:\\\\\"|[^\"])*\"|\\s*`(?:\\\\`|[^`])*`|[^#\\r\\n]+)?\\s*(?:#.*)?$")
	out := map[string]string{}
	for _, m := range line.FindAllStringSubmatch(unixBreaks(text), -1) {
		v := strings.TrimSpace(m[2])
		quoted := strings.HasPrefix(v, `"`)
		if n := len(v); n > 1 && strings.ContainsAny(v[:1], "\"'`") && v[0] == v[n-1] {
			v = v[1 : n-1]
		}
		if quoted {
			v = strings.ReplaceAll(strings.ReplaceAll(v, `\n`, "\n"), `\r`, "\r")
		}
		out[m[1]] = v
	}
	return out
}

func unixBreaks(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// phpReaders são os dois jeitos de o vlucas/phpdotenv 5 juntar linhas: o da
// 5.6.2 e o da 5.8.1. A 5.7.0 conta as aspas como a primeira e olha o # como a
// segunda.
func phpReaders() map[string]func(string) (map[string]string, bool) {
	return map[string]func(string) (map[string]string, bool){
		"5.6.2": func(s string) (map[string]string, bool) { return phpRead(s, true, false) },
		"5.7.0": func(s string) (map[string]string, bool) { return phpRead(s, true, true) },
		"5.8.1": func(s string) (map[string]string, bool) { return phpRead(s, false, true) },
	}
}

// phpRead porta o Lines.php e o autômato do EntryParser.php. oldCount conta só
// a aspa que tem um caractere antes; hashFirst não abre valor depois de um #.
// ok é falso onde ele recusa o arquivo e onde trocaria um ${NOME}.
func phpRead(text string, oldCount, hashFirst bool) (map[string]string, bool) {
	quotes := func(l string) int {
		if oldCount && l == `"` {
			return 1
		}
		n, last := 0, byte(0)
		for i, c := range []byte(strings.ReplaceAll(l, `\\`, "")) {
			if c == '"' && last != '\\' && (i > 0 || !oldCount) {
				n++
			}
			last = c
		}
		return n
	}
	var entries, buffer []string
	for _, l := range strings.Split(unixBreaks(text), "\n") {
		if buffer != nil {
			buffer = append(buffer, l)
			if quotes(l) == 0 {
				continue
			}
			l, buffer = strings.Join(buffer, "\n"), nil
		} else if pos, hash := strings.Index(l, `="`), strings.Index(l, "#"); pos >= 0 && (!hashFirst || hash < 0 || hash > pos) && quotes(l) < 2 {
			buffer = []string{l}
			continue
		}
		if s := strings.Trim(l, " \t\n\x00\v"); s != "" && s[0] != '#' {
			entries = append(entries, l)
		}
	}
	if buffer != nil && !oldCount { // a antiga perde estas linhas calada
		return nil, false
	}
	out := map[string]string{}
	for _, e := range entries {
		k, v, found := strings.Cut(e, "=")
		v, ok := phpValue(strings.Trim(v, " \n\r\t\x00\v"))
		if !found || !ok {
			return nil, false
		}
		out[strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(k), "export "))] = v
	}
	return out, true
}

func phpValue(v string) (string, bool) {
	const start, bare, single, double, escape, blank = 0, 1, 2, 3, 4, 5
	state, out := start, ""
	for i, c := range []byte(v) {
		space := strings.IndexByte(" \t\n\r\v\f", c) >= 0
		switch {
		case state == single && c == '\'', state == double && c == '"', state == bare && space:
			state = blank
		case state == double && c == '\\':
			state = escape
		case state == escape:
			at := strings.IndexByte("\"\\$fnrtv", c)
			if at < 0 {
				return "", false
			}
			out, state = out+"\"\\$\f\n\r\t\v"[at:at+1], double
		case state == start && c == '\'':
			state = single
		case state == start && c == '"':
			state = double
		case state != single && state != double && c == '#':
			return out, true
		case state == blank && !space:
			return "", false
		case state == blank:
		case state != single && strings.HasPrefix(v[i:], "${"):
			return "", false
		default:
			out += string([]byte{c})
			if state == start {
				state = bare
			}
		}
	}
	return out, state != single && state != double && state != escape
}

// bashRead lê com o bash de verdade: set -a; . arquivo.
func bashRead(t *testing.T, text string) map[string]string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bash, "--norc", "--noprofile", "-c", `set -a; . "$1"; printf '%s\0' "$KEY" "$B"`, "bash", file)
	cmd.Env = []string{"PATH=" + t.TempDir()} // nada que o arquivo chame existe
	out, err := cmd.Output()
	parts := strings.Split(string(out), "\x00")
	if err != nil || len(parts) != 3 {
		t.Fatal("o bash não leu o arquivo")
	}
	return map[string]string{"KEY": parts[0], "B": parts[1]}
}

// O valor que o Set grava, na forma escolhida, lido por cada consumidor. all
// falso é a forma que o dotenv do Node lê com as barras a mais.
func TestSetReadByConsumers(t *testing.T) {
	for _, c := range []struct {
		name, value, form string
		all               bool
	}{
		{"simples", "aZ09_./:@%+,=-", "aZ09_./:@%+,=-", true},
		{"vazio", "", "", true},
		{"espaço", " x  y ", `" x  y "`, true},
		{"tabulação", "x\ty", "\"x\ty\"", true},
		{"acento", "ação", `"ação"`, true},
		{"til", "~/x", `"~/x"`, true},
		{"cerquilha colada", "a#b", `"a#b"`, true},
		{"cerquilha", "a #b", `"a #b"`, true},
		{"exclamação", "a!b!!", `"a!b!!"`, true},
		{"operadores do shell", "a;b&c|d>(e)*?", `"a;b&c|d>(e)*?"`, true},
		{"aspas simples", "it's", `"it's"`, true},
		{"várias linhas", "l1\n\n# l'3\nB=9\n", "\"l1\n\n# l'3\nB=9\n\"", true},
		{"cifrão", "a$b$$", `'a$b$$'`, true},
		{"cifrão com chaves", "${B}", `'${B}'`, true},
		{"comando do shell", "$(id)", `'$(id)'`, true},
		{"crase", "a`id`", "'a`id`'", true},
		{"barra invertida", `a\nb\\c`, `'a\nb\\c'`, true},
		{"barra invertida no fim", `a\`, `'a\'`, true},
		{"aspas duplas", `{"a":"b #c"}`, `'{"a":"b #c"}'`, true},
		{"igual e aspas em par", `a="b"`, `'a="b"'`, true},
		{"igual e aspas sem par", `a="b`, `"a=\"b"`, false},
		{"igual e aspas, a segunda escapada", `a="b\"`, `"a=\"b\\\""`, false},
		{"aspas simples e duplas", `'"`, `"'\""`, false},
		{"aspas simples e cifrão", `'$B${B}`, `"'\$B\${B}"`, false},
		{"aspas simples e barra", `'\n\`, `"'\\n\\"`, false},
		{"várias linhas e aspas duplas", "{\n\"a\"\n}", "\"{\n\\\"a\\\"\n}\"", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			for i, line := range []string{"KEY=1", "export KEY='x' # um", "KEY=\"1\n2\" # it's \"b\"", "KEY=\"1\"  "} {
				e, err := parseEnv(t, line+"\nB=2\n").Set("KEY", secret(c.value))
				if err != nil {
					t.Fatal(err)
				}
				text := string(e.Bytes().Reveal())
				if i == 0 && !strings.HasPrefix(text, "KEY="+c.form+"\n") {
					t.Fatal("gravou outra forma")
				}
				want := map[string]string{"KEY": c.value, "B": "2"}
				same := func(got map[string]string) bool {
					return got["KEY"] == want["KEY"] && got["B"] == want["B"]
				}
				if !same(bashRead(t, text)) {
					t.Error("o bash lê outro valor")
				}
				for version, read := range phpReaders() {
					if php, ok := read(text); !ok || !same(php) {
						t.Errorf("o phpdotenv %s lê outro valor", version)
					}
				}
				// As aspas de um comentário podem deixar caber a forma que ele lê.
				if node := same(nodeRead(text)); node != c.all && (i == 0 || c.all) {
					t.Errorf("o dotenv do Node lê igual: esperado %v", c.all)
				}
			}
		})
	}
}

// Os leitores de referência acusam as formas que o Set evita.
func TestConsumersDisagree(t *testing.T) {
	for _, c := range []struct {
		name, text, value string
		readers           []string
	}{
		{"cerquilha sem aspas", "KEY=a#b\nB=2\n", "a#b", []string{"bash"}},
		{"crase em aspas duplas", "KEY=\"a`id`\"\nB=2\n", "a`id`", []string{"php", "php antigo", "node"}},
		{"aspas simples em duas linhas", "KEY='a\nb'\nB=2\n", "a\nb", []string{"bash", "node"}},
		{"igual e aspas em aspas simples", "KEY='a=\"b'\nB=2\n", `a="b`, []string{"bash", "node"}},
		{"quebra escapada", "KEY=\"a\\nb\"\nB=2\n", "a\nb", []string{"php", "php antigo", "node"}},
		{"comentário depois da aspa que abre a linha", "KEY=\"a\n\" # c\nB=2\n", "a\n", []string{"bash", "php", "node"}},
		{"última linha só de barras", "KEY=\"a\n\\\\\"\nB=2\n", "a\n\\", []string{"bash", "php"}},
		{"igual e aspas no comentário", "KEY=1 # x=\"\nB=2\n", "1", []string{"bash", "php", "node"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			php, _ := phpRead(c.text, false, true)
			old, _ := phpRead(c.text, true, false)
			var got []string
			for _, r := range []struct {
				name string
				read map[string]string
			}{{"bash", bashRead(t, c.text)}, {"php", php}, {"php antigo", old}, {"node", nodeRead(c.text)}} {
				if r.read["KEY"] == c.value && r.read["B"] == "2" {
					got = append(got, r.name)
				}
			}
			if !slices.Equal(got, c.readers) {
				t.Errorf("leem igual: %v; esperado %v", got, c.readers)
			}
		})
	}
}
