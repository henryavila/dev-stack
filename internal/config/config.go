// Package config lê o devstack.toml, confere tudo de uma vez e traduz cada
// seção em pedidos (ADRs 0007 e 0026, item 4). Não lê arquivo: recebe os bytes
// do app.
package config

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	mainFile      = ".devstack/devstack.toml"
	schemaVersion = 1
	maxFile       = 64 * 1024 // ADR 0007: o custo da leitura tem teto
)

// Input é o que o app leu do projeto.
type Input struct {
	Dir     string            // pasta do projeto, absoluta
	Files   map[string][]byte // caminho relativo -> conteúdo; ausente não entra
	Profile string            // "" é a base
}

// Project é o projeto lido, com os pedidos dele.
type Project struct {
	ID           string
	Dir          string
	Devstack     domain.Range
	Requirements []domain.Requirement
}

// Problem é um erro ou aviso de leitura, com o lugar.
type Problem struct {
	File, Key, Message string
	Line               int  // 0 quando não há
	Warn               bool // aviso não reprova
}

// Files devolve os caminhos que o app tenta ler, em ordem.
func Files() []string {
	return []string{mainFile}
}

// Load lê o projeto. Com algum problema que não é aviso, o Project vem zerado.
func Load(in Input) (Project, []Problem) {
	data, ok := in.Files[mainFile]
	if !ok {
		return Project{}, []Problem{{File: mainFile, Message: "o arquivo não existe"}}
	}
	if len(data) > maxFile {
		return Project{}, []Problem{{File: mainFile, Message: fmt.Sprintf(
			"o arquivo tem %d bytes; o limite é %d (64 KiB)", len(data), maxFile)}}
	}
	c := &checker{idx: newIndex(data)}
	doc, ok := c.decode(data)
	if !ok {
		return Project{}, c.problems
	}
	p := c.project(doc, in)
	if len(c.problems) == 0 {
		return p, nil
	}
	slices.SortStableFunc(c.problems, func(a, b Problem) int {
		return cmp.Compare(a.Line, b.Line)
	})
	return Project{}, c.problems
}

// checker junta os problemas de um arquivo.
type checker struct {
	idx      index
	problems []Problem
}

// add registra um problema na chave path, na linha dela ou, se ela falta, na
// da tabela que a devia ter.
func (c *checker) add(path []string, format string, args ...any) {
	c.addAt(c.idx.line(path), path, format, args...)
}

func (c *checker) addAt(line int, path []string, format string, args ...any) {
	c.problems = append(c.problems, Problem{
		File: mainFile, Key: keyName(path), Message: fmt.Sprintf(format, args...), Line: line,
	})
}
