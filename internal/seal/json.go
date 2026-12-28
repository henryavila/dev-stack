package seal

import (
	"bytes"
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"errors"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
)

// badJSON é fixo: o erro do jsontext cita nome de chave e texto do documento.
const badJSON = "json: o documento não é um objeto JSON válido, sem chave repetida"

// findJSON acha o valor de key no topo de doc: doc[start:end]. Sem a chave, os
// dois são o lugar do } final e comma diz se já há outra antes. O jsontext
// recusa chave repetida, em qualquer nível, e UTF-8 inválido.
func findJSON(doc jsontext.Value, key string) (start, end int, comma bool, err error) {
	if !doc.IsValid() || doc.Kind() != '{' {
		return 0, 0, false, errors.New(badJSON)
	}
	dec := jsontext.NewDecoder(bytes.NewReader(doc))
	_, err = dec.ReadToken()
	for err == nil && dec.PeekKind() != '}' {
		name, _ := dec.ReadToken() // doc já foi conferido
		found := name.String() == key
		var v jsontext.Value
		if v, err = dec.ReadValue(); err != nil {
			break
		}
		if end = int(dec.InputOffset()); found {
			return end - len(v), end, true, nil
		}
		comma = true
	}
	if err != nil {
		return 0, 0, false, errors.New(badJSON)
	}
	end = bytes.LastIndexByte(doc, '}')
	return end, end, comma, nil
}

// SubtreeJSON devolve o valor de key no topo de doc, sem os brancos: a impressão
// digital não muda com a indentação. Doc vazio não tem a chave.
func SubtreeJSON(doc domain.Secret, key string) (domain.Secret, bool, error) {
	b := jsontext.Value(cmp.Or(string(bytes.TrimSpace(doc.Reveal())), "{}"))
	start, end, _, err := findJSON(b, key)
	if err != nil || start == end {
		return domain.Secret{}, false, err
	}
	v := b[start:end]
	if v.Compact() != nil {
		return domain.Secret{}, false, errors.New(badJSON)
	}
	return domain.NewSecret(v), true, nil
}

// MergeJSON troca o valor de key, ou o põe no fim, e grava com dois espaços. A
// ordem, os números e os escapes ficam; o mesmo valor não muda byte nenhum.
func MergeJSON(doc domain.Secret, key string, value domain.Secret) (domain.Secret, error) {
	old, found, err := SubtreeJSON(doc, key)
	if err != nil {
		return domain.Secret{}, err
	}
	v := jsontext.Value(value.Reveal())
	name, err := jsontext.AppendQuote(nil, key)
	if err != nil || !v.IsValid() || v.Compact() != nil {
		return domain.Secret{}, errors.New("json: o nome da chave ou o valor não é JSON válido, sem chave repetida")
	}
	if found && bytes.Equal(old.Reveal(), v) {
		return doc, nil
	}
	b, tail := doc.Reveal(), ""
	if n := len(bytes.TrimSpace(b)); n == 0 {
		b, tail = []byte("{}"), "\n"
	} else if bytes.HasSuffix(b, []byte("\n")) {
		tail = "\n"
	}
	start, end, comma, err := findJSON(b, key)
	if err != nil {
		return domain.Secret{}, err
	}
	if !found {
		v = slices.Concat(name, []byte(":"), v)
		if comma {
			v = slices.Concat([]byte(","), v)
		}
	}
	out := jsontext.Value(slices.Concat(b[:start], v, b[end:]))
	if err := out.Indent(jsontext.WithIndent("  ")); err != nil {
		return domain.Secret{}, errors.New("json: não consegui gravar o documento")
	}
	return domain.NewSecret(append(out, tail...)), nil
}

// Fingerprint é o HMAC-SHA-256 de data com a chave key, em hexadecimal.
func Fingerprint(key, data domain.Secret) string {
	mac := hmac.New(sha256.New, key.Reveal())
	mac.Write(data.Reveal())
	return hex.EncodeToString(mac.Sum(nil))
}

// SameFingerprint compara em tempo constante.
func SameFingerprint(a, b string) bool { return hmac.Equal([]byte(a), []byte(b)) }
