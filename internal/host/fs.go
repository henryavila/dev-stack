// Package host tem as portas do host e os tipos de valor das assinaturas
// delas, sem lógica nem IO (ADR 0001; ADR 0023).
package host

import "io/fs"

// ReadFS lê arquivos e não tem método de escrita (ADR 0003, item 6).
type ReadFS interface {
	Stat(path string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
}

// FS lê e escreve.
type FS interface {
	ReadFS
	WriteFile(path string, data []byte, perm fs.FileMode) error
	Remove(path string) error
}
