package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// schemaVersion é o formato que este pacote lê e escreve.
const schemaVersion = 1

// read decodifica o arquivo em out e devolve falso quando ele não existe.
// Schema de outra versão, chave repetida, campo desconhecido ou sobra depois
// do JSON é erro.
func (s *Store) read(name string, out any) (bool, error) {
	path := filepath.Join(s.root, name)
	data, err := s.fsys.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// O schema é lido antes do resto: um formato maior pode ter outros campos.
	// O Unmarshal recusa também a sobra depois do JSON.
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return false, badFile(path, err)
	}
	if err := checkKeys(json.NewDecoder(bytes.NewReader(data))); err != nil {
		return false, badFile(path, err)
	}
	if head.Schema != schemaVersion {
		return false, badFile(path, fmt.Errorf("schema %d; esta versão só lê o %d", head.Schema, schemaVersion))
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return false, badFile(path, err)
	}
	return true, nil
}

// checkKeys percorre um valor JSON e recusa a chave repetida no mesmo objeto e
// a que não é só de a-z e "_". O encoding/json aceita as duas em silêncio: a
// última vence, e o nome casa sem olhar a caixa. Todo campo deste pacote é
// minúsculo; com as duas recusas, só o nome exato chega a ele.
func checkKeys(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	open, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if open == '{' {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := tok.(string)
			if key == "" || strings.Trim(key, "abcdefghijklmnopqrstuvwxyz_") != "" {
				return fmt.Errorf("chave desconhecida: %q", key)
			}
			if seen[key] {
				return fmt.Errorf("chave repetida: %q", key)
			}
			seen[key] = true
		}
		if err := checkKeys(dec); err != nil {
			return err
		}
	}
	_, err = dec.Token() // o fecho
	return err
}

// write grava o arquivo inteiro; o FS.WriteFile é atômico.
func (s *Store) write(name string, in any) error {
	data, err := json.MarshalIndent(in, "", "  ")
	if err != nil {
		return err
	}
	return s.fsys.WriteFile(filepath.Join(s.root, name), append(data, '\n'), 0o600)
}

func badFile(path string, err error) error {
	return fmt.Errorf("estado ilegível em %s: %w", path, err)
}
