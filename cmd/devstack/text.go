package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/henryavila/dev-stack/internal/domain"
)

// planItem é o item do install que traz uma linha por ação. O app garante que
// só ele quebra as linhas; nenhum ID que vem de fora é igual, porque todos os
// outros levam prefixo.
const planItem = "plan"

// planLines mantém as linhas do plano, recuadas, e escapa o resto de cada uma.
func planLines(detail string) string {
	lines := strings.Split(detail, "\n")
	for i, line := range lines {
		lines[i] = escape(line)
	}
	return strings.Join(lines, "\n    ")
}

// visible escapa o que o terminal interpretaria. Texto de devstack.toml e nome
// de pasta são de outra pessoa: podem limpar a tela ou forjar uma linha "ok".
func visible(emit func(domain.Event)) func(domain.Event) {
	return func(e domain.Event) {
		it := &e.Item
		clean := escape
		if it.ID == planItem {
			clean = planLines
		}
		it.Detail = clean(it.Detail)
		it.ID, it.Label, it.Hint = escape(it.ID), escape(it.Label), escape(it.Hint)
		emit(e)
	}
}

// escape troca o que não é gráfico, a quebra de linha inclusive, pela escrita
// do Go (\n, \x1b, \u202e).
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case !unicode.IsGraphic(r):
			quoted := strconv.QuoteRune(r)
			b.WriteString(quoted[1 : len(quoted)-1])
		default:
			b.WriteRune(r)
		}
		i += size
	}
	return b.String()
}

// escapedJSON escreve como \u00XX o DEL e os controles C1, que o encoding/json
// deixa crus. No JSON eles só aparecem dentro de string: o valor não muda.
type escapedJSON struct{ w io.Writer }

func (e escapedJSON) Write(p []byte) (int, error) {
	var b strings.Builder
	for _, r := range string(p) {
		if r >= 0x7f && r <= 0x9f {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	if _, err := io.WriteString(e.w, b.String()); err != nil {
		return 0, err
	}
	return len(p), nil
}
