package vault

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
)

const sequences = 500 // de semente 1 em diante

type world struct {
	t    *testing.T
	r    *rand.Rand
	far  *remote
	two  []*machine
	n    int
	item int // os passos são quase todos sobre um item só
	says []string
}

func (w *world) log(format string, args ...any) {
	w.says = append(w.says, fmt.Sprintf(format, args...))
}

func (w *world) broken(format string, args ...any) {
	w.t.Helper()
	w.t.Fatalf("%s\n%s", fmt.Sprintf(format, args...), strings.Join(w.says, "\n"))
}

func (w *world) one(n int) bool { return w.r.IntN(n) == 0 }

func (w *world) fresh() string { w.n++; return fmt.Sprintf("v%d", w.n) }

func newWorld(t *testing.T, seed uint64) *world {
	w := &world{t: t, r: rand.New(rand.NewPCG(seed, 0)), far: &remote{ever: map[unit]map[string]bool{}, turn: map[unit]int{}}}
	for _, name := range []string{"m1", "m2"} {
		m := &machine{box: newBox(t), name: name, far: w.far, seen: map[unit]map[string]bool{}, left: map[unit]bool{}, done: map[unit]bool{}, laid: map[unit]int{}, gone: map[unit]int{}}
		if len(w.two) != 0 {
			m.id, m.to = w.two[0].id, w.two[0].to
			m.put(data+"/identity.txt", string(m.id.Reveal()))
		}
		m.fake = m.answer
		m.before = func(name string) {
			if name == m.at {
				m.dead = 1
			}
			if strings.HasSuffix(name, "/applied.json") && (m.dead == 0 || m.n+1 < m.dead) { // chega ao disco
				m.saves++
			}
		}
		m.ok(errors.Join(m.MkdirAll(project+"/certs", 0o700), m.MkdirAll(project2+"/certs", 0o700), m.MkdirAll(project2+"/.git", 0o755), vaultdisk.Purge(m.FS, m.clone())))
		w.two = append(w.two, m)
	}
	start := values{}
	for _, u := range units() {
		if u.key != "C" && !strings.HasSuffix(u.path, "c.pem") {
			start[u] = w.fresh()
		}
	}
	w.push(start)
	for _, m := range w.two {
		m.ok(m.person().Refresh(t.Context(), repo))
		_, err := m.person("s").(*vault).recipients(t.Context(), m.clone())
		m.ok(err)
	}
	return w
}

// sealed é o arquivo do cofre com all.
func (w *world) sealed(all values) string {
	var items []seal.Item
	add := func(u unit, name, text string) {
		i := slices.IndexFunc(items, func(it seal.Item) bool { return it.ID == u.item })
		if i < 0 {
			i, items = len(items), append(items, seal.Item{ID: u.item, Kind: u.kind})
		}
		items[i].Files = append(items[i].Files, seal.File{Path: name, Mode: 0o600, Data: domain.NewSecret([]byte(text))})
	}
	env := ""
	for _, u := range units() {
		switch {
		case all[u] == "":
		case u.kind == kindEnv:
			env += u.key + "=" + all[u] + "\n"
		case u.kind == kindJSON:
			add(u, u.path, `"`+all[u]+`"`)
		default:
			add(u, u.path, all[u])
		}
	}
	if env != "" {
		add(units()[0], ".env", env)
	}
	text, err := seal.Encrypt("fixture-a", items, w.two[0].to)
	w.two[0].ok(err)
	return string(text)
}

// push é outra pessoa que muda o cofre.
func (w *world) push(all values) {
	w.far.publish(w.sealed(all), all)
}

// run roda uma ação do devstack, que pode morrer no meio.
func (w *world) run(m *machine, do func() error) (err error, died bool) {
	m.saves = 0
	if w.one(4) {
		m.dead = m.n + 1 + w.r.IntN(9)
	}
	err = do()
	died, m.dead = errors.Is(err, errDead) || m.dead != 0 && m.n >= m.dead, 0
	w.log("  morreu %v, erro %v", died, err)
	return err, died
}

