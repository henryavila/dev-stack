package vaultdisk

import (
	"crypto/hmac"
	"io/fs"
	"maps"
	"slices"
	"strings"
)

const maxPast = 50 // escolha do executor: versões antigas do cofre lembradas

// Version é um estado de um destino: o SHA-256 do cofre, as chaves de except e uma
// impressão por chave. Marks é só o que foi aplicado com certeza: veio de um commit que
// o remoto tem, e a gravação terminou ou o destino o mostra. Keep é o que o cofre daqui
// tem de diferente disso: o valor de um commit não enviado, que está no destino e por
// isso em Here, ou o que a pessoa não aceitou.
type Version struct {
	Item   string            `json:"item,omitempty"`
	From   string            `json:"from"` // o repositório e o escopo
	Sealed string            `json:"sealed"`
	Except string            `json:"except,omitempty"`
	Marks  map[string]string `json:"marks"`
	Keep   map[string]string `json:"keep,omitempty"`
	Here   []string          `json:"here,omitempty"`
}

// full são as impressões da versão: com Keep, vale o dele.
func (v *Version) full() map[string]string {
	out := map[string]string{}
	if v != nil {
		maps.Copy(out, v.Marks)
		maps.Copy(out, v.Keep)
	}
	return out
}

// Record é um destino. Next é gravado antes da renomeação e vira Applied depois:
// quem morre entre as duas não sabe se ele chegou ao disco.
type Record struct {
	Applied *Version          `json:"applied,omitempty"`
	Next    *Version          `json:"next,omitempty"`
	Past    []string          `json:"past,omitempty"` // SHA-256 dos cofres que Applied já teve
	Seen    string            `json:"seen,omitempty"` // o cofre em que o destino foi achado editado
	Gone    map[string]string `json:"gone,omitempty"` // a impressão do que o cofre deixou de ter
	From    string            `json:"from,omitempty"` // o cofre do Gone
	Mode    fs.FileMode       `json:"mode,omitempty"` // o que ficou, num disco que não guarda o 0600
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

// seen são todas as impressões que o cofre já deu a este destino, a mais nova no fim.
func (r Record) seen() []map[string]string {
	out := []map[string]string{r.Gone}
	for _, v := range []*Version{r.Applied, r.Next} {
		if v != nil {
			out = append(out, v.Marks, v.Keep)
		}
	}
	return out
}

// Keys são as chaves que as versões têm.
func (r Record) Keys() []string {
	return slices.AppendSeq(slices.Collect(maps.Keys(r.Applied.full())), maps.Keys(r.Next.full()))
}

// moved diz se o destino deixou de ter o valor de um commit não enviado: até voltar ao
// aplicado antes, ou apagar a chave, é mudança da pessoa.
func (r Record) moved(key, mine string) bool {
	return r.Applied != nil && slices.Contains(r.Applied.Here, key) && mine != r.Applied.Keep[key]
}

// Had diz se este destino já teve o valor mark, que o cofre tem.
func (r Record) Had(key, mark string) bool {
	return r.Applied != nil && (r.Applied.Marks[key] == mark || r.moved(key, "") && r.Applied.Keep[key] == mark)
}

// base é o valor de uma chave que esta máquina aplicou com certeza, sabendo o que o
// destino tem agora; "" é a dúvida. É a regra única do ADR 0031, item 7.
func (r Record) base(key, mine string) string {
	next, old, kept := r.Next.full()[key], "", ""
	if r.Applied != nil {
		old, kept = r.Applied.Marks[key], r.Applied.Keep[key]
	}
	switch {
	case r.moved(key, mine):
		return ""
	case mine == old:
		return old
	case mine != "" && next != "" && mine == r.Next.Marks[key]:
		return mine
	case kept != "": // pode ter sido enviado à mão, e outra pessoa pode tê-lo trocado
		return ""
	case next != "" && (mine == "" || next != old): // pode ter chegado ao disco, ou não
		return ""
	}
	return old
}

// Version é a de Sealed depois que o destino, que tinha was, passou a ter have. want é o
// que o cofre pede, e sent diz se o remoto o tem.
func (r Record) Version(v Version, was, have, want map[string]string, sent bool) Version {
	r = r.In(v.From)
	v.Marks, v.Keep, v.Here = map[string]string{}, map[string]string{}, nil
	for k, w := range want {
		old := r.base(k, was[k])
		if have[k] == w && sent {
			old = w
		}
		if old != "" {
			v.Marks[k] = old
		}
		if old != w {
			v.Keep[k] = w
			if have[k] == w {
				v.Here = append(v.Here, k)
			}
		}
	}
	slices.Sort(v.Here)
	return v
}

// Retire larga as chaves que o cofre from deixou de ter: passam a ser da pessoa, e só
// fica a lembrança delas.
func (r Record) Retire(from string, want map[string]string) Record {
	r = r.In(from)
	gone := copied(r.Gone)
	for _, p := range []**Version{&r.Applied, &r.Next} {
		if *p == nil {
			continue
		}
		v := **p
		v.Marks, v.Keep = copied(v.Marks), copied(v.Keep)
		for k, mark := range v.full() {
			if want[k] == "" {
				gone[k] = mark
				delete(v.Marks, k)
				delete(v.Keep, k)
			}
		}
		v.Here = slices.DeleteFunc(slices.Clone(v.Here), func(k string) bool { return want[k] == "" })
		*p = &v
	}
	r.Gone, r.From = gone, from
	return r
}

// Learn anota o que o destino, em que nada foi gravado, tem igual ao que o cofre pede.
// Se só uma parte das chaves é igual, a versão aplicada continua a mesma; do que é
// diferente, fica só a lembrança de que o cofre o teve.
func (r Record) Learn(v Version, have, want map[string]string, sent bool) Record {
	here := maps.Clone(have)
	maps.DeleteFunc(here, func(k, _ string) bool { return want[k] == "" })
	next := r.Version(v, here, here, want, sent)
	if len(Compare(want, here)) == 0 {
		return r.Done(next)
	}
	r = r.Retire(v.From, want)
	part := Version{Item: v.Item, From: v.From, Except: v.Except, Marks: map[string]string{}, Keep: map[string]string{}}
	if r.Applied != nil {
		part = *r.Applied
	}
	equal := false
	for k, w := range want {
		if have[k] != w {
			r.Gone[k] = w
			continue
		}
		equal = true
		delete(part.Keep, k)
		part.Here = slices.DeleteFunc(slices.Clone(part.Here), func(h string) bool { return h == k })
		if sent {
			part.Marks[k] = w
		} else if part.Marks[k] != w {
			part.Keep[k] = w
			part.Here = append(part.Here, k)
		}
	}
	if equal {
		r.Applied = &part
	}
	return r
}

func copied(marks map[string]string) map[string]string {
	out := map[string]string{}
	maps.Copy(out, marks)
	return out
}

// Done troca o Applied pela versão que acabou de ser gravada, e lembra o que ela já
// não tem.
func (r Record) Done(v Version) Record {
	out := Record{Applied: &v, Past: r.Past, Gone: map[string]string{}, From: v.From, Mode: r.Mode}
	if old := r.Applied; old != nil && old.Sealed != "" && old.Sealed != v.Sealed && !slices.Contains(r.Past, old.Sealed) {
		out.Past = append(slices.Clone(r.Past), old.Sealed)
		out.Past = out.Past[max(0, len(out.Past)-maxPast):]
	}
	for _, marks := range r.In(v.From).seen() {
		maps.Copy(out.Gone, marks)
	}
	maps.DeleteFunc(out.Gone, func(k, _ string) bool { return v.full()[k] != "" })
	return out
}

// Left é o destino que o cofre from deixou de ter: não há mais versão aplicada, só a
// lembrança, também do que ia ser gravado.
func (r Record) Left(from string) Record {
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
		want := v.full()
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
	Doubt  []string // o cofre tem outro valor, e não é certo de quem é a mudança
	Gone   []string // só aqui, com o valor que o cofre deixou de ter
	Back   []string // só aqui, com outro valor que o que o cofre deixou de ter
	Out    []string // foi aplicada, a pessoa tirou, e o cofre não mudou
}

// Choose junta em três vias o destino, o cofre e a versão aplicada aqui (ADR 0031,
// item 7). As de except que o cofre tem são de outro dono: vale a de lá.
func (r Record) Choose(have, want map[string]string, except []string) Choice {
	var c Choice
	all := map[string]string{}
	maps.Copy(all, want)
	maps.Copy(all, have)
	for _, k := range slices.Sorted(maps.Keys(all)) {
		mine, theirs, old := have[k], want[k], r.base(k, have[k])
		switch {
		case mine == theirs:
		case theirs == "":
			c.only(k, mine, r.seen())
		case slices.Contains(except, k) || mine == old && !r.moved(k, mine):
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
