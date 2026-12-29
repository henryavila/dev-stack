// Package vaultdisk é o que o cofre faz no disco sem ver valor: o registro do que foi
// aplicado em cada destino, do que o cofre deixou de ter e das pessoas já aceitas, e a
// guarda dos caminhos (ADR 0046). Só vê impressões: nada daqui recebe valor nem a chave.
package vaultdisk

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/henryavila/dev-stack/internal/host"
)

const schema = 1

type ledger struct {
	Schema  int                 `json:"schema"`
	Targets map[string]Record   `json:"targets"`
	People  map[string][]Person `json:"people,omitempty"` // por clone
}

// Book é o applied.json. Targets tem um Record por destino.
type Book struct {
	ledger
	file string
	raw  []byte // o arquivo como está no disco
}

// Read só lê. Arquivo ausente é "nada foi aplicado"; ilegível é erro.
func Read(fsys host.ReadFS, dir string) (*Book, error) {
	b := &Book{ledger: ledger{Schema: schema, Targets: map[string]Record{}}, file: path.Join(dir, "applied.json")}
	raw, err := fsys.ReadFile(b.file)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	var head struct {
		Schema int `json:"schema"`
	}
	if json.Unmarshal(raw, &head) == nil && head.Schema > schema {
		return nil, fmt.Errorf("%s é de uma versão mais nova: atualize o devstack", b.file)
	}
	var l ledger
	if err := json.Unmarshal(raw, &l, json.RejectUnknownMembers(true)); err != nil || l.Schema != schema || l.Targets == nil {
		return nil, fmt.Errorf("%s está ilegível: apague-o, e o devstack volta a comparar com o cofre", b.file)
	}
	b.ledger, b.raw = l, raw
	return b, nil
}

// Save grava o que mudou.
func (b *Book) Save(fsys host.FS) error {
	raw, err := json.Marshal(b.ledger, json.Deterministic(true))
	if err != nil || bytes.Equal(raw, b.raw) {
		return err
	}
	if err := fsys.MkdirAll(path.Dir(b.file), 0o700); err != nil {
		return err
	}
	if err := fsys.WriteFile(b.file, raw, 0o600); err != nil {
		return err
	}
	b.raw = raw
	return nil
}

// Person é alguém da lista do cofre; ID é o SHA-256 da chave pública.
type Person struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Recovery bool   `json:"recovery,omitempty"`
}

// News diz o que mudou na lista do clone desde que ela foi aceita aqui: Text é o que
// muda para a Person.
type News struct {
	Person
	Text string
}

// News compara a lista de hoje com a aceita.
func (b *Book) News(clone string, now []Person) []News {
	was := b.People[clone]
	var out []News
	for _, p := range now {
		i := slices.IndexFunc(was, func(o Person) bool { return o.ID == p.ID })
		switch {
		case i < 0 && p.Recovery:
			out = append(out, News{p, "é novo para esta máquina, vai poder ler todo este cofre e é a chave de recuperação"})
		case i < 0:
			out = append(out, News{p, "é novo para esta máquina, e vai poder ler todo este cofre"})
		case p.Recovery && !was[i].Recovery:
			out = append(out, News{p, "passou a ser a chave de recuperação"})
		case !p.Recovery && was[i].Recovery:
			out = append(out, News{p, "deixou de ser a chave de recuperação"})
		}
	}
	for _, o := range was {
		if !slices.ContainsFunc(now, func(p Person) bool { return p.ID == o.ID }) {
			text := "saiu da lista, e não vai mais abrir o cofre"
			if o.Recovery {
				text = "era a chave de recuperação e saiu da lista, e não vai mais abrir o cofre"
			}
			out = append(out, News{o, text})
		}
	}
	return out
}

// Accept guarda a lista que a pessoa aceitou.
func (b *Book) Accept(clone string, now []Person) {
	if b.People == nil {
		b.People = map[string][]Person{}
	}
	b.People[clone] = now
}
