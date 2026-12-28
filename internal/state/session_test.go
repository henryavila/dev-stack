package state_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/state"
)

// TestDone: a origem depois de cada efeito, terminado, com erro ou
// interrompido, para cada origem anterior.
func TestDone(t *testing.T) {
	var none domain.Origin
	created, adopted := domain.OriginCreated, domain.OriginAdopted
	cases := []struct {
		effect domain.Effect
		had    domain.Origin
		want   domain.Origin
	}{
		{domain.EffectCreate, none, created},
		{domain.EffectCreate, created, created},
		{domain.EffectCreate, adopted, created},
		{domain.EffectStart, none, adopted},
		{domain.EffectStart, created, created},
		{domain.EffectStart, adopted, adopted},
		{domain.EffectRewrite, none, adopted},
		{domain.EffectRewrite, created, created},
		{domain.EffectRewrite, adopted, adopted},
	}
	ends := map[string]func(s *state.Session, id int) error{
		"terminada":    func(s *state.Session, id int) error { return s.Done(id, nil) },
		"com_erro":     func(s *state.Session, id int) error { return s.Done(id, errors.New("senha=abc123")) },
		"interrompida": func(*state.Session, int) error { return nil },
	}
	for name, end := range ends {
		for _, c := range cases {
			t.Run(name+"/"+string(c.effect)+"_"+string(c.had), func(t *testing.T) {
				e := newEnv()
				s := e.open(t)
				if c.had == adopted {
					must(t, s.Adopt(file("x")))
				}
				if c.had == created {
					id, err := s.Begin(act(domain.EffectCreate, "x"))
					must(t, err)
					must(t, s.Done(id, nil))
				}
				id, err := s.Begin(act(c.effect, "x"))
				must(t, err)
				must(t, end(s, id))
				must(t, s.Close())
				must(t, e.open(t).Close())
				wantOrigin(t, e.store(), "x", c.want, true)
				if strings.Contains(e.files(t)["journal.json"], "abc123") {
					t.Error("o texto do erro foi para o journal")
				}
			})
		}
	}
}

// Uma ação interrompida é resolvida uma vez só: não volta por cima do que
// veio depois dela.
func TestRetomadaUmaVez(t *testing.T) {
	e := newEnv()
	s := e.open(t)
	_, err := s.Begin(act(domain.EffectCreate, "x"))
	must(t, err)
	must(t, s.Close())
	wantOrigin(t, e.store(), "x", *new(domain.Origin), false)

	must(t, e.open(t).Close())
	wantOrigin(t, e.store(), "x", domain.OriginCreated, true)

	// O create retomado saiu do host e do registro; o usuário fez o dele.
	must(t, e.disk.Remove(filepath.Join(root, "origins.json")))
	s = e.open(t)
	must(t, s.Adopt(file("x")))
	must(t, s.Close())
	must(t, e.open(t).Close())
	wantOrigin(t, e.store(), "x", domain.OriginAdopted, true)
}

func TestJournalAntesEDepois(t *testing.T) {
	e := newEnv()
	s := e.open(t)
	id, err := s.Begin(act(domain.EffectCreate, "x"))
	must(t, err)
	begun := e.clock.Now()
	want := []journalRow{{ID: id, Op: 1, Stage: "open", Begun: begun}}
	if got := e.journal(t); !slices.Equal(got, want) {
		t.Errorf("depois do Begin: %v, quero %v", got, want)
	}
	e.clock.Advance(time.Minute)
	must(t, s.Done(id, nil))
	want[0].Stage, want[0].Ended = "done", e.clock.Now()
	if got := e.journal(t); !slices.Equal(got, want) {
		t.Errorf("depois do Done: %v, quero %v", got, want)
	}
}

