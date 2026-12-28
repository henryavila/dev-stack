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
	Dir   string        // "" é a pasta do processo
	Env   []string      // "NOME=valor", por cima do ambiente do construtor; nunca segredo (ADR 0004)
	Stdin []byte        // nil fecha o stdin
	Root  bool          // roda por sudo; uma porta de leitura recusa (ADR 0026, item 3)
	TTY   bool          // o processo herda o terminal e a saída não é capturada; não vai com Stdin nem Root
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
// ErrOverLimit; com c.Root, ErrRootDenied. Toda implementação recusa
// c.Limit <= 0 com ErrNoLimit, antes de rodar (D05-68). A árvore de processos
// encerrada no limite devolve ErrLimit.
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
	ErrRootDenied = errors.New("chamada de root numa porta de leitura")
	ErrNoRoot     = errors.New("sudo pede senha") // nada rodou
)