// apply confere a invariante (a): o que some do destino já esteve no remoto, ou há
// cópia dele, que só o --force dispensa de recusar.
func (w *world) apply(m *machine, force, install bool) {
	i := w.item
	url := []string{repo, "dono/nome"}[w.r.IntN(2)]
	r := resources(url)[i]
	w.log("%s: apply %s force=%v install=%v %s", m.name, r.ID, force, install, url)
	_ = m.person().Refresh(w.t.Context(), url) // o clone que não se atualiza ainda serve
	old := m.disk()
	_, statErr := m.Lstat(units()[0].file())
	exists := statErr == nil
	err, died := w.run(m, func() error {
		if install {
			return NewApplier(host.Ports{FS: m, Exec: m, Data: data, Home: home}).Apply(w.t.Context(), domain.Action{Effect: domain.EffectRewrite, Resource: r})
		}
		_, err := m.person().Apply(w.t.Context(), provider.VaultRef{Project: "fixture-a", Dir: project, Repo: url, Scope: "fixture-a", Items: []domain.Resource{r}}, "", force)
		return err
	})
	now, copies := m.disk(), m.copies()
	for _, u := range units() {
		// O arquivo inteiro que falta o apply repõe; a chave, não.
		if u.kind == kindEnv && exists && !force && m.gone[u] != 0 && m.gone[u] == m.far.turn[u] && now[u] != "" {
			w.broken("(d) a pessoa apagou %v, o cofre não a mudou, e ela voltou", u)
		}
		if now[u] != "" || died && m.saves != 0 {
			delete(m.gone, u)
		}
		if died && m.saves != 0 {
			delete(m.laid, u) // não é certo que o apply a tenha posto
		}
		if old[u] != "" && now[u] != old[u] && !m.far.ever[u][old[u]] && (!force || !strings.Contains(copies, old[u])) {
			w.broken("(a) o apply destruiu %s de %v: agora %q", old[u], u, now[u])
		}
		// A intenção de um commit não enviado pode ser descartada com ele.
		if "fixture-a/"+u.item == r.ID && (now[u] != "" || died && m.saves != 0 && !m.waits()) {
			m.left[u] = false
		}
	}
	if in := m.inside(m.text(m.clone() + "/fixture-a.age")); err == nil && !died {
		mine := slices.DeleteFunc(units(), func(u unit) bool { return "fixture-a/"+u.item != r.ID || in[u] == "" })
		if !slices.ContainsFunc(mine, func(u unit) bool { return in[u] != now[u] }) { // com edição, nada foi registrado
			for _, u := range mine {
				m.done[u] = m.done[u] || m.far.ever[u][in[u]] // o que só há neste clone pode não chegar
				if in[u] == m.far.now[u] {
					m.laid[u] = m.far.turn[u]
				}
			}
		}
	}
	m.learn()
	if err == nil && !died && install && m.see(r) == "rewrite" {
		w.broken("o install se repete em %s", r.ID)
	}
}

// always responde o mesmo a tudo.
type always struct {
	host.Prompt
	yes bool
}

func (a always) Interactive() bool { return true }

func (a always) Confirm(context.Context, string) (bool, error) { return a.yes, nil }

// told confere que a captura diz toda diferença entre o destino e o cofre, e a certa.
func (w *world) told(m *machine, diff []provider.VaultDiff, disk, old values) {
	w.retired(m, diff, disk, nil)
	w.erased(m, diff, disk)
	for _, u := range units() {
		mine := (u.item == "certs2") == (w.item == 4)
		said := slices.ContainsFunc(diff, func(c provider.VaultDiff) bool { return c.Item == u.item && c.Key == u.name() })
		if mine && !said && disk[u] != old[u] {
			w.broken("(f) %v é %q aqui e %q no cofre, e a captura não disse: %v", u, disk[u], old[u], diff)
		}
	}
}