// O hash é o do Spec em JSON com as chaves ordenadas, e só acompanha uma
// reescrita que terminou bem.
func TestHashDoSpec(t *testing.T) {
	e := newEnv()
	s := e.open(t)
	check := func(when, spec string) {
		t.Helper()
		sum := sha256.Sum256([]byte(spec))
		var doc struct {
			Schema  int
			Origins []struct{ Hash string }
		}
		must(t, json.Unmarshal([]byte(e.files(t)["origins.json"]), &doc))
		if doc.Schema != 1 || len(doc.Origins) != 1 || doc.Origins[0].Hash != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: origins.json = %+v, quero schema 1 e hash %x", when, doc, sum)
		}
	}
	must(t, s.Adopt(file("x")))
	check("Adopt", `{"body":"x","mode":"0644"}`)
	rewrite := domain.Action{Effect: domain.EffectRewrite, Resource: domain.Resource{
		Kind: domain.KindFile, ID: "x", Spec: map[string]string{"mode": "0600"},
	}}
	for _, step := range []struct {
		when, spec string
		err        error
	}{
		{"rewrite com erro", `{"body":"x","mode":"0644"}`, errDisk},
		{"rewrite", `{"mode":"0600"}`, nil},
	} {
		id, err := s.Begin(rewrite)
		must(t, err)
		must(t, s.Done(id, step.err))
		check(step.when, step.spec)
	}
}

func TestAdoptMantemCriado(t *testing.T) {
	e := newEnv()
	s := e.open(t)
	id, err := s.Begin(act(domain.EffectCreate, "x"))
	must(t, err)
	must(t, s.Done(id, nil))
	must(t, s.Adopt(file("x")))
	wantOrigin(t, e.store(), "x", domain.OriginCreated, true)
}

func TestFinishPoda(t *testing.T) {
	e := newEnv()
	run := func(id string, applyErr error) *state.Session {
		s := e.open(t)
		n, err := s.Begin(act(domain.EffectCreate, id))
		must(t, err)
		must(t, s.Done(n, applyErr))
		return s
	}
	must(t, run("a", nil).Close())
	must(t, run("b", errDisk).Close())
	s := e.open(t)
	_, err := s.Begin(act(domain.EffectCreate, "c"))
	must(t, err)
	if err := s.Finish(); err == nil {
		t.Error("Finish com ação aberta passou")
	}
	must(t, s.Close())
	s = run("d", nil)
	if got := len(e.journal(t)); got != 4 {
		t.Fatalf("antes do Finish: %d entradas, quero 4", got)
	}
	must(t, s.Finish())
	must(t, s.Close())
	var got []string
	for _, r := range e.journal(t) {
		got = append(got, r.Stage)
	}
	if want := []string{"failed", "resumed", "done"}; !slices.Equal(got, want) {
		t.Errorf("depois do Finish: %v, quero %v", got, want)
	}
}

func TestAddProject(t *testing.T) {
	first := state.Project{ID: "app", Dir: "/src/app", CommonDir: "/src/app/.git"}
	plain := state.Project{ID: "app", Dir: "/src/app"}
	cases := []struct {
		name string
		had  state.Project
		add  state.Project
		err  error
		want int
	}{
		{"novo", first, state.Project{ID: "other", Dir: "/src/other"}, nil, 2},
		{"repetido", first, first, nil, 1},
		{"repetido_com_barra", first, state.Project{ID: "app", Dir: "/src/app/", CommonDir: "/src/app/.git"}, nil, 1},
		{"worktree", first, state.Project{ID: "app", Dir: "/src/wt", CommonDir: "/src/app/.git/"}, nil, 2},
		{"outra_pasta", first, state.Project{ID: "app", Dir: "/src/copy", CommonDir: "/src/copy/.git"}, state.ErrProjectID, 1},
		{"outra_pasta_sem_git", plain, state.Project{ID: "app", Dir: "/src/copy"}, state.ErrProjectID, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.mkdir(t, "/src/app/.git", "/src/copy")
			s := e.open(t)
			must(t, s.AddProject(c.had))
			if err := s.AddProject(c.add); !errors.Is(err, c.err) {
				t.Fatalf("AddProject = %v, quero %v", err, c.err)
			}
			got, err := e.store().Projects()
			must(t, err)
			if len(got) != c.want || got[0] != c.had {
				t.Errorf("Projects = %v, quero %d, o primeiro %v", got, c.want, c.had)
			}
		})
	}
}

