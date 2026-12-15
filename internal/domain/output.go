package domain

// Item é um resultado da saída (ADR 0006, item 3; D05-40). Só tem campos de
// texto e de vocabulário: um Secret não cabe nele por tipo (ADR 0004, item 3).
type Item struct {
	ID     string
	State  ItemState
	Label  string
	Detail string
	Hint   string
	Data   map[string]string
}

// Event é o que o app emite e a UI formata. Texto e --json saem do mesmo fluxo
// (ADR 0006, item 5; ADR 0011).
type Event struct {
	Kind EventKind
	Item Item // quando Kind é EventItem
}
