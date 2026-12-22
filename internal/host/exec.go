package host

import (
	"context"
	"errors"
	"time"
)

// Call é uma chamada de processo.
type Call struct {
	Argv  []string      // Argv[0] é o programa; nunca leva segredo (ADR 0004, item 4)
	Limit time.Duration // obrigatório e > 0; não há limite padrão (D05-68)
}

// Result é o fim de um processo.
type Result struct {
	Code   int
	Stdout []byte
	Stderr []byte
}

// ReadExec roda só os comandos da declaração de observação de um provider.
// Confere a chamada com a declaração antes de rodar: sem item que case,
// devolve ErrUndeclared; com c.Limit maior que o limite declarado,
// ErrOverLimit. Toda implementação recusa c.Limit <= 0 com ErrNoLimit, antes
// de rodar (D05-68). A árvore de processos encerrada no limite devolve
// ErrLimit.
type ReadExec interface {
	Observe(ctx context.Context, c Call) (Result, error)
}

// Exec roda qualquer comando. Toda implementação recusa c.Limit <= 0 com
// ErrNoLimit, antes de rodar (D05-68); a árvore de processos encerrada no
// limite devolve ErrLimit.
type Exec interface {
	Run(ctx context.Context, c Call) (Result, error)
}

var (
	ErrNoLimit    = errors.New("chamada sem limite")         // Limit <= 0; recusada antes de rodar
	ErrUndeclared = errors.New("comando não declarado")      // fora da declaração; recusada antes de rodar
	ErrOverLimit  = errors.New("limite acima do declarado")  // Limit maior que o da declaração; recusada antes de rodar
	ErrLimit      = errors.New("limite da chamada estourou") // a árvore de processos foi encerrada
)
