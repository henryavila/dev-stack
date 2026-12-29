package vault

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/seal"
)

// unit é a menor coisa que muda sozinha: uma chave, um arquivo ou o valor de um json.
type unit struct{ item, kind, path, key string }

func (u unit) file() string {
	if rest, ok := strings.CutPrefix(u.path, "~/"); ok {
		return home + "/" + rest
	}
	if u.item == "certs2" {
		return project2 + "/" + u.path
	}
	return project + "/" + u.path
}

func units() []unit {
	return []unit{
		{"env", kindEnv, ".env", "A"}, {"env", kindEnv, ".env", "B"}, {"env", kindEnv, ".env", "C"},
		{"certs", kindGlob, "certs/a.pem", ""}, {"certs", kindGlob, "certs/b.pem", ""}, {"certs", kindGlob, "certs/c.pem", ""},
		{"chave", kindFile, "k.pem", ""}, {"doc", kindJSON, "~/k.json", "k"},
		{"certs2", kindGlob, "certs/d.pem", ""}, {"certs2", kindGlob, "certs/e.pem", ""}, // o segundo projeto
	}
}

// name é a unidade como a diferença a diz.
func (u unit) name() string { return cmp.Or(u.key, u.path) }

type values map[unit]string

// remote é o repositório do cofre; ever são os valores que ele já teve.
type remote struct {
	text string
	n    int
	ever map[unit]map[string]bool
	now  values
	turn map[unit]int // o n em que cada unidade mudou
	sent []string     // cada texto que ele já teve, na ordem
}

// machine é uma máquina e o clone dela.
type machine struct {
	*box
	name  string
	far   *remote
	head  string // o último commit do clone
	upN   int
	ahead bool
	split bool                     // o clone e o remoto andaram, e o clone sabe
	fork  int                      // o upN de quando se separaram
	other []string                 // o que outros ramos têm: o de proposta, ou o de um rebase no meio
	moved bool                     // no meio de um rebase: o clone está fora do ramo
	seen  map[unit]map[string]bool // o que esteve igual no destino e no clone
	left  map[unit]bool            // a pessoa apagou, e nenhuma aplicação tentou repor
	done  map[unit]bool            // o apply a pôs no registro, e o cofre ainda a tem
	laid  map[unit]int             // a volta do remoto em que o apply a pôs aqui
	gone  map[unit]int             // idem, e a pessoa a apagou depois
	at    string                   // morre ao gravar este arquivo
	saves int                      // gravações do registro
}

func (f *remote) publish(text string, all values) {
	f.text, f.n, f.sent = text, f.n+1, append(f.sent, text)
	for _, u := range units() {
		if f.now[u] != all[u] {
			f.turn[u] = f.n
		}
	}
	f.now = maps.Clone(all)
	for u, v := range all {
		if f.ever[u] == nil {
			f.ever[u] = map[string]bool{}
		}
		if v != "" {
			f.ever[u][v] = true
		}
	}
}

// inside são os valores de um arquivo do cofre.
func (b *box) inside(text string) values {
	b.t.Helper()
	items, err := seal.Decrypt([]byte(text), "fixture-a", b.id)
	b.ok(err)
	out := values{}
	for _, u := range units() {
		for _, it := range items {
			for _, f := range it.Files {
				if it.ID == u.item && f.Path == u.path {
					out[u] = u.cut(string(f.Data.Reveal()))
				}
			}
		}
	}
	return out
}

func (u unit) cut(text string) string {
	if u.kind == kindEnv {
		_, text, _ = strings.Cut("\n"+text, "\n"+u.key+"=")
		text, _, _ = strings.Cut(text, "\n")
	}
	return strings.Trim(text, `"`)
}

func (m *machine) disk() values {
	out := values{}
	for _, u := range units() {
		text, err := m.ReadFile(u.file())
		if err != nil {
			continue
		}
		if u.kind == kindJSON {
			value, _, err := seal.SubtreeJSON(domain.NewSecret(text), u.key)
			m.ok(err)
			text = value.Reveal()
		}
		out[u] = u.cut(string(text))
	}
	return out
}

// answer é o git do clone, com um remoto que é um número e um texto.
func (m *machine) answer(argv []string) host.Result {
	age, line := m.clone()+"/fixture-a.age", strings.Join(argv, " ")
	has := func(words string) bool { return strings.Contains(line, words) }
	work := func(text string) {
		m.upN, m.head, m.ahead, m.split = m.far.n, text, false, false
		m.ok(m.FS.WriteFile(age, []byte(text), 0o600))
	}
	switch {
	case has(" clone "):
		list, err := seal.FormatRecipients(m.to)
		m.ok(errors.Join(err, m.FS.MkdirAll(m.clone()+"/.git", 0o700), m.FS.WriteFile(m.clone()+"/recipients.toml", list, 0o600)))
		work(m.far.text)
	case has(" pull ") && m.ahead && (m.split || m.upN != m.far.n):
		if !m.split {
			m.fork = m.upN
		}
		m.split, m.upN = true, m.far.n // o fetch dele deu certo
		return host.Result{Code: 1}
	case has(" pull ") && m.moved:
		return host.Result{Code: 1}
	case has(" pull ") && !m.ahead && m.text(age) == m.head:
		work(m.far.text)
	case has(" push ") && (m.split || m.upN != m.far.n):
		return host.Result{Code: 1}
	case has(" commit "):
		m.head, m.ahead = m.text(age), true
	case has(" push "):
		m.far.publish(m.head, m.inside(m.head))
		work(m.head)
	case has(" status ") && m.text(age) != m.head:
		return host.Result{Stdout: []byte(" M fixture-a.age")}
	default:
		return m.tells(argv, line)
	}
	return host.Result{}
}

