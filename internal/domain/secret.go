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
// O valor só vive num closure, atrás de um ponteiro. O fmt não chama o
// Format de um campo não exportado e imprime o campo por reflexão: o ponteiro
// sai como endereço, e uma função também, em todo verbo. Um percorredor por
// reflexão (que segue Elem em cada nível) chega à função e não aos bytes que
// ela guarda. O reflect.DeepEqual de dois Secret criados por NewSecret com o
// mesmo valor é falso: como o ==, ele compara por identidade (dois valores
// zero, ou um Secret e uma cópia dele, dão verdadeiro) e não diz nada sobre o
// valor.
//
// O ponteiro deixa o Secret comparável (cabe como chave de mapa), mas a
// comparação é por identidade: NewSecret(x) == NewSecret(x) é falso, e
// NewSecret(nil) != Secret{}. O == não quer dizer "mesmo segredo" nem
// "vazio". O valor zero é um segredo vazio.
type Secret struct {
	box *secretBox
}

// secretBox guarda o closure que devolve uma cópia do valor.
type secretBox struct {
	get func() []byte
}

// NewSecret devolve um Secret com uma cópia de value: mudar value depois da
// chamada não muda o Secret.
func NewSecret(value []byte) Secret {
	c := bytes.Clone(value)
	return Secret{box: &secretBox{get: func() []byte { return append([]byte{}, c...) }}}
}

// Reveal devolve uma cópia do valor; é o único caminho dele (D05-97). O valor
// zero devolve um slice vazio, não nil.
func (s Secret) Reveal() []byte {
	if s.box == nil {
		return []byte{}
	}
	return s.box.get()
}

// Format escreve a máscara fixa em todo verbo que chega a ele, com qualquer
// largura e flag. O %T e o %p o fmt resolve antes, com o tipo e um endereço.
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
// encoding/xml e a chave de mapa em JSON. O encoding/gob não chama
// MarshalText: ele recusa o Secret porque o tipo não tem campo exportado.
func (s Secret) MarshalText() ([]byte, error) {
	return nil, errors.New("domain: Secret não vira texto; o valor só sai por Reveal")
}
