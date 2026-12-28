package config

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// document é o devstack.toml. Ponteiro onde importa saber se a chave veio.
type document struct {
	Schema  int64        `toml:"schema"`
	Project projectTable `toml:"project"`
	sections
	Profiles map[string]profileTable `toml:"profiles"`
}

// sections são as seções que a base e o perfil têm em comum.
type sections struct {
	Apt      []string                `toml:"apt"`
	Runtimes map[string]string       `toml:"runtimes"`
	Services map[string]serviceTable `toml:"services"`
	Sites    map[string]siteTable    `toml:"sites"`
}

type projectTable struct {
	ID       *string `toml:"id"`
	Devstack *string `toml:"devstack"`
}

type serviceTable struct {
	Min   *string `toml:"min"`
	Max   *string `toml:"max"`
	Start *string `toml:"start"`
}

type siteTable struct {
	Domain   *string  `toml:"domain"`
	Aliases  []string `toml:"aliases"`
	Root     *string  `toml:"root"`
	Template *string  `toml:"template"`
	HTTPS    *string  `toml:"https"`
}

// profileTable só é conferida na forma: o perfil ainda não se aplica.
type profileTable struct {
	Inherit *bool    `toml:"inherit"`
	Disable []string `toml:"disable"`
	sections
}

// futureSections são as do ADR 0007 que esta versão ainda não lê.
func futureSections() []string {
	return []string{"php", "workers", "vault", "steps", "doctor"}
}

// decode lê o texto; falso quando não há o que validar: TOML inválido, schema
// que não é o 1 ou tipo errado. Chave desconhecida não para a validação.
func (c *checker) decode(data []byte) (document, bool) {
	// Só o schema primeiro: um arquivo de outra versão não deve sair como uma
	// lista de chaves desconhecidas.
	var first struct {
		Schema any `toml:"schema"`
	}
	if err := toml.Unmarshal(data, &first); err != nil {
		c.decodeError(err, false)
		return document{}, false
	}
	schema := []string{"schema"}
	switch v, ok := first.Schema.(int64); {
	case first.Schema == nil:
		c.add(schema, "falta a chave; esta versão do devstack lê a %d", schemaVersion)
		return document{}, false
	case !ok:
		c.add(schema, "tipo errado: a chave pede um número inteiro")
		return document{}, false
	case v != schemaVersion:
		c.add(schema, "versão de schema %d; esta versão do devstack lê a %d", v, schemaVersion)
		return document{}, false
	}
	var doc document
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	err := dec.Decode(&doc)
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		c.unknownKeys(strict)
	} else if err != nil {
		c.decodeError(err, true)
		return document{}, false
	}
	c.caseKeys()
	return doc, true
}

// decodeError registra o erro único do decodificador. Com typed, o texto já
// passou como TOML válido, e o que sobra é valor de tipo errado.
func (c *checker) decodeError(err error, typed bool) {
	var de *toml.DecodeError
	if !errors.As(err, &de) {
		c.addAt(0, nil, "TOML inválido: %v", err)
		return
	}
	at := c.place(de)
	if !typed {
		line, col := de.Position()
		if dup, ok := c.idx.dups[position{line, col}]; ok {
			at = dup
		}
		c.addAt(at.line, at.path, "TOML inválido: %s", strings.TrimPrefix(de.Error(), "toml: "))
		return
	}
	for _, v := range c.idx.values {
		if t, ok := typeAt(v.path); ok && !accepts(t, v.kind) {
			at = place{v.line, v.key}
			break
		}
	}
	// "id.x = 1" pede uma tabela onde o formato tem texto: a chave é "id".
	t, ok := typeAt(at.path)
	for !ok {
		at.path = at.path[:len(at.path)-1]
		t, ok = typeAt(at.path)
	}
	c.addAt(at.line, at.path, "tipo errado: a chave pede %s", typeName(t))
}

// place devolve o lugar de um erro da biblioteca. O caminho do índice vem
// antes do dela, que em tabela inline e em chave repetida traz só o fim.
func (c *checker) place(de *toml.DecodeError) place {
	line, col := de.Position()
	if path, ok := c.idx.at[position{line, col}]; ok {
		return place{line, path}
	}
	return place{line, de.Key()}
}

// unknownKeys registra uma vez cada chave desconhecida e cada seção futura.
func (c *checker) unknownKeys(strict *toml.StrictMissingError) {
	seen := map[string]bool{}
	for i := range strict.Errors {
		at := c.place(&strict.Errors[i])
		path := at.path
		message := "chave desconhecida"
		if n := futureSection(path); n > 0 {
			path = path[:n]
			message = "a seção " + path[n-1] + " ainda não é suportada nesta versão"
		}
		if name := keyName(path); !seen[name] {
			seen[name] = true
			c.addAt(at.line, path, "%s", message)
		}
	}
}

// futureSection devolve quantas partes de path formam uma seção futura, na
// base ou num perfil; 0 quando não é uma.
func futureSection(path []string) int {
	at := 0
	if len(path) > 2 && path[0] == "profiles" {
		at = 2
	}
	if len(path) > at && slices.Contains(futureSections(), path[at]) {
		return at + 1
	}
	return 0
}

// caseKeys recusa a chave que só difere na caixa: a biblioteca a aceita, mas o
// TOML diferencia "ID" de "id".
func (c *checker) caseKeys() {
	for _, path := range c.idx.paths {
		last := len(path) - 1
		t, ok := typeAt(path[:last])
		if !ok || t.Kind() != reflect.Struct {
			continue
		}
		if _, ok := field(t, path[last]); ok {
			continue
		}
		for _, f := range reflect.VisibleFields(t) {
			if name := f.Tag.Get("toml"); strings.EqualFold(name, path[last]) {
				c.add(path, "chave desconhecida; escreva %q", name)
			}
		}
	}
}

// typeAt devolve o tipo que o formato dá ao caminho; falso se ele não existe.
func typeAt(path []string) (reflect.Type, bool) {
	t := reflect.TypeFor[document]()
	for _, p := range path {
		switch t.Kind() {
		case reflect.Struct:
			f, ok := field(t, p)
			if !ok {
				return nil, false
			}
			t = f
		case reflect.Map, reflect.Slice:
			t = t.Elem()
		default:
			return nil, false
		}
	}
	return t, true
}

// field devolve o tipo do campo de chave name, sem o ponteiro.
func field(t reflect.Type, name string) (reflect.Type, bool) {
	for _, f := range reflect.VisibleFields(t) {
		if tag, ok := f.Tag.Lookup("toml"); ok && tag == name {
			if f.Type.Kind() == reflect.Pointer {
				return f.Type.Elem(), true
			}
			return f.Type, true
		}
	}
	return nil, false
}

// accepts diz se o valor do TOML serve para o tipo.
func accepts(t reflect.Type, kind unstable.Kind) bool {
	switch t.Kind() {
	case reflect.String:
		return kind == unstable.String
	case reflect.Bool:
		return kind == unstable.Bool
	case reflect.Int64:
		return kind == unstable.Integer
	case reflect.Slice:
		return kind == unstable.Array
	default:
		return kind == unstable.InlineTable
	}
}

// typeName é o tipo na mensagem.
func typeName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "um texto"
	case reflect.Bool:
		return "true ou false"
	case reflect.Slice:
		return "uma lista de textos"
	case reflect.Int64:
		return "um número inteiro"
	default:
		return "uma tabela"
	}
}
