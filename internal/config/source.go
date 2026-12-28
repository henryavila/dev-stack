package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	miseFile    = "mise.toml"
	toolsFile   = ".tool-versions"
	nvmrcFile   = ".nvmrc"
	packageFile = "package.json"
	// escolha do executor: o package.json real pode ser grande; o ADR não dá
	// limite.
	maxPackage = 1024 * 1024
	maxValue   = 100 // faixa de node maior que isto não é faixa
)

// source é o que um arquivo de versão diz do node.
type source struct {
	file, text string
	span       domain.Range
	err        error // o arquivo não dá para ler
}

// reader tira de um arquivo o texto da faixa de node; falso quando o arquivo
// não fala de node.
type reader struct {
	file string
	read func([]byte) (string, bool, error)
}

// readers são as fontes, da maior precedência para a menor.
//
// escolha do executor: o ADR 0007 não ordena as fontes do mesmo nível. O
// mise.toml vence o .tool-versions, como no mise, e o .nvmrc, que fixa a
// versão, vence o engines do package.json, que diz o que o projeto aceita.
func readers() []reader {
	return []reader{
		{miseFile, readMise}, {toolsFile, readToolVersions},
		{nvmrcFile, readNvmrc}, {packageFile, readPackage},
	}
}

// readSources lê as fontes que falam de node, na ordem da precedência.
func readSources(files map[string][]byte) []source {
	var out []source
	for _, r := range readers() {
		data, ok := files[r.file]
		if !ok {
			continue
		}
		s := source{file: r.file}
		limit, found := maxFile, true
		if r.file == packageFile {
			limit = maxPackage
		}
		if len(data) > limit {
			s.err = fmt.Errorf("o arquivo tem %d bytes; o limite é %d", len(data), limit)
		} else {
			s.text, found, s.err = r.read(bytes.TrimPrefix(data, []byte("\ufeff")))
			if found && s.err == nil {
				s.span, s.err = foreignRange(s.text)
			}
		}
		if found || s.err != nil {
			out = append(out, s)
		}
	}
	return out
}

// foreignRange lê a faixa escrita por outra ferramenta, que aceita espaço
// depois do operador (">= 22").
func foreignRange(text string) (domain.Range, error) {
	if len(text) > maxValue {
		return domain.Range{}, fmt.Errorf("a faixa %q... tem %d bytes; fixe a versão no TOML", cut(text), len(text))
	}
	s := regexp.MustCompile(`(>=|<=|>|<|\^|~)\s+`).ReplaceAllString(strings.TrimSpace(text), "$1")
	if s == "" {
		return domain.Range{}, fmt.Errorf("faixa vazia %q; fixe a versão no TOML", text)
	}
	r, err := domain.ParseRange(s)
	if err != nil {
		return domain.Range{}, fmt.Errorf("não dá para ler %q: %w", text, err)
	}
	return r, nil
}

