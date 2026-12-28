package domain

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	maxParts  = 4         // componentes de uma versão
	maxDigits = 9         // dígitos de um componente
	maxPart   = 999999999 // o maior componente com maxDigits
)

// Version é uma versão de 1 a 4 componentes numéricos (ADR 0026, item 1). O
// valor zero não é uma versão e vira "".
type Version struct {
	parts [maxParts]int // componente ausente vale 0
	n     int           // componentes escritos
}

// ParseVersion aceita só dígitos e pontos: "8", "8.0.5".
func ParseVersion(s string) (Version, error) {
	fields := strings.Split(s, ".")
	if len(fields) > maxParts {
		return Version{}, fmt.Errorf("versão %q: mais de %d componentes", s, maxParts)
	}
	v := Version{n: len(fields)}
	for i, f := range fields {
		if f == "" || len(f) > maxDigits || strings.Trim(f, "0123456789") != "" {
			return Version{}, fmt.Errorf("versão %q: o componente %q não é um número de até %d dígitos", s, f, maxDigits)
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			return Version{}, fmt.Errorf("versão %q: %w", s, err)
		}
		v.parts[i] = n
	}
	return v, nil
}

// Compare devolve -1, 0 ou 1; componente ausente vale 0.
func (v Version) Compare(o Version) int {
	return slices.Compare(v.parts[:], o.parts[:])
}

// String devolve os componentes escritos, separados por ponto.
func (v Version) String() string {
	out := make([]string, v.n)
	for i := range out {
		out[i] = strconv.Itoa(v.parts[i])
	}
	return strings.Join(out, ".")
}

// bump devolve o teto de v no componente i: os anteriores, e o i mais um.
func (v Version) bump(i int) (Version, error) {
	if v.parts[i] == maxPart {
		return Version{}, fmt.Errorf("o teto de %s passa de %d dígitos", v, maxDigits)
	}
	out := Version{n: i + 1}
	copy(out.parts[:i+1], v.parts[:i+1])
	out.parts[i]++
	return out, nil
}

// Range é a faixa [min, below). O valor zero aceita tudo.
type Range struct {
	min, below       Version
	hasMin, hasBelow bool // falso: o lado é aberto
}

// NewRange monta a faixa; "" deixa o lado aberto, e min >= below é erro.
func NewRange(min, below string) (Range, error) {
	var r Range
	var errMin, errBelow error
	r.min, r.hasMin, errMin = parseSide(min)
	r.below, r.hasBelow, errBelow = parseSide(below)
	if err := errors.Join(errMin, errBelow); err != nil {
		return Range{}, err
	}
	if r.empty() {
		return Range{}, fmt.Errorf("faixa vazia: o piso %s não é menor que o teto %s", cmp.Or(min, "0"), below)
	}
	return r, nil
}

// parseSide lê um lado do NewRange; falso quando ele é aberto ou inválido.
func parseSide(s string) (Version, bool, error) {
	if s == "" {
		return Version{}, false, nil
	}
	v, err := ParseVersion(s)
	return v, err == nil, err
}

// ParseRange lê a sintaxe do ADR 0026, item 1. O erro traz a dica.
func ParseRange(s string) (Range, error) {
	// escolha do executor: "" é a faixa zero, para o String dela voltar.
	if s == "" {
		return Range{}, nil
	}
	r, err := parseExpr(s)
	if err == nil && r.empty() {
		err = errors.New("faixa vazia: nenhuma versão fica abaixo de 0")
	}
	if err == nil {
		return r, nil
	}
	hint := "fixe a versão no TOML"
	rest, tilde := strings.CutPrefix(s, "~")
	if v, verr := parseNumber(rest); tilde && verr == nil && v.n == 2 {
		hint = "use ~" + v.String() + ".0"
	}
	return Range{}, fmt.Errorf("faixa %q: %w; %s", s, err, hint)
}

// parseExpr lê um termo, ou o par ">=" e "<" separado por espaço ou vírgula.
func parseExpr(s string) (Range, error) {
	i := strings.IndexAny(s, " ,")
	if i < 0 {
		return parseTerm(s)
	}
	second := strings.TrimLeft(s[i:], " ,")
	sep := s[i : len(s)-len(second)]
	if strings.Count(sep, ",") > 1 || strings.ContainsAny(second, " ,") {
		return Range{}, errors.New("só >= e < se juntam, um de cada")
	}
	a, err := parseTerm(s[:i])
	if err != nil {
		return Range{}, err
	}
	b, err := parseTerm(second)
	if err != nil {
		return Range{}, err
	}
	if a.hasBelow {
		a, b = b, a
	}
	if !a.hasMin || a.hasBelow || b.hasMin || !b.hasBelow {
		return Range{}, errors.New("só >= e < se juntam, um de cada")
	}
	return NewRange(a.min.String(), b.below.String())
}

