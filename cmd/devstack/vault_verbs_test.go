package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// desk é a máquina com o binário: a identidade no lugar e um git que anota os
// argumentos de cada chamada.
type desk struct {
	captor
	argv string
}

func newDesk(t *testing.T, env string) desk {
	t.Helper()
	d := desk{captor: newCaptor(t, env)}
	d.argv = d.root + "/argv"
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	d.program(t, "git", "printf '%s\\n' \"$*\" >> "+d.argv+"\nexec "+git+" \"$@\"\n")
	return d
}

// clean confere que o segredo não está em nada que o devstack escreveu em claro:
// a saída, os argumentos, o estado, os dados fora da cópia e os commits.
func (d desk) clean(t *testing.T, out ...string) {
	t.Helper()
	places := map[string]string{"saída": strings.Join(out, "\n"), "argv": ""}
	if raw, err := os.ReadFile(d.argv); err == nil {
		places["argv"] = string(raw)
	}
	for _, root := range []string{d.data, d.state} {
		for name, text := range tree(t, root) {
			if !strings.HasPrefix(name, d.data+"/vault/backup/") {
				places[name] = text
			}
		}
	}
	if found, _ := filepath.Glob(d.data + "/vault/????????????/.git"); len(found) == 1 {
		clone := filepath.Dir(found[0])
		places["log"] = d.output(t, clone, "log", "--all", "-p", "--format=%an%n%B")
	}
	for place, text := range places {
		if strings.Contains(text, valueSentinel) {
			t.Errorf("o segredo aparece em %s", place)
		}
	}
	d.noDraft(t)
}

