package state

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

const journalFile = "journal.json"

// stage é o ponto em que uma ação está no journal.
type stage string

const (
	stageOpen    stage = "open"    // Begin sem Done
	stageDone    stage = "done"    // Done sem erro
	stageFailed  stage = "failed"  // Done com erro
	stageResumed stage = "resumed" // interrompida, com a origem já resolvida pela retomada
)

func (s stage) valid() bool {
	switch s {
	case stageOpen, stageDone, stageFailed, stageResumed:
		return true
	}
	return false
}

// entry é uma ação do journal. O texto do erro de aplicar não é gravado: vem
// de comando externo e poderia trazer um segredo.
type entry struct {
	ID     int                 `json:"id"`
	Op     int                 `json:"op"` // a operação (uma Session)
	Effect domain.Effect       `json:"effect"`
	Kind   domain.ResourceKind `json:"kind"`
	Name   string              `json:"resource"`
	Hash   string              `json:"hash"`
	Stage  stage               `json:"stage"`
	Begun  time.Time           `json:"begun"`
	Ended  time.Time           `json:"ended,omitzero"`
}

func (e entry) ref() domain.Ref { return domain.Ref{Kind: e.Kind, ID: e.Name} }

type journalDoc struct {
	Schema  int     `json:"schema"`
	Entries []entry `json:"entries"`
}

// checkEffect aceita só os efeitos cuja origem o ADR 0026 define.
// escolha do executor: read e destructive são erro; o install não os aplica.
func checkEffect(e domain.Effect) error {
	switch e {
	case domain.EffectCreate, domain.EffectStart, domain.EffectRewrite:
		return nil
	}
	return fmt.Errorf("o journal não registra o efeito %q", e)
}

// checkJournal recusa o que este pacote nunca escreve. Uma ação aberta é
// sempre a última do seu recurso: retomá-la por cima de outra mais nova
// poderia trocar "adotado" por "criado".
func checkJournal(all []entry) error {
	open := map[domain.Ref]bool{}
	var last entry
	for _, e := range all {
		if err := errors.Join(checkEffect(e.Effect), checkRef(e.ref()), checkHash(e.Hash)); err != nil {
			return fmt.Errorf("entrada %d: %w", e.ID, err)
		}
		if !e.Stage.valid() {
			return fmt.Errorf("entrada %d: situação inválida: %q", e.ID, e.Stage)
		}
		if e.ID <= last.ID || e.Op < 1 || e.Op < last.Op {
			return fmt.Errorf("entrada %d fora de ordem", e.ID)
		}
		if open[e.ref()] {
			return fmt.Errorf("entrada %d depois de uma ação aberta de %s", e.ID, e.ref())
		}
		open[e.ref()] = e.Stage == stageOpen
		last = e
	}
	return nil
}

func (s *Store) readJournal() ([]entry, error) {
	var doc journalDoc
	found, err := s.read(journalFile, &doc)
	if err != nil || !found {
		return nil, err
	}
	path := filepath.Join(s.root, journalFile)
	if doc.Entries == nil {
		return nil, badFile(path, errors.New("falta a lista entries"))
	}
	if err := checkJournal(doc.Entries); err != nil {
		return nil, badFile(path, err)
	}
	return doc.Entries, nil
}

func (s *Store) writeJournal(all []entry) error {
	if all == nil {
		all = []entry{}
	}
	return s.write(journalFile, journalDoc{Schema: schemaVersion, Entries: all})
}

// settle dá o registro do recurso depois da ação e. Só create vira "criado",
// terminada ou não; o resto mantém a origem que havia ou, sem nenhuma, é
// "adotado". O hash só muda quando se sabe o que ficou escrito.
func settle(all origins, e entry, finished bool) record {
	if e.Effect == domain.EffectCreate {
		return record{origin: domain.OriginCreated, hash: e.Hash}
	}
	old, ok := all[e.ref()]
	switch {
	case !ok:
		return record{origin: domain.OriginAdopted, hash: e.Hash}
	case finished:
		return record{origin: old.origin, hash: e.Hash}
	default:
		return old
	}
}

// resolveOpen é a retomada: dá a origem de cada ação aberta. Não muda as
// entradas recebidas, e repeti-la sobre o próprio resultado dá o mesmo.
func resolveOpen(journal []entry, all origins) origins {
	out := maps.Clone(all)
	for _, e := range journal {
		if e.Stage == stageOpen {
			out[e.ref()] = settle(out, e, false)
		}
	}
	return out
}

// closeOpen marca as ações abertas como resolvidas, para que a próxima
// retomada não as aplique de novo sobre uma origem mais nova.
func closeOpen(journal []entry, now time.Time) []entry {
	out := slices.Clone(journal)
	for i := range out {
		if out[i].Stage == stageOpen {
			out[i].Stage, out[i].Ended = stageResumed, now
		}
	}
	return out
}

// prune deixa as entradas da operação op e as que não terminaram bem.
func prune(journal []entry, op int) []entry {
	return slices.DeleteFunc(slices.Clone(journal), func(e entry) bool {
		return e.Op != op && e.Stage == stageDone
	})
}
