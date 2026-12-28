package state_test

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/state"
)

func originsJSON(rows ...string) string {
	return `{"schema":1,"origins":[` + strings.Join(rows, ",") + `]}`
}

func projectsJSON(rows ...string) string {
	return `{"schema":1,"projects":[` + strings.Join(rows, ",") + `]}`
}

func projectRow(id, dir string) string {
	return `{"id":"` + id + `","dir":"` + dir + `","common_dir":""}`
}

func originRow(kind, id, origin, hash string) string {
	return `{"kind":"` + kind + `","id":"` + id + `","origin":"` + origin + `","hash":"` + hash + `"}`
}

func journalJSON(rows ...string) string {
	return `{"schema":1,"entries":[` + strings.Join(rows, ",") + `]}`
}

func entryRow(id, op, effect, resource, stage string) string {
	return `{"id":` + id + `,"op":` + op + `,"effect":"` + effect + `","kind":"file","resource":"` + resource +
		`","hash":"` + strings.Repeat("a", 64) + `","stage":"` + stage + `","begun":"2026-12-23T10:00:00Z"}`
}

type badCase struct{ name, file, data string }

func badProjects() []badCase {
	return []badCase{
		{"projetos_cortado", "projects.json", `{"schema":1,"projects":[{"id":"a"`},
		{"projetos_schema_2", "projects.json", `{"schema":2,"projects":[],"novo":{}}`},
		{"projetos_sem_pasta", "projects.json", `{"schema":1,"projects":[{"id":"a","dir":"","common_dir":""}]}`},
		{"projetos_pasta_com_barra", "projects.json", projectsJSON(projectRow("a", "/a/"))},
		{"projetos_pasta_com_ponto_ponto", "projects.json", projectsJSON(projectRow("a", "/a/../b"))},
		{"projetos_comum_com_barra", "projects.json", `{"schema":1,"projects":[{"id":"a","dir":"/a","common_dir":"/a/.git/"}]}`},
		{"projetos_sem_lista", "projects.json", `{"schema":1}`},
		{"projetos_pasta_repetida", "projects.json", projectsJSON(projectRow("a", "/a"), projectRow("b", "/a"))},
		{"projetos_pasta_repetida_com_barra", "projects.json", projectsJSON(projectRow("a", "/a"), projectRow("b", "/a/"))},
		{"projetos_lista_repetida", "projects.json", `{"schema":1,"projects":[` + projectRow("a", "/a") + `],"projects":[]}`},
		{"projetos_caixa", "projects.json", `{"schema":1,"Projects":[]}`},
	}
}

// Arquivo que não se entende é erro, solta a trava e fica como estava, assim
// como os outros dois: a retomada pendente não é gravada.
func TestArquivoRuim(t *testing.T) {
	h := strings.Repeat("a", 64)
	good := entryRow("1", "1", "create", "x", "open")
	cases := []badCase{
		{"origens_vazio", "origins.json", ``},
		{"origens_cortado", "origins.json", originsJSON(originRow("file", "x", "adopted", h))[:60]},
		{"origens_schema_2", "origins.json", `{"schema":2,"origins":[]}`},
		{"origens_sem_schema", "origins.json", `{"origins":[]}`},
		{"origens_sem_lista", "origins.json", `{"schema":1,"origins":null}`},
		{"origens_campo_novo", "origins.json", `{"schema":1,"origins":[],"extra":1}`},
		{"origens_sobra", "origins.json", originsJSON() + `{}`},
		{"origens_valor_novo", "origins.json", originsJSON(originRow("file", "x", "outra", h))},
		{"origens_tipo_novo", "origins.json", originsJSON(originRow("outro", "x", "adopted", h))},
		{"origens_hash_curto", "origins.json", originsJSON(originRow("file", "x", "adopted", "aa"))},
		{"origens_repetida", "origins.json", originsJSON(originRow("file", "x", "adopted", h), originRow("file", "x", "created", h))},
		{"origens_lista_repetida", "origins.json", `{"schema":1,"origins":[` + originRow("file", "x", "adopted", h) + `],"origins":[]}`},
		{"origens_lista_repetida_herda", "origins.json", `{"schema":1,"origins":[` + originRow("file", "x", "created", h) +
			`],"origins":[{"kind":"file","id":"y","hash":"` + h + `"}]}`},
		{"origens_origem_repetida", "origins.json", originsJSON(`{"kind":"file","id":"x","origin":"adopted","origin":"created","hash":"` + h + `"}`)},
		{"origens_origem_caixa", "origins.json", originsJSON(`{"kind":"file","id":"x","origin":"adopted","Origin":"created","hash":"` + h + `"}`)},
		{"origens_so_caixa", "origins.json", originsJSON(`{"kind":"file","id":"x","ORIGIN":"created","hash":"` + h + `"}`)},
		{"origens_letra_parecida", "origins.json", originsJSON(`{"kind":"file","id":"x","origin":"adopted","ha\u017fh":"` + h + `"}`)},
		{"origens_repetida_com_escape", "origins.json", originsJSON(`{"kind":"file","id":"x","origin":"adopted","\u006frigin":"created","hash":"` + h + `"}`)},
		{"origens_schema_repetido", "origins.json", `{"schema":2,"schema":1,"origins":[]}`},
		{"journal_lista_repetida", "journal.json", `{"schema":1,"entries":[` + good + `],"entries":[]}`},
		{"journal_situacao_repetida", "journal.json", journalJSON(good[:len(good)-1] + `,"stage":"done"}`)},
		{"journal_caixa", "journal.json", journalJSON(good[:len(good)-1] + `,"Stage":"done"}`)},
		{"journal_cortado", "journal.json", journalJSON(good)[:80]},
		{"journal_schema_2", "journal.json", `{"schema":2,"entries":[]}`},
		{"journal_sem_lista", "journal.json", `{"schema":1}`},
		{"journal_efeito_novo", "journal.json", journalJSON(entryRow("1", "1", "outro", "x", "open"))},
		{"journal_situacao_nova", "journal.json", journalJSON(entryRow("1", "1", "create", "x", "outra"))},
		{"journal_sem_nome", "journal.json", journalJSON(entryRow("1", "1", "create", "", "open"))},
		{"journal_id_repetido", "journal.json", journalJSON(good, entryRow("1", "1", "create", "y", "done"))},
		{"journal_op_volta", "journal.json", journalJSON(entryRow("1", "2", "create", "x", "done"), entryRow("2", "1", "create", "y", "done"))},
		{"journal_aberta_no_meio", "journal.json", journalJSON(good, entryRow("2", "1", "start", "x", "done"))},
	}
	for _, c := range slices.Concat(badProjects(), cases) {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv()
			e.put(t, "journal.json", journalJSON(good))
			e.put(t, c.file, c.data)
			before := e.files(t)
			_, err := e.store().Lock(context.Background(), domain.CommandInstall)
			if err == nil || !strings.Contains(err.Error(), filepath.Join(root, c.file)) {
				t.Errorf("Lock = %v, quero erro que cita %s", err, c.file)
			}
			if after := e.files(t); !maps.Equal(after, before) {
				t.Errorf("o estado mudou: %v", after)
			}
			e.free(t)
		})
	}
}

