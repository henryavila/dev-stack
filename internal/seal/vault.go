// Package seal é o formato do cofre (ADR 0031): a lista de recipients, as
// rotações, o conteúdo cifrado e a identidade de cada pessoa. É puro: recebe
// e devolve bytes. Nenhum erro daqui mostra valor: o da biblioteca que leu
// texto puro, ou um arquivo que pode ser texto puro, não é embrulhado.
package seal

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	schemaVersion = 1
	maxSealed     = 8 << 20 // escolha do executor: bytes de um arquivo cifrado
	maxLabel      = 1024    // escolha do executor: bytes de um nome, id ou path
	badLabel      = " vazio, longo, com espaço na ponta ou com caractere invisível"
)

// File é um arquivo de um item. Path é relativo ao projeto; no kind json,
// pode começar por ~/.
type File struct {
	Path string
	Mode fs.FileMode
	Data domain.Secret
}

// Item é um item do cofre.
type Item struct {
	ID, Kind string
	Files    []File
}

// O JSON do ADR 0031, item 2.
type (
	vaultDoc struct {
		Schema int                `json:"schema"`
		Items  map[string]itemDoc `json:"items"`
	}
	itemDoc struct {
		Kind  string    `json:"kind"`
		Files []fileDoc `json:"files"`
	}
	fileDoc struct {
		Path string  `json:"path"`
		Mode string  `json:"mode"`
		Data *[]byte `json:"data"` // ponteiro: campo ausente não é arquivo vazio
	}
)

// Encrypt cifra os itens para as pessoas da lista; o JSON sai em ordem de id.
// O que o Decrypt recusa é recusado aqui, antes de gravar.
func Encrypt(items []Item, to []Recipient) ([]byte, error) {
	keys, err := ageRecipients(to)
	if err != nil {
		return nil, err
	}
	if err := checkItems(items); err != nil {
		return nil, err
	}
	doc := vaultDoc{Schema: schemaVersion, Items: map[string]itemDoc{}}
	for _, it := range items {
		row := itemDoc{Kind: it.Kind}
		for _, f := range it.Files {
			data := f.Data.Reveal()
			row.Files = append(row.Files, fileDoc{f.Path, fmt.Sprintf("%04o", f.Mode.Perm()), &data})
		}
		doc.Items[it.ID] = row
	}
	plain, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		return nil, errors.New("cofre: não consegui montar o JSON")
	}
	return sealAge("cofre", plain, keys...)
}

// Decrypt abre o cofre com a identidade e devolve os itens em ordem de id.
func Decrypt(sealed []byte, identity domain.Secret) ([]Item, error) {
	id, err := parseIdentity(identity.Reveal())
	if err != nil {
		return nil, err
	}
	plain, err := openAge("cofre", sealed, id, "a chave desta identidade não está entre os recipients")
	if err != nil {
		return nil, err
	}
	var head struct {
		Schema int `json:"schema"`
	}
	var doc vaultDoc
	// O encoding/json/v2 recusa chave repetida, chave em outra caixa e texto
	// depois do fim; o erro dele cita o texto puro e fica aqui.
	err = json.Unmarshal(plain, &head)
	if err == nil && head.Schema != schemaVersion {
		return nil, fmt.Errorf("cofre: schema %d; esta versão do devstack lê só o %d", head.Schema, schemaVersion)
	}
	if err == nil {
		err = json.Unmarshal(plain, &doc, json.RejectUnknownMembers(true))
	}
	if err != nil || doc.Items == nil {
		return nil, errors.New("cofre: o conteúdo não é o JSON do formato (sintaxe, tipo, campo ausente, desconhecido ou repetido)")
	}
	var items []Item
	for _, id := range slices.Sorted(maps.Keys(doc.Items)) {
		it := Item{ID: id, Kind: doc.Items[id].Kind}
		for i, f := range doc.Items[id].Files {
			if f.Data == nil {
				return nil, fmt.Errorf("cofre: item %q, arquivo %d: data ausente", id, i+1)
			}
			mode, err := strconv.ParseUint(f.Mode, 8, 32)
			if err != nil || len(f.Mode) != 4 {
				mode = 0 // o checkItems recusa
			}
			it.Files = append(it.Files, File{f.Path, fs.FileMode(mode), domain.NewSecret(*f.Data)})
		}
		items = append(items, it)
	}
	if err := checkItems(items); err != nil {
		return nil, err
	}
	return items, nil
}