// tells são as perguntas que não mudam nada.
func (m *machine) tells(argv []string, line string) host.Result {
	has := func(words string) bool { return strings.Contains(line, words) }
	switch {
	case has("hash-object"):
		return host.Result{Stdout: []byte(m.hash(argv))}
	case has("--get-regexp"):
		return host.Result{Stdout: []byte("branch.main.merge refs/heads/main\n")}
	case has("for-each-ref"):
		return host.Result{Stdout: []byte(fmt.Sprintf("c%03d", m.upN))}
	case has("ls-tree"):
		return host.Result{Stdout: []byte(change(m.far.sent[m.upN-1]))}
	case has("ls-files"):
		return host.Result{Stdout: []byte(change(m.head))}
	case has(" log "):
		return host.Result{Stdout: []byte(m.history(line))}
	case has("merge-base") && m.split:
		return host.Result{Stdout: []byte(fmt.Sprintf("c%03d\n", m.fork))}
	case has("merge-base"):
		return host.Result{Stdout: []byte(fmt.Sprintf("c%03d\n", m.upN))}
	case has("cat-file"):
		n, err := strconv.Atoi(argv[len(argv)-1][1:4])
		m.ok(err)
		return host.Result{Stdout: []byte(m.far.sent[n-1])}
	case has("--left-right"):
		return host.Result{Stdout: []byte("1\t1")}
	case has("rev-list c"):
		all := ""
		for n := range m.upN {
			all += fmt.Sprintf("c%03d\n", n+1)
		}
		return host.Result{Stdout: []byte(all)}
	case has("rev-list") && m.ahead:
		return host.Result{Stdout: []byte("1")}
	case has("rev-list"):
		return host.Result{Stdout: []byte("0")}
	case has("ls-remote"):
		return host.Result{Stdout: []byte(fmt.Sprint(m.far.n, "\tmain"))}
	case has("rev-parse"):
		return host.Result{Stdout: []byte(fmt.Sprint(m.upN))}
	case has("config"), has("symbolic-ref"):
		return host.Result{Stdout: []byte("main")}
	}
	return host.Result{}
}

// history são os cofres dos commits do git log: os que só este clone tem, os do ramo, ou os
// dele depois da base.
func (m *machine) history(line string) string {
	texts, out := m.far.sent[:m.upN], ""
	if strings.Contains(line, " HEAD ") {
		texts = slices.Clone(m.other)
		if m.ahead {
			texts = append(texts, m.head)
		}
	} else if _, from, ok := strings.Cut(line, " --not c"); ok {
		base, err := strconv.Atoi(from[:3])
		m.ok(err)
		texts = texts[base:]
	}
	for _, text := range texts {
		out += change(text)
	}
	return out
}

// waits diz se o clone tem o que o remoto não tem.
func (m *machine) waits() bool { return m.ahead || m.text(m.clone()+"/fixture-a.age") != m.head }

// erase é a pessoa que apaga.
func (m *machine) erase(u unit) {
	had := m.disk()[u]
	m.left[u] = m.left[u] || had != ""
	if had != "" && m.laid[u] == m.far.turn[u] && had == m.far.now[u] {
		m.gone[u] = m.laid[u]
	}
	m.write(u, "")
}

// write põe um valor novo da pessoa no destino; "" apaga.
func (m *machine) write(u unit, value string) {
	text := value
	switch u.kind {
	case kindJSON:
		text = `{"k": "` + value + `"}`
	case kindEnv:
		now, text2 := m.disk(), ""
		now[u] = value
		for _, k := range units() {
			if k.kind == kindEnv && now[k] != "" {
				text2 += k.key + "=" + now[k] + "\n"
			}
		}
		text = text2
	}
	if value == "" && u.kind != kindEnv || text == "" {
		_ = m.FS.Remove(u.file()) // já podia não estar lá
		return
	}
	m.put(u.file(), text)
}

func resources(url string) []domain.Resource {
	out := []domain.Resource{ask4(kindEnv, ".env"), ask4(kindGlob, "certs/*.pem"), ask4(kindFile, "k.pem"), ask4(kindJSON, "~/k.json", "key", "k"), ask4(kindGlob, "certs/*.pem", "dir", project2)}
	for i, name := range []string{"env", "certs", "chave", "doc", "certs2"} {
		out[i].ID, out[i].Spec["repo"] = "fixture-a/"+name, url
	}
	out[3].Spec["item"] = "doc"
	return out
}

// known são os valores que esta máquina aplicou: estiveram no destino e no clone, e o
// remoto os teve, ainda que depois.
func (m *machine) known(u unit) map[string]bool {
	out := maps.Clone(m.seen[u])
	maps.DeleteFunc(out, func(v string, _ bool) bool { return !m.far.ever[u][v] })
	return out
}

// learn anota o que está igual no destino e no clone.
func (m *machine) learn() {
	text := m.text(m.clone() + "/fixture-a.age")
	if strings.HasPrefix(text, "<") {
		return
	}
	in := m.inside(text)
	for u := range m.done {
		m.done[u] = m.done[u] && in[u] != ""
	}
	for u, v := range m.disk() {
		if v != "" && in[u] == v {
			if m.seen[u] == nil {
				m.seen[u] = map[string]bool{}
			}
			m.seen[u][v] = true
		}
	}
}

func (m *machine) copies() string {
	out, folder := "", data+"/vault/backup"
	entries, _ := m.ReadDir(folder)
	for _, e := range entries {
		out += m.text(folder + "/" + e.Name())
		inner, _ := m.ReadDir(folder + "/" + e.Name())
		for _, f := range inner {
			out += m.text(folder + "/" + e.Name() + "/" + f.Name())
		}
	}
	return out
}

func (m *machine) cloned() bool {
	_, err := m.Lstat(m.clone())
	return err == nil
}
