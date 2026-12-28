package seal

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/pelletier/go-toml/v2"
)

// escolha do executor: bytes de cada arquivo TOML. O go-toml leva tempo ao
// quadrado do número de chaves; no limite, um arquivo hostil custa segundos.
const maxTOML = 512 << 10

// Recipient é uma pessoa da lista: a chave pública dela abre o cofre.
type Recipient struct {
	Name     string `toml:"name" json:"name"`
	Key      string `toml:"key" json:"key"`
	Recovery bool   `toml:"recovery,omitempty" json:"recovery"`
}

// Pending é uma chave que Member podia ler quando saiu da lista. Since e
// Rotated são datas AAAA-MM-DD; Rotated vazio é rotação por fazer.
type Pending struct {
	ID      string `toml:"id" json:"id"`
	Member  string `toml:"member" json:"member"`
	Since   string `toml:"since" json:"since"`
	Rotated string `toml:"rotated,omitempty" json:"rotated"`
}

// As tags json são da leitura (readTOML); as toml, da gravação.
type (
	recipientsDoc struct {
		Schema    int         `toml:"schema" json:"schema"`
		Recipient []Recipient `toml:"recipient,omitempty" json:"recipient"`
	}
	rotationDoc struct {
		Schema  int       `toml:"schema" json:"schema"`
		Pending []Pending `toml:"pending,omitempty" json:"pending"`
	}
)

// ParseRecipients lê o recipients.toml e recusa a lista que o Encrypt recusa.
func ParseRecipients(b []byte) ([]Recipient, error) {
	var doc recipientsDoc
	if err := readTOML("recipients.toml", b, &doc); err != nil {
		return nil, err
	}
	if _, err := ageRecipients(doc.Recipient); err != nil {
		return nil, err
	}
	return doc.Recipient, nil
}

// FormatRecipients grava a lista na ordem dada.
func FormatRecipients(r []Recipient) ([]byte, error) {
	if _, err := ageRecipients(r); err != nil {
		return nil, err
	}
	return writeTOML("recipients.toml", recipientsDoc{schemaVersion, r})
}

// ParseRotation lê o rotation.toml.
func ParseRotation(b []byte) ([]Pending, error) {
	var doc rotationDoc
	if err := readTOML("rotation.toml", b, &doc); err != nil {
		return nil, err
	}
	if err := checkPending(doc.Pending); err != nil {
		return nil, err
	}
	return doc.Pending, nil
}

// FormatRotation grava as rotações na ordem dada.
func FormatRotation(p []Pending) ([]byte, error) {
	if err := checkPending(p); err != nil {
		return nil, err
	}
	return writeTOML("rotation.toml", rotationDoc{schemaVersion, p})
}

// ageRecipients confere a lista e devolve as chaves. O erro não mostra a
// chave: alguém pode ter colado ali a identidade.
func ageRecipients(list []Recipient) ([]age.Recipient, error) {
	var out []age.Recipient
	names, keys, recovery := map[string]bool{}, map[string]bool{}, 0
	for i, r := range list {
		key, err := age.ParseHybridRecipient(r.Key)
		bad := ""
		switch {
		case !label(r.Name):
			bad = "name" + badLabel
		case names[r.Name]:
			bad = "name repetido"
		case strings.HasPrefix(r.Key, "age1") && strings.Count(r.Key, "1") == 1: // o bech32 não usa o 1 nos dados
			bad = "key: " + oldKey
		case err != nil || key.String() != r.Key:
			bad = "key não é uma chave pública age1pq1…"
		case keys[r.Key]:
			bad = "key repetida"
		}
		if bad != "" {
			return nil, fmt.Errorf("recipients.toml: recipient %d: %s", i+1, bad)
		}
		names[r.Name], keys[r.Key] = true, true
		out = append(out, key)
		if r.Recovery {
			recovery++
		}
	}
	if recovery != 1 {
		return nil, fmt.Errorf("recipients.toml: recovery: %d pessoas marcadas; tem de haver exatamente uma", recovery)
	}
	return out, nil
}

func checkPending(list []Pending) error {
	for i, p := range list {
		// A chave pode ter barra: num glob, ela é o caminho do arquivo.
		parts := strings.SplitN(p.ID, "/", 3)
		_, since := time.Parse(time.DateOnly, p.Since)
		_, rotated := time.Parse(time.DateOnly, p.Rotated)
		bad := ""
		switch {
		case !label(p.ID) || len(parts) != 3 || slices.Contains(parts, ""):
			bad = "id não é <escopo>/<item>/<chave>"
		case !label(p.Member):
			bad = "member" + badLabel
		case since != nil:
			bad = "since não é uma data AAAA-MM-DD"
		case p.Rotated != "" && rotated != nil:
			bad = "rotated não é uma data AAAA-MM-DD"
		}
		if bad != "" {
			return fmt.Errorf("rotation.toml: pending %d: %s", i+1, bad)
		}
	}
	return nil
}

// readTOML lê b em doc. O schema vem primeiro, para um arquivo de outra versão
// não sair como chave desconhecida. Os erros dizem o lugar, nunca o texto dele.
//
// Quem recusa a chave desconhecida é o encoding/json/v2: o go-toml a aceita em
// outra caixa e copia o arquivo para cada uma, minutos num arquivo hostil.
func readTOML(file string, b []byte, doc any) error {
	if len(b) > maxTOML {
		return tooBig(file, maxTOML)
	}
	var raw map[string]any
	if err := toml.Unmarshal(b, &raw); err != nil {
		at := &toml.DecodeError{}
		errors.As(err, &at)
		line, _ := at.Position()
		return fmt.Errorf("%s: linha %d: TOML inválido", file, line)
	}
	if raw["schema"] != any(int64(schemaVersion)) {
		return fmt.Errorf("%s: schema: esta versão do devstack lê só o %d", file, schemaVersion)
	}
	text, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(text, doc, json.RejectUnknownMembers(true))
	}
	if err != nil {
		at := &json.SemanticError{}
		errors.As(err, &at)
		return fmt.Errorf("%s: chave desconhecida ou valor de tipo errado em %q, contando do 0", file, at.JSONPointer.Parent()+"/")
	}
	return nil
}

func writeTOML(file string, doc any) ([]byte, error) {
	b, err := toml.Marshal(doc)
	if err == nil && len(b) > maxTOML {
		return nil, tooBig(file, maxTOML)
	}
	return b, err
}
