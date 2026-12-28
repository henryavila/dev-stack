// Package host tem as portas do host e os tipos de valor das assinaturas
// delas, sem lógica nem IO (ADR 0001; ADR 0023).
package host

import "io/fs"

// ReadFS lê arquivos e não tem método de escrita (ADR 0003, item 6).
type ReadFS interface {
	Stat(path string) (fs.FileInfo, error)
	ReadFile(path string) ([]byte, error)
	// ReadDir devolve as entradas da pasta, ordenadas por nome.
	ReadDir(path string) ([]fs.DirEntry, error)
}

// FS lê e escreve.
type FS interface {
	ReadFS
	WriteFile(path string, data []byte, perm fs.FileMode) error
	Remove(path string) error
	// MkdirAll cria a pasta e as que faltam acima dela; pasta que já existe
	// não é erro.
	MkdirAll(path string, perm fs.FileMode) error
}
