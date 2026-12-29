package vault

import (
	"github.com/henryavila/dev-stack/internal/testkit"
)

// clone é o que a pessoa faz à mão com o clone, com um git que não é o do devstack.
func (w *world) clone(op int, m *machine, u unit) {
	switch {
	case op < 22 || !m.cloned() || m.moved:
		w.lose(m, u)
	case op < 24:
		w.propose(m, u)
	case op < 26:
		w.old(m, u)
	default:
		w.rebase(m, u)
	}
}

// show põe text na pasta do clone.
func (m *machine) show(text string) { m.put(m.clone()+"/fixture-a.age", text) }

func (w *world) reset(m *machine) {
	w.log("%s: git reset --hard @{upstream}", m.name)
	m.head, m.ahead, m.split = m.far.sent[m.upN-1], false, false
	m.show(m.head)
}

// looks é a pessoa que volta ao devstack.
func (w *world) looks(m *machine) {
	if w.one(2) {
		w.capture(m, false, testkit.NewPrompt())
	} else {
		w.apply(m, false, false)
	}
}

// commits captura sem envio e diz se há um commit por enviar, e só ele.
func (w *world) commits(m *machine, u unit) bool {
	switch w.r.IntN(3) {
	case 0:
		w.log("%s: apaga %v", m.name, u)
		m.erase(u)
	case 1:
		w.writes(m, u)
	}
	w.capture(m, false, testkit.NewPrompt())
	return m.cloned() && m.ahead && m.text(m.clone()+"/fixture-a.age") == m.head
}

// lose captura o que mudou, talvez com u apagado, e o commit nunca chega ao remoto.
func (w *world) lose(m *machine, u unit) {
	if w.one(2) {
		w.log("%s: apaga %v", m.name, u)
		m.erase(u)
	}
	w.capture(m, false, testkit.NewPrompt())
	if m.cloned() {
		w.reset(m)
	}
	w.looks(m)
}

// propose leva o commit a um ramo de proposta, que pode entrar depois.
func (w *world) propose(m *machine, u unit) {
	if !w.commits(m, u) {
		return
	}
	w.log("%s: git push origin HEAD:proposta", m.name)
	mine := m.head
	m.other = append(m.other, mine)
	w.reset(m)
	w.looks(m)
	if w.one(2) {
		w.log("a proposta entrou")
		m.far.publish(mine, m.inside(mine))
	}
	w.looks(m)
}

// old volta o arquivo a uma versão que o remoto já teve, num commit ou não.
func (w *world) old(m *machine, u unit) {
	if w.one(2) {
		w.log("%s: apaga %v", m.name, u)
		m.erase(u)
	}
	n := w.r.IntN(m.upN)
	w.log("%s: git checkout da versão %d de %d", m.name, n+1, m.upN)
	m.show(m.far.sent[n])
	if w.one(2) {
		w.log("%s: git commit", m.name)
		m.ahead, m.head = true, m.far.sent[n]
	}
	w.apply(m, false, false)
	if m.cloned() {
		w.reset(m)
	}
	w.looks(m)
}

// rebase para no conflito com o que outra pessoa enviou, roda o devstack ali, e termina com
// o arquivo daqui.
func (w *world) rebase(m *machine, u unit) {
	if !w.commits(m, u) {
		return
	}
	all := m.inside(w.far.text)
	all[u] = w.fresh()
	w.log("outra pessoa: %v = %q no cofre, e %s: git pull --rebase, com conflito", u, all[u], m.name)
	w.push(all)
	mine := m.head
	m.other, m.moved, m.ahead, m.split, m.upN, m.head = append(m.other, mine), true, false, false, m.far.n, m.far.text
	m.show(m.head)
	w.looks(m)
	m.moved = false
	w.log("%s: git checkout --theirs, git rebase --continue e git push", m.name)
	m.show(mine)
	m.head = mine
	m.answer([]string{"", "push", ""})
	if all := m.inside(w.far.text); w.one(2) {
		w.log("outra pessoa: retira %v do cofre", u)
		all[u] = ""
		w.push(all)
	}
	w.looks(m)
}
