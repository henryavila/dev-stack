package main

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// Os três estados de uma pendência, como o Refresh os deixa no registro.
const (
	fateWaits   = "espera"
	fateArrived = "chegou"
	fateLost    = "se perdeu"
)

// fate é uma captura da chave K que não foi enviada: sealed é o cofre dela.
type fate struct {
	target
	t             *testing.T
	clone, sealed string
}

func newFate(t *testing.T) *fate {
	t.Helper()
	f := &fate{target: newTarget(t, "env-file"), t: t}
	f.clone = f.captor.clone(t)
	f.put(t, "1")
	f.keeps(t, "K: nova")
	f.sealed = fileText(t, f.clone+"/"+sealedFile)
	return f
}

// git roda no clone, um comando por linha.
func (f *fate) git(lines ...string) { f.t.Helper(); f.steps(f.t, f.clone, lines...) }

// commit grava text, que ninguém vai abrir, no cofre de dir.
func (f *fate) commit(dir, text string) {
	f.t.Helper()
	putFile(f.t, dir+"/"+sealedFile, text)
	f.steps(f.t, dir, "add "+sealedFile, "commit -qm muda")
}

// others é outra pessoa que grava text no ramo do cofre.
func (f *fate) others(text string) {
	f.t.Helper()
	f.steps(f.t, f.work, "fetch -q origin", "checkout -q -B main origin/main")
	f.commit(f.work, text)
	f.steps(f.t, f.work, "push -q origin main")
}

// merges junta o ramo do remoto ao do clone, em conflito, com o cofre de side, ou com text,
// e envia.
func (f *fate) merges(side, text string) {
	f.t.Helper()
	f.others("outro")
	f.git("fetch -q")
	f.stops(f.t, f.clone, "merge", "-q", "origin/main")
	f.git("checkout -q --" + side + " -- " + sealedFile)
	if text != "" {
		putFile(f.t, f.clone+"/"+sealedFile, text)
	}
	f.git("add "+sealedFile, "commit -qm junta", "push -q")
}

// state é o que o Refresh fez da pendência; sem ela, vale o que o registro sabe de K.
func (f *fate) state() string {
	f.t.Helper()
	_ = f.vault(testkit.NewPrompt()).Refresh(f.t.Context(), f.repo) // o clone que não se atualiza ainda serve
	var book struct {
		Targets map[string]struct {
			Applied struct{ Marks map[string]string }
			Pending []struct{}
		}
	}
	if err := json.Unmarshal([]byte(fileText(f.t, f.data+"/vault/applied.json")), &book, json.MatchCaseInsensitiveNames(true)); err != nil {
		f.t.Fatal(err)
	}
	rec := book.Targets[f.dir+"/.env"]
	switch {
	case len(rec.Pending) != 0:
		return fateWaits
	case rec.Applied.Marks["K"] != "":
		return fateArrived
	}
	return fateLost
}

// story é o que aconteceu com o commit da captura.
type story struct {
	want string
	do   func(f *fate)
}

func (s story) check(t *testing.T) {
	t.Parallel()
	f := newFate(t)
	s.do(f)
	if got := f.state(); got != s.want {
		t.Errorf("%s, quer %s", got, s.want)
	}
}

// steps são comandos no clone.
func steps(lines ...string) func(f *fate) { return func(f *fate) { f.git(lines...) } }

const back = "reset -q --hard origin/main"

// O que só o clone tem espera enquanto estiver na pasta, no índice ou num ramo.
func TestPendenciaNoClone(t *testing.T) {
	for name, s := range map[string]story{
		"num commit":            {fateWaits, steps()},
		"debaixo de outro":      {fateWaits, func(f *fate) { f.commit(f.clone, "outro") }},
		"noutro ramo local":     {fateWaits, steps("branch guardado", back)},
		"só na pasta":           {fateWaits, steps("reset -q origin/main")},
		"desfeito":              {fateLost, steps(back)},
		"desfeito, sem a pasta": {fateLost, steps(back, "rm -q "+sealedFile)},
		"só no índice": {fateWaits, func(f *fate) {
			f.git("reset -q --soft origin/main")
			putFile(f.t, f.clone+"/"+sealedFile, "outro")
		}},
	} {
		t.Run(name, s.check)
	}
}

