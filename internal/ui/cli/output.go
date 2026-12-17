// Package cli formata a saída da CLI: texto e schema 1 em JSON, do mesmo
// fluxo de Event (ADR 0006; ADR 0023). A UI não tem regra: o código de saída
// vem de domain.ExitFor.
package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/henryavila/dev-stack/internal/domain"
)

// Envelope é o documento do schema 1 (ADR 0006; D05-40, D05-41).
type Envelope struct {
	Schema  int             `json:"schema"`            // sempre 1
	Command string          `json:"command,omitempty"` // escolha 7; opcional no schema; o devstack sempre preenche
	Exit    domain.ExitCode `json:"exit"`
	Items   []Item          `json:"items"` // nunca null: sem itens é []
}

// Item é um item do schema 1.
type Item struct {
	ID     string            `json:"id"`
	State  domain.ItemState  `json:"state"`
	Label  string            `json:"label,omitempty"`
	Detail string            `json:"detail,omitempty"`
	Hint   string            `json:"hint,omitempty"`
	Data   map[string]string `json:"data,omitempty"`
}

// Output junta os eventos de um comando e escreve a saída.
type Output struct {
	w     io.Writer
	cmd   domain.Command
	json  bool
	items []Item
	err   error
}

// NewText devolve um Output que escreve texto. Não escreve nada ainda.
func NewText(w io.Writer, c domain.Command) *Output {
	return &Output{w: w, cmd: c, items: []Item{}}
}

// NewJSON devolve um Output que escreve o schema 1 em JSON no Close.
func NewJSON(w io.Writer, c domain.Command) *Output {
	return &Output{w: w, cmd: c, json: true, items: []Item{}}
}

// Emit converte o evento em item e, no modo texto, escreve a linha dele. O
// primeiro erro fica guardado para o Close.
func (o *Output) Emit(e domain.Event) {
	if e.Kind != domain.EventItem {
		o.fail(fmt.Errorf("evento de tipo desconhecido: %q", e.Kind))
		return
	}
	it := Item{
		ID:     e.Item.ID,
		State:  e.Item.State,
		Label:  e.Item.Label,
		Detail: e.Item.Detail,
		Hint:   e.Item.Hint,
		Data:   copyData(e.Item.Data),
	}
	o.items = append(o.items, it)
	if !o.json {
		o.writeItem(it)
	}
}

// Close escreve o que falta e devolve o código de saída, calculado só por
// domain.ExitFor.
func (o *Output) Close() (domain.ExitCode, error) {
	states := make([]domain.ItemState, len(o.items))
	for i, it := range o.items {
		states[i] = it.State
	}
	code := domain.ExitFor(states)
	if !o.cmd.Valid() {
		return domain.ExitIncomplete, fmt.Errorf("comando inválido: %q", o.cmd)
	}
	if o.err != nil {
		return domain.ExitIncomplete, o.err
	}
	if o.json {
		env := Envelope{Schema: 1, Command: string(o.cmd), Exit: code, Items: o.items}
		enc := json.NewEncoder(o.w)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(env); err != nil {
			return domain.ExitIncomplete, err
		}
	}
	return code, nil
}

// fail guarda o primeiro erro visto.
func (o *Output) fail(err error) {
	if o.err == nil {
		o.err = err
	}
}

// writeItem escreve a linha do item no modo texto.
func (o *Output) writeItem(it Item) {
	name := it.Label
	if name == "" {
		name = it.ID
	}
	if _, err := fmt.Fprintf(o.w, "%s %s\n", string(it.State), name); err != nil {
		o.fail(err)
		return
	}
	if it.Detail != "" {
		if _, err := fmt.Fprintf(o.w, "    %s\n", it.Detail); err != nil {
			o.fail(err)
			return
		}
	}
	if it.Hint != "" {
		if _, err := fmt.Fprintf(o.w, "    dica: %s\n", it.Hint); err != nil {
			o.fail(err)
		}
	}
}

// copyData copia o mapa para o chamador não mudar a saída depois.
func copyData(d map[string]string) map[string]string {
	if d == nil {
		return nil
	}
	out := make(map[string]string, len(d))
	for k, v := range d {
		out[k] = v
	}
	return out
}
