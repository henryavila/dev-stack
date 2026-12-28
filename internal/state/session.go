package state

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// Session é a única que escreve no estado, e só existe com a trava. É uma
// operação do journal. Depois de uma escrita que falhou não se sabe o que
// chegou ao disco: todo método que grava passa a devolver erro, e só o Close
// funciona; a próxima Session relê os arquivos. Não é segura para uso
// concorrente.
type Session struct {
	store    *Store
	lease    host.Lease
	op       int
	closed   bool
	failed   error // a primeira escrita que falhou
	projects []Project
	journal  []entry
	origins  origins
}

func (s *Session) checkOpen() error {
	if s.closed {
		return fmt.Errorf("sessão do estado: %w", fs.ErrClosed)
	}
	return nil
}

// check vem antes de tudo em todo método que grava.
func (s *Session) check() error {
	if s.failed != nil {
		return errors.Join(s.checkOpen(), fmt.Errorf("sessão do estado inutilizada por uma escrita que falhou: %w", s.failed))
	}
	return s.checkOpen()
}

// wrote guarda a falha de uma escrita, que inutiliza a Session.
func (s *Session) wrote(err error) error {
	if err != nil {
		s.failed = err
	}
	return err
}

// resume grava a retomada: as origens antes do journal. Uma queda entre as
// duas deixa as ações abertas, e a próxima Session chega ao mesmo resultado.
func (s *Session) resume() error {
	if !slices.ContainsFunc(s.journal, isOpen) {
		return nil
	}
	return s.commit(resolveOpen(s.journal, s.origins), closeOpen(s.journal, s.store.clock.Now().UTC()))
}

func isOpen(e entry) bool { return e.Stage == stageOpen }

// commit grava as origens, se mudaram, e depois o journal.
func (s *Session) commit(all origins, journal []entry) error {
	if err := s.saveOrigins(all); err != nil {
		return err
	}
	return s.saveJournal(journal)
}

func (s *Session) saveOrigins(all origins) error {
	if maps.Equal(all, s.origins) {
		return nil
	}
	if err := s.wrote(s.store.writeOrigins(all)); err != nil {
		return err
	}
	s.origins = all
	return nil
}

func (s *Session) saveJournal(journal []entry) error {
	if err := s.wrote(s.store.writeJournal(journal)); err != nil {
		return err
	}
	s.journal = journal
	return nil
}

// refuseOpen recusa mexer num recurso que tem ação aberta nesta Session.
func (s *Session) refuseOpen(r domain.Ref) error {
	if slices.ContainsFunc(s.journal, func(e entry) bool { return isOpen(e) && e.ref() == r }) {
		return fmt.Errorf("%s tem uma ação sem Done", r)
	}
	return nil
}

// AddProject registra o projeto. Repetir a mesma pasta com o mesmo ID não faz
// nada, salvo atualizar uma pasta git comum nova; com ID novo, troca o registro
// dela. O mesmo ID em outra pasta que não existe mais é trocado; na que existe,
// só passa se for worktree do mesmo repositório, ou se o .git dela aponta hoje
// para ele (principal movido), e então o registro dela recebe a pasta git nova.
func (s *Session) AddProject(p Project) error {
	if err := errors.Join(s.check(), p.validate()); err != nil {
		return err
	}
	p.Dir = filepath.Clean(p.Dir)
	if p.CommonDir != "" {
		p.CommonDir = filepath.Clean(p.CommonDir)
	}
	all, changed, err := register(s.projects, p, s.store.gone, s.store.linked)
	if err != nil || !changed {
		return err
	}
	if err := s.wrote(s.store.writeProjects(all)); err != nil {
		return err
	}
	s.projects = all
	return nil
}

// Begin grava a ação antes de ela ser aplicada e devolve o id para o Done.
// Com erro, a ação não pode ser aplicada.
func (s *Session) Begin(a domain.Action) (int, error) {
	ref := a.Resource.Ref()
	err := errors.Join(s.check(), a.Validate(), checkEffect(a.Effect), checkRef(ref), s.refuseOpen(ref))
	if err != nil {
		return 0, err
	}
	hash, err := specHash(a.Resource.Spec)
	if err != nil {
		return 0, err
	}
	id := 1
	if n := len(s.journal); n > 0 {
		id = s.journal[n-1].ID + 1
	}
	e := entry{
		ID: id, Op: s.op, Effect: a.Effect, Kind: ref.Kind, Name: ref.ID,
		Hash: hash, Stage: stageOpen, Begun: s.store.clock.Now().UTC(),
	}
	if err := s.saveJournal(append(slices.Clone(s.journal), e)); err != nil {
		return 0, err
	}
	return id, nil
}

// Done grava o fim da ação: a origem primeiro, depois o journal. applyErr
// diferente de nil conta como interrompida: pode ter feito parte. Com
// host.ErrNoRoot o comando não rodou, e a origem fica como antes do Begin.
func (s *Session) Done(id int, applyErr error) error {
	if err := s.check(); err != nil {
		return err
	}
	i := slices.IndexFunc(s.journal, func(e entry) bool { return e.ID == id && isOpen(e) })
	if i < 0 {
		return fmt.Errorf("journal: nenhuma ação aberta com id %d", id)
	}
	e := s.journal[i]
	all := s.origins
	if !errors.Is(applyErr, host.ErrNoRoot) {
		all = maps.Clone(s.origins)
		all[e.ref()] = settle(s.origins, e, applyErr == nil)
	}
	e.Stage, e.Ended = stageDone, s.store.clock.Now().UTC()
	if applyErr != nil {
		e.Stage = stageFailed
	}
	journal := slices.Clone(s.journal)
	journal[i] = e
	return s.commit(all, journal)
}

// Adopt registra como adotado o recurso que já estava como o pedido. Quem já
// tem origem fica como está.
func (s *Session) Adopt(r domain.Resource) error {
	ref := r.Ref()
	if err := errors.Join(s.check(), checkRef(ref), s.refuseOpen(ref)); err != nil {
		return err
	}
	if _, ok := s.origins[ref]; ok {
		return nil
	}
	hash, err := specHash(r.Spec)
	if err != nil {
		return err
	}
	all := maps.Clone(s.origins)
	all[ref] = record{origin: domain.OriginAdopted, hash: hash}
	return s.saveOrigins(all)
}

// Finish diz que a operação terminou inteira e poda o journal. Com uma ação
// sem Done, ela não terminou: é erro.
func (s *Session) Finish() error {
	if err := s.check(); err != nil {
		return err
	}
	if slices.ContainsFunc(s.journal, isOpen) {
		return errors.New("journal: há ação sem Done; a operação não terminou")
	}
	kept := prune(s.journal, s.op)
	if len(kept) == len(s.journal) {
		return nil
	}
	return s.saveJournal(kept)
}

// Close solta a trava. Sem Finish, a operação fica incompleta. Depois dele,
// todo método devolve erro, também quando soltar falhou.
func (s *Session) Close() error {
	if err := s.checkOpen(); err != nil {
		return err
	}
	s.closed = true
	return s.lease.Release()
}
