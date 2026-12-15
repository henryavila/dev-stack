package domain

import (
	"bytes"
	"encoding"
	"encoding/base64"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template"
)

// Os testes do Secret (ADR 0004, item 3; ADR 0023) formatam o tipo para
// provar a máscara: é a exceção do L-SEC (a) e (b) para os _test.go de
// internal/domain (ADR 0024). Nenhum teste passa o Secret, o resultado de
// Reveal ou uma saída que traz o valor a t.Log, t.Error e afins (D05-98):
// quando o valor aparece, a mensagem só diz que apareceu.

const (
	secretSentinel = "orca-valor-sentinela"
	wantSecretMask = "[segredo]"
)

// secretHolder tem o Secret num campo exportado.
type secretHolder struct {
	S Secret
	N int
}

// secretHidden tem o Secret num campo não exportado: o fmt não chama o
// Format dele e imprime o campo por reflexão.
type secretHidden struct {
	s Secret
	N int
}

func sentinelSecret() Secret { return NewSecret([]byte(secretSentinel)) }

// secretByteForm escreve os cinco primeiros bytes do sentinela na base dada,
// cada um com o prefixo e separados por sep.
func secretByteForm(prefix string, base int, sep string) string {
	digits := make([]string, 5)
	for i, b := range []byte(secretSentinel)[:5] {
		digits[i] = prefix + strconv.FormatUint(uint64(b), base)
	}
	return strings.Join(digits, sep)
}

// secretLeaks diz se out traz o valor em alguma forma: texto; bytes em
// decimal (o %v de um []byte), em octal (o %o, o %#o e o %O) e na forma do
// %#v (0x6f, 0x72, ...); hexadecimal ou base64.
func secretLeaks(out string) bool {
	raw := []byte(secretSentinel)
	forms := []string{
		secretSentinel,
		secretByteForm("", 10, " "),
		secretByteForm("", 8, " "),
		secretByteForm("0", 8, " "),
		secretByteForm("0o", 8, " "),
		secretByteForm("0x", 16, ", "),
		hex.EncodeToString(raw),
		strings.ToUpper(hex.EncodeToString(raw)),
		base64.StdEncoding.EncodeToString(raw),
	}
	for _, f := range forms {
		if strings.Contains(out, f) {
			return true
		}
	}
	return false
}

// checkNoLeak falha se out traz o valor, sem imprimir out.
func checkNoLeak(t *testing.T, name, out string) {
	t.Helper()
	if secretLeaks(out) {
		t.Errorf("%s: a saída traz o valor do segredo", name)
	}
}

// checkMasked falha se out traz o valor ou não traz a máscara.
func checkMasked(t *testing.T, name, out string) {
	t.Helper()
	if secretLeaks(out) {
		t.Errorf("%s: a saída traz o valor do segredo", name)
		return
	}
	if !strings.Contains(out, wantSecretMask) {
		t.Errorf("%s: a saída (%d bytes) não traz a máscara", name, len(out))
	}
}

func TestSecretFmtVerbs(t *testing.T) {
	s := sentinelSecret()
	formats := []string{
		"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d",
		"%o", "%O", "%b", "%c", "%U", "%e",
		"%10v", "%-v", "%-12s", "%08x", "% x", "%#q", "%.3s", "%#o",
	}
	for _, f := range formats {
		if out := fmt.Sprintf(f, s); out != wantSecretMask {
			t.Errorf("Sprintf(%q) difere da máscara fixa (%d bytes, quero %d)", f, len(out), len(wantSecretMask))
		}
	}
	checkMasked(t, "Sprint", fmt.Sprint(s))
	checkMasked(t, "Sprintln", fmt.Sprintln(s))
	var buf bytes.Buffer
	if _, err := fmt.Fprint(&buf, s); err != nil {
		t.Fatalf("Fprint: %v", err)
	}
	checkMasked(t, "Fprint", buf.String())
}

func TestSecretFmtContainers(t *testing.T) {
	s := sentinelSecret()
	values := map[string]any{
		"ponteiro":              &s,
		"any":                   any(s),
		"slice":                 []Secret{s, s},
		"valor de mapa":         map[string]Secret{"k": s},
		"chave de mapa":         map[Secret]int{s: 1},
		"campo exportado":       secretHolder{S: s, N: 1},
		"ponteiro para struct":  &secretHolder{S: s, N: 1},
		"slice de ponteiros":    []*Secret{&s},
		"campo exportado anon.": struct{ S Secret }{S: s},
	}
	for name, v := range values {
		for _, f := range []string{"%v", "%+v", "%#v", "%s"} {
			checkMasked(t, name+" "+f, fmt.Sprintf(f, v))
		}
		checkMasked(t, name+" Sprint", fmt.Sprint(v))
	}
}

