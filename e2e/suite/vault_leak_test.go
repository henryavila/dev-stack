//go:build e2e

package suite

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// semSentinela falha se algum dos textos mostra o segredo do cofre do e2e.
func semSentinela(t *testing.T, textos ...string) {
	t.Helper()
	if strings.Join(textos, "") == "" {
		t.Fatal("não há texto para conferir; não prova nada")
	}
	for i, texto := range textos {
		if form := leakedForm(texto); form != "" {
			t.Errorf("o texto %d de %d mostra o segredo do cofre, em %q", i+1, len(textos), form)
		}
	}
}

// leakedForm procura cada pedaço do segredo, porque o espaço e a aspa mudam com o
// escape de quem o escreve: puro, em hexadecimal, como []byte em decimal e em
// base64, que é como ele está no cofre. O cofre aberto também pode sair codificado: o
// base64 do pedaço é procurado de novo nas três formas. O pedaço acha também o texto
// maior que o tem, como o .env inteiro, o do cofre ou o editado.
func leakedForm(text string) string {
	lower := strings.ToLower(text)
	for _, piece := range sentinelPieces() {
		for _, inner := range append(base64Forms(piece), piece) {
			if form := hex.EncodeToString([]byte(inner)); strings.Contains(lower, form) {
				return form
			}
			for _, form := range append(base64Forms(inner), inner, decimalBytes(inner)) {
				if strings.Contains(text, form) {
					return form
				}
			}
		}
	}
	return ""
}

// sentinelPieces são os pedaços do segredo sem espaço nem aspa. O "d" sozinho não
// diz nada.
func sentinelPieces() []string {
	pieces := strings.FieldsFunc(vaultSentinel, func(r rune) bool { return r == ' ' || r == '\'' })
	return slices.DeleteFunc(pieces, func(p string) bool { return len(p) < 2 })
}

// base64Forms são os três jeitos de o pedaço aparecer no base64 de um texto maior,
// conforme o resto por 3 da posição dele. Só ficam os caracteres que não dependem
// dos bytes vizinhos.
func base64Forms(piece string) []string {
	var forms []string
	for before := range 3 {
		all := base64.RawStdEncoding.EncodeToString([]byte(strings.Repeat("x", before) + piece))
		forms = append(forms, all[(before*8+5)/6:(before+len(piece))*8/6])
	}
	return forms
}

// decimalBytes é o texto como o fmt escreve um []byte, sem os colchetes.
func decimalBytes(text string) string {
	return strings.Trim(fmt.Sprintf("%d", []byte(text)), "[]")
}

// TestLeakedForm não usa a máquina: confere que o semSentinela veria o segredo em
// cada forma que uma saída lhe daria.
func TestLeakedForm(t *testing.T) {
	quoted, err := json.Marshal(vaultSentinel)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(text string) string { return base64.StdEncoding.EncodeToString([]byte(text)) }
	leaks := map[string]string{
		"inteiro":            "SENHA=" + vaultSentinel,
		"json":               string(quoted),
		"shell":              strings.ReplaceAll(vaultSentinel, "'", `'\''`),
		"só o fim":           "d'agua-9b2c",
		"só o fim, escapado": `d\u0027agua-9b2c`,
		"só o começo":        "sentinela-7f3a",
		"cofre aberto":       vaultPlain(t, vaultProject),
		"base64 do .env":     encode(vaultEnv),
		"base64 do editado":  encode(vaultEdited),
		"base64 do valor":    encode(vaultSentinel),
		"hex":                hex.EncodeToString([]byte(vaultSentinel)),
		"hex em maiúsculas":  fmt.Sprintf("%X", vaultSentinel),
		"[]byte em decimal":  "[" + decimalBytes(vaultSentinel) + "]",

		"cofre aberto, em base64":  encode(vaultPlain(t, vaultProject)),
		"cofre aberto, em hex":     hex.EncodeToString([]byte(vaultPlain(t, vaultProject))),
		"cofre aberto, em decimal": decimalBytes(vaultPlain(t, vaultProject)),
	}
	// Um pedaço por vez: com os dois, um acharia o que o outro perdeu.
	for _, piece := range sentinelPieces() {
		for before := range 3 {
			inside := encode("SENHA="[:before] + piece + "\" fim")
			name := fmt.Sprintf("base64 de %s depois de %d bytes", piece, before)
			leaks[name] = inside
			leaks[name+", em hex"] = hex.EncodeToString([]byte(inside))
			leaks[name+", em decimal"] = decimalBytes(inside)
			for again := range 3 {
				leaks[fmt.Sprintf("%s, em base64 depois de %d", name, again)] = encode("{\"d"[:again] + inside)
			}
		}
	}
	for name, text := range leaks {
		if leakedForm(text) == "" {
			t.Errorf("%s: não achou o segredo", name)
		}
	}
	clean := "editado à mão: SENHA: mudou; d'agua " + encode("APP_NAME=fixture") + decimalBytes("APP_NAME")
	if got := leakedForm(clean); got != "" {
		t.Errorf("limpo: achou %q", got)
	}
}
