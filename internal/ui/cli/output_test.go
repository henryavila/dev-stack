package cli_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/ui/cli"
)

// ev monta um evento de item, o único tipo que o Output aceita.
func ev(it domain.Item) domain.Event {
	return domain.Event{Kind: domain.EventItem, Item: it}
}

func TestJSONGolden(t *testing.T) {
	cases := []struct {
		name   string
		events []domain.Event
		want   string
		code   domain.ExitCode
	}{
		{
			name: "version",
			events: []domain.Event{ev(domain.Item{
				ID:    "version",
				State: domain.ItemOK,
				Label: "devstack v0.0.0",
				Data:  map[string]string{"version": "v0.0.0"},
			})},
			want: `{"schema":1,"command":"version","exit":0,"items":[{"id":"version","state":"ok","label":"devstack v0.0.0","data":{"version":"v0.0.0"}}]}` + "\n",
			code: domain.ExitOK,
		},
		{
			name: "vazio",
			want: `{"schema":1,"command":"version","exit":2,"items":[]}` + "\n",
			code: domain.ExitIncomplete,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			o := cli.NewJSON(&buf, domain.CommandVersion)
			for _, e := range c.events {
				o.Emit(e)
			}
			code, err := o.Close()
			if err != nil {
				t.Fatalf("Close() erro = %v", err)
			}
			if code != c.code {
				t.Errorf("Close() código = %d, quer %d", code, c.code)
			}
			if got := buf.String(); got != c.want {
				t.Errorf("saída = %q, quer %q", got, c.want)
			}
		})
	}
}

func TestCloseUsaExitFor(t *testing.T) {
	var zero domain.ItemState
	cases := []struct {
		name   string
		states []domain.ItemState
		want   domain.ExitCode
	}{
		{"nenhum item", nil, domain.ExitIncomplete},
		{"ok", []domain.ItemState{domain.ItemOK}, domain.ExitOK},
		{"fail", []domain.ItemState{domain.ItemFail}, domain.ExitFail},
		{"unverified e fail", []domain.ItemState{domain.ItemUnverified, domain.ItemFail}, domain.ExitIncomplete},
		{"estado zero", []domain.ItemState{zero}, domain.ExitIncomplete},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := domain.ExitFor(c.states); got != c.want {
				t.Fatalf("domain.ExitFor(%q) = %d, a tabela diz %d", c.states, got, c.want)
			}
			var buf bytes.Buffer
			o := cli.NewJSON(&buf, domain.CommandVersion)
			for _, s := range c.states {
				o.Emit(ev(domain.Item{ID: "x", State: s}))
			}
			code, err := o.Close()
			if err != nil {
				t.Fatalf("Close() erro = %v", err)
			}
			if code != c.want {
				t.Errorf("Close() código = %d, quer %d", code, c.want)
			}
		})
	}
}

