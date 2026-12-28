package config

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// maxPath é a profundidade do índice. O caminho mais fundo do formato tem sete
// partes (profiles.x.vault.items.y.except e o elemento); sem limite, uma chave
// pontilhada enorme gastaria memória ao quadrado.
const maxPath = 8

// position é linha e coluna em bytes, a partir de 1, como no DecodeError.
type position struct{ line, col int }

// index diz onde cada chave e cada valor estão no texto. O erro do
// decodificador, dentro de tabela inline e de lista, perde a linha ou o
// caminho da chave.
type index struct {
	paths  [][]string            // cada chave uma vez, na ordem do arquivo
	lines  map[string]int        // keyName do caminho -> linha da primeira vez
	at     map[position][]string // onde começa a chave -> caminho
	keys   []place               // cada tabela e cada chave com valor, repetida ou não
	values []value               // na ordem do arquivo
	dups   map[position]place    // início da expressão -> chave repetida dentro dela
}

// place é uma chave e a linha do problema dela.
type place struct {
	line int
	path []string
}

// value é um valor do texto; o da lista tem o caminho do elemento e a chave da
// lista.
type value struct {
	place
	key  []string
	kind unstable.Kind
}

// newIndex lê até o fim ou até o primeiro erro de sintaxe, que é do decode.
func newIndex(data []byte) index {
	b := &indexer{data: data, starts: []int{0}, index: index{
		lines: map[string]int{}, at: map[position][]string{}, dups: map[position]place{},
	}}
	for i, ch := range data {
		if ch == '\n' {
			b.starts = append(b.starts, i+1)
		}
	}
	b.parser.Reset(data)
	var table []string
	for b.parser.NextExpression() {
		switch n := b.parser.Expression(); n.Kind {
		case unstable.Table, unstable.ArrayTable:
			table, _, _ = b.key(nil, n)
		case unstable.KeyValue:
			path, first, end := b.key(table, n)
			b.first, b.leaf, b.inner = first, map[string]bool{}, map[string]bool{}
			b.value(path, path, n.Value(), end)
		}
	}
	return b.index
}

type indexer struct {
	index
	parser unstable.Parser
	data   []byte
	starts []int // onde cada linha começa

	first       position        // início da expressão atual
	leaf, inner map[string]bool // chaves com valor e prefixos, nas tabelas inline dela
}

// key registra a chave de n, pontilhada ou não, dentro de table. Devolve o
// caminho, cortado em maxPath, onde ela começa e onde termina.
func (b *indexer) key(table []string, n *unstable.Node) (path []string, first position, end int) {
	path = table[:len(table):len(table)] // o append copia
	for it := n.Key(); it.Next(); {
		raw := it.Node().Raw
		pos := b.position(int(raw.Offset))
		if first.line == 0 {
			first = pos
		}
		end = int(raw.Offset + raw.Length)
		if len(path) < maxPath {
			path = append(path, string(it.Node().Data))
			b.mark(path, pos.line)
		}
	}
	b.at[first] = path
	b.keys = append(b.keys, place{first.line, path})
	return path, first, end
}

// value registra o valor n e desce em lista e tabela inline. A lista não traz
// o lugar dela, que se acha a partir de from, o fim do que veio antes. Devolve
// onde o valor termina, sem contar o que o fecha.
func (b *indexer) value(path, key []string, n *unstable.Node, from int) int {
	start, end := int(n.Raw.Offset), int(n.Raw.Offset+n.Raw.Length)
	if n.Raw.Length == 0 {
		start = b.bracket(from)
		end = start + 1
	}
	at := place{b.position(start).line, path}
	b.values = append(b.values, value{at, key, n.Kind})
	if len(path) == maxPath {
		return end
	}
	switch n.Kind {
	case unstable.InlineTable:
		for it := n.Children(); it.Next(); {
			sub, first, keyEnd := b.key(path, it.Node())
			b.repeated(len(path), place{first.line, sub})
			end = b.value(sub, sub, it.Node().Value(), keyEnd)
		}
	case unstable.Array:
		i := 0
		for it := n.Children(); it.Next(); i++ {
			e := element(path, i)
			end = b.value(e, key, it.Node(), end)
			b.mark(e, b.values[len(b.values)-1].line)
		}
	}
	return end
}

// bracket acha o próximo "[" a partir de from, fora de comentário.
func (b *indexer) bracket(from int) int {
	comment := false
	for i := from; i < len(b.data); i++ {
		switch ch := b.data[i]; {
		case ch == '\n':
			comment = false
		case ch == '#':
			comment = true
		case ch == '[' && !comment:
			return i
		}
	}
	return from
}

// repeated anota a primeira chave repetida nas tabelas inline da expressão: a
// biblioteca dá o lugar da expressão, não o da chave. outer é o tamanho do
// caminho da tabela inline que a contém.
func (b *indexer) repeated(outer int, p place) {
	name := keyName(p.path)
	dup := b.leaf[name] || b.inner[name]
	for i := outer + 1; i < len(p.path); i++ {
		prefix := keyName(p.path[:i])
		dup = dup || b.leaf[prefix]
		b.inner[prefix] = true
	}
	b.leaf[name] = true
	if _, ok := b.dups[b.first]; dup && !ok && len(p.path) < maxPath {
		b.dups[b.first] = p
	}
}

// mark guarda a primeira vez de um caminho.
func (b *indexer) mark(path []string, line int) {
	name := keyName(path)
	if _, ok := b.lines[name]; !ok {
		b.lines[name] = line
		b.paths = append(b.paths, path[:len(path):len(path)])
	}
}

func (b *indexer) position(offset int) position {
	i := sort.SearchInts(b.starts, offset+1) - 1 // a última linha que começa até offset
	return position{line: i + 1, col: offset - b.starts[i] + 1}
}

// line devolve a linha da chave ou, se ela não está no arquivo, a da tabela
// mais próxima que a devia ter; 0 quando nem essa existe.
func (x index) line(path []string) int {
	for ; len(path) > 0; path = path[:len(path)-1] {
		if l, ok := x.lines[keyName(path)]; ok {
			return l
		}
	}
	return 0
}

// element é o caminho do elemento i de uma lista, só para achar a linha.
func element(path []string, i int) []string {
	return append(path[:len(path):len(path)], strconv.Itoa(i))
}

// keyName escreve o caminho como no TOML: só a parte que pede aspas as leva.
func keyName(path []string) string {
	var out bytes.Buffer
	for i, p := range path {
		if i > 0 {
			out.WriteByte('.')
		}
		if p == "" || strings.Trim(p, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" {
			p = strconv.Quote(p)
		}
		out.WriteString(p)
	}
	return out.String()
}
