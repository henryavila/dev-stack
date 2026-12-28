package state

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/henryavila/dev-stack/internal/domain"
)

func hashOf(c string) string { return strings.Repeat(c, 64) }

func opened(id int, effect domain.Effect, hash string) entry {
	return entry{ID: id, Op: 1, Effect: effect, Kind: domain.KindFile, Name: "x", Hash: hash, Stage: stageOpen}
}

func at(s stage, e entry) entry {
	e.Stage = s
	return e
}

// A retomada como função pura: cada linha do ADR 0026, item 6.
func TestResolveOpen(t *testing.T) {
	ref := domain.Ref{Kind: domain.KindFile, ID: "x"}
	created := record{origin: domain.OriginCreated, hash: hashOf("a")}
	adopted := record{origin: domain.OriginAdopted, hash: hashOf("a")}
	b := hashOf("b")
	create, start, rewrite := domain.EffectCreate, domain.EffectStart, domain.EffectRewrite
	cases := []struct {
		name    string
		had     origins
		journal []entry
		want    origins
	}{
		{"journal_vazio", origins{ref: adopted}, nil, origins{ref: adopted}},
		{"create_sem_origem", origins{}, []entry{opened(1, create, b)}, origins{ref: {domain.OriginCreated, b}}},
		{"create_sobre_criado", origins{ref: created}, []entry{opened(1, create, b)}, origins{ref: {domain.OriginCreated, b}}},
		{"create_sobre_adotado", origins{ref: adopted}, []entry{opened(1, create, b)}, origins{ref: {domain.OriginCreated, b}}},
		{"start_sem_origem", origins{}, []entry{opened(1, start, b)}, origins{ref: {domain.OriginAdopted, b}}},
		{"start_sobre_criado", origins{ref: created}, []entry{opened(1, start, b)}, origins{ref: created}},
		{"start_sobre_adotado", origins{ref: adopted}, []entry{opened(1, start, b)}, origins{ref: adopted}},
		{"rewrite_sem_origem", origins{}, []entry{opened(1, rewrite, b)}, origins{ref: {domain.OriginAdopted, b}}},
		{"rewrite_sobre_criado", origins{ref: created}, []entry{opened(1, rewrite, b)}, origins{ref: created}},
		{"rewrite_sobre_adotado", origins{ref: adopted}, []entry{opened(1, rewrite, b)}, origins{ref: adopted}},
		{"create_terminado_nao_volta", origins{ref: adopted}, []entry{at(stageDone, opened(1, create, b))}, origins{ref: adopted}},
		{"create_com_erro_nao_volta", origins{ref: adopted}, []entry{at(stageFailed, opened(1, create, b))}, origins{ref: adopted}},
		{"create_ja_retomado_nao_volta", origins{ref: adopted}, []entry{at(stageResumed, opened(1, create, b))}, origins{ref: adopted}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			had, journal := maps.Clone(c.had), slices.Clone(c.journal)
			got := resolveOpen(journal, had)
			if !maps.Equal(got, c.want) {
				t.Errorf("retomada = %v, quero %v", got, c.want)
			}
			if again := resolveOpen(journal, got); !maps.Equal(again, got) {
				t.Errorf("repetida = %v, quero %v", again, got)
			}
			if !maps.Equal(had, c.had) || !slices.Equal(journal, c.journal) {
				t.Error("a retomada mudou a entrada")
			}
			if closed := closeOpen(journal, time.Time{}); slices.ContainsFunc(closed, isOpen) {
				t.Errorf("sobrou ação aberta: %v", closed)
			}
		})
	}
}
