package state_test

import (
	"context"
	"fmt"
	"maps"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/state"
)

// scenario é um install inteiro. "old", "changed", "started" e "broken" já
// existiam na máquina; "new" e "half" são criados aqui. begun diz quais
// create tiveram o Begin gravado, isto é, podem ter sido aplicados.
func scenario(s *state.Store) (begun map[string]bool, err error) {
	begun = map[string]bool{}
	session, err := s.Lock(context.Background(), domain.CommandInstall)
	if err != nil {
		return begun, err
	}
	// O processo que morre solta a trava, e nada mais.
	defer func() { _ = session.Close() }()
	if err := session.AddProject(state.Project{ID: "a", Dir: "/a"}); err != nil {
		return begun, err
	}
	for _, id := range []string{"old", "started"} {
		if err := session.Adopt(file(id)); err != nil {
			return begun, err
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
			return begun, err
		}
		if st.effect == domain.EffectCreate {
			begun[st.id] = true
		}
		if err := session.Done(n, st.applyErr); err != nil {
			return begun, err
		}
	}
	return begun, session.Finish()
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
					begun, err := scenario(e.storeOn(&failFS{FS: e.disk, failAt: n, late: late}))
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

// Depois de uma escrita que falhou, a mesma Session tenta de novo e termina.
func TestRepeteDepoisDaFalha(t *testing.T) {
	for _, failAt := range []int{3, 4} { // 1 raiz, 2 Begin, 3 origens, 4 journal
		e := newEnv()
		disk := &failFS{FS: e.disk, failAt: failAt}
		s, err := e.storeOn(disk).Lock(context.Background(), domain.CommandInstall)
		must(t, err)
		id, err := s.Begin(act(domain.EffectCreate, "x"))
		must(t, err)
		if err := s.Done(id, nil); err == nil {
			t.Fatalf("Done passou com falha na escrita %d", failAt)
		}
		disk.failAt = 0
		must(t, s.Done(id, nil))
		must(t, s.Finish())
		must(t, s.Close())
		wantOrigin(t, e.store(), "x", domain.OriginCreated, true)
	}
}