func TestSecretUnexportedField(t *testing.T) {
	h := secretHidden{s: sentinelSecret(), N: 1}
	// %s e %q não servem a ponteiro: o fmt reimprime o campo como se fosse o
	// primeiro nível, onde um ponteiro para slice sai com o conteúdo.
	for _, f := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d"} {
		checkNoLeak(t, "campo não exportado "+f, fmt.Sprintf(f, h))
		checkNoLeak(t, "ponteiro, campo não exportado "+f, fmt.Sprintf(f, &h))
	}
	for name, handler := range secretHandlers() {
		var buf bytes.Buffer
		slog.New(handler(&buf)).Info("m", "k", h)
		checkNoLeak(t, name+" campo não exportado", buf.String())
	}
}

func TestSecretErrors(t *testing.T) {
	s := sentinelSecret()
	inner := fmt.Errorf("senha do banco: %v", s)
	errs := map[string]error{
		"Errorf %v":   inner,
		"Errorf %+v":  fmt.Errorf("%+v", s),
		"Errorf %w":   fmt.Errorf("conectar: %w", inner),
		"errors.Join": errors.Join(errors.New("abrir"), inner),
		"dois níveis": fmt.Errorf("aplicar: %w", fmt.Errorf("conectar: %w", inner)),
	}
	for name, err := range errs {
		checkMasked(t, name, err.Error())
		checkMasked(t, name+" %+v", fmt.Sprintf("%+v", err))
	}
	if !errors.Is(errs["dois níveis"], inner) {
		t.Errorf("o erro embrulhado perdeu a cadeia até o erro de dentro")
	}
}

func TestSecretStdLog(t *testing.T) {
	s := sentinelSecret()
	var buf bytes.Buffer
	l := log.New(&buf, "", 0)
	l.Print(s)
	l.Printf("%v", s)
	l.Println(s)
	l.Print(secretHolder{S: s})
	out := buf.String()
	checkMasked(t, "log", out)
	if n := strings.Count(out, wantSecretMask); n != 4 {
		t.Errorf("log: %d máscaras na saída, quero 4", n)
	}
}

// secretHandlers devolve os dois handlers da biblioteca padrão, cada um
// montado sobre o buffer do teste (sem mudar o logger padrão do pacote).
func secretHandlers() map[string]func(*bytes.Buffer) slog.Handler {
	return map[string]func(*bytes.Buffer) slog.Handler{
		"slog text": func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) },
		"slog json": func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) },
	}
}

func TestSecretSlog(t *testing.T) {
	s := sentinelSecret()
	for name, handler := range secretHandlers() {
		emit := map[string]func(*slog.Logger){
			"par chave e valor": func(l *slog.Logger) { l.Info("m", "k", s) },
			"ponteiro":          func(l *slog.Logger) { l.Info("m", "k", &s) },
			"slog.Any":          func(l *slog.Logger) { l.Info("m", slog.Any("k", s)) },
			"slog.Group":        func(l *slog.Logger) { l.Info("m", slog.Group("g", slog.Any("k", s))) },
			"With":              func(l *slog.Logger) { l.With("k", s).Info("m") },
			"LogAttrs": func(l *slog.Logger) {
				l.LogAttrs(t.Context(), slog.LevelInfo, "m", slog.Any("k", s))
			},
		}
		for what, fn := range emit {
			var buf bytes.Buffer
			fn(slog.New(handler(&buf)))
			checkMasked(t, name+" "+what, buf.String())
		}
		var buf bytes.Buffer
		slog.New(handler(&buf)).Info("m", "k", secretHolder{S: s, N: 1})
		checkNoLeak(t, name+" struct com campo exportado", buf.String())
	}
}

func TestSecretMarshalFails(t *testing.T) {
	s := sentinelSecret()
	values := map[string]any{
		"Secret":                s,
		"ponteiro":              &s,
		"struct com campo":      secretHolder{S: s},
		"map[string]Secret":     map[string]Secret{"k": s},
		"Secret como chave":     map[Secret]int{s: 1},
		"slice de Secret":       []Secret{s},
		"campo exportado anon.": struct{ S Secret }{S: s},
	}
	for name, v := range values {
		out, err := json.Marshal(v)
		if err == nil {
			t.Errorf("json.Marshal(%s): quero erro, veio nil", name)
		}
		checkNoLeak(t, "json "+name+" (bytes)", string(out))
		if err != nil {
			checkNoLeak(t, "json "+name+" (erro)", err.Error())
		}
	}
	marshalers := map[string]func() ([]byte, error){
		"MarshalJSON":               s.MarshalJSON,
		"MarshalText":               s.MarshalText,
		"MarshalText do valor zero": Secret{}.MarshalText,
	}
	for name, fn := range marshalers {
		out, err := fn()
		if err == nil {
			t.Errorf("%s: quero erro, veio nil", name)
		}
		checkNoLeak(t, name, string(out))
	}
}

