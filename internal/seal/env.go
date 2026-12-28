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

// Env é um .env lido (ADR 0031, item 6).
type Env struct{ lines []envLine }

// envLine é uma atribuição ou, com key vazia, outra linha. head, raw, tail e
// eol são os bytes originais; raw é o valor como está escrito. O texto fica em
// Secret porque o fmt imprime por reflexão o campo não exportado.
type envLine struct {
	key, eol               string
	head, raw, tail, value domain.Secret
}

const (
	envKey = `[A-Za-z_][A-Za-z0-9_]*`
	// Grupos: head, key, raw, tail e eol. O # só começa comentário depois de um
	// branco. O CR sozinho termina a linha, como no phpdotenv e no dotenv do Node.
	envSyntax = `^(?:([ \t]*(?:export[ \t]+)?(` + envKey + `)=)` +
		`('[^'\r\n]*'|"(?:[^"\\]|\\(?s:.))*"|[^'" \t\r\n][^ \t\r\n]*|))?` +
		`([ \t]*(?:(?:^|[ \t])#[^\r\n]*)?)(\r\n|\r|\n|\z)`
)

// ParseEnv lê b; o erro só diz o número da linha.
func ParseEnv(b domain.Secret) (Env, error) {
	text, syntax := string(b.Reveal()), regexp.MustCompile(envSyntax)
	e, seen := Env{}, map[string]bool{}
	if rest, ok := strings.CutPrefix(text, "\ufeff"); ok {
		e.lines, text = append(e.lines, envLine{head: secretText("\ufeff")}), rest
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
		e.lines = append(e.lines, envLine{m[2], m[5], secretText(m[1]), secretText(m[3]), secretText(m[4]), secretText(readValue(m[3]))})
		n += strings.Count(unixBreaks(m[0]), "\n")
		text = text[len(m[0]):]
	}
	return e, nil
}

func secretText(s string) domain.Secret { return domain.NewSecret([]byte(s)) }

func unixBreaks(s string) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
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

// plain diz se todos leem o valor igual, com ou sem aspas.
func plain(v string) bool {
	return !strings.ContainsFunc(v, func(r rune) bool {
		return (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && !strings.ContainsRune("_./:@%+,=-", r)
	})
}

// writeValue escolhe a forma que o bash, o phpdotenv e o dotenv do Node leem
// igual. Sem uma, vale a do bash e do phpdotenv: o dotenv não desfaz \", \\ e \$.
func writeValue(v string) (string, bool) {
	// O phpdotenv junta linhas a partir de =" com aspas sem par, até em simples.
	q := strings.ReplaceAll(v, `\\`, "")
	joins := strings.Contains(v, `="`) && strings.Count(q, `"`)-strings.Count(q, `\"`) < 2
	switch {
	case plain(v):
		return v, true
	case strings.ContainsAny(v, "\x00\r"):
		return "", false
	case !strings.ContainsAny(v, "\"$`\\"):
		return `"` + v + `"`, true
	case !strings.ContainsAny(v, "'\n") && !joins:
		return "'" + v + "'", true
	}
	// Entre aspas duplas o bash executaria a crase, e o phpdotenv recusa \`.
	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`)
	return `"` + escape.Replace(v) + `"`, !strings.Contains(v, "`")
}

// Keys são as chaves, na ordem do arquivo.
func (e Env) Keys() []string {
	var out []string
	for _, l := range e.lines {
		if l.key != "" {
			out = append(out, l.key)
		}
	}
	return out
}

// Get é o valor de key, sem trocar ${NOME}.
func (e Env) Get(key string) (domain.Secret, bool) {
	for _, l := range e.lines {
		if l.key == key && key != "" {
			return l.value, true
		}
	}
	return domain.Secret{}, false
}

// Set devolve outro Env com o valor de key trocado na linha dela, ou no fim.
func (e Env) Set(key string, value domain.Secret) (Env, error) {
	if !regexp.MustCompile(`^` + envKey + `$`).MatchString(key) {
		return Env{}, errors.New(".env: nome de chave inválido")
	}
	raw, ok := writeValue(string(value.Reveal()))
	if !ok {
		return Env{}, fmt.Errorf(".env: %s: o valor não tem forma que o bash e o phpdotenv leiam igual", key)
	}
	return e.put(envLine{key: key, raw: secretText(raw), value: value}), nil
}

// put troca o valor das chaves que e tem e põe as outras no fim, com a quebra
// que o arquivo usa.
func (e Env) put(from ...envLine) Env {
	lines, at := slices.Clone(e.lines), map[string]int{}
	for i, l := range lines {
		at[l.key] = i
	}
	for _, l := range from {
		if i, ok := at[l.key]; ok {
			v := string(l.value.Reveal())
			if !plain(v) || v != string(lines[i].value.Reveal()) {
				lines[i].raw, lines[i].value = l.raw, l.value
			}
			continue
		}
		eol, n := "\n", len(lines)
		if n > 0 {
			eol = cmp.Or(lines[n-1].eol, lines[max(n-2, 0)].eol, eol)
			lines[n-1].eol = eol
		}
		lines = append(lines, envLine{l.key, eol, secretText(l.key + "="), l.raw, domain.Secret{}, l.value})
	}
	return Env{lines}
}

// Bytes é o arquivo; sem mudança, os mesmos bytes que o ParseEnv leu.
func (e Env) Bytes() domain.Secret {
	var out []byte
	for _, l := range e.lines {
		for _, part := range []domain.Secret{l.head, l.raw, l.tail} {
			out = append(out, part.Reveal()...)
		}
		out = append(out, l.eol...)
	}
	return domain.NewSecret(out)
}

// MergeEnv põe em dst as chaves de src fora de except. O valor vai como está
// escrito em src: o Set trocaria "${NOME}", que a aplicação expande, por texto.
func MergeEnv(dst, src Env, except []string) (Env, error) {
	from := slices.DeleteFunc(slices.Clone(src.lines), func(l envLine) bool {
		return l.key == "" || slices.Contains(except, l.key)
	})
	return dst.put(from...), nil
}
