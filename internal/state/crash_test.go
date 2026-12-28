package state_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/state"
)

// scenario é um install inteiro. "old", "changed", "started" e "broken" já
// existiam na máquina; "new" e "half" são criados aqui. begun diz quais
// create tiveram o Begin gravado, isto é, podem ter sido aplicados. Depois de
// uma falha, heal conserta o disco, e a mesma Session tem de recusar tudo.
func scenario(s *state.Store, heal func()) (begun map[string]bool, err error) {
	begun = map[string]bool{}
	session, err := s.Lock(context.Background(), domain.CommandInstall)
	if err != nil {
		return begun, err
	}
	// O processo que morre solta a trava, e nada mais.
	defer func() { _ = session.Close() }()
	if err = install(session, begun); err != nil {
		heal()
		for name, call := range writes() {
			if call(session) == nil {
				err = errors.Join(err, fmt.Errorf("%w: %s", errAccepted, name))
			}
		}
	}
	return begun, err
}

var errAccepted = errors.New("a Session gravou depois de uma falha")

// writes são os métodos que gravam, sobre os recursos do cenário.
func writes() map[string]func(s *state.Session) error {
	out := map[string]func(s *state.Session) error{
		"AddProject": func(s *state.Session) error { return s.AddProject(state.Project{ID: "b", Dir: "/b"}) },
		"repetido":   func(s *state.Session) error { return s.AddProject(state.Project{ID: "a", Dir: "/a"}) },
		"Begin":      func(s *state.Session) error { _, err := s.Begin(act(domain.EffectStart, "z")); return err },
		"Finish":     func(s *state.Session) error { return s.Finish() },
	}
	for _, id := range []string{"new", "half", "changed"} {
		out["Adopt "+id] = func(s *state.Session) error { return s.Adopt(file(id)) }
	}
	for id := range 7 {
		out[fmt.Sprintf("Done %d", id)] = func(s *state.Session) error { return s.Done(id, nil) }
	}
	return out
}

func install(session *state.Session, begun map[string]bool) error {
	if err := session.AddProject(state.Project{ID: "a", Dir: "/a"}); err != nil {
		return err
	}
	for _, id := range []string{"old", "started"} {
		if err := session.Adopt(file(id)); err != nil {
			return err
		}
	}
	steps := []struct {
		effect   domain.Effect
		id       string
		applyErr error
	}{
		{domain.EffectCreate, "new", nil},
		{domain.EffectRewrite, "changed", nil},
		{domain.EffectStart, "started", nil},
		{domain.EffectRewrite, "new", nil},
		{domain.EffectRewrite, "broken", errDisk},
		{domain.EffectCreate, "half", errDisk},
	}
	for _, st := range steps {
		n, err := session.Begin(act(st.effect, st.id))
		if err != nil {
			return err
		}
		if st.effect == domain.EffectCreate {
			begun[st.id] = true
		}
		if err := session.Done(n, st.applyErr); err != nil {
			return err
		}
	}
	return session.Finish()
}

// checkOrigins confere a propriedade: o que já existia nunca é "criado", e o
// create que pode ter sido aplicado nunca se perde.
func checkOrigins(t *testing.T, s *state.Store, begun map[string]bool) {
	t.Helper()
	for _, id := range []string{"old", "changed", "started", "broken"} {
		got, ok, err := s.Origin(file(id).Ref())
		must(t, err)
		if ok && got != domain.OriginAdopted {
			t.Errorf("%s já existia e ficou %q", id, got)
		}
	}
	for id := range begun {
		wantOrigin(t, s, id, domain.OriginCreated, true)
	}
}

// Queda em cada escrita do install e, para cada uma, em cada escrita da
// retomada; com a escrita que falhou no disco e sem ela.
func TestQuedaEmCadaEscrita(t *testing.T) {
	for _, late := range []bool{false, true} {
		t.Run(fmt.Sprintf("chegou_ao_disco=%v", late), func(t *testing.T) {
			passed := false
			points := 0
			for n := 1; !passed; n++ {
				points = n
				for m := 1; ; m++ {
					e := newEnv()
					disk := &failFS{FS: e.disk, failAt: n, late: late}
					begun, err := scenario(e.storeOn(disk), func() { disk.failAt = 0 })
					if errors.Is(err, errAccepted) {
						t.Error(err)
					}
					passed = err == nil
					e.free(t)
					if crashResume(t, e, begun, m, late) {
						break
					}
				}
				if t.Failed() {
					t.Fatalf("queda na escrita %d", n)
				}
			}
			// Raiz, projeto, 2 adoções, 6 Begin, 6 journals e 5 origens.
			if points < 21 {
				t.Errorf("só %d pontos de queda", points)
			}
		})
	}
}

// crashResume derruba a retomada na escrita m, retoma de novo e confere.
// Verdadeiro quando a retomada passou sem chegar à escrita m.
func crashResume(t *testing.T, e env, begun map[string]bool, m int, late bool) bool {
	t.Helper()
	s, err := e.storeOn(&failFS{FS: e.disk, failAt: m, late: late}).Lock(context.Background(), domain.CommandInstall)
	if err == nil {
		must(t, s.Close())
	}
	e.free(t)
	must(t, e.open(t).Close())
	checkOrigins(t, e.store(), begun)
	before := e.files(t)
	must(t, e.open(t).Close())
	if after := e.files(t); !maps.Equal(after, before) {
		t.Errorf("a retomada repetida mudou o estado: %v", after)
	}
	return err == nil
}

// O Begin que chegou ao disco e devolveu erro: o Adopt do mesmo recurso não
// pode passar, porque a retomada o trocaria para "criado".
func TestAdoptDepoisDeBeginQueFalhou(t *testing.T) {
	e := newEnv()
	disk := &failFS{FS: e.disk, failAt: 2, late: true} // 1 raiz, 2 Begin
	s, err := e.storeOn(disk).Lock(context.Background(), domain.CommandInstall)
	must(t, err)
	if _, err := s.Begin(act(domain.EffectCreate, "x")); !errors.Is(err, errDisk) {
		t.Fatalf("Begin = %v, quero a falha do disco", err)
	}
	disk.failAt = 0
	if err := s.Adopt(file("x")); !errors.Is(err, errDisk) {
		t.Errorf("Adopt = %v, quero recusa que cita a falha", err)
	}
	must(t, s.Close())
	e.free(t)
}