func TestSecretOtherEncoders(t *testing.T) {
	s := sentinelSecret()
	for name, v := range map[string]any{"Secret": s, "struct com campo": secretHolder{S: s}} {
		out, err := xml.Marshal(v)
		if err == nil {
			t.Errorf("xml.Marshal(%s): quero erro, veio nil", name)
		}
		checkNoLeak(t, "xml "+name, string(out))
		// O gob não chama MarshalText: recusa o Secret por não ter campo
		// exportado.
		var buf bytes.Buffer
		err = gob.NewEncoder(&buf).Encode(v)
		if err == nil || !strings.Contains(err.Error(), "has no exported fields") {
			t.Errorf("gob Encode(%s): quero o erro de tipo sem campo exportado, veio %v", name, err)
		}
		checkNoLeak(t, "gob "+name, buf.String())
	}
	tmpl := template.Must(template.New("t").Parse("{{.}}|{{printf \"%s\" .}}"))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, s); err != nil {
		t.Fatalf("template: %v", err)
	}
	if want := wantSecretMask + "|" + wantSecretMask; buf.String() != want {
		t.Errorf("template difere de %q (%d bytes)", want, buf.Len())
	}
}

func TestSecretMaskIsFixed(t *testing.T) {
	cases := map[string]Secret{
		"curto":      NewSecret([]byte("a")),
		"longo":      NewSecret(bytes.Repeat([]byte("x"), 4096)),
		"vazio":      NewSecret([]byte{}),
		"nil":        NewSecret(nil),
		"valor zero": {},
	}
	for name, s := range cases {
		for _, f := range []string{"%v", "%10x"} {
			if out := fmt.Sprintf(f, s); out != wantSecretMask {
				t.Errorf("%s: %s difere da máscara (%d bytes, quero %d)", name, f, len(out), len(wantSecretMask))
			}
		}
		v := s.LogValue()
		if v.Kind() != slog.KindString || v.String() != wantSecretMask {
			t.Errorf("%s: LogValue (%v, %d bytes) difere da máscara", name, v.Kind(), len(v.String()))
		}
	}
}

func TestSecretMethodSet(t *testing.T) {
	want := []string{"Format", "LogValue", "MarshalJSON", "MarshalText", "Reveal"}
	for _, typ := range []reflect.Type{reflect.TypeFor[Secret](), reflect.TypeFor[*Secret]()} {
		var got []string
		for m := range typ.Methods() {
			got = append(got, m.Name)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("métodos exportados de %v = %v, quero exatamente %v", typ, got, want)
		}
	}
	for f := range reflect.TypeFor[Secret]().Fields() {
		if f.IsExported() {
			t.Errorf("Secret tem o campo exportado %s", f.Name)
		}
	}
	var (
		_ fmt.Formatter          = Secret{}
		_ slog.LogValuer         = Secret{}
		_ json.Marshaler         = Secret{}
		_ encoding.TextMarshaler = Secret{}
	)
}

func TestSecretReveal(t *testing.T) {
	in := []byte(secretSentinel)
	s := NewSecret(in)
	if !bytes.Equal(s.Reveal(), []byte(secretSentinel)) {
		t.Fatalf("Reveal não devolve o valor de NewSecret, byte a byte")
	}
	got := s.Reveal()
	got[0] ^= 0xff
	if !bytes.Equal(s.Reveal(), []byte(secretSentinel)) {
		t.Errorf("mudar o slice de Reveal mudou o Secret: Reveal não devolve cópia")
	}
	in[0] ^= 0xff
	if !bytes.Equal(s.Reveal(), []byte(secretSentinel)) {
		t.Errorf("mudar o slice dado a NewSecret mudou o Secret: NewSecret não guarda cópia")
	}
	empty := map[string]Secret{"valor zero": {}, "NewSecret(nil)": NewSecret(nil), "NewSecret(vazio)": NewSecret([]byte{})}
	for name, e := range empty {
		if r := e.Reveal(); r == nil || len(r) != 0 {
			t.Errorf("%s: Reveal devolve nil ou %d bytes, quero um slice vazio, não nil", name, len(r))
		}
	}
}

// secretWalk percorre v por reflexão, como os impressores que seguem Elem em
// cada nível e leem a folha sem chamar método (spew, pretty): junta o texto
// e os bytes que alcança.
func secretWalk(v reflect.Value, depth int, out *strings.Builder) {
	if depth > 16 || !v.IsValid() {
		return
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			secretWalk(v.Elem(), depth+1, out)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			secretWalk(v.Field(i), depth+1, out)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			secretWalk(v.Index(i), depth+1, out)
		}
	case reflect.Uint8:
		out.WriteByte(byte(v.Uint()))
	case reflect.String:
		out.WriteString(v.String())
	default:
		out.WriteString(v.Kind().String())
	}
}

func TestSecretReflectionWalk(t *testing.T) {
	s := sentinelSecret()
	for name, v := range map[string]any{"Secret": s, "ponteiro": &s, "campo não exportado": secretHidden{s: s}} {
		var out strings.Builder
		secretWalk(reflect.ValueOf(v), 0, &out)
		checkNoLeak(t, "percorredor "+name, out.String())
	}
	if reflect.DeepEqual(sentinelSecret(), sentinelSecret()) {
		t.Errorf("reflect.DeepEqual de dois Secret criados por NewSecret com o mesmo valor deu verdadeiro: compara o valor")
	}
}