// tree é o conteúdo de cada arquivo abaixo de root, e o tipo do que não é arquivo.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		out[name] = info.Mode().String()
		if info.Mode().IsRegular() {
			out[name] += info.ModTime().String() + fileText(t, name)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

// both roda o verbo em texto e com --json e confere o segredo nos dois; devolve o
// código e os itens do JSON.
func (d desk) both(t *testing.T, args ...string) (int, map[string]jsonItem) {
	t.Helper()
	code, out, errb := d.run(t, d.dir, args...)
	d.clean(t, out, errb)
	again, js, errj := d.run(t, d.dir, append(args, "--json")...)
	d.clean(t, js, errj)
	if code != again {
		t.Errorf("%q: %d em texto e %d em JSON\n%s\n%s", args, code, again, out, js)
	}
	return again, itemsOf(t, js)
}

type jsonItem struct {
	ID, State, Detail, Hint string
	Data                    map[string]string
}

func itemsOf(t *testing.T, js string) map[string]jsonItem {
	t.Helper()
	envelope(t, js)
	var got struct{ Items []jsonItem }
	if err := json.Unmarshal([]byte(js), &got); err != nil {
		t.Fatal(err)
	}
	out := map[string]jsonItem{}
	for _, it := range got.Items {
		out[it.ID] = it
	}
	return out
}

const envID = "fixture-a/env"

func (d desk) shown(t *testing.T, verb string) (int, string) {
	t.Helper()
	code, items := d.both(t, "vault", verb)
	return code, items[envID].Data["state"]
}

// status e list só leem: sem rede, sem mudar nada, e com os três estados.
func TestBinarioVaultStatus(t *testing.T) {
	d := newDesk(t, "A="+valueSentinel+"\n")
	d.publish(t, "A="+valueSentinel+"\nB=1\n")
	for verb, spoil := range map[string]func(){
		"status": func() { putFile(t, d.dir+"/.env", "A="+valueSentinel+"9\n") },
		"list":   func() {},
	} {
		before := tree(t, d.root)
		if code, state := d.shown(t, verb); code != 0 || state != "aplicado" {
			t.Errorf("%s: %d %q, quer aplicado: a versão nova está só no remoto", verb, code, state)
		}
		after := tree(t, d.root)
		delete(after, d.argv)
		delete(before, d.argv)
		// O sandbox tem a pasta do argv; só o arquivo muda.
		for name, text := range after {
			if before[name] != text {
				t.Errorf("%s mudou %s", verb, name)
			}
		}
		if len(before) != len(after) {
			t.Errorf("%s: %d arquivos, eram %d", verb, len(after), len(before))
		}
		if raw, _ := os.ReadFile(d.argv); strings.Contains(string(raw), "fetch") || strings.Contains(string(raw), "pull") {
			t.Errorf("%s usou a rede: %s", verb, raw)
		}
		spoil()
		if verb == "status" {
			code, items := d.both(t, "vault", "status")
			if it := items[envID]; code != 0 || it.Data["state"] != "editado" || it.Detail != "A: mudou" {
				t.Errorf("editado: %d %+v", code, it)
			}
			putFile(t, d.dir+"/.env", "A="+valueSentinel+"\n")
		}
	}
	d.mustRefresh(t)
	if code, state := d.shown(t, "status"); code != 0 || state != "atrasado" {
		t.Errorf("com o clone novo: %d %q", code, state)
	}
	// A rotação pendente é do repositório, e reprova.
	putFile(t, d.clone(t)+"/rotation.toml", "schema = 1\n[[pending]]\nid = 'fixture-a/env/A'\nmember = 'pessoa-9'\nsince = '2026-12-01'\n"+
		"[[pending]]\nid = 'fixture-a/env/B'\nmember = 'pessoa-9'\nsince = '2026-12-01'\nrotated = '2026-12-02'\n")
	for _, verb := range []string{"status", "list"} {
		code, items := d.both(t, "vault", verb)
		if it := items["rotation/fixture-a/env/A"]; code != 1 || it.State != "fail" || !strings.Contains(it.Detail, "pessoa-9") {
			t.Errorf("%s: %d %+v", verb, code, items)
		}
		if _, there := items["rotation/fixture-a/env/B"]; there {
			t.Error("a rotação feita aparece")
		}
	}
	putFile(t, d.clone(t)+"/rotation.toml", valueSentinel)
	code, js, _ := d.run(t, d.dir, "vault", "status", "--json")
	if it := itemsOf(t, js)["rotation"]; code != 2 || it.State != "unverified" || strings.Contains(js, valueSentinel) {
		t.Errorf("rotation.toml ilegível: %d %+v", code, it)
	}
	if it := itemsOf(t, js)[envID]; it.Data["state"] != "atrasado" {
		t.Errorf("a lista ilegível esconde o item: %+v", it)
	}
}

// Sem --force, o editado fica; com ele, a cópia 0600 fica pronta e o cofre vence.
func TestBinarioVaultApply(t *testing.T) {
	d := newDesk(t, "A=1\n")
	mine := "A=" + valueSentinel + "\nMINHA=1\n"
	putFile(t, d.dir+"/.env", mine)
	d.publish(t, "A=2\n")
	code, items := d.both(t, "vault", "apply")
	if it := items[envID]; code != 0 || it.State != "warn" || !strings.Contains(it.Detail, "A: mudou") || fileText(t, d.dir+"/.env") != mine {
		t.Errorf("sem --force: %d %+v", code, it)
	}
	gone(t, d.data+"/vault/backup")
	for _, item := range []string{"outro", "outra/env"} {
		if code, items := d.both(t, "vault", "apply", "--force", "--item", item); code != 1 || items["vault apply"].State != "fail" {
			t.Errorf("%s: %d %+v", item, code, items)
		}
	}
	code, out, errb := d.run(t, d.dir, "vault", "apply", "--force", "--item", envID)
	d.clean(t, out, errb)
	if code != 0 || !strings.Contains(out, "A: mudou") || fileText(t, d.dir+"/.env") != "A=2\nMINHA=1\n" {
		t.Errorf("com --force: %d %s%s", code, out, errb)
	}
	copies, err := filepath.Glob(d.data + "/vault/backup/????????-??????-env")
	if err != nil || len(copies) != 1 || fileText(t, copies[0]) != mine || mode(t, copies[0]) != 0o600 || mode(t, d.data+"/vault/backup") != 0o700|fs.ModeDir {
		t.Fatalf("cópias = %q, %v", copies, err)
	}
	if code, items := d.both(t, "vault", "apply", "--force"); code != 0 || items[envID].State != "ok" {
		t.Errorf("de novo: %d %+v", code, items)
	}
	if again, _ := filepath.Glob(d.data + "/vault/backup/*"); len(again) != 1 {
		t.Errorf("cópias sem edição: %q", again)
	}
	// Sem identidade, o destino ausente não é gravado.
	if err := os.Rename(d.data+"/identity.txt", d.data+"/fora"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(d.dir + "/.env"); err != nil {
		t.Fatal(err)
	}
	if code, items := d.both(t, "vault", "apply"); code != 1 || items[envID].State != "action" || !strings.Contains(items[envID].Hint, "identity import") {
		t.Errorf("sem identidade: %d %+v", code, items)
	}
	for _, verb := range []string{"capture", "edit"} {
		if code, items := d.both(t, "vault", verb, "--commit", "--push"); code != 1 || items["vault "+verb].State != "action" {
			t.Errorf("%s sem identidade: %d %+v", verb, code, items)
		}
	}
}

// Sem a cópia, nada é trocado.
func TestBinarioVaultApplySemCopia(t *testing.T) {
	d := newDesk(t, "A=1\n")
	putFile(t, d.dir+"/.env", "A="+valueSentinel+"\n")
	putFile(t, d.data+"/vault/backup", "no lugar da pasta")
	code, items := d.both(t, "vault", "apply", "--force")
	if code != 1 || items[envID].State != "fail" || fileText(t, d.dir+"/.env") != "A="+valueSentinel+"\n" {
		t.Errorf("%d %+v", code, items)
	}
}

// Sem terminal não abre editor nem pergunta: sem --commit não grava nada, e pessoa
// nova na lista para.
func TestBinarioVaultSemTerminal(t *testing.T) {
	d := newDesk(t, "A=1\n")
	head := d.output(t, d.origin, "rev-parse", "main")
	if code, items := d.both(t, "vault", "capture"); code != 0 || items["vault capture"].State != "ok" {
		t.Errorf("sem mudança: %d %+v", code, items)
	}
	putFile(t, d.dir+"/.env", "A="+valueSentinel+"\n")
	for want, args := range map[string][]string{
		"--commit": {"vault", "capture"}, "terminal": {"vault", "edit", "--commit"}, "pessoa-0": {"vault", "capture", "--commit", "--push"},
	} {
		code, items := d.both(t, args...)
		it := items[strings.Join(args[:2], " ")]
		if code != 1 || it.State != "action" || !strings.Contains(it.Detail+it.Hint, want) {
			t.Errorf("%q: %d %+v", args, code, items)
		}
	}
	if d.output(t, d.clone(t), "status", "--porcelain") != "" || d.output(t, d.origin, "rev-parse", "main") != head {
		t.Error("gravou no cofre")
	}
	if code, _, errb := d.run(t, d.dir, "vault", "capture", "--push"); code != 2 || !strings.Contains(errb, "--commit") {
		t.Errorf("--push sozinho: %d %s", code, errb)
	}
	d.accept(t)
	code, out, errb := d.run(t, d.dir, "vault", "capture", "--commit", "--push")
	d.clean(t, out, errb)
	if code != 0 || !strings.Contains(out, "A: mudou") || d.published(t) != "A="+valueSentinel+"\n" {
		t.Errorf("com as flags: %d %s%s", code, out, errb)
	}
	if got := d.output(t, d.origin, "log", "-1", "--format=%s", "main"); got != "cofre: atualiza fixture-a" {
		t.Errorf("mensagem = %q", got)
	}
	// Um erro do destino e um do cofre, com o segredo por perto.
	putFile(t, d.dir+"/.env", "A = "+valueSentinel+"\n")
	if code, _ := d.both(t, "vault", "capture", "--commit", "--push"); code != 1 {
		t.Errorf("linha que não se lê: %d", code)
	}
	putFile(t, d.clone(t)+"/fixture-a.age", valueSentinel[:4])
	if code, _ := d.both(t, "vault", "apply", "--force"); code == 0 {
		t.Error("cofre cortado passou")
	}
}

// Projeto sem cofre não é erro, e o nome do ambiente sem EDITOR é o nano.
func TestVaultSemItem(t *testing.T) {
	s := newSandbox(t)
	dir := s.project(t, "p", "schema = 1\n[project]\nid = \"fixture-a\"\n")
	for _, verb := range []string{"capture", "edit", "apply", "status", "list"} {
		code, out, _ := s.run(t, dir, "vault", verb, "--json")
		if it := itemsOf(t, out)["vault "+verb]; code != 0 || it.State != string(domain.ItemSkip) {
			t.Errorf("%s: %d %+v", verb, code, it)
		}
	}
	for value, want := range map[string]string{"": "nano", "  ": "nano", " code  --wait ": "code --wait"} {
		env := readEnvironment(func(name string) string { return map[string]string{"EDITOR": value}[name] })
		if got := strings.Join(env.editor, " "); got != want {
			t.Errorf("EDITOR %q = %q", value, got)
		}
	}
}
