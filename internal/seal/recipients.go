package seal

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/pelletier/go-toml/v2"
)

// escolha do executor: bytes de cada arquivo TOML e de cada linha, e linhas com
// conteúdo por tabela. Trinta mil rotações (20 projetos, 50 chaves, 30 saídas) medem 4 MiB.
const (
	maxRecipients = 512 << 10
	maxRotation   = 8 << 20
	maxLine       = 4 << 10
	maxTableLines = 20
)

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
	if err := readTOML("recipients.toml", "recipient", b, maxRecipients, &doc); err != nil {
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
	return writeTOML("recipients.toml", maxRecipients, recipientsDoc{schemaVersion, r})
}

// ParseRotation lê o rotation.toml.
func ParseRotation(b []byte) ([]Pending, error) {
	var doc rotationDoc
	if err := readTOML("rotation.toml", "pending", b, maxRotation, &doc); err != nil {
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
	return writeTOML("rotation.toml", maxRotation, rotationDoc{schemaVersion, p})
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
		case !label(r.Name, maxName):
			bad = "name" + badLabel
		case names[r.Name]:
			bad = "name repetido"
		case classic(r.Key):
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

// classic diz se a chave tem a forma da X25519: age1 e 58 letras do bech32. A
// soma dela não é conferida: errada ou não, a pessoa precisa de outra chave.
func classic(key string) bool {
	data, ok := strings.CutPrefix(key, "age1")
	return ok && len(data) == 58 && strings.Trim(data, "qpzry9x8gf2tvdw0s3jn54khce6mua7l") == ""
}

// Owe põe em rows uma rotação por chave dos items que member podia ler, e devolve as dele. A
// que ele já devia, de quando saiu antes, não se repete.
func Owe(rows *[]Pending, scope string, items []Item, member, since string) (owed []Pending) {
	for _, it := range items {
		for _, f := range it.Files {
			keys := []string{f.Path}
			if env, err := ParseEnv(f.Data); it.Kind == "env-file" && err == nil {
				keys = env.Keys()
			}
			for _, k := range keys {
				p := Pending{ID: scope + "/" + it.ID + "/" + k, Member: member, Since: since}
				i := slices.IndexFunc(*rows, func(o Pending) bool { return o.ID == p.ID && o.Member == member && o.Rotated == "" })
				if i < 0 {
					i, *rows = len(*rows), append(*rows, p)
				}
				owed = append(owed, (*rows)[i])
			}
		}
	}
	return owed
}

// Rotate marca em rows as rotações de id, ou as que começam por ele, se termina em barra;
// falso é que não há nenhuma. A que já estava feita fica com a data dela.
func Rotate(rows []Pending, id, date string) (found bool) {
	for i, p := range rows {
		if p.ID == id || strings.HasSuffix(id, "/") && strings.HasPrefix(p.ID, id) {
			found, rows[i].Rotated = true, cmp.Or(p.Rotated, date)
		}
	}
	return found
}

func checkPending(list []Pending) error {
	for i, p := range list {
		// A chave pode ter barra: num glob, ela é o caminho do arquivo.
		parts := strings.SplitN(p.ID, "/", 3)
		_, since := time.Parse(time.DateOnly, p.Since)
		_, rotated := time.Parse(time.DateOnly, p.Rotated)
		bad := ""
		switch {
		case len(parts) != 3 || !segment(parts[0]) || !segment(parts[1]) || !label(parts[2], maxPath):
			bad = "id não é <escopo>/<item>/<chave>"
		case !label(p.Member, maxName):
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

// readTOML lê b, que só tem schema e a lista table, em doc. O schema vem
// primeiro, para um arquivo de outra versão não sair como chave desconhecida.
// Os erros dizem o lugar, nunca o texto dele.
//
// Quem recusa a chave desconhecida é o encoding/json/v2: o go-toml a aceita em
// outra caixa e copia o arquivo para cada uma, minutos num arquivo hostil.
func readTOML(file, table string, b []byte, limit int, doc any) error {
	if len(b) > limit {
		return tooBig(file, limit)
	}
	raw, err := parseTables(file, table, b)
	if err != nil {
		return err
	}
	if v, ok := raw["schema"].(int64); !ok || v != schemaVersion {
		return badSchema(file, v > schemaVersion)
	}
	text, err := json.Marshal(raw)
	if err != nil { // nan ou inf; o lugar deste erro pode trazer uma chave qualquer
		return fmt.Errorf("%s: TOML com número ou aninhamento que o formato não usa", file)
	}
	if err := json.Unmarshal(text, doc, json.RejectUnknownMembers(true)); err != nil {
		at := &json.SemanticError{}
		errors.As(err, &at)
		return fmt.Errorf("%s: chave desconhecida ou valor de tipo errado em %q, contando do 0", file, at.JSONPointer.Parent()+"/")
	}
	return nil
}

// parseTables lê uma tabela da lista por vez: o go-toml leva tempo ao quadrado
// do número de chaves do texto que recebe, e o rotation.toml inteiro deixaria
// um arquivo hostil prendê-lo. O que ela aceita o go-toml aceita inteiro e lê
// igual: a chave da lista escrita de outro jeito antes da primeira [[…]] é erro,
// porque a tabela seguinte tomaria o lugar dela calada.
func parseTables(file, table string, b []byte) (map[string]any, error) {
	raw := map[string]any{}
	var rows []any
	listed := false // já passou a primeira [[table]]
	start, end, first, n, used := 0, 0, 1, 0, 0
	parse := func() error {
		part := map[string]any{}
		if err := toml.Unmarshal(b[start:end], &part); err != nil {
			at := &toml.DecodeError{}
			errors.As(err, &at)
			line, _ := at.Position()
			return fmt.Errorf("%s: linha %d: TOML inválido", file, first+max(line, 1)-1)
		}
		if list, ok := part[table].([]any); ok {
			rows = append(rows, list...)
			part[table] = rows
		}
		maps.Copy(raw, part)
		return nil
	}
	for line := range bytes.Lines(b) {
		text := bytes.TrimSpace(line)
		if bytes.HasPrefix(text, []byte("[["+table+"]]")) {
			if err := parse(); err != nil {
				return nil, err
			}
			if _, ok := raw[table]; ok && !listed {
				return nil, fmt.Errorf("%s: linha %d: %s já apareceu antes, fora de [[%s]]", file, n+1, table, table)
			}
			listed = true
			start, first, used = end, n+1, 0
		}
		n++
		end += len(line)
		if len(text) > 0 && text[0] != '#' {
			used++
		}
		if len(line) > maxLine || used > maxTableLines {
			return nil, fmt.Errorf("%s: linha %d: linha longa ou tabela com linhas demais", file, n)
		}
	}
	return raw, parse()
}

func writeTOML(file string, limit int, doc any) ([]byte, error) {
	b, err := toml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("%s: não consegui montar o TOML", file)
	}
	if len(b) > limit {
		return nil, tooBig(file, limit)
	}
	return b, nil
}