// O schema maior é dito antes das chaves que só ele conhece.
func TestSchemaAntesDasChaves(t *testing.T) {
	e := newEnv()
	e.put(t, "projects.json", `{"schema":2,"byDir":{}}`)
	if _, err := e.store().Projects(); err == nil || !strings.Contains(err.Error(), "schema 2;") {
		t.Errorf("Projects = %v, quero o erro do schema 2", err)
	}
}

// Ler não trava nem escreve, nem com ação interrompida no journal.
func TestLeituraNaoEscreve(t *testing.T) {
	for name, seed := range map[string]bool{"sem_estado": false, "com_estado": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			if seed {
				e.put(t, "journal.json", journalJSON(entryRow("1", "1", "create", "x", "open")))
				e.put(t, "origins.json", originsJSON())
			}
			lease, err := e.lock.TryAcquire(context.Background(), domain.CommandInstall)
			must(t, err)
			defer func() { must(t, lease.Release()) }()
			disk := &failFS{FS: e.disk}
			s := e.storeOn(disk)
			all, err := s.Projects()
			if err != nil || len(all) != 0 {
				t.Errorf("Projects = %v, %v; quero vazio", all, err)
			}
			wantOrigin(t, s, "x", *new(domain.Origin), false)
			if disk.writes != 0 {
				t.Errorf("%d escritas numa leitura", disk.writes)
			}
		})
	}
}

func TestLeituraDeArquivoRuim(t *testing.T) {
	e := newEnv()
	e.put(t, "projects.json", `{"schema":2}`)
	e.put(t, "origins.json", `{"schema":1,"origins":[`)
	if _, err := e.store().Projects(); err == nil {
		t.Error("Projects leu schema 2")
	}
	if _, ok, err := e.store().Origin(file("x").Ref()); err == nil || ok {
		t.Errorf("Origin = %v, %v; quero erro", ok, err)
	}
}

// Os modos pedidos: 0700 na raiz e 0600 em cada arquivo.
func TestModos(t *testing.T) {
	e := newEnv()
	s := e.open(t)
	must(t, s.AddProject(state.Project{ID: "a", Dir: "/a"}))
	id, err := s.Begin(act(domain.EffectCreate, "x"))
	must(t, err)
	must(t, s.Done(id, nil))
	must(t, s.Close())
	for name, want := range map[string]string{
		"": "drwx------", "projects.json": "-rw-------",
		"journal.json": "-rw-------", "origins.json": "-rw-------",
	} {
		info, err := e.disk.Stat(filepath.Join(root, name))
		must(t, err)
		if got := info.Mode().String(); got != want {
			t.Errorf("modo de %q = %s, quero %s", name, got, want)
		}
	}
}
