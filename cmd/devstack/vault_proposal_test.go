package main

import (
	"os"
	"strings"
	"testing"

	"filippo.io/age"
)

// opens diz se id abre o arquivo name do ramo do cofre no remoto.
func (d desk) opens(t *testing.T, id *age.HybridIdentity, name string) bool {
	t.Helper()
	raw := d.output(t, d.origin, "show", "main:"+name)
	return openSealed(id, raw+"\n") == nil
}

// A proposta aberta antes do remove devolve ao ramo do cofre um arquivo que quem saiu abre. O
// remove avisa dela, e o replace com a mesma chave recifra tudo e põe as rotações que faltam.
func TestPropostaVelhaDepoisDoRemove(t *testing.T) {
	for name, scope := range map[string]string{"escopo novo": "fixture-b", "o mesmo escopo": "fixture-a"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, bia := newDesk(t, "A=1\n"), newPerson(t)
			d.accept(t)
			d.does(t, 0, "vault", "recipients", "add", "bia", bia.Recipient().String())
			d.git(t, d.work, "pull", "-q", "--ff-only", "origin", "main")
			d.git(t, d.work, "checkout", "-q", "-b", "proposta")
			raw, err := sealFor([]age.Recipient{d.id.Recipient(), bia.Recipient()}, scope, "novo", "env-file", ".env.novo", "N="+valueSentinel+"\n")
			if err != nil {
				t.Fatal(err)
			}
			file := scope + ".age"
			putFile(t, d.work+"/"+file, string(raw))
			d.git(t, d.work, "add", "-A")
			d.git(t, d.work, "commit", "-qm", "proposta")
			d.git(t, d.work, "push", "-q", "origin", "proposta")

			items := d.does(t, 0, "vault", "recipients", "remove", "bia")
			if it := items["proposal/proposta"]; it.State != "warn" || !strings.Contains(it.Hint, "recipients replace") {
				t.Errorf("o remove não avisa: %+v", items)
			}
			if d.opens(t, bia, sealedFile) {
				t.Fatal("bia ainda abre depois do remove")
			}
			d.git(t, d.work, "checkout", "-q", "main")
			d.git(t, d.work, "pull", "-q", "--ff-only", "origin", "main")
			d.git(t, d.work, "merge", "-q", "--no-edit", "-X", "theirs", "origin/proposta")
			d.git(t, d.work, "checkout", "-q", "origin/proposta", "--", file)
			if d.output(t, d.work, "status", "--porcelain") != "" {
				d.git(t, d.work, "commit", "-qm", "o da proposta")
			}
			d.git(t, d.work, "push", "-q", "origin", "main")
			if !d.opens(t, bia, file) {
				t.Fatal("a proposta não trouxe o arquivo velho")
			}

			items = d.does(t, 0, "vault", "recipients", "replace", "pessoa-0")
			if it := items["rotation/"+scope+"/novo/N"]; it.State != "warn" || !strings.Contains(it.Detail, "bia") {
				t.Errorf("sem a rotação do que entrou: %+v", items)
			}
			for _, f := range []string{sealedFile, file} {
				if d.opens(t, bia, f) || !d.opens(t, d.id, f) {
					t.Errorf("%s: bia abre %v, ana abre %v", f, d.opens(t, bia, f), d.opens(t, d.id, f))
				}
			}
			if _, there := items["proposal/proposta"]; there {
				t.Errorf("avisa do ramo que já foi juntado: %+v", items)
			}
			if got := fileText(t, d.clone(t)+"/recipients.toml"); strings.Count(got, "[[recipient]]") != 1 {
				t.Errorf("a lista mudou: %s", got)
			}
		})
	}
}

// Repetir com o commit por enviar diz como enviá-lo, nos quatro verbos, e não que a pessoa
// não existe. O list avisa que o remoto tem outra lista.
func TestBinarioRecipientsPorEnviar(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	bia := newPerson(t).Recipient().String()
	d.does(t, 0, "vault", "recipients", "add", "bia", bia)
	if code, _, errb := d.run(t, d.dir, "vault", "recipients", "remove", "bia", "--commit"); code != 0 {
		t.Fatalf("remove: %d %s", code, errb)
	}
	for _, args := range [][]string{
		{"vault", "recipients", "remove", "bia"}, {"vault", "recipients", "add", "bia", bia},
		{"vault", "recipients", "replace", "bia", bia}, {"vault", "rotated", "fixture-a/"},
	} {
		items := d.does(t, 1, args...)
		id := strings.Join(args[:len(args)-1], " ")
		if args[1] == "recipients" {
			id = strings.Join(args[:3], " ")
		}
		if it := items[id]; it.State != "action" || !strings.Contains(it.Detail, "rode git push em") {
			t.Errorf("%q: %+v", args[:3], items)
		}
	}
	code, items := d.both(t, "vault", "recipients", "list")
	if it := items["vault recipients list"]; code != 0 || it.State != "warn" || len(items) != 2 {
		t.Errorf("list por enviar: %d %+v", code, items)
	}
	d.git(t, d.clone(t), "push", "-q")
	if code, items = d.both(t, "vault", "recipients", "list"); code != 0 || len(items) != 1 {
		t.Errorf("list depois do envio: %d %+v", code, items)
	}
	d.does(t, 0, "vault", "rotated", "fixture-a/")
	head := d.output(t, d.origin, "rev-parse", "main")
	if it := d.does(t, 0, "vault", "rotated", "fixture-a/")["vault rotated"]; !strings.Contains(it.Detail, "não havia o que marcar") {
		t.Errorf("rotated de novo: %+v", it)
	}
	if d.output(t, d.origin, "rev-parse", "main") != head || d.output(t, d.clone(t), "status", "--porcelain") != "" {
		t.Error("o rotated sem o que marcar gravou")
	}
}

