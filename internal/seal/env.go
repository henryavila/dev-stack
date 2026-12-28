package seal

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Env é um .env lido (ADR 0031, item 6). As linhas ficam num closure, como no
// Secret: o fmt imprime por reflexão o campo não exportado. O valor zero é o
// arquivo vazio.
type Env struct{ get func() []envLine }

// envLine é uma atribuição ou, com key vazia, outra linha. head, raw, tail e
// eol são os bytes originais; raw é o valor como está escrito.
type envLine struct{ key, eol, head, raw, tail, value string }

const (
	maxEnv = 256 << 10
	bom    = "\ufeff"
	envKey = `[A-Za-z_][A-Za-z0-9_]*`
	// Grupos: head, key, raw, tail e eol. O # só começa comentário depois de um
	// branco. O CR sozinho termina a linha, como no phpdotenv e no dotenv do Node.
	envSyntax = `^(?:([ \t]*(?:export[ \t]+)?(` + envKey + `)=)` +
		`('[^'\r\n]*'|"(?:[^"\\]|\\(?s:.))*"|[^'" \t\r\n][^ \t\r\n]*|))?` +
		`([ \t]*(?:(?:^|[ \t])#[^\r\n]*)?)(\r\n|\r|\n|\z)`
	// envPlain é o que todos leem igual, com ou sem aspas.
	envPlain = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_./:@%+,=-"
)

// ParseEnv lê b; o erro só diz o número da linha.
func ParseEnv(b domain.Secret) (Env, error) {
	text, syntax := string(b.Reveal()), regexp.MustCompile(envSyntax)
	lines, seen := []envLine(nil), map[string]bool{}
	if len(text) > maxEnv {
		return Env{}, tooBig(".env", maxEnv)
	}
	if rest, ok := strings.CutPrefix(text, bom); ok {
		lines, text = append(lines, envLine{head: bom}), rest
	}
	for n := 1; text != ""; {
		m := syntax.FindStringSubmatch(text)
		if m == nil {
			return Env{}, fmt.Errorf(".env: linha %d: não é CHAVE=valor, as aspas não fecham ou sobra texto depois do valor", n)
		}
		if key := m[2]; key != "" {
			if seen[key] {
				return Env{}, fmt.Errorf(".env: linha %d: chave repetida", n)
			}
			seen[key] = true
		}
		lines = append(lines, envLine{m[2], m[5], m[1], m[3], m[4], readValue(m[3])})
		n += strings.Count(unixBreaks(m[0]), "\n")
		text = text[len(m[0]):]
	}
	return newEnv(lines), nil
}

func newEnv(lines []envLine) Env { return Env{func() []envLine { return lines }} }

func (e Env) lines() []envLine {
	if e.get == nil {
		return nil
	}
	return e.get()
}

