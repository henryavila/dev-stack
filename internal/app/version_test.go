package app_test

import (
	"maps"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
)

func collect(t *testing.T, b app.BuildInfo) domain.Item {
	t.Helper()
	var got []domain.Event
	app.Version(b, func(e domain.Event) { got = append(got, e) })
	if len(got) != 1 {
		t.Fatalf("emitiu %d eventos, quer 1", len(got))
	}
	e := got[0]
	if e.Kind != domain.EventItem {
		t.Fatalf("Kind = %q, quer %q", e.Kind, domain.EventItem)
	}
	if e.Item.ID != "version" {
		t.Fatalf("ID = %q, quer %q", e.Item.ID, "version")
	}
	return e.Item
}

func TestVersion(t *testing.T) {
	t.Run("com_revisao", func(t *testing.T) {
		item := collect(t, app.BuildInfo{Known: true, Version: "v1.2.3", Revision: "abc"})
		if item.State != domain.ItemOK {
			t.Errorf("State = %q, quer %q", item.State, domain.ItemOK)
		}
		if item.Label != "devstack v1.2.3" {
			t.Errorf("Label = %q, quer %q", item.Label, "devstack v1.2.3")
		}
		want := map[string]string{"version": "v1.2.3", "revision": "abc"}
		if !maps.Equal(item.Data, want) {
			t.Errorf("Data = %v, quer %v", item.Data, want)
		}
	})

	t.Run("sem_revisao", func(t *testing.T) {
		item := collect(t, app.BuildInfo{Known: true, Version: "v1.2.3"})
		if item.State != domain.ItemOK {
			t.Errorf("State = %q, quer %q", item.State, domain.ItemOK)
		}
		want := map[string]string{"version": "v1.2.3"}
		if !maps.Equal(item.Data, want) {
			t.Errorf("Data = %v, quer %v", item.Data, want)
		}
		if _, ok := item.Data["revision"]; ok {
			t.Errorf("Data tem a chave revision: %v", item.Data)
		}
	})

	t.Run("sem_build", func(t *testing.T) {
		item := collect(t, app.BuildInfo{})
		if item.State != domain.ItemUnverified {
			t.Errorf("State = %q, quer %q", item.State, domain.ItemUnverified)
		}
		if got := domain.ExitFor([]domain.ItemState{item.State}); got != domain.ExitIncomplete {
			t.Errorf("ExitFor = %d, quer %d", got, domain.ExitIncomplete)
		}
	})
}
