package state_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
	"github.com/henryavila/dev-stack/internal/testkit"
)

const root = "/base/devstack"

var errDisk = errors.New("disco cheio")

// failFS falha da enésima escrita em diante, como um processo que morreu ali.
// Com late, a enésima chega ao disco antes da falha. failAt 0 nunca falha.
type failFS struct {
	host.FS
	failAt, writes int
	late           bool
}

func (f *failFS) step(write func() error) error {
	f.writes++
	if f.failAt == 0 || f.writes < f.failAt {
		return write()
	}
	if f.late && f.writes == f.failAt {
		if err := write(); err != nil {
			return err
		}
	}
	return errDisk
}

func (f *failFS) MkdirAll(name string, perm fs.FileMode) error {
	return f.step(func() error { return f.FS.MkdirAll(name, perm) })
}

func (f *failFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return f.step(func() error { return f.FS.WriteFile(name, data, perm) })
}

func (f *failFS) Remove(name string) error {
	return f.step(func() error { return f.FS.Remove(name) })
}

// env é uma máquina: o disco e a trava sobrevivem ao Store.
type env struct {
	disk  *testkit.FS
	lock  *testkit.Lock
	clock *testkit.Clock
}

func newEnv() env {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	return env{disk: testkit.NewFS(), lock: testkit.NewLock(), clock: testkit.NewClock(now)}
}

func (e env) store() *state.Store { return state.New(root, e.disk, e.lock, e.clock) }

func (e env) storeOn(f host.FS) *state.Store { return state.New(root, f, e.lock, e.clock) }

func (e env) open(t *testing.T) *state.Session {
	t.Helper()
	s, err := e.store().Lock(context.Background(), domain.CommandInstall)
	must(t, err)
	return s
}

// put grava um arquivo do estado como outra execução o deixaria.
func (e env) put(t *testing.T, name, data string) {
	t.Helper()
	must(t, e.disk.MkdirAll(root, 0o700))
	must(t, e.disk.WriteFile(filepath.Join(root, name), []byte(data), 0o600))
}

// files devolve o conteúdo de tudo o que há na raiz.
func (e env) files(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := e.disk.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return out
	}
	must(t, err)
	for _, d := range entries {
		data, err := e.disk.ReadFile(filepath.Join(root, d.Name()))
		must(t, err)
		out[d.Name()] = string(data)
	}
	return out
}

func (e env) free(t *testing.T) {
	t.Helper()
	lease, err := e.lock.TryAcquire(context.Background(), domain.CommandInstall)
	if err != nil {
		t.Fatalf("a trava ficou presa: %v", err)
	}
	must(t, lease.Release())
}

type journalRow struct {
	ID, Op int
	Stage  string
	Begun  time.Time
	Ended  time.Time
}

func (e env) journal(t *testing.T) []journalRow {
	t.Helper()
	var doc struct{ Entries []journalRow }
	must(t, json.Unmarshal([]byte(e.files(t)["journal.json"]), &doc))
	return doc.Entries
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func file(id string) domain.Resource {
	return domain.Resource{Kind: domain.KindFile, ID: id, Spec: map[string]string{"mode": "0644", "body": id}}
}

func act(effect domain.Effect, id string) domain.Action {
	return domain.Action{Effect: effect, Resource: file(id)}
}

func wantOrigin(t *testing.T, s *state.Store, id string, want domain.Origin, wantOK bool) {
	t.Helper()
	got, ok, err := s.Origin(file(id).Ref())
	if err != nil || ok != wantOK || got != want {
		t.Errorf("Origin(%s) = %q, %v, %v; quero %q, %v", id, got, ok, err, want, wantOK)
	}
}
