package domain

// Ref identifica um recurso: o tipo e o ID dentro dele (ADR 0026, item 1).
type Ref struct {
	Kind ResourceKind
	ID   string
}

// Ref devolve a identidade do recurso.
func (r Resource) Ref() Ref {
	return Ref{Kind: r.Kind, ID: r.ID}
}

// String devolve "tipo/id", o ID do item na saída (ADR 0006).
func (r Ref) String() string {
	return string(r.Kind) + "/" + r.ID
}
