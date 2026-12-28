package state_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
)

var errRelease = errors.New("a trava não soltou")

// denyFS nega a leitura de um arquivo, que existe.
type denyFS struct {
	host.FS
	name string
}

func (d denyFS) ReadFile(name string) ([]byte, error) {
	if name == d.name {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return d.FS.ReadFile(name)
}

// stuckLock entrega uma trava cujo Release sempre falha.
type stuckLock struct{ host.Lock }

type stuckLease struct{ host.Lease }

func (l stuckLock) TryAcquire(ctx context.Context, holder domain.Command) (host.Lease, error) {
	lease, err := l.Lock.TryAcquire(ctx, holder)
	return stuckLease{lease}, err
}

func (stuckLease) Release() error { return errRelease }

// Arquivo que existe e não se deixa ler é erro, nunca estado vazio.
func TestLeituraNegada(t *testing.T) {
	reads := map[string]func(s *state.Store) error{
		"projects.json": func(s *state.Store) error { _, err := s.Projects(); return err },
		"origins.json":  func(s *state.Store) error { _, _, err := s.Origin(file("x").Ref()); return err },
		"journal.json":  func(*state.Store) error { return fs.ErrPermission }, // só o Lock o lê
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			_, err := scenario(e.store(), func() {})
			must(t, err)
			before := e.files(t)
			s := e.storeOn(denyFS{FS: e.disk, name: filepath.Join(root, name)})
			if err := read(s); !errors.Is(err, fs.ErrPermission) {
				t.Errorf("leitura = %v, quero fs.ErrPermission", err)
			}
			if _, err := s.Lock(context.Background(), domain.CommandInstall); !errors.Is(err, fs.ErrPermission) {
				t.Errorf("Lock = %v, quero fs.ErrPermission", err)
			}
			if after := e.files(t); !maps.Equal(after, before) {
				t.Errorf("o estado mudou: %v", after)
			}
			e.free(t)
		})
	}
}

// O id segue o maior do journal, também quando a poda tirou o começo dele.
func TestIDDepoisDaPoda(t *testing.T) {
	e := newEnv()
	for _, step := range []struct {
		id       string
		applyErr error
	}{{"a", nil}, {"b", errDisk}, {"c", nil}} {
		s := e.open(t)
		id, err := s.Begin(act(domain.EffectCreate, step.id))
		must(t, err)
		must(t, s.Done(id, step.applyErr))
		if step.id == "c" {
			must(t, s.Finish())
		}
		must(t, s.Close())
	}
	if got := e.journal(t); len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Fatalf("depois da poda: %v, quero os ids 2 e 3", got)
	}
	s := e.open(t)
	id, err := s.Begin(act(domain.EffectCreate, "d"))
	if err != nil || id != 4 {
		t.Errorf("Begin = %d, %v; quero 4", id, err)
	}
	must(t, s.Done(id, nil))
	must(t, s.Close())
	must(t, e.open(t).Close())
}

func TestCloseQueNaoSolta(t *testing.T) {
	e := newEnv()
	s, err := state.New(root, e.disk, stuckLock{e.lock}, e.clock).Lock(context.Background(), domain.CommandInstall)
	must(t, err)
	if err := s.Close(); !errors.Is(err, errRelease) {
		t.Errorf("Close = %v, quero o erro do Release", err)
	}
	if err := s.Adopt(file("x")); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("Adopt depois do Close = %v, quero fs.ErrClosed", err)
	}
	if err := s.Close(); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("segundo Close = %v, quero fs.ErrClosed", err)
	}
}

func TestLockQueFalhaENaoSolta(t *testing.T) {
	e := newEnv()
	e.put(t, "origins.json", `{"schema":1,"origins":[`)
	_, err := state.New(root, e.disk, stuckLock{e.lock}, e.clock).Lock(context.Background(), domain.CommandInstall)
	var syntax *json.SyntaxError
	if !errors.Is(err, errRelease) || !errors.As(err, &syntax) {
		t.Errorf("Lock = %v, quero o erro do arquivo e o do Release", err)
	}
}