func unixBreaks(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// readValue tira as aspas. Sem elas o valor é literal, como no phpdotenv: o
// bash ainda trocaria $, crase, barra e aspas.
func readValue(raw string) string {
	switch {
	case strings.HasPrefix(raw, "'"):
		return raw[1 : len(raw)-1]
	case strings.HasPrefix(raw, `"`):
		unescape := strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\\`, `\`, `\$`, `$`)
		return unescape.Replace(unixBreaks(raw[1 : len(raw)-1]))
	}
	return raw
}

func plain(v string) bool { return strings.Trim(v, envPlain) == "" }

// forms são os jeitos de escrever v que o bash e o phpdotenv leem igual; vem
// antes o que o dotenv do Node, que não desfaz \", \\ e \$, também lê.
func forms(v string) (out []string) {
	if strings.ContainsAny(v, "\x00\r") {
		return nil
	}
	if plain(v) {
		out = append(out, v)
	}
	double := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(v) + `"`
	simple := !strings.ContainsAny(v, "\"$`\\")
	if simple {
		out = append(out, double)
	}
	if !strings.ContainsAny(v, "'\n") {
		out = append(out, "'"+v+"'")
	}
	// Entre aspas duplas o bash executaria a crase, e o phpdotenv recusa \`.
	if !simple && !strings.Contains(v, "`") {
		out = append(out, double)
	}
	return out
}

// whole diz se o phpdotenv lê text como uma entrada só. Ele junta linhas a
// partir de =" com aspas sem par, até em comentário e entre aspas simples; até
// a 5.7.0, não conta a aspa que abre uma linha, a não ser sozinha nela.
func whole(text string) bool {
	open := false
	for i, l := range strings.Split(unixBreaks(text), "\n") {
		s := strings.ReplaceAll(l, `\\`, "")
		n := strings.Count(s, `"`) - strings.Count(s, `\"`)
		if strings.HasPrefix(s, `"`) && l != `"` {
			n--
		}
		open = i == 0 && strings.Contains(l, `="`) && n < 2 || open && n < 1
	}
	return !open
}

// write devolve l com o valor de n na primeira forma que cabe na linha: a que n
// traz, e as outras se ele pode ser reescrito. Se só couber sem o comentário do
// fim, ele vai para uma linha própria.
func (l envLine) write(n envLine, eol string) ([]envLine, error) {
	options := forms(n.value)
	if _, fixed := classify(n.raw); !fixed {
		options = []string{n.raw}
	} else if n.raw != "" {
		options = slices.Insert(options, 0, n.raw)
	}
	l.value = n.value
	for _, l.raw = range options {
		if whole(l.head + l.raw + l.tail) {
			return []envLine{l}, nil
		}
		if whole(l.head+l.raw) && whole(l.tail) {
			rest := envLine{eol: l.eol, tail: l.tail}
			l.tail, l.eol = "", cmp.Or(l.eol, eol)
			return []envLine{l, rest}, nil
		}
	}
	return nil, fmt.Errorf(".env: %s: o valor não tem forma que o bash e o phpdotenv leiam igual", l.key)
}

// Keys são as chaves, na ordem do arquivo.
func (e Env) Keys() []string {
	var out []string
	for _, l := range e.lines() {
		if l.key != "" {
			out = append(out, l.key)
		}
	}
	return out
}

// Get é o valor de key, sem trocar ${NOME}.
func (e Env) Get(key string) (domain.Secret, bool) {
	for _, l := range e.lines() {
		if l.key == key && key != "" {
			return domain.NewSecret([]byte(l.value)), true
		}
	}
	return domain.Secret{}, false
}

// Set devolve outro Env com o valor de key trocado na linha dela, ou no fim.
func (e Env) Set(key string, value domain.Secret) (Env, error) {
	if !regexp.MustCompile(`^` + envKey + `$`).MatchString(key) {
		return Env{}, errors.New(".env: nome de chave inválido")
	}
	return e.put([]envLine{{key: key, head: key + "=", value: string(value.Reveal())}})
}

// put troca o valor das chaves que e tem e põe as outras no fim, com a quebra
// que o arquivo usa. Sem raw, a forma do valor é escolhida.
func (e Env) put(from []envLine) (Env, error) {
	eol, has, lines := "\n", map[string]bool{}, slices.Clone(e.lines())
	for _, l := range lines {
		eol, has[l.key] = cmp.Or(l.eol, eol), true
	}
	change := map[string]envLine{}
	for _, l := range from {
		change[l.key] = l
		if n := len(lines); !has[l.key] {
			if n > 0 {
				lines[n-1].eol = cmp.Or(lines[n-1].eol, eol)
			}
			lines = append(lines, envLine{key: l.key, eol: eol, head: l.head})
		}
	}
	var out []envLine
	for _, l := range lines {
		n, ok := change[l.key]
		if !ok || plain(n.value) && l.value == n.value && whole(l.head+l.raw+l.tail) {
			out = append(out, l)
			continue
		}
		written, err := l.write(n, eol)
		if err != nil {
			return Env{}, err
		}
		out = append(out, written...)
	}
	if len(newEnv(out).text()) > maxEnv {
		return Env{}, tooBig(".env", maxEnv)
	}
	return newEnv(out), nil
}

func (e Env) text() string {
	var out strings.Builder
	for _, l := range e.lines() {
		out.WriteString(l.head + l.raw + l.tail + l.eol)
	}
	return out.String()
}

// Bytes é o arquivo; sem mudança, os mesmos bytes que o ParseEnv leu.
func (e Env) Bytes() domain.Secret { return domain.NewSecret([]byte(e.text())) }

// MergeEnv põe em dst as chaves de src fora de except. O valor vai como está
// escrito em src: o Set trocaria "${NOME}", que a aplicação expande, por texto.
// O que o bash executaria passa antes pelo Inert.
func MergeEnv(dst, src Env, except []string) (Env, error) {
	from := slices.DeleteFunc(slices.Clone(src.lines()), func(l envLine) bool {
		return l.key == "" || slices.Contains(except, l.key)
	})
	src, err := newEnv(from).Inert()
	if err != nil {
		return Env{}, err
	}
	return dst.put(src.lines())
}

// Inert devolve o arquivo com cada valor que o bash executaria regravado como
// texto. O BOM sai e o CR sozinho vira LF: com eles o bash não vê o começo de
// um comentário, e executaria o que há nele. As chaves de numbers têm de ser
// número: o bash faz a conta do valor delas, e a conta executa o $( ) de um índice.
func (e Env) Inert() (Env, error) {
	var lines, change []envLine
	numbers := []string{"RANDOM", "SRANDOM", "HISTCMD", "OPTIND", "SECONDS", "MAILCHECK"}
	for _, l := range e.lines() {
		if l.head == bom {
			continue
		}
		if l.eol == "\r" {
			l.eol = "\n"
		}
		lines = append(lines, l)
		if slices.Contains(numbers, l.key) && (l.value == "" || strings.Trim(l.value, "0123456789") != "") {
			return Env{}, fmt.Errorf(".env: %s: o bash faz a conta deste valor, que tem de ser só dígitos", l.key)
		}
		if active, fixed := classify(l.raw); active && !fixed {
			return Env{}, fmt.Errorf(".env: %s: o bash executaria o valor, e como texto a aplicação leria outro", l.key)
		} else if active {
			l.raw = ""
			change = append(change, l)
		}
	}
	return newEnv(lines).put(change)
}

// classify diz se o bash pode executar raw (na dúvida, sim) e se o valor pode
// ser reescrito: sem ${NOME}, que a aplicação expande, e sem o que o phpdotenv
// lê de outro jeito que o readValue (outro escape, # sem aspas).
func classify(raw string) (active, fixed bool) {
	if strings.HasPrefix(raw, "'") {
		return false, true
	}
	if strings.HasPrefix(raw, `"`) {
		raw = strings.NewReplacer(`\n`, " ", `\"`, " ", `\\`, " ", `\$`, " ").Replace(raw)
		fixed = !strings.Contains(raw, `\`)
		// O bash apaga a barra e a quebra antes de ler, e "$\⏎(" vira "$(".
		active = strings.Contains(unixBreaks(raw), "\\\n")
	} else {
		// A aspa solta e a barra no fim fariam o bash juntar a linha seguinte.
		active = strings.ContainsAny(raw, `;&|<>()'"`) || strings.HasSuffix(raw, `\`)
		fixed = !strings.Contains(raw, "#")
	}
	active = active || strings.ContainsAny(raw, "`\x00") || strings.Contains(raw, "$(") || strings.Contains(raw, "$[")
	for _, after := range strings.Split(raw, "${")[1:] {
		name, _, closed := strings.Cut(after, "}")
		word := strings.Trim(name, envPlain[:63]) == "" && name != ""
		active = active || !closed || !word || name[0] >= '0' && name[0] <= '9'
		expands := closed && name != "" && strings.Trim(name, envPlain[:64]) == ""
		fixed = fixed && !expands
	}
	return active, fixed
}
