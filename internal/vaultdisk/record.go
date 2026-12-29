package vaultdisk

import (
	"crypto/hmac"
	"maps"
	"slices"
	"strings"
)

const maxPast = 50 // escolha do executor: versões antigas do cofre lembradas

// Version é o que uma gravação deixou num destino: o SHA-256 do cofre, as chaves de
// except e uma impressão por chave. Marks é o que esta máquina gravou, ou achou igual
// ao cofre. Keep é o que o cofre tem numa chave em que o destino ficou com o valor da
// pessoa: esse valor nunca foi aplicado aqui.
type Version struct {
	From   string            `json:"from"` // o repositório e o escopo
	Sealed string            `json:"sealed"`
	Except string            `json:"except,omitempty"`
	Marks  map[string]string `json:"marks"`
	Keep   map[string]string `json:"keep,omitempty"`
}

// Record é um destino. Next é gravado antes da renomeação e vira Applied depois:
// quem morre entre as duas deixa um destino que ainda se reconhece, e que não passa
// por edição da pessoa.
type Record struct {
	Applied *Version          `json:"applied,omitempty"`
	Next    *Version          `json:"next,omitempty"`
	Past    []string          `json:"past,omitempty"` // SHA-256 dos cofres que Applied já teve
	Seen    string            `json:"seen,omitempty"` // o cofre em que um arquivo do glob foi achado editado
	Gone    map[string]string `json:"gone,omitempty"` // a impressão do que o cofre deixou de ter
	From    string            `json:"from,omitempty"` // o cofre do Gone
}

// In é o que o registro sabe do destino num cofre: o que veio de outro não diz o que
// este já teve.
func (r Record) In(from string) Record {
	if r.Applied != nil && r.Applied.From != from {
		r.Applied = nil
	}
	if r.Next != nil && r.Next.From != from {
		r.Next = nil
	}
	if r.From != from {
		r.Gone = nil
	}
	return r
}

// Known diz se alguma versão foi aplicada, ou ia ser.
func (r Record) Known() bool { return r.Applied != nil || r.Next != nil }

// seen são todas as impressões que o cofre já deu a este destino.
func (r Record) seen() []map[string]string {
	out := []map[string]string{r.Gone}
	for _, v := range []*Version{r.Next, r.Applied} {
		if v != nil {
			out = append(out, v.Marks, v.Keep)
		}
	}
	return out
}

// Keys são as chaves que as versões têm.
func (r Record) Keys() []string {
	var out []string
	for _, marks := range r.seen()[1:] {
		out = slices.AppendSeq(out, maps.Keys(marks))
	}
	return out
}

// Done troca o Applied pela versão que acabou de ser gravada, e lembra o que ela já
// não tem.
func (r Record) Done(v Version) Record {
	out := Record{Applied: &v, Past: r.Past, Gone: map[string]string{}, From: v.From}
	if old := r.Applied; old != nil && old.Sealed != v.Sealed && !slices.Contains(r.Past, old.Sealed) {
		out.Past = append(slices.Clone(r.Past), old.Sealed)
		out.Past = out.Past[max(0, len(out.Past)-maxPast):]
	}
	for _, marks := range r.In(v.From).seen() {
		maps.Copy(out.Gone, marks)
	}
	maps.DeleteFunc(out.Gone, func(k, _ string) bool { return v.Marks[k] != "" || v.Keep[k] != "" })
	return out
}

// Left é o destino que o cofre deixou de ter: não há mais versão aplicada, só a
// lembrança.
func (r Record) Left() Record {
	from := r.From
	if r.Applied != nil {
		from = r.Applied.From
	}
	r = r.Done(Version{From: from})
	r.Applied = nil
	return r
}

// Match é a versão que o destino ainda tem; nil é que ele foi editado, e a diferença
// diz em que chaves. Next vem antes: num .env que só ganhou chaves, o que está no
// disco também casa com Applied, e a chave nova pareceria da pessoa.
func (r Record) Match(have map[string]string, except []string) (*Version, []Change) {
	var first []Change
	for _, v := range []*Version{r.Next, r.Applied} {
		if v == nil {
			continue
		}
		want := maps.Clone(v.Marks)
		if want == nil {
			want = map[string]string{}
		}
		maps.Copy(want, v.Keep)
		maps.DeleteFunc(want, func(k, _ string) bool { return slices.Contains(except, k) })
		here := maps.Clone(have)
		maps.DeleteFunc(here, func(k, _ string) bool { return want[k] == "" })
		diff := Compare(want, here)
		if len(diff) == 0 {
			return v, nil
		}
		if first == nil || len(diff) < len(first) {
			first = diff
		}
	}
	return nil, first
}

// Choice é de quem vale cada chave na captura. A chave que não está em nenhuma lista
// é igual nos dois ou é notícia do destino, e vale a dele.
type Choice struct {
	Theirs []string // vale o cofre: a pessoa não mexeu
	Clash  []string // mudou aqui e no cofre desde o que foi aplicado
	Doubt  []string // o cofre tem outro valor, que esta máquina nunca aplicou
	Gone   []string // só aqui, com o valor que o cofre deixou de ter
	Back   []string // só aqui, com outro valor que o que o cofre deixou de ter
	Out    []string // foi aplicada, a pessoa tirou, e o cofre não mudou
}

// Choose junta em três vias o destino, o cofre e a versão aplicada aqui (ADR 0031,
// item 7). As de except que o cofre tem são de outro dono: vale a de lá.
func (r Record) Choose(have, want map[string]string, except []string) Choice {
	base, _ := r.Match(have, except)
	if base == nil {
		base = r.Applied // o Next que não chegou ao destino não é base
	}
	var was map[string]string
	if base != nil {
		was = base.Marks
	}
	var c Choice
	all := maps.Clone(want)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, have)
	for _, k := range slices.Sorted(maps.Keys(all)) {
		mine, theirs, old := have[k], want[k], was[k]
		switch {
		case mine == theirs:
		case theirs == "":
			c.only(k, mine, r.seen())
		case slices.Contains(except, k) || mine == old:
			c.Theirs = append(c.Theirs, k)
		case old == "":
			c.Doubt = append(c.Doubt, k)
		case theirs != old:
			c.Clash = append(c.Clash, k)
		case mine == "":
			c.Out = append(c.Out, k)
		}
	}
	return c
}

// only é a chave que o cofre não tem.
func (c *Choice) only(k, mine string, seen []map[string]string) {
	had := false
	for _, marks := range seen {
		if marks[k] == mine {
			c.Gone = append(c.Gone, k)
			return
		}
		had = had || marks[k] != ""
	}
	if had {
		c.Back = append(c.Back, k)
	}
}

// Change é uma chave que difere. What é "nova", "mudou" ou "saiu".
type Change struct{ Key, What string }

// Compare diz as chaves que mudaram de old para now, em ordem.
func Compare(old, now map[string]string) []Change {
	all := map[string]string{}
	maps.Copy(all, old)
	maps.Copy(all, now)
	var out []Change
	for _, k := range slices.Sorted(maps.Keys(all)) {
		before, had := old[k]
		after, has := now[k]
		what := "mudou"
		switch {
		case !had:
			what = "nova"
		case !has:
			what = "saiu"
		case hmac.Equal([]byte(before), []byte(after)):
			continue
		}
		out = append(out, Change{k, what})
	}
	return out
}

// Text junta as mudanças, só com nome de chave.
func Text(diff []Change) string {
	parts := make([]string, 0, len(diff))
	for _, d := range diff {
		parts = append(parts, d.Key+": "+d.What)
	}
	return strings.Join(parts, ", ")
}