// O que o ramo do cofre teve depois da base chegou. Sem a base nele, não há como dizer.
func TestPendenciaEnviada(t *testing.T) {
	for name, s := range map[string]story{
		"e trocado":                 {fateArrived, func(f *fate) { f.git("push -q"); f.others("outro") }},
		"e o clone fora de um ramo": {fateArrived, steps("push -q", "checkout -q --detach")},
		"sem a base": {fateLost, func(f *fate) {
			f.git("push -q")
			f.others("outro")
			book := f.data + "/vault/applied.json"
			before, after, ok := strings.Cut(fileText(f.t, book), `"base":"`)
			if !ok {
				f.t.Fatal("a pendência não tem base")
			}
			putFile(f.t, book, before+`"base":"`+strings.Repeat("1", 40)+after[40:])
		}},
		"e o histórico foi reescrito": {fateLost, func(f *fate) {
			f.git("push -q", "checkout -q --orphan novo", "commit -qm tudo", "push -q -f origin HEAD:main",
				"checkout -q -B main origin/main", "branch -q -D novo")
			f.others("outro")
		}},
		"não, e o histórico foi reescrito": {fateWaits, func(f *fate) {
			f.steps(f.t, f.work, "fetch -q origin", "checkout -q --orphan novo origin/main", "commit -qm tudo", "push -q -f origin HEAD:main")
			f.git("fetch -q")
		}},
	} {
		t.Run(name, s.check)
	}
}

// Um ramo de proposta não é o do cofre; quando ela entra, vale o que o ramo ficou tendo.
func TestPendenciaNumaProposta(t *testing.T) {
	for name, s := range map[string]story{
		"no remoto":               {fateWaits, steps("push -q origin HEAD:refs/heads/proposta", back)},
		"com acompanhamento":      {fateWaits, steps("checkout -q -b proposta", "push -q -u origin proposta")},
		"entrou com o cofre dela": {fateArrived, func(f *fate) { f.merges("ours", "") }},
		"entrou sem o cofre dela": {fateLost, func(f *fate) { f.merges("theirs", "") }},
		"nasceu no merge": {fateArrived, func(f *fate) {
			f.git(back)
			f.commit(f.clone, "antes")
			f.merges("ours", f.sealed)
		}},
		"entrou sem o cofre dela, e o ramo não tinha andado": {fateLost, steps("checkout -q -b proposta", "checkout -q main", back,
			"merge -q --no-edit --no-ff -s ours proposta", "push -q", "branch -q -D proposta")},
	} {
		t.Run(name, s.check)
	}
}

// A proposta com K=2 entra por último, com o arquivo dela, depois de K=3 no ramo do cofre: o
// 2 não foi o último aplicado aqui, e a captura não o troca pelo 3 sem perguntar.
func TestPropostaVelhaEntraPorUltimo(t *testing.T) {
	for name, sends := range map[string]func(f *fate){
		"envio do devstack":        func(f *fate) { f.sends(f.t, "K: nova") },
		"envio à mão":              func(f *fate) { f.keeps(f.t, "K: nova"); f.git("push -q"); _ = f.state() },
		"as duas no mesmo Refresh": func(f *fate) { f.keeps(f.t, "K: nova"); f.git("push -q") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := &fate{target: newTarget(t, "env-file"), t: t}
			f.clone = f.captor.clone(t)
			f.put(t, "2")
			f.keeps(t, "K: nova")
			f.git("branch proposta", "push -q origin proposta", back)
			f.put(t, "3")
			sends(f)
			f.steps(t, f.work, "fetch -q origin", "checkout -q -B main origin/main",
				"checkout -q origin/proposta -- "+sealedFile, "commit -qm proposta", "push -q origin main")
			f.says(t, "")
			f.applies(t) // sem --force: o 3 é o aplicado aqui, e não edição da pessoa
			f.env(t, "A=1\nK=2\n")
		})
	}
}

// A mais velha que chega com a nova ainda esperando vale, e a nova continua.
func TestPropostaVelhaEntraPrimeiro(t *testing.T) {
	f := newFate(t)
	f.git("branch proposta", "push -q origin proposta", back)
	f.put(t, "3")
	f.keeps(t, "K: nova")
	f.git("branch nova", "push -q origin origin/proposta:main")
	if got := f.state(); got != fateWaits {
		t.Fatalf("a nova %s, quer %s", got, fateWaits)
	}
	f.git("fetch -q", "reset -q --hard origin/main")
	f.says(t, "K: mudou") // o 1 da proposta foi aplicado aqui
	f.git("checkout -q nova -- "+sealedFile, "commit -qm nova", "push -q")
	f.others("outro")
	if got := f.state(); got != fateArrived {
		t.Errorf("a nova %s, quer %s", got, fateArrived)
	}
}

// Só a que chegou descarta as mais velhas: a proposta segue esperando quando a nova se
// perde, também se o cofre dela foi reaplicado sem envio.
func TestPropostaVelhaContinuaEsperando(t *testing.T) {
	for name, again := range map[string]func(f *fate){
		"a nova se perdeu":                func(*fate) {},
		"a nova foi reaplicada e perdida": func(f *fate) { f.applies(f.t) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFate(t)
			f.git("branch proposta", "push -q origin proposta", back, "branch -q -D proposta")
			f.put(t, "3")
			f.keeps(t, "K: nova")
			again(f)
			f.git(back)
			if got := f.state(); got != fateWaits {
				t.Fatalf("a proposta %s, quer %s", got, fateWaits)
			}
			f.git("push -q origin origin/proposta:main")
			if got := f.state(); got != fateArrived {
				t.Errorf("a proposta %s, quer %s", got, fateArrived)
			}
		})
	}
}