func TestMesmoFluxo(t *testing.T) {
	events := []domain.Event{
		ev(domain.Item{ID: "a", State: domain.ItemOK, Label: "primeiro"}),
		ev(domain.Item{ID: "b", State: domain.ItemFail, Label: "segundo", Detail: "detalhe"}),
		ev(domain.Item{ID: "c", State: domain.ItemUnverified, Label: "terceiro", Hint: "dica"}),
	}
	var jbuf bytes.Buffer
	jo := cli.NewJSON(&jbuf, domain.CommandVersion)
	for _, e := range events {
		jo.Emit(e)
	}
	jcode, err := jo.Close()
	if err != nil {
		t.Fatalf("JSON Close() erro = %v", err)
	}
	var env cli.Envelope
	if err := json.Unmarshal(jbuf.Bytes(), &env); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	var tbuf bytes.Buffer
	to := cli.NewText(&tbuf, domain.CommandVersion)
	for _, e := range events {
		to.Emit(e)
	}
	tcode, err := to.Close()
	if err != nil {
		t.Fatalf("texto Close() erro = %v", err)
	}
	if tcode != jcode {
		t.Errorf("código texto = %d, JSON = %d", tcode, jcode)
	}
	if len(env.Items) != len(events) {
		t.Fatalf("JSON tem %d itens, quer %d", len(env.Items), len(events))
	}
	var want []string
	for _, it := range env.Items {
		name := it.Label
		if name == "" {
			name = it.ID
		}
		want = append(want, name)
	}
	var got []string
	for _, line := range strings.Split(tbuf.String(), "\n") {
		for _, name := range want {
			if strings.Contains(line, name) {
				got = append(got, name)
				break
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("texto mostra %q, quer %q", got, want)
	}
}

func TestTextoFormato(t *testing.T) {
	cases := []struct {
		name string
		item domain.Item
		want string
	}{
		{
			"completo",
			domain.Item{ID: "id", State: domain.ItemWarn, Label: "rótulo", Detail: "detalhe", Hint: "dica"},
			"warn rótulo\n    detalhe\n    dica: dica\n",
		},
		{"sem label usa id", domain.Item{ID: "id", State: domain.ItemOK}, "ok id\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			o := cli.NewText(&buf, domain.CommandVersion)
			o.Emit(ev(c.item))
			if _, err := o.Close(); err != nil {
				t.Fatalf("Close() erro = %v", err)
			}
			if got := buf.String(); got != c.want {
				t.Errorf("saída = %q, quer %q", got, c.want)
			}
		})
	}
}

// falha é um io.Writer que sempre devolve erro.
type falha struct{}

func (falha) Write([]byte) (int, error) {
	return 0, errors.New("falha de escrita")
}

func TestErroDeEscrita(t *testing.T) {
	cases := []struct {
		name string
		new  func(io.Writer) *cli.Output
	}{
		{"json", func(w io.Writer) *cli.Output { return cli.NewJSON(w, domain.CommandVersion) }},
		{"texto", func(w io.Writer) *cli.Output { return cli.NewText(w, domain.CommandVersion) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := c.new(falha{})
			o.Emit(ev(domain.Item{ID: "x", State: domain.ItemOK}))
			code, err := o.Close()
			if err == nil {
				t.Fatal("Close() erro = nil, quer erro")
			}
			if code != domain.ExitIncomplete {
				t.Errorf("Close() código = %d, quer %d", code, domain.ExitIncomplete)
			}
		})
	}
}

func TestEventoDesconhecido(t *testing.T) {
	var buf bytes.Buffer
	o := cli.NewJSON(&buf, domain.CommandVersion)
	o.Emit(domain.Event{})
	code, err := o.Close()
	if err == nil {
		t.Fatal("Close() erro = nil, quer erro")
	}
	if code != domain.ExitIncomplete {
		t.Errorf("Close() código = %d, quer %d", code, domain.ExitIncomplete)
	}
}

func TestComandoInvalido(t *testing.T) {
	var c domain.Command
	var buf bytes.Buffer
	o := cli.NewJSON(&buf, c)
	code, err := o.Close()
	if err == nil {
		t.Fatal("Close() erro = nil, quer erro")
	}
	if code != domain.ExitIncomplete {
		t.Errorf("Close() código = %d, quer %d", code, domain.ExitIncomplete)
	}
	if buf.Len() != 0 {
		t.Errorf("escreveu %q, quer nada", buf.String())
	}
}

func TestDataCopiado(t *testing.T) {
	data := map[string]string{"k": "v"}
	var buf bytes.Buffer
	o := cli.NewJSON(&buf, domain.CommandVersion)
	o.Emit(ev(domain.Item{ID: "x", State: domain.ItemOK, Data: data}))
	data["k"] = "mudou"
	data["novo"] = "x"
	if _, err := o.Close(); err != nil {
		t.Fatalf("Close() erro = %v", err)
	}
	want := `{"schema":1,"command":"version","exit":0,"items":[{"id":"x","state":"ok","data":{"k":"v"}}]}` + "\n"
	if got := buf.String(); got != want {
		t.Errorf("saída = %s, quer %s", got, want)
	}
}
