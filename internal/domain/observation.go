package domain

import "time"

// Observation declara um comando que o Observe do provider pode rodar
// (ADR 0003, D05-36; ADR 0010, D05-68).
type Observation struct {
	Program string        // nome exato do programa, sem barra; o PATH o resolve
	Prefix  []string      // argumentos com que a chamada tem de começar
	Limit   time.Duration // limite máximo da chamada; obrigatório e > 0 (ADR 0010; D05-68)
}

// Allows diz se argv casa: argv[0] igual a Program e argv[1:] começando por Prefix,
// elemento a elemento. argv vazio, Program vazio ou com barra e argv[0] com caminho
// nunca casam.
func (o Observation) Allows(argv []string) bool {
	if len(argv) == 0 || o.Program == "" || hasSlash(o.Program) || argv[0] != o.Program {
		return false
	}
	args := argv[1:]
	if len(args) < len(o.Prefix) {
		return false
	}
	for i, p := range o.Prefix {
		if args[i] != p {
			return false
		}
	}
	return true
}

// Match devolve o maior Limit entre os itens da declaração que casam argv, e se
// algum casou.
func Match(decl []Observation, argv []string) (limit time.Duration, ok bool) {
	for _, o := range decl {
		if !o.Allows(argv) {
			continue
		}
		if !ok || o.Limit > limit {
			limit = o.Limit
		}
		ok = true
	}
	return limit, ok
}

// hasSlash diz se s tem uma barra: um nome com barra é caminho, e o PATH não
// o resolve.
func hasSlash(s string) bool {
	for i := range len(s) {
		if s[i] == '/' {
			return true
		}
	}
	return false
}
