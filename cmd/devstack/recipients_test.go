package main

import (
	"os"
	"strings"
	"testing"

	"filippo.io/age"
)

// does roda o verbo com o commit e o envio e confere o segredo no que ele deixou.
func (d desk) does(t *testing.T, want int, args ...string) map[string]jsonItem {
	t.Helper()
	code, js, errb := d.run(t, d.dir, append(args, "--commit", "--push", "--json")...)
	d.clean(t, js, errb)
	if code != want {
		t.Fatalf("%q: %d %s%s", args, code, js, errb)
	}
	return itemsOf(t, js)
}

// O caminho inteiro no binário: entra, sai com a lista do que trocar, e a rotação feita
// some do status. Em cada passo, o segredo não sai do cofre.
func TestBinarioRecipients(t *testing.T) {
	d := newDesk(t, "A="+valueSentinel+"\nB=1\n")
	d.accept(t)
	bia := newPerson(t).Recipient().String()
	if it := d.does(t, 0, "vault", "recipients", "add", "bia", bia)["vault recipients add"]; it.State != "ok" {
		t.Errorf("add: %+v", it)
	}
	code, out, _ := d.run(t, d.dir, "vault", "recipients", "list")
	if code != 0 || !strings.Contains(out, shortPrint(bia)) || !strings.Contains(out, "bia") || strings.Contains(out, "age1") {
		t.Errorf("list: %d %s", code, out)
	}
	code, items := d.both(t, "vault", "recipients", "list")
	if it := items["recipient/bia"]; code != 0 || len(items) != 2 || it.Data["key"] != bia || it.Data["fingerprint"] != shortPrint(bia) || it.Data["recovery"] != "false" {
		t.Errorf("list --json: %d %+v", code, items)
	}
	if code, items = d.both(t, "vault", "recipients", "remove", "bia"); code != 1 || items["vault recipients remove"].State != "action" {
		t.Errorf("sem terminal e sem --commit: %d %+v", code, items)
	}
	items = d.does(t, 0, "vault", "recipients", "remove", "bia")
	if len(items) != 3 || items["rotation/fixture-a/env/A"].State != "warn" || items["rotation/fixture-a/env/B"].State != "warn" ||
		!strings.Contains(items["vault recipients remove"].Hint, "histórico do git") {
		t.Errorf("remove: %+v", items)
	}
	if code, _ := d.both(t, "vault", "status"); code != 1 {
		t.Errorf("status com rotação por fazer: %d", code)
	}
	d.does(t, 1, "vault", "rotated", "fixture-a/env/A", "fixture-a/env/X")
	if code, items = d.both(t, "vault", "status"); code != 1 || items["rotation/fixture-a/env/A"].State != "fail" {
		t.Errorf("um id errado marcou o outro: %d %+v", code, items)
	}
	d.does(t, 0, "vault", "rotated", "fixture-a/env/")
	if code, items = d.both(t, "vault", "status"); code != 0 || items[envID].Data["state"] == "editado" {
		t.Errorf("status depois do rotated: %d %+v", code, items)
	}
	if got := d.output(t, d.origin, "log", "-2", "--format=%s", "main"); got != "cofre: marca rotações\ncofre: muda a lista de pessoas" {
		t.Errorf("mensagens = %q", got)
	}
}