// erased confere que a captura diz "saiu" do que a pessoa apagou e o cofre não mudou.
func (w *world) erased(m *machine, diff []provider.VaultDiff, disk values) {
	for _, u := range units() {
		mine := (u.item == "certs2") == (w.item == 4) && (u.kind == kindEnv || u.kind == kindGlob)
		left := slices.ContainsFunc(units(), func(o unit) bool { return o.item == u.item && disk[o] != "" && m.far.now[o] != "" }) // o item não fica vazio
		if mine && left && m.gone[u] != 0 && m.gone[u] == m.far.turn[u] &&
			!slices.Contains(diff, provider.VaultDiff{Item: u.item, Key: u.name(), Change: "saiu"}) {
			w.broken("(d) a pessoa apagou %v, o cofre não a mudou, e a captura não disse que saiu: %v", u, diff)
		}
	}
}

// retired confere que "retirada do cofre" só sai para o que o remoto já teve.
func (w *world) retired(m *machine, diff []provider.VaultDiff, disk values, err error) {
	for _, u := range units() {
		if slices.Contains(diff, provider.VaultDiff{Item: u.item, Key: u.name(), Change: provider.OnlyHere}) && !m.far.ever[u][disk[u]] ||
			err != nil && strings.Contains(err.Error(), u.item+": "+u.name()+": foi retirada") && len(m.far.ever[u]) == 0 {
			w.broken("(e) %v = %q nunca esteve no remoto, e saiu como retirada", u, disk[u])
		}
	}
}

// capture confere (b) e (c), quando não há terminal.
func (w *world) capture(m *machine, push bool, p host.Prompt) {
	url := []string{repo, "dono/nome"}[w.r.IntN(2)]
	v := m.asking(p)
	w.log("%s: capture push=%v terminal=%v %s", m.name, push, p.Interactive(), url)
	if err := v.Refresh(w.t.Context(), url); err != nil {
		w.log("  refresh: %v", err)
		return
	}
	ever := map[unit]map[string]bool{}
	for u, all := range m.far.ever {
		ever[u] = maps.Clone(all)
	}
	known := map[unit]map[string]bool{}
	for _, u := range units() {
		known[u] = m.known(u)
	}
	old, disk := m.inside(m.text(m.clone()+"/fixture-a.age")), m.disk()
	dir, items := project, resources(url)[:4]
	if w.item == 4 {
		dir, items = project2, resources(url)[4:]
	}
	_, _ = w.run(m, func() error {
		d, diff, err := v.Capture(w.t.Context(), provider.VaultRef{Project: "fixture-a", Dir: dir, Repo: url, Scope: "fixture-a", Items: items})
		if err != nil {
			return err
		}
		w.told(m, diff, disk, old)
		if p.Interactive() {
			diff, err = d.Edit(w.t.Context())
		}
		changes := slices.ContainsFunc(diff, func(c provider.VaultDiff) bool { return c.Change != provider.OnlyHere })
		if err == nil && changes {
			if err = d.Seal(w.t.Context()); err == nil {
				err = v.Publish(w.t.Context(), url, "m", push)
			} else {
				w.retired(m, nil, disk, err)
			}
		}
		return errors.Join(err, d.Discard())
	})
	m.learn()
	if p.Interactive() {
		return
	}
	now := m.inside(m.text(m.clone() + "/fixture-a.age"))
	for _, u := range units() {
		switch {
		case old[u] == now[u]:
		case (u.item == "certs2") != (w.item == 4):
			w.broken("(b) %v é de outro projeto: era %q, agora %q", u, old[u], now[u])
		case ever[u][now[u]]:
			w.broken("(c) %v voltou ao cofre com %s, que ele já teve (tinha %q)", u, now[u], old[u])
		case old[u] == "" && len(known[u]) != 0:
			w.broken("(c) %v foi retirada, e voltou com %s sem pergunta", u, now[u])
		case old[u] != "" && !known[u][old[u]]:
			w.broken("(b) %v saiu do cofre com %s, nunca aplicado aqui: agora %q", u, old[u], now[u])
		case now[u] == "" && !m.left[u]:
			w.broken("(b) %v saiu do cofre, e a pessoa não a apagou", u)
		}
	}
}

