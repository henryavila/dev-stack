package state

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/henryavila/dev-stack/internal/domain"
)

const originsFile = "origins.json"

// record é o que se sabe de um recurso: a origem e o hash do Spec.
type record struct {
	origin domain.Origin
	hash   string
}

type origins map[domain.Ref]record

type originRow struct {
	Kind   domain.ResourceKind `json:"kind"`
	ID     string              `json:"id"`
	Origin domain.Origin       `json:"origin"`
	Hash   string              `json:"hash"`
}

type originsDoc struct {
	Schema  int         `json:"schema"`
	Origins []originRow `json:"origins"`
}

// specHash é o SHA-256 do Spec em JSON, que o Go escreve com as chaves
// ordenadas.
func specHash(spec map[string]string) (string, error) {
	data, err := json.Marshal(spec)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func checkRef(r domain.Ref) error {
	if !r.Kind.Valid() || r.ID == "" || !utf8.ValidString(r.ID) {
		return fmt.Errorf("recurso inválido: %q", r.String())
	}
	return nil
}

func checkHash(hash string) error {
	if sum, err := hex.DecodeString(hash); err != nil || len(sum) != sha256.Size {
		return fmt.Errorf("hash inválido: %q", hash)
	}
	return nil
}

func (s *Store) readOrigins() (origins, error) {
	var doc originsDoc
	out := origins{}
	found, err := s.read(originsFile, &doc)
	if err != nil || !found {
		return out, err
	}
	path := filepath.Join(s.root, originsFile)
	if doc.Origins == nil {
		return nil, badFile(path, errors.New("falta a lista origins"))
	}
	for _, row := range doc.Origins {
		ref := domain.Ref{Kind: row.Kind, ID: row.ID}
		if err := errors.Join(checkRef(ref), checkHash(row.Hash)); err != nil {
			return nil, badFile(path, err)
		}
		if !row.Origin.Valid() {
			return nil, badFile(path, fmt.Errorf("origem inválida de %s: %q", ref, row.Origin))
		}
		if _, dup := out[ref]; dup {
			return nil, badFile(path, fmt.Errorf("%s repetido", ref))
		}
		out[ref] = record{origin: row.Origin, hash: row.Hash}
	}
	return out, nil
}

func (s *Store) writeOrigins(all origins) error {
	refs := slices.SortedFunc(maps.Keys(all), func(a, b domain.Ref) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
	})
	rows := make([]originRow, 0, len(refs))
	for _, r := range refs {
		rows = append(rows, originRow{Kind: r.Kind, ID: r.ID, Origin: all[r].origin, Hash: all[r].hash})
	}
	return s.write(originsFile, originsDoc{Schema: schemaVersion, Origins: rows})
}