// Sem a chave, ou com a mesma, o replace diz que a chave não foi trocada, para quem a
// esqueceu não achar que trocou a vazada. A troca de verdade não diz isso.
func TestBinarioReplaceSemAChave(t *testing.T) {
	const same, how = "a lista continua a mesma, só houve recifragem: ", "passe a nova: devstack vault recipients replace bia <chave>"
	d := newDesk(t, "A=1\n")
	d.accept(t)
	old, next := newPerson(t).Recipient().String(), newPerson(t).Recipient().String()
	d.does(t, 0, "vault", "recipients", "add", "bia", old)
	says := func(it jsonItem, kept bool) {
		t.Helper()
		if strings.HasPrefix(it.Detail, same) != kept || strings.Contains(it.Hint, how) != kept || strings.Contains(it.Hint, "chave antiga") == kept {
			t.Errorf("continua = %v: %+v", kept, it)
		}
	}
	const verb = "vault recipients replace"
	says(d.does(t, 0, "vault", "recipients", "replace", "bia")[verb], true)
	says(d.does(t, 0, "vault", "recipients", "replace", "bia", old)[verb], true)
	says(d.does(t, 0, "vault", "recipients", "replace", "bia", next)[verb], false)
	for kept, args := range map[bool][]string{true: nil, false: {old}} {
		code, out, errb := d.run(t, d.dir, append([]string{"vault", "recipients", "replace", "bia", "--commit", "--push"}, args...)...)
		if code != 0 || strings.Contains(out, same) != kept || strings.Contains(out, how) != kept {
			t.Errorf("texto, continua = %v: %d %s%s", kept, code, out, errb)
		}
	}
	code, js, errb := d.run(t, d.dir, "vault", "recipients", "replace", "bia", "--commit", "--json")
	it := itemsOf(t, js)[verb]
	if says(it, true); code != 0 || it.State != "warn" || !strings.Contains(it.Detail, "não foi enviado") || !strings.Contains(it.Hint, "git push") {
		t.Errorf("sem --push: %d %+v %s", code, it, errb)
	}
}

// Com o envio recusado, o replace sem a chave também diz que a chave não foi trocada, sem
// perder a instrução de enviar. O nome vai na dica do jeito que o shell o lê.
func TestBinarioReplaceEnvioRecusado(t *testing.T) {
	const name, same = "Ana D'Ávila", "a lista continua a mesma, só houve recifragem: "
	const how = `passe a nova: devstack vault recipients replace 'Ana D'\''Ávila' <chave>`
	d := newDesk(t, "A=1\n")
	d.accept(t)
	d.does(t, 0, "vault", "recipients", "add", name, newPerson(t).Recipient().String())
	hook := d.origin + "/hooks/pre-receive"
	putFile(t, hook, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hook, 0o700); err != nil {
		t.Fatal(err)
	}
	refused := func(args ...string) (string, string) {
		t.Helper()
		code, out, errb := d.run(t, d.dir, append([]string{"vault", "recipients", "replace", name, "--commit", "--push"}, args...)...)
		d.clean(t, out, errb)
		if code != 1 {
			t.Fatalf("%q: %d %s%s", args, code, out, errb)
		}
		d.git(t, d.clone(t), "reset", "-q", "--hard", "origin/main")
		return out, errb
	}
	out, errb := refused()
	if !strings.Contains(out, same) || !strings.Contains(out, how) || !strings.Contains(out, "rode git push") || strings.Contains(out, "chave antiga") {
		t.Errorf("texto: %s%s", out, errb)
	}
	js, _ := refused("--json")
	it := itemsOf(t, js)["vault recipients replace"]
	if it.State != "fail" || !strings.HasPrefix(it.Detail, same) || !strings.Contains(it.Detail, "rode git push") ||
		!strings.Contains(it.Hint, how) || strings.Contains(it.Hint, "chave antiga") {
		t.Errorf("json: %+v", it)
	}
	js, _ = refused(newPerson(t).Recipient().String(), "--json")
	if it = itemsOf(t, js)["vault recipients replace"]; strings.Contains(it.Detail, same) || !strings.Contains(it.Hint, "chave antiga") {
		t.Errorf("troca de verdade: %+v", it)
	}
}

// Num terminal, a impressão vem na pergunta, antes de gravar; o não deixa tudo como estava.
func TestBinarioRecipientsPergunta(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	bia := newPerson(t).Recipient().String()
	for _, reply := range []string{"n", "s"} {
		tty := d.start(t, "vault", "recipients", "add", "bia", bia)
		tty.answer(t, shortPrint(bia), reply)
		if reply == "s" {
			tty.answer(t, "Enviar o commit", "s")
		}
		if code := tty.end(t); (code == 0) != (reply == "s") {
			t.Errorf("%s: %d %s", reply, code, tty.out)
		}
		if there := strings.Contains(fileText(t, d.clone(t)+"/recipients.toml"), bia); there != (reply == "s") {
			t.Errorf("%s: na lista = %v", reply, there)
		}
	}
}

