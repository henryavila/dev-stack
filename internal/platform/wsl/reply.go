package wsl

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	marker     = "#devstack-leitura-1#" // o read.ps1 o escreve antes da resposta
	maxReply   = 1 << 20
	maxReason  = 500              // caracteres do erro da tarefa, como no sync.ps1
	maxSilence = 60 * time.Second // sem heartbeat por mais que isso, a tarefa parou
	hostsBegin = "# devstack:begin"
	hostsEnd   = "# devstack:end"
	localAddr  = "127.0.0.1"
)

// windows é a resposta do read.ps1. Em cada campo, nulo é o que o Windows não
// deixou ler e vazio é o que não existe. O texto é hostil: os métodos conferem o
// que usam, e nenhum erro daqui repete o que veio.
type windows struct {
	Now, SID *string // a hora do Windows e a conta da pessoa
	// Os valores de HKLM\Software\devstack.
	Sync, Status, Setup *string
	CA                  *string // SHA-1 das CAs que o setup.ps1 pôs, uma por linha
	Roots               *string // SHA-256 das CAs de LocalMachine\Root, com espaço no meio
	Hosts               *string // o arquivo hosts em base64, do primeiro marcador ao último

	now time.Time // Now, conferido
}

// parseReply tira a resposta da saída do PowerShell. O que vem antes do marcador
// é ruído; depois dela, não pode vir nada.
func parseReply(out []byte) (windows, error) {
	bad := errors.New("a resposta do PowerShell veio torta")
	if len(out) > maxReply {
		return windows{}, errors.New("a resposta do PowerShell é grande demais")
	}
	_, text, found := bytes.Cut(out, []byte(marker))
	if !found || !utf8.Valid(text) {
		return windows{}, bad
	}
	var w windows
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.DisallowUnknownFields()
	if dec.Decode(&w) != nil {
		return windows{}, bad
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return windows{}, bad
	}
	if w.Now == nil || w.SID == nil || !regexp.MustCompile(`\AS-1-[0-9-]+\z`).MatchString(*w.SID) {
		return windows{}, bad
	}
	now, err := time.Parse(time.RFC3339, *w.Now)
	if err != nil {
		return windows{}, bad
	}
	w.now = now
	return w, nil
}

// trusts diz se o Windows confia no certificado, dado em DER.
func (w windows) trusts(der []byte) (bool, error) {
	if w.Roots == nil {
		return false, errors.New("o Windows não deixou ler as CAs dele")
	}
	prints := strings.Fields(*w.Roots)
	valid := regexp.MustCompile(`\A[0-9A-F]{64}\z`)
	if slices.ContainsFunc(prints, func(p string) bool { return !valid.MatchString(p) }) {
		return false, errors.New("a lista de CAs do Windows veio torta")
	}
	sum := sha256.Sum256(der)
	return slices.Contains(prints, strings.ToUpper(hex.EncodeToString(sum[:]))), nil
}

// ours diz se foi o devstack que pôs o certificado no Windows. O SHA-1 é o nome
// que o Windows dá a ele; quem confere os bytes é o trusts.
func (w windows) ours(der []byte) (bool, error) {
	if w.CA == nil {
		return false, errors.New("o Windows não deixou ler que CAs o devstack pôs nele")
	}
	sum := sha1.Sum(der)
	return slices.Contains(strings.Fields(*w.CA), strings.ToUpper(hex.EncodeToString(sum[:]))), nil
}

// names são os nomes do bloco do hosts do Windows, em ordem. Marcador sem par é
// erro: a tarefa também não escreve num arquivo assim.
func (w windows) names() ([]string, error) {
	if w.Hosts == nil {
		return nil, errors.New("o Windows não deixou ler o arquivo hosts dele")
	}
	text, err := base64.StdEncoding.DecodeString(*w.Hosts)
	if err != nil {
		return nil, errors.New("o arquivo hosts do Windows veio torto")
	}
	var names []string
	begins, ends := 0, 0
	for line := range strings.Lines(strings.TrimPrefix(string(text), "\xef\xbb\xbf")) {
		switch strings.TrimSpace(line) {
		case hostsBegin:
			begins++
		case hostsEnd:
			ends++
		default:
			if begins > ends {
				names = append(names, pointed(line)...)
			}
		}
		if begins > 1 || ends > begins {
			break // os dois ficam diferentes
		}
	}
	if begins != ends {
		return nil, errors.New("o arquivo hosts do Windows tem marcadores do devstack sem par: " +
			"deixe um bloco só, ou nenhum, e repita")
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// pointed são os nomes que uma linha de arquivo hosts aponta para cá.
func pointed(line string) []string {
	line, _, _ = strings.Cut(line, "#")
	fields := strings.Fields(strings.ToLower(line))
	if len(fields) < 2 || fields[0] != localAddr {
		return nil
	}
	return fields[1:]
}

// task é a tarefa devstack-sync, pelo que ela mesma conta. O valor zero é a que
// nunca rodou.
type task struct {
	alive  bool
	id     string // do último pedido lido
	code   int    // 0 aplicado, 1 recusado, 2 o Windows não deixou
	reason string
}

// task lê o valor status. A idade do heartbeat é pela hora do Windows: a do WSL
// atrasa quando a máquina dorme.
func (w windows) task() (task, error) {
	bad := errors.New("o estado da tarefa devstack-sync não se entende")
	if w.Status == nil {
		return task{}, errors.New("o Windows não deixou ler o estado da tarefa devstack-sync")
	}
	text := strings.TrimPrefix(*w.Status, "\ufeff")
	if text == "" {
		return task{}, nil
	}
	var (
		beat       time.Time
		id, reason string
		code       int
	)
	if !decodeExact(text, map[string]any{"heartbeat": &beat, "id": &id, "code": &code, "error": &reason}) ||
		beat.IsZero() || code < 0 || code > 2 || !regexp.MustCompile(`\A[a-z0-9-]{0,64}\z`).MatchString(id) ||
		utf8.RuneCountInString(reason) > maxReason || strings.ContainsFunc(reason, unsafe) {
		return task{}, bad
	}
	return task{alive: w.now.Sub(beat).Abs() <= maxSilence, id: id, code: code, reason: reason}, nil
}

// decodeExact lê um objeto JSON que tem de ter cada chave de into uma vez só,
// nessa caixa, e nenhuma outra. O Unmarshal aceitaria a que falta, a nula e a
// repetida, e um code assim viraria 0, "aplicado".
func decodeExact(text string, into map[string]any) bool {
	dec := json.NewDecoder(strings.NewReader(text))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		key, _ := token.(string)
		var raw json.RawMessage
		if err != nil || seen[key] || dec.Decode(&raw) != nil || string(raw) == "null" ||
			json.Unmarshal(raw, into[key]) != nil {
			return false
		}
		seen[key] = true
	}
	_, errClose := dec.Token()
	_, errEnd := dec.Token()
	return errClose == nil && errors.Is(errEnd, io.EOF) && len(seen) == len(into)
}

// unsafe é o caractere de controle, de direção ou de quebra, que mexeria no
// terminal.
func unsafe(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) }