// rename captura um item com outro nome: se esta máquina aplicou o destino com o nome
// antigo, que o cofre ainda tem, é recusa.
func (w *world) rename(m *machine) {
	r := resources(repo)[w.item]
	old := strings.TrimPrefix(r.ID, "fixture-a/")
	r.ID = "fixture-a/novo"
	if r.Spec["item"] != "" {
		r.Spec["item"] = "novo"
	}
	w.log("%s: captura %s como novo", m.name, old)
	v := m.person()
	if v.Refresh(w.t.Context(), repo) != nil {
		return
	}
	in := m.inside(m.text(m.clone() + "/fixture-a.age"))
	d, _, err := v.Capture(w.t.Context(), provider.VaultRef{Project: "fixture-a", Dir: r.Spec["dir"], Repo: repo, Scope: "fixture-a", Items: []domain.Resource{r}})
	if err == nil {
		m.ok(d.Discard())
	}
	for _, u := range units() {
		if u.item == old && m.done[u] && in[u] != "" && (err == nil || !errors.Is(err, domain.ErrNeedsUser) && !strings.Contains(err.Error(), fmt.Sprintf("%q", old))) {
			w.broken("(g) %s foi renomeado, e a captura disse: %v", old, err)
		}
	}
}

// lose captura o que mudou, talvez com u apagado, e o commit nunca chega ao remoto.
func (w *world) lose(m *machine, u unit) {
	if w.one(2) {
		w.log("%s: apaga %v", m.name, u)
		m.erase(u)
	}
	w.capture(m, false, testkit.NewPrompt())
	if m.cloned() {
		w.log("%s: git reset --hard @{upstream}", m.name)
		m.put(m.clone()+"/fixture-a.age", m.far.sent[m.upN-1])
		m.head, m.ahead = m.far.sent[m.upN-1], false
	}
	if w.one(2) {
		w.capture(m, false, testkit.NewPrompt())
	} else {
		w.apply(m, false, false)
	}
}

// step é um passo sorteado.
func (w *world) step() {
	m, u := w.two[w.r.IntN(2)], units()[w.r.IntN(len(units()))]
	if name := []string{"env", "certs", "chave", "doc", "certs2"}[w.item]; !w.one(10) {
		mine := slices.DeleteFunc(units(), func(o unit) bool { return o.item != name })
		u = mine[w.r.IntN(len(mine))]
	}
	switch op := w.r.IntN(24); {
	case op < 5:
		v := w.fresh()
		w.log("%s: escreve %v = %s", m.name, u, v)
		m.write(u, v)
		m.left[u] = false
		delete(m.gone, u)
	case op < 7:
		w.log("%s: apaga %v", m.name, u)
		m.erase(u)
	case op < 11:
		w.apply(m, w.one(4), w.one(4))
	case op < 15:
		w.capture(m, w.one(2), testkit.NewPrompt())
	case op == 15:
		w.capture(m, w.one(2), always{yes: !w.one(4)})
	case op == 16 && !m.cloned():
	case op == 16:
		w.log("%s: git checkout e push", m.name)
		m.put(m.clone()+"/fixture-a.age", m.head)
		m.answer([]string{"", "push", ""})
	case op == 17:
		w.log("%s: move o clone", m.name)
		m.ok(vaultdisk.Purge(m.FS, m.clone()))
		m.ahead = false
	case op == 18: // apaga, e morre ao repor
		w.log("%s: apaga %v, e o apply morre ao repor", m.name, u)
		m.erase(u)
		m.at = u.file()
		w.apply(m, false, false)
		m.at = ""
		w.capture(m, w.one(2), testkit.NewPrompt())
	case op == 19:
		w.rename(m)
	case op < 22:
		w.lose(m, u)
	default:
		all := m.inside(w.far.text)
		past := slices.Sorted(maps.Keys(w.far.ever[u]))
		all[u] = append(past, "", "", "", w.fresh(), w.fresh())[w.r.IntN(len(past)+5)]
		w.log("outra pessoa: %v = %q no cofre", u, all[u])
		w.push(all)
	}
}

// Sem terminal, nenhum valor se perde nem volta sem certeza: a regra do ADR 0031, item 7.
func TestSequenciasSorteadas(t *testing.T) {
	for seed := range uint64(sequences) {
		t.Run(fmt.Sprintf("semente %d", seed+1), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, seed+1)
			w.item = w.r.IntN(5)
			for range 25 {
				w.step()
			}
		})
	}
}