// Dois cofres no mesmo destino: o 3 veio do outro, e a proposta que entra neste não prova
// que o 2 é o aplicado aqui. A captura pergunta.
func TestPropostaVelhaDeOutroCofre(t *testing.T) {
	c := newTarget(t, "env-file")
	other, clone := c, c.clone(t)
	other.origin = c.root + "/outro.git"
	other.repo = "file://" + other.origin
	c.git(t, c.root, "clone", "-q", "--bare", c.origin, other.origin)
	other.ref.Repo, other.ref.Items = other.repo, []domain.Resource{envItem(c.dir, other.repo)}
	c.put(t, "2")
	c.keeps(t, "K: nova")
	c.steps(t, clone, "push -q origin HEAD:refs/heads/proposta", back)
	c.put(t, "3")
	if diff, err := other.capture(t, other.vault(testkit.NewPrompt("s")), true); err != nil || diff != "K: nova" {
		t.Fatalf("%q, %v", diff, err)
	}
	c.steps(t, clone, "push -q origin origin/proposta:main")
	if diff, err := c.capture(t, c.vault(testkit.NewPrompt()), true); !errors.Is(err, domain.ErrNeedsUser) {
		t.Errorf("trocou sem perguntar: %q, %v", diff, err)
	}
}

// O destino que a pessoa pôs igual ao ramo do cofre, visto por um apply ou uma captura, não
// gera pendência; a proposta velha que entra depois também não o faz parecer edição.
func TestPropostaVelhaDepoisDeIgualAoCofre(t *testing.T) {
	for name, looks := range map[string]func(f *fate){
		"apply":   func(f *fate) { f.applies(f.t) },
		"captura": func(f *fate) { f.sends(f.t, "") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := &fate{target: newTarget(t, "env-file"), t: t}
			f.clone = f.captor.clone(t)
			f.put(t, "2")
			f.keeps(t, "K: nova")
			f.git("push -q origin HEAD:refs/heads/proposta", back)
			f.steps(t, f.work, "fetch -q origin", "checkout -q -B main origin/main")
			f.publish(t, "A=1\nK=3\n")
			f.put(t, "3")
			looks(f)
			f.steps(t, f.work, "checkout -q origin/proposta -- "+sealedFile, "commit -qm proposta", "push -q origin main")
			f.says(t, "")
			f.applies(t)
			f.env(t, "A=1\nK=2\n")
		})
	}
}

// A chave N que nasceu no ramo do cofre depois da proposta, e que o destino já tem, foi
// aplicada: se a proposta entra sem ela, a captura não a devolve ao cofre.
func TestPropostaSemAChaveNova(t *testing.T) {
	for name, env := range map[string]string{"posta à mão": "A=1\nK=2\nN=5\n", "posta pelo apply": "A=1\nK=2\n"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := &fate{target: newTarget(t, "env-file"), t: t}
			f.clone = f.captor.clone(t)
			f.put(t, "2")
			f.keeps(t, "K: nova")
			f.git("push -q origin HEAD:refs/heads/proposta", back)
			f.steps(t, f.work, "fetch -q origin", "checkout -q -B main origin/main")
			f.publish(t, "A=1\nN=5\n")
			putFile(t, f.dir+"/.env", env)
			f.applies(t)
			f.env(t, "A=1\nK=2\nN=5\n")
			f.steps(t, f.work, "checkout -q origin/proposta -- "+sealedFile, "commit -qm proposta", "push -q origin main")
			f.says(t, "N: "+provider.OnlyHere)
		})
	}
}

// A chave que veio de outro cofre no mesmo destino nunca esteve neste: a proposta que entra
// sem ela não a faz parecer retirada.
func TestPropostaNaoConheceAChaveDeOutroCofre(t *testing.T) {
	c := newTarget(t, "env-file")
	other, clone := c, c.clone(t)
	other.origin = c.root + "/outro.git"
	other.repo = "file://" + other.origin
	c.git(t, c.root, "clone", "-q", "--bare", c.origin, other.origin)
	other.ref.Repo, other.ref.Items = other.repo, []domain.Resource{envItem(c.dir, other.repo)}
	c.put(t, "2")
	c.keeps(t, "K: nova")
	c.steps(t, clone, "push -q origin HEAD:refs/heads/proposta", back)
	c.git(t, c.work, "remote", "set-url", "origin", other.origin)
	c.steps(t, c.work, "fetch -q origin", "checkout -q -B main origin/main")
	c.publish(t, "A=1\nN=5\n")
	putFile(t, c.dir+"/.env", "A=1\nN=5\n")
	other.sends(t, "") // só vê que é igual
	c.steps(t, clone, "push -q origin origin/proposta:main")
	c.says(t, "K: saiu, N: nova")
}
