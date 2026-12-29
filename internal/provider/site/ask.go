package site

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/henryavila/dev-stack/internal/domain"
)

// As chaves do pedido (ADR 0026, item 4).
const (
	attrDomain   = "domain"
	attrAliases  = "aliases"
	attrRoot     = "root"
	attrTemplate = "template"
	attrHTTPS    = "https"
)

func attrs() []string {
	return []string{attrDomain, attrAliases, attrRoot, attrTemplate, attrHTTPS}
}

const (
	templateStatic = "static"

	httpsRedirect = "redirect" // a 80 manda para a 443
	httpsBoth     = "both"     // o site nas duas
	httpsOff      = "off"      // só na 80, sem certificado
)

// ask é o pedido lido. Todo texto dele veio do repositório de outra pessoa e já
// passou pela forma fechada que cabe no .conf.
type ask struct {
	id    string
	names []string // o domínio e os aliases, sem repetição; o domínio primeiro
	root  string
	https string
}

func (a ask) tls() bool { return a.https != httpsOff }

// refuse cita o id entre aspas: ele também é texto de fora.
func refuse(r domain.Resource, format string, args ...any) error {
	return fmt.Errorf("site %q: %w", r.ID, fmt.Errorf(format, args...))
}

// parseNames lê o domínio e os aliases, que é tudo de que a remoção precisa.
// Chave desconhecida é erro aqui: nenhum efeito roda sobre um pedido que o
// provider não entende.
func parseNames(r domain.Resource) ([]string, error) {
	for _, k := range slices.Sorted(maps.Keys(r.Spec)) {
		if !slices.Contains(attrs(), k) {
			return nil, refuse(r, "o provider site não conhece o atributo %q", k)
		}
	}
	if err := checkDomain(r.ID); err != nil {
		return nil, refuse(r, "%w", err)
	}
	if name, ok := r.Spec[attrDomain]; ok && name != r.ID {
		return nil, refuse(r, "domain=%q não é o do recurso", name)
	}
	names := []string{r.ID}
	if r.Spec[attrAliases] == "" {
		return names, nil
	}
	for _, name := range strings.Split(r.Spec[attrAliases], " ") {
		if err := checkDomain(name); err != nil {
			return nil, refuse(r, "aliases: %w", err)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func parseAsk(r domain.Resource) (ask, error) {
	names, err := parseNames(r)
	if err != nil {
		return ask{}, err
	}
	for _, k := range attrs() {
		if _, ok := r.Spec[k]; !ok {
			return ask{}, refuse(r, "falta o atributo %q", k)
		}
	}
	a := ask{id: r.ID, names: names, root: r.Spec[attrRoot], https: r.Spec[attrHTTPS]}
	if t := r.Spec[attrTemplate]; t != templateStatic {
		return ask{}, refuse(r, "template=%q não vale: só %q", t, templateStatic)
	}
	if !slices.Contains([]string{httpsRedirect, httpsBoth, httpsOff}, a.https) {
		return ask{}, refuse(r, "https=%q não vale: só %q, %q ou %q", a.https, httpsRedirect, httpsBoth, httpsOff)
	}
	if err := checkPath(a.root); err != nil {
		return ask{}, refuse(r, "root: %w", err)
	}
	return a, nil
}

// checkDomain é a regra de domínio do ADR 0026, item 4, com os limites de
// tamanho do DNS. O que passa não tem nada que o nginx leia de outro jeito.
func checkDomain(name string) error {
	const label = `[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?`
	if len(name) > 253 || !regexp.MustCompile(`^(`+label+`\.)+test$`).MatchString(name) {
		return fmt.Errorf("não é um domínio .test: %q", name)
	}
	return nil
}

// checkPath aceita só o caminho absoluto e limpo, feito de letras e números de
// qualquer língua e da pontuação de pathChar. Entre aspas, o nginx só dá sentido
// a aspas, barra invertida e cifrão, e nenhum dos três está na lista.
func checkPath(name string) error {
	if !path.IsAbs(name) || path.Clean(name) != name {
		return fmt.Errorf("não é um caminho absoluto e limpo: %q", name)
	}
	for _, c := range name {
		if !pathChar(c) {
			return fmt.Errorf("o caminho %q tem %q, que não vale na configuração do site: "+
				"só letras, números, espaço e %s", name, c, pathMarks)
		}
	}
	return nil
}

const pathMarks = "/._-+@,=~()"

// pathChar: o byte que não é UTF-8 chega como U+FFFD, que não é letra.
func pathChar(c rune) bool {
	return unicode.IsLetter(c) || unicode.IsMark(c) || unicode.IsDigit(c) || c == ' ' || strings.ContainsRune(pathMarks, c)
}
