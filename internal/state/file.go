package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

// schemaVersion é o formato que este pacote lê e escreve.
const schemaVersion = 1

// read decodifica o arquivo em out e devolve falso quando ele não existe.
// Schema de outra versão, campo desconhecido ou sobra depois do JSON é erro.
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