// lines devolve as linhas com conteúdo, sem o comentário.
func lines(data []byte) []string {
	var out []string
	for l := range strings.SplitSeq(string(data), "\n") {
		l, _, _ = strings.Cut(l, "#")
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// shown escreve um valor do arquivo, de outra pessoa, para a mensagem: cortado
// e sem caractere de controle cru.
func shown(v any) string {
	s := fmt.Sprint(v)
	if len(s) > maxValue {
		s = cut(s) + "..."
	}
	return strconv.Quote(s)
}

// reason é o motivo inteiro de um erro do domain, com cada valor que ele cita cortado.
func reason(err error) string {
	cited := regexp.MustCompile(`"(\\.|[^"\\])*"`)
	return cited.ReplaceAllStringFunc(err.Error(), func(q string) string {
		v, _ := strconv.Unquote(q) // o domain cita com %q
		return shown(v)
	})
}

// cut corta s, maior que maxValue, sem partir um caractere no meio.
func cut(s string) string {
	n := maxValue
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func severalVersions(found any) error {
	return fmt.Errorf("mais de uma versão de node, %s; fixe a versão no TOML", shown(found))
}

func readNvmrc(data []byte) (string, bool, error) {
	switch l := lines(data); len(l) {
	case 0:
		return "", true, nil // o foreignRange recusa o vazio
	case 1:
		return l[0], true, nil
	default:
		return "", true, severalVersions(strings.Join(l, " "))
	}
}

// readToolVersions lê a linha "node X" ou "nodejs X", o nome do asdf.
func readToolVersions(data []byte) (string, bool, error) {
	var versions []string
	found := false
	for _, l := range lines(data) {
		f := strings.Fields(l)
		if f[0] == "node" || f[0] == "nodejs" {
			found = true
			versions = append(versions, f[1:]...)
		}
	}
	// escolha do executor: várias versões são uma lista de reserva, e não há
	// como traduzi-la numa faixa.
	if len(versions) > 1 {
		return "", true, severalVersions(strings.Join(versions, " "))
	}
	return strings.Join(versions, ""), found, nil
}

func readMise(data []byte) (string, bool, error) {
	var doc struct {
		Tools any `toml:"tools"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return "", false, fmt.Errorf("TOML inválido: %s", shown(err))
	}
	tools, ok := doc.Tools.(map[string]any)
	if doc.Tools != nil && !ok {
		return "", true, errors.New("tools tem de ser uma tabela do TOML")
	}
	var found []any
	for _, name := range []string{"node", "nodejs"} {
		if v, ok := tools[name]; ok {
			found = append(found, v)
		}
	}
	switch len(found) {
	case 0:
		return "", false, nil
	case 1:
		text, err := miseVersion(found[0])
		return text, true, err
	default:
		return "", true, severalVersions(found)
	}
}

// miseVersion aceita "22", {version = "22"} e a lista de um.
func miseVersion(v any) (string, error) {
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return "", errors.New("a lista de node está vazia, []; fixe a versão no TOML")
		}
		if len(list) > 1 {
			return "", severalVersions(list)
		}
		v = list[0]
	}
	if table, ok := v.(map[string]any); ok {
		if v, ok = table["version"]; !ok {
			return "", errors.New("a tabela de node não tem version; fixe a versão no TOML")
		}
	}
	text, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("a versão de node tem de ser um texto, não %s", shown(v))
	}
	return text, nil
}

func readPackage(data []byte) (string, bool, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) { // a mensagem dele cita o tipo do Go
			return "", false, errors.New("o topo do arquivo tem de ser um objeto")
		}
		return "", false, fmt.Errorf("JSON inválido: %w", err)
	}
	var engines map[string]json.RawMessage
	if raw, ok := doc["engines"]; ok {
		if err := json.Unmarshal(raw, &engines); err != nil {
			return "", true, fmt.Errorf("engines tem de ser um objeto, não %s", shown(string(raw)))
		}
	}
	raw, ok := engines["node"]
	if !ok {
		return "", false, nil
	}
	var text *string
	if err := json.Unmarshal(raw, &text); err != nil || text == nil {
		return "", true, fmt.Errorf("engines.node tem de ser um texto, não %s", shown(string(raw)))
	}
	return *text, true, nil
}

// sourceProblem registra um problema da fonte s.
func (c *checker) sourceProblem(s source, warn bool, format string, args ...any) {
	c.problems = append(c.problems, Problem{File: s.file, Message: fmt.Sprintf(format, args...), Warn: warn})
}

// againstTOML avisa as fontes que não se leem ou que recusam alguma versão que
// o TOML aceita; o TOML vence.
//
// escolha do executor: o ADR diz "a que diverge é aviso"; diverge é não conter
// a faixa do TOML, escrita em text no arquivo from.
func (c *checker) againstTOML(sources []source, from, text string, want domain.Range) {
	for _, s := range sources {
		switch {
		case s.err != nil:
			c.sourceProblem(s, true, "%s: %v; vale o %s do %s", s.file, s.err, shown(text), from)
		case !within(want, s.span):
			c.sourceProblem(s, true, "o %s pede node %s e o %s pede %q; vale o %s",
				from, shown(text), s.file, s.text, from)
		}
	}
}

// within diz se toda versão de inner cabe em outer.
func within(inner, outer domain.Range) bool {
	common, ok := inner.Intersect(outer)
	if !ok {
		return false
	}
	low, below := inner.Bounds()
	commonLow, commonBelow := common.Bounds()
	return sameVersion(low, commonLow) && sameVersion(below, commonBelow)
}

// sameVersion compara dois lados de faixa: "22" é "22.0", e "" só é "".
func sameVersion(a, b string) bool {
	va, errA := domain.ParseVersion(a)
	vb, errB := domain.ParseVersion(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return va.Compare(vb) == 0
}

// fromSources escolhe entre as fontes, sem valor no TOML: falso quando não há
// pedido a fazer.
func (c *checker) fromSources(sources []source) (source, bool) {
	if len(sources) == 0 {
		return source{}, false
	}
	chosen := sources[0]
	if chosen.err != nil {
		c.sourceProblem(chosen, false, "%s: %v", chosen.file, chosen.err)
	}
	for _, s := range sources[1:] {
		if s.err != nil {
			c.sourceProblem(s, true, "%s: %v; vale o %s", s.file, s.err, chosen.file)
		}
	}
	readable := slices.DeleteFunc(slices.Clone(sources), func(s source) bool { return s.err != nil })
	for i, a := range readable {
		for _, b := range readable[i+1:] {
			if _, ok := a.span.Intersect(b.span); !ok {
				c.sourceProblem(a, false, "o %s pede node %q e o %s pede %q: as faixas não se cruzam; fixe runtimes.node no %s",
					a.file, a.text, b.file, b.text, mainFile)
			}
		}
	}
	return chosen, chosen.err == nil
}
