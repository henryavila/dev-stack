package domain

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
)

// secretMask é o texto de todo Secret em fmt e em slog, qualquer que seja o
// valor: igual para o vazio, o curto e o longo, sem vazar o comprimento
// (ADR 0004, item 3; ADR 0023).
const secretMask = "[segredo]"

// Secret guarda um segredo. Sem String, GoString nem Error.
//
// O valor só sai por Reveal (ADR 0004, item 3; D05-97). Em fmt e em slog o
// Secret vira a máscara fixa; MarshalJSON e MarshalText falham. Quem pode
// chamar Reveal é o lint L-SEC (ADR 0024; D05-98).
//
// O valor fica atrás de dois ponteiros. O fmt não chama o Format de um campo
// não exportado e imprime o campo por reflexão. Um ponteiro abaixo do
// primeiro nível sai como endereço; mas um verbo que não serve a ponteiro
// (%s, %q) faz o fmt reimprimir o campo como se fosse o primeiro nível, onde
// o ponteiro para slice sai com o conteúdo (&[...]). Um ponteiro para
// ponteiro sai como endereço nos dois casos. Os ponteiros também deixam o
// Secret comparável (cabe como chave de mapa). O valor zero é um segredo
// vazio.
type Secret struct {
	value **[]byte
}

// NewSecret devolve um Secret com uma cópia de value: mudar value depois da
// chamada não muda o Secret.
func NewSecret(value []byte) Secret {
	c := bytes.Clone(value)
	p := &c
	return Secret{value: &p}
}

// Reveal devolve uma cópia do valor; é o único caminho dele (D05-97). O valor
// zero devolve um slice vazio.
func (s Secret) Reveal() []byte {
	if s.value == nil {
		return []byte{}
	}
	return append([]byte{}, **s.value...)
}

// Format escreve a máscara fixa em todo verbo, largura e flag.
func (s Secret) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(secretMask))
}

// LogValue devolve a mesma máscara do Format.
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(secretMask)
}

// MarshalJSON sempre falha: um Secret numa saída JSON faz a serialização
// falhar em vez de vazar o valor.
func (s Secret) MarshalJSON() ([]byte, error) {
	return nil, errors.New("domain: Secret não vira JSON; o valor só sai por Reveal")
}

// MarshalText sempre falha, pela mesma razão do MarshalJSON; cobre também o
// encoding/xml, o encoding/gob e a chave de mapa em JSON.
func (s Secret) MarshalText() ([]byte, error) {
	return nil, errors.New("domain: Secret não vira texto; o valor só sai por Reveal")
}