// parseTerm lê um termo só, com ou sem operador.
func parseTerm(s string) (Range, error) {
	if rest, ok := strings.CutPrefix(s, ">="); ok {
		v, err := parseNumber(rest)
		return Range{min: v, hasMin: err == nil}, err
	}
	if rest, ok := strings.CutPrefix(s, "<"); ok {
		v, err := parseNumber(rest)
		return Range{below: v, hasBelow: err == nil}, err
	}
	if rest, ok := strings.CutPrefix(s, "^"); ok {
		return parseCaret(rest)
	}
	if rest, ok := strings.CutPrefix(s, "~"); ok {
		return parseTilde(rest)
	}
	return parseBare(s)
}

// parseNumber é ParseVersion com o "v" opcional da sintaxe de faixa.
func parseNumber(s string) (Version, error) {
	return ParseVersion(strings.TrimPrefix(s, "v"))
}

// parseCaret fixa até o primeiro componente diferente de zero; se todos os
// escritos são zero, até o último.
func parseCaret(s string) (Range, error) {
	v, err := parseNumber(s)
	if err != nil {
		return Range{}, err
	}
	i := 0
	for i < v.n-1 && v.parts[i] == 0 {
		i++
	}
	return upTo(v, i)
}

// parseTilde só aceita três componentes: com outra quantidade o npm e o
// Composer divergem, ou o ADR não diz o que vale.
func parseTilde(s string) (Range, error) {
	v, err := parseNumber(s)
	if err != nil {
		return Range{}, err
	}
	if v.n != 3 {
		return Range{}, errors.New("~ pede três componentes")
	}
	return upTo(v, 1)
}

// parseBare fixa os componentes escritos: "8.3" e "8.3.x" são [8.3, 8.4).
func parseBare(s string) (Range, error) {
	// escolha do executor: o ".x" vale depois de 1 a 3 componentes.
	base, wild := strings.CutSuffix(s, ".x")
	v, err := parseNumber(base)
	if err != nil {
		return Range{}, err
	}
	if wild && v.n == maxParts {
		return Range{}, fmt.Errorf("mais de %d componentes", maxParts)
	}
	return upTo(v, v.n-1)
}

// upTo é a faixa de v até o teto no componente i.
func upTo(v Version, i int) (Range, error) {
	below, err := v.bump(i)
	if err != nil {
		return Range{}, err
	}
	return Range{min: v, below: below, hasMin: true, hasBelow: true}, nil
}

// empty diz se nenhuma versão cabe entre os dois lados. Sem piso, o min é o
// valor zero, a menor versão: por isso "<0" é vazia.
func (r Range) empty() bool {
	return r.hasBelow && r.min.Compare(r.below) >= 0
}

// Contains diz se v está em [min, below).
func (r Range) Contains(v Version) bool {
	if r.hasMin && v.Compare(r.min) < 0 {
		return false
	}
	return !r.hasBelow || v.Compare(r.below) < 0
}

// Intersect devolve a faixa comum; falso quando ela é vazia.
func (r Range) Intersect(o Range) (Range, bool) {
	out := r
	if o.hasMin && (!out.hasMin || tighter(o.min, out.min, 1)) {
		out.min, out.hasMin = o.min, true
	}
	if o.hasBelow && (!out.hasBelow || tighter(o.below, out.below, -1)) {
		out.below, out.hasBelow = o.below, true
	}
	if out.empty() {
		return Range{}, false
	}
	return out, true
}

// tighter diz se a substitui b como limite: want é o sinal de a.Compare(b) que
// aperta a faixa. No empate ("8" e "8.0") fica a escrita mais curta, para a
// interseção ser comutativa.
func tighter(a, b Version, want int) bool {
	c := a.Compare(b)
	return c == want || c == 0 && a.n < b.n
}

// Bounds devolve os dois limites; "" no lado aberto.
func (r Range) Bounds() (min, below string) {
	return r.min.String(), r.below.String()
}

// String devolve a faixa na sintaxe que o ParseRange lê; "" para a zero.
func (r Range) String() string {
	var out []string
	if r.hasMin {
		out = append(out, ">="+r.min.String())
	}
	if r.hasBelow {
		out = append(out, "<"+r.below.String())
	}
	return strings.Join(out, " ")
}