// Com o arquivo da chave de recuperação, a máquina que perdeu a identidade dela volta a
// abrir o cofre. A única chave de recuperação não sai, mas troca.
func TestBinarioRecipientsRecuperacao(t *testing.T) {
	b, d := newIdentityBox(t), newDesk(t, "A=1\n")
	id, err := age.ParseHybridIdentity(b.secret)
	if err != nil {
		t.Fatal(err)
	}
	stranger := newPerson(t)
	d.id = id
	d.people(t, id)
	d.publish(t, "A="+valueSentinel+"\n")
	putFile(t, d.data+"/identity.txt", stranger.String())
	d.mustRefresh(t)
	list := fileText(t, d.clone(t)+"/recipients.toml")
	tty := d.start(t, "vault", "recipients", "add", "daqui", stranger.Recipient().String(), "--identity", b.copied, "--passphrase-file", b.pass, "--commit")
	tty.answer(t, "Aceitar a lista assim?", "s")
	tty.answer(t, "Enviar o commit", "s")
	if code := tty.end(t); code != 0 {
		t.Fatalf("add: %d %s", code, tty.out)
	}
	for _, private := range append(b.private, passSentinel, valueSentinel) {
		for place, text := range tree(t, d.root) {
			if strings.Contains(text, private) && !strings.HasPrefix(place, d.work) {
				t.Errorf("segredo em %s", place)
			}
		}
		if strings.Contains(tty.all, private) {
			t.Error("segredo na tela")
		}
	}
	if err := os.Remove(d.dir + "/.env"); err != nil {
		t.Fatal(err)
	}
	if code, _, errb := d.run(t, d.dir, "vault", "apply"); code != 0 || fileText(t, d.dir+"/.env") != "A="+valueSentinel+"\n" {
		t.Errorf("a identidade daqui não abre: %d %s", code, errb)
	}
	it := d.does(t, 1, "vault", "recipients", "remove", "pessoa-0")["vault recipients remove"]
	if !strings.Contains(it.Detail, "recipients replace") {
		t.Errorf("remove da única: %+v", it)
	}
	next := newPerson(t).Recipient().String()
	d.does(t, 0, "vault", "recipients", "replace", "pessoa-0", next)
	got := fileText(t, d.clone(t)+"/recipients.toml")
	if got == list || !strings.Contains(got, next) || strings.Contains(got, b.public) || strings.Count(got, "recovery = true") != 1 {
		t.Errorf("lista = %s", got)
	}
}

// Erro de uso sai 2 e não repete o que foi colado.
func TestRecipientsUso(t *testing.T) {
	s := newSandbox(t)
	secret := newPerson(t).String()
	for want, args := range map[string][]string{
		"<nome>": {"recipients", "add"}, "<chave>": {"recipients", "add", "bia"}, "argumento vazio": {"recipients", "replace", "bia", ""}, "argumento a mais": {"recipients", "add", "bia", "age1", secret},
		"<id>": {"rotated"}, "vazio": {"rotated", ""}, "--identity": {"recipients", "remove", "bia", "--passphrase-file", "x"},
		"--commit": {"rotated", "a/b/c", "--push"}, "argumento inesperado": {"recipients", "list", "x"},
	} {
		if code, out, errb := s.run(t, "", append([]string{"vault"}, args...)...); code != 2 || !strings.Contains(errb, want) || strings.Contains(out+errb, secret) {
			t.Errorf("%q: %d %.300s", want, code, errb)
		}
	}
	dir := s.project(t, "p", "schema = 1\n[project]\nid = \"fixture-a\"\n")
	if code, out, _ := s.run(t, dir, "vault", "recipients", "list"); code != 1 || !strings.Contains(out, "não tem cofre") {
		t.Errorf("sem cofre: %d %s", code, out)
	}
}

// A identidade colada no lugar da chave pública não vai para a tela nem para o cofre.
func TestBinarioRecipientsChavePrivada(t *testing.T) {
	d := newDesk(t, "A=1\n")
	d.accept(t)
	secret := newPerson(t).String()
	code, js, errb := d.run(t, d.dir, "vault", "recipients", "add", "bia", secret, "--commit", "--push", "--json")
	if code != 1 || strings.Contains(js+errb, secret[:40]) {
		t.Errorf("%d %.200s%.200s", code, js, errb)
	}
	if d.output(t, d.clone(t), "status", "--porcelain") != "" {
		t.Error("mexeu no clone")
	}
}