// Uma pasta tem um registro só: o id novo troca o que havia, no mesmo lugar,
// salvo se ele já é de outro repositório.
func TestAddProjectTrocaID(t *testing.T) {
	app := state.Project{ID: "app", Dir: "/src/app", CommonDir: "/src/app/.git"}
	other := state.Project{ID: "other", Dir: "/src/other", CommonDir: "/src/other/.git"}
	cases := []struct {
		name string
		add  state.Project
		err  error
		want state.Project
	}{
		{"id_livre", state.Project{ID: "novo", Dir: "/src/app/", CommonDir: "/src/git"}, nil,
			state.Project{ID: "novo", Dir: "/src/app", CommonDir: "/src/git"}},
		{"mesmo_id_sem_git", state.Project{ID: "app", Dir: "/src/app"}, nil, app},
		{"id_de_outra_pasta", state.Project{ID: "other", Dir: "/src/app", CommonDir: "/src/app/.git"}, state.ErrProjectID, app},
		{"id_da_worktree", state.Project{ID: "other", Dir: "/src/app", CommonDir: "/src/other/.git"}, nil,
			state.Project{ID: "other", Dir: "/src/app", CommonDir: "/src/other/.git"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.mkdir(t, "/src/app/.git", "/src/other/.git")
			s := e.open(t)
			must(t, s.AddProject(app))
			must(t, s.AddProject(other))
			if err := s.AddProject(c.add); !errors.Is(err, c.err) {
				t.Fatalf("AddProject = %v, quero %v", err, c.err)
			}
			got, err := e.store().Projects()
			must(t, err)
			if want := []state.Project{c.want, other}; !slices.Equal(got, want) {
				t.Errorf("Projects = %v, quero %v", got, want)
			}
		})
	}
}

// A mesma pasta com o mesmo id atualiza a pasta git comum, e só quando ela vem
// e difere: o projeto registrado antes do git init passa a aceitar a worktree.
func TestAddProjectPastaGit(t *testing.T) {
	out := state.Project{ID: "app", Dir: "/src/app"}
	in := state.Project{ID: "app", Dir: "/src/app", CommonDir: "/src/app/.git"}
	moved := state.Project{ID: "app", Dir: "/src/app", CommonDir: "/src/git"}
	wt := state.Project{ID: "app", Dir: "/src/wt", CommonDir: "/src/app/.git"}
	cases := []struct {
		name   string
		had    []state.Project
		add    state.Project
		err    error
		writes int
		want   []state.Project
	}{
		{"git_init_depois", []state.Project{out}, in, nil, 1, []state.Project{in}},
		{"vazio_nao_apaga", []state.Project{in}, out, nil, 0, []state.Project{in}},
		{"igual_nao_escreve", []state.Project{in}, in, nil, 0, []state.Project{in}},
		{"troca", []state.Project{in}, moved, nil, 1, []state.Project{moved}},
		{"com_worktree_nao_casa", []state.Project{in, wt}, moved, state.ErrProjectID, 0, []state.Project{in, wt}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.mkdir(t, "/src/app/.git", "/src/wt")
			s := e.open(t)
			for _, p := range c.had {
				must(t, s.AddProject(p))
			}
			must(t, s.Close())
			disk := &failFS{FS: e.disk}
			s, err := e.storeOn(disk).Lock(context.Background(), domain.CommandInstall)
			must(t, err)
			before := disk.writes
			if err := s.AddProject(c.add); !errors.Is(err, c.err) {
				t.Fatalf("AddProject = %v, quero %v", err, c.err)
			}
			got, err := e.store().Projects()
			must(t, err)
			if disk.writes-before != c.writes || !slices.Equal(got, c.want) {
				t.Errorf("%d escritas e %v; quero %d e %v", disk.writes-before, got, c.writes, c.want)
			}
		})
	}
	// Depois da atualização, a worktree do repositório entra.
	e := newEnv()
	s := e.open(t)
	must(t, s.AddProject(out))
	must(t, s.AddProject(in))
	must(t, s.AddProject(wt))
}

