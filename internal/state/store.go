// Package state é o dono único do estado do host: os projetos registrados, o
// journal das ações e a origem de cada recurso (ADR 0008; ADR 0026, item 6).
//
// A origem decide o que a devstack pode remover. Por isso o que não se
// entende num arquivo é erro, nunca um valor suposto, e só uma ação create
// torna um recurso "criado".
package state

import (
	"context"
	"errors"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Store lê o estado sem trava; quem escreve é a Session.
type Store struct {
	root  string
	fsys  host.FS
	lock  host.Lock
	clock host.Clock
}

// New recebe a raiz do estado, que o cmd resolve (D05-61), e as portas. Não
// toca no disco.
func New(root string, fsys host.FS, lock host.Lock, clock host.Clock) *Store {
	return &Store{root: root, fsys: fsys, lock: lock, clock: clock}
}

// Projects devolve os projetos na ordem em que foram registrados.
func (s *Store) Projects() ([]Project, error) {
	return s.readProjects()
}

// Origin devolve a origem gravada do recurso; falso quando não há. Uma ação
// interrompida só ganha origem na próxima Session.
func (s *Store) Origin(r domain.Ref) (domain.Origin, bool, error) {
	all, err := s.readOrigins()
	if err != nil {
		var none domain.Origin
		return none, false, err
	}
	rec, ok := all[r]
	return rec.origin, ok, nil
}

// Lock cria a raiz, toma a trava, lê os três arquivos e faz a retomada. Com a
// trava ocupada, o erro é *host.BusyError. Se algo falha depois da trava,
// solta-a.
func (s *Store) Lock(ctx context.Context, holder domain.Command) (*Session, error) {
	if err := s.fsys.MkdirAll(s.root, 0o700); err != nil {
		return nil, err
	}
	lease, err := s.lock.TryAcquire(ctx, holder)
	if err != nil {
		return nil, err
	}
	session, err := s.open(lease)
	if err != nil {
		return nil, errors.Join(err, lease.Release())
	}
	return session, nil
}

// open lê os três arquivos antes de qualquer escrita: um deles ilegível deixa
// todos como estavam.
func (s *Store) open(lease host.Lease) (*Session, error) {
	projects, err := s.readProjects()
	if err != nil {
		return nil, err
	}
	journal, err := s.readJournal()
	if err != nil {
		return nil, err
	}
	origins, err := s.readOrigins()
	if err != nil {
		return nil, err
	}
	session := &Session{
		store: s, lease: lease, op: 1,
		projects: projects, journal: journal, origins: origins,
	}
	if n := len(journal); n > 0 {
		session.op = journal[n-1].Op + 1
	}
	return session, session.resume()
}
