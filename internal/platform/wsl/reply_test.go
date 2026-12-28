package wsl

import (
	"strings"
	"testing"
	"time"
)

const goodReply = `{"now":"2026-12-28T12:00:00Z","sid":"S-1-5-21-1","sync":"","status":"","setup":"","roots":"","hosts":""}`

func TestParseReply(t *testing.T) {
	for name, c := range map[string]struct {
		out string
		ok  bool
	}{
		"certa":             {marker + goodReply, true},
		"crlf":              {"\r\n" + marker + goodReply + "\r\n", true},
		"ruido_antes":       {"AVISO: perfil \xe9 {\"hosts\":1}\r\n" + marker + goodReply + "\r\n", true},
		"acento":            {marker + strings.Replace(goodReply, `"setup":""`, `"setup":"erro: C:\\Users\\João"`, 1), true},
		"campo_nulo":        {marker + strings.Replace(goodReply, `"hosts":""`, `"hosts":null`, 1), true},
		"sem_marcador":      {goodReply, false},
		"vazia":             {"", false},
		"so_marcador":       {marker, false},
		"dois_marcadores":   {marker + goodReply + "\n" + marker + goodReply, false},
		"ruido_depois":      {marker + goodReply + "\r\nmais", false},
		"cortada":           {marker + goodReply[:40], false},
		"nao_utf8":          {marker + strings.Replace(goodReply, `"setup":""`, "\"setup\":\"Jo\xe3o\"", 1), false},
		"outro_tipo":        {marker + strings.Replace(goodReply, `"roots":""`, `"roots":["A"]`, 1), false},
		"campo_a_mais":      {marker + strings.Replace(goodReply, `{`, `{"outro":"",`, 1), false},
		"nula":              {marker + "null", false},
		"hora_torta":        {marker + strings.Replace(goodReply, "2026-12-28T", "ontem", 1), false},
		"sid_torto":         {marker + strings.Replace(goodReply, "S-1-5-21-1", "S-1-5'; x", 1), false},
		"grande_demais":     {strings.Repeat(" ", maxReply) + marker + goodReply, false},
		"sem_o_campo_sid":   {marker + strings.Replace(goodReply, `"sid":"S-1-5-21-1",`, "", 1), false},
		"no_limite_do_teto": {strings.Repeat(" ", maxReply-len(marker+goodReply)) + marker + goodReply, true},
	} {
		if _, err := parseReply([]byte(c.out)); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Nada do que o Windows disse vai para o erro.
func TestErroSemConteudo(t *testing.T) {
	const secret = "sentinela"
	for _, out := range []string{
		secret, marker + secret, marker + `{"` + secret + `":1}`, marker + `{"now":"` + secret + `"}`,
		marker + strings.Replace(goodReply, "S-1-5-21-1", secret, 1),
	} {
		if _, err := parseReply([]byte(out)); err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("%q: %v", out, err)
		}
	}
	text := secret
	w := windows{Roots: &text, Hosts: &text, Status: &text, now: time.Now()}
	_, errRoots := w.trusts([]byte("x"))
	_, errHosts := w.names()
	_, errTask := w.task()
	for _, err := range []error{errRoots, errHosts, errTask} {
		if err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("%v", err)
		}
	}
}

func TestTask(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	status := func(beat, rest string) string { return `{"heartbeat":"` + beat + `",` + rest + `}` }
	const applied = `"id":"abc-1","code":0,"error":""`
	for name, c := range map[string]struct {
		text  *string
		want  task
		fails bool
	}{
		"viva":            {new(status("2026-12-28T11:59:00Z", applied)), task{alive: true, id: "abc-1"}, false},
		"parada":          {new(status("2026-12-28T11:58:59Z", applied)), task{id: "abc-1"}, false},
		"no_futuro":       {new(status("2026-12-28T12:01:01Z", applied)), task{id: "abc-1"}, false},
		"bom_e_crlf":      {new("\ufeff" + status("2026-12-28T12:00:00Z", "\r\n"+applied) + "\r\n"), task{alive: true, id: "abc-1"}, false},
		"com_erro":        {new(status("2026-12-28T12:00:00Z", `"id":"","code":2,"error":"não\u00a0deu"`)), task{alive: true, code: 2, reason: "não\u00a0deu"}, false},
		"ausente":         {new(""), task{}, false},
		"nao_leu":         {nil, task{}, true},
		"nao_e_json":      {new("x"), task{}, true},
		"hora_torta":      {new(status("agora", applied)), task{}, true},
		"id_torto":        {new(status("2026-12-28T12:00:00Z", `"id":"A b","code":0,"error":""`)), task{}, true},
		"sem_codigo":      {new(status("2026-12-28T12:00:00Z", `"id":"a","error":""`)), task{}, true},
		"codigo_nulo":     {new(status("2026-12-28T12:00:00Z", `"id":"a","code":null,"error":""`)), task{}, true},
		"codigo_texto":    {new(status("2026-12-28T12:00:00Z", `"id":"a","code":"0","error":""`)), task{}, true},
		"codigo_repetido": {new(status("2026-12-28T12:00:00Z", `"id":"a","code":2,"code":0,"error":""`)), task{}, true},
		"repetido_caixa":  {new(status("2026-12-28T12:00:00Z", `"id":"a","code":2,"Code":0,"error":""`)), task{}, true},
		"outra_caixa":     {new(status("2026-12-28T12:00:00Z", `"id":"a","CODE":0,"error":""`)), task{}, true},
		"sem_id":          {new(status("2026-12-28T12:00:00Z", `"code":0,"error":""`)), task{}, true},
		"sobra":           {new(status("2026-12-28T12:00:00Z", applied) + "{}"), task{}, true},
		"cortado":         {new(strings.TrimSuffix(status("2026-12-28T12:00:00Z", applied), "}")), task{}, true},
		"lista":           {new("[]"), task{}, true},
		"nulo":            {new("null"), task{}, true},
		"codigo_torto":    {new(status("2026-12-28T12:00:00Z", `"id":"a","code":3,"error":""`)), task{}, true},
		"erro_grande":     {new(status("2026-12-28T12:00:00Z", `"id":"a","code":1,"error":"`+strings.Repeat("é", 501)+`"`)), task{}, true},
		"erro_controle":   {new(status("2026-12-28T12:00:00Z", `"id":"a","code":1,"error":"\u001b[2J"`)), task{}, true},
	} {
		got, err := windows{Status: c.text, now: now}.task()
		if got != c.want || (err != nil) != c.fails {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}