func TestRecusas(t *testing.T) {
	cases := map[string]func(s *state.Session) error{
		"id_vazio":       func(s *state.Session) error { return s.AddProject(state.Project{Dir: "/a"}) },
		"pasta_relativa": func(s *state.Session) error { return s.AddProject(state.Project{ID: "a", Dir: "b"}) },
		"pasta_nao_utf8": func(s *state.Session) error { return s.AddProject(state.Project{ID: "a", Dir: "/\xff"}) },
		"sem_efeito":     func(s *state.Session) error { _, err := s.Begin(domain.Action{Resource: file("x")}); return err },
		"read":           func(s *state.Session) error { _, err := s.Begin(act(domain.EffectRead, "x")); return err },
		"destructive":    func(s *state.Session) error { _, err := s.Begin(act(domain.EffectDestructive, "x")); return err },
		"sem_nome":       func(s *state.Session) error { _, err := s.Begin(act(domain.EffectCreate, "")); return err },
		"ja_aberta":      func(s *state.Session) error { _, err := s.Begin(act(domain.EffectStart, "open")); return err },
		"adota_sem_nome": func(s *state.Session) error { return s.Adopt(file("")) },
		"adota_aberta":   func(s *state.Session) error { return s.Adopt(file("open")) },
		"done_estranho":  func(s *state.Session) error { return s.Done(99, nil) },
		"done_repetido":  func(s *state.Session) error { return s.Done(1, nil) },
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			s := e.open(t)
			id, err := s.Begin(act(domain.EffectStart, "done"))
			must(t, err)
			must(t, s.Done(id, nil))
			_, err = s.Begin(act(domain.EffectCreate, "open"))
			must(t, err)
			before := e.files(t)
			if err := call(s); err == nil {
				t.Error("passou, quero erro")
			}
			if after := e.files(t); !maps.Equal(after, before) {
				t.Errorf("a recusa mudou o estado: %v", after)
			}
		})
	}
}

func TestDepoisDoClose(t *testing.T) {
	calls := map[string]func(s *state.Session) error{
		"AddProject": func(s *state.Session) error { return s.AddProject(state.Project{ID: "a", Dir: "/a"}) },
		"Begin":      func(s *state.Session) error { _, err := s.Begin(act(domain.EffectCreate, "x")); return err },
		"Done":       func(s *state.Session) error { return s.Done(1, nil) },
		"Adopt":      func(s *state.Session) error { return s.Adopt(file("y")) },
		"Finish":     func(s *state.Session) error { return s.Finish() },
		"Close":      func(s *state.Session) error { return s.Close() },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			s := e.open(t)
			_, err := s.Begin(act(domain.EffectCreate, "open"))
			must(t, err)
			must(t, s.Close())
			e.free(t)
			before := e.files(t)
			if err := call(s); !errors.Is(err, fs.ErrClosed) {
				t.Errorf("%s = %v, quero fs.ErrClosed", name, err)
			}
			if after := e.files(t); !maps.Equal(after, before) {
				t.Errorf("mudou o estado: %v", after)
			}
		})
	}
}

func TestTravaOcupada(t *testing.T) {
	e := newEnv()
	s := e.open(t)
	_, err := s.Begin(act(domain.EffectCreate, "x"))
	must(t, err)
	before := e.files(t)
	_, err = e.store().Lock(context.Background(), domain.CommandProjectAdd)
	var busy *host.BusyError
	if !errors.As(err, &busy) || busy.Holder != domain.CommandInstall {
		t.Errorf("Lock = %v, quero *BusyError do install", err)
	}
	if after := e.files(t); !maps.Equal(after, before) {
		t.Errorf("mudou o estado: %v", after)
	}
	must(t, s.Close())
	e.free(t)
}