// checkItems confere os itens, venham de quem captura ou de um arquivo que
// outra pessoa da lista cifrou.
func checkItems(items []Item) error {
	ids, owner := map[string]bool{}, map[string]string{}
	for i, it := range items {
		if !label(it.ID) || strings.Contains(it.ID, "/") {
			return fmt.Errorf("cofre: item %d: id com barra ou%s", i+1, badLabel)
		}
		where := fmt.Sprintf("cofre: item %q", it.ID)
		switch {
		case ids[it.ID]:
			return errors.New(where + " repetido")
		case !slices.Contains([]string{"env-file", "file", "glob", "json"}, it.Kind):
			return errors.New(where + ": kind que esta versão do devstack não conhece")
		case it.Kind != "glob" && len(it.Files) != 1:
			return errors.New(where + ": files: só o glob não tem exatamente um arquivo")
		}
		ids[it.ID] = true
		for n, f := range it.Files {
			// Dois json dividem o arquivo, cada um com a sua chave.
			other, seen := owner[f.Path]
			bad := ""
			switch {
			case !validPath(f.Path, it.Kind):
				bad = "path que não é relativo, limpo e dentro do projeto"
			case seen && (other != "json" || it.Kind != "json"):
				bad = "path repetido"
			case f.Mode&^0o777 != 0 || f.Mode&0o002 != 0 || f.Mode&0o400 == 0:
				bad = "mode inválido, especial, com escrita para outros ou sem leitura para o dono"
			}
			if bad != "" {
				return fmt.Errorf("%s, arquivo %d: %s", where, n+1, bad)
			}
			owner[f.Path] = it.Kind
		}
	}
	return nil
}

// validPath: relativo, sem .., sem barra invertida e sem caractere invisível.
// Só o json pode começar por ~/.
func validPath(p, kind string) bool {
	if kind == "json" {
		p = strings.TrimPrefix(p, "~/")
	}
	return label(p) && fs.ValidPath(p) && p != "." && p[0] != '~' && !strings.Contains(p, `\`)
}

// label diz se s pode ir para o terminal como nome: sem caractere de
// controle nem o que inverte o texto.
func label(s string) bool {
	hidden := func(r rune) bool { return !unicode.IsPrint(r) }
	return s != "" && len(s) <= maxLabel && utf8.ValidString(s) &&
		strings.TrimSpace(s) == s && !strings.ContainsFunc(s, hidden)
}

func tooBig(what string, limit int) error {
	return fmt.Errorf("%s: passa do limite de %d bytes", what, limit)
}

// sealAge cifra plain para to, com armadura.
func sealAge(what string, plain []byte, to ...age.Recipient) ([]byte, error) {
	var out bytes.Buffer
	arm := armor.NewWriter(&out)
	w, err := age.Encrypt(arm, to...)
	if err == nil {
		_, err = w.Write(plain)
		// O do age fecha primeiro: ele ainda escreve o último bloco na armadura.
		err = errors.Join(err, w.Close(), arm.Close())
	}
	if err != nil {
		return nil, fmt.Errorf("%s: não consegui cifrar: %w", what, err)
	}
	if out.Len() > maxSealed {
		return nil, tooBig(what, maxSealed)
	}
	return out.Bytes(), nil
}

// openAge abre b até o fim antes de devolver qualquer byte: o age só
// autentica o último bloco no fim. denied é o erro de quem não tem a chave.
func openAge(what string, b []byte, id age.Identity, denied string) (plain []byte, err error) {
	if len(b) > maxSealed {
		return nil, tooBig(what, maxSealed)
	}
	r, err := age.Decrypt(armor.NewReader(bytes.NewReader(b)), id)
	if errors.Is(err, age.ErrIncorrectIdentity) {
		return nil, fmt.Errorf("%s: %s", what, denied)
	}
	if err == nil {
		plain, err = io.ReadAll(r)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: arquivo cortado, alterado ou fora do formato", what)
	}
	return plain, nil
}