// O remove que perdeu a corrida e se repete, sem terminal, não pergunta por quem sai.
func TestBinarioRemoveDeNovo(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	d.does(t, 0, "vault", "recipients", "add", "bia", newPerson(t).Recipient().String())
	if code, _, errb := d.run(t, d.dir, "vault", "recipients", "remove", "bia", "--commit"); code != 0 {
		t.Fatalf("remove: %d %s", code, errb)
	}
	d.second(t, d.id) // o remoto anda
	if err := os.Rename(d.clone(t), d.root+"/guardado"); err != nil {
		t.Fatal(err)
	}
	if it := d.does(t, 0, "vault", "recipients", "remove", "bia")["vault recipients remove"]; it.State != "ok" {
		t.Errorf("de novo: %+v", it)
	}
}

// Tirar a si mesmo pergunta à parte, também com --commit; e o git stash da instrução devolve
// o arquivo que era da pessoa.
func TestBinarioRemoveASiMesmo(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	d.does(t, 0, "vault", "recipients", "add", "bia", newPerson(t).Recipient().String())
	next := newPerson(t).Recipient().String()
	it := d.does(t, 1, "vault", "recipients", "replace", "pessoa-0", next)["vault recipients replace"]
	if it.State != "action" || !strings.Contains(it.Detail, "deixa de abrir o cofre") {
		t.Errorf("sem terminal: %+v", it)
	}
	tty := d.start(t, "vault", "recipients", "replace", "pessoa-0", next, "--commit", "--push")
	tty.answer(t, "deixa de abrir o cofre", "n")
	if code := tty.end(t); code != 1 || strings.Contains(fileText(t, d.clone(t)+"/recipients.toml"), next) {
		t.Errorf("com um não: %d %s", code, tty.out)
	}
	putFile(t, d.clone(t)+"/notas", "minhas")
	it = d.does(t, 1, "vault", "rotated", "a/b/c")["vault rotated"]
	if !strings.Contains(it.Detail, "git stash pop") {
		t.Errorf("instrução: %+v", it)
	}
	d.git(t, d.clone(t), "stash", "push", "--include-untracked")
	gone(t, d.clone(t)+"/notas")
	d.git(t, d.clone(t), "stash", "pop")
	if fileText(t, d.clone(t)+"/notas") != "minhas" {
		t.Error("o stash pop não devolveu o arquivo")
	}
}

// O escopo com acento também é avisado: o git o escreveria entre aspas.
func TestPropostaComAcento(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	d.does(t, 0, "vault", "recipients", "add", "bia", newPerson(t).Recipient().String())
	d.git(t, d.work, "checkout", "-q", "--orphan", "gestão")
	d.git(t, d.work, "rm", "-rfq", ".")
	putFile(t, d.work+"/gestão.age", "x")
	d.git(t, d.work, "add", "-A")
	d.git(t, d.work, "commit", "-qm", "proposta")
	d.git(t, d.work, "push", "-q", "origin", "gestão")
	if items := d.does(t, 0, "vault", "recipients", "remove", "bia"); items["proposal/gestão"].State != "warn" {
		t.Errorf("sem o aviso: %+v", items)
	}
}

// Quem sai está na lista de agora e na do commit de cada arquivo: a rotação sai uma vez.
func TestRemoveUmaRotacaoPorChave(t *testing.T) {
	d := newDesk(t, "A=1\nB=2\n")
	d.accept(t)
	d.does(t, 0, "vault", "recipients", "add", "bia", newPerson(t).Recipient().String())
	_, js, _ := d.run(t, d.dir, "vault", "recipients", "remove", "bia", "--commit", "--push", "--json")
	for _, id := range []string{"rotation/fixture-a/env/A", "rotation/fixture-a/env/B"} {
		if n := strings.Count(js, `"`+id+`"`); n != 1 {
			t.Errorf("%s saiu %d vezes", id, n)
		}
	}
}
