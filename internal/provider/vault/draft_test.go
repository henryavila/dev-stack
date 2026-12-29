package vault

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// seen é a diferença num texto só.
func seen(diff []provider.VaultDiff) string {
	var out []string
	for _, d := range diff {
		out = append(out, d.Key+": "+d.Change)
	}
	return strings.Join(out, ", ")
}

// begin é a captura até o rascunho, que sai no fim do teste; "" é o edit.
func (c cell) begin(v provider.Vault, dir string) (provider.Draft, string) {
	c.t.Helper()
	d, diff, err := v.Capture(c.t.Context(), ref(dir, c.r))
	c.ok(err)
	c.t.Cleanup(func() { c.ok(d.Discard()) })
	return d, seen(diff)
}

// env é o texto do item no cofre.
func (c cell) env() string {
	c.t.Helper()
	items, err := seal.Decrypt([]byte(c.text(c.clone()+"/fixture-a.age")), "fixture-a", c.id)
	c.ok(err)
	return string(items[0].Files[0].Data.Reveal())
}

// A chave que o cofre deixou de ter não volta sozinha, também depois de um apply; o
// que a pessoa mudou nas outras vai, e o texto do cofre fica com os comentários dele.
func TestCapturaRetirada(t *testing.T) {
	c := newCell(t, kindEnv)
	c.vault("item", kindEnv, ".env", "# nota\nA=1\nB=1\nD=1\n")
	c.ok(c.apply(c.r))
	c.vault("item", kindEnv, ".env", "# nota\nA=1\nD=1\n")
	for _, applied := range []bool{false, true} {
		if applied {
			c.ok(c.apply(c.r))
		}
		v := c.person()
		_, diff := c.begin(v, project)
		if diff != "B: "+provider.OnlyHere {
			t.Errorf("aplicado %v: %q", applied, diff)
		}
	}
	c.put(project+"/.env", "A=2\nB=1\nD=1\nN=1\n")
	v := c.person()
	d, diff := c.begin(v, project)
	if diff != "A: mudou, N: nova, B: "+provider.OnlyHere {
		t.Errorf("com outra mudança: %q", diff)
	}
	c.ok(errors.Join(d.Seal(t.Context()), v.Publish(t.Context(), repo, "m", true)))
	if c.env() != "# nota\nA=2\nD=1\nN=1\n" {
		t.Errorf("cofre = %q", c.env())
	}
	// O registro do que saiu sobrevive à publicação, e a chave tirada aqui sai de lá.
	c.put(project+"/.env", "B=1\nD=1\nN=1\n")
	v = c.person()
	if d, diff = c.begin(v, project); diff != "A: saiu, B: "+provider.OnlyHere {
		t.Errorf("depois: %q", diff)
	}
	c.ok(errors.Join(d.Seal(t.Context()), v.Publish(t.Context(), repo, "m", true)))
	if c.env() != "D=1\nN=1\n" {
		t.Errorf("cofre = %q", c.env())
	}
	// No editor, a pessoa a põe de volta.
	c.edit = func(call host.Call) error {
		return c.FS.WriteFile(call.Argv[1], []byte("B=1\nD=1\nN=1\n"), 0o600)
	}
	d, _ = c.begin(c.person("x"), project)
	got, err := d.Edit(t.Context())
	if err != nil || seen(got) != "B: nova" {
		t.Errorf("de volta: %q, %v", seen(got), err)
	}
}

// A chave tirada aqui sai, e a outra, mudada lá, fica como está lá.
func TestCapturaTiradaEMudada(t *testing.T) {
	c := newCell(t, kindEnv)
	c.vault("item", kindEnv, ".env", "A=1\nB=1\nC=1\n")
	c.ok(c.apply(c.r))
	c.vault("item", kindEnv, ".env", "A=1\nB=2\nC=1\n")
	c.put(project+"/.env", "B=1\nC=1\n")
	d, diff := c.begin(c.person(), project)
	c.ok(d.Seal(t.Context()))
	if diff != "A: saiu, B: "+provider.Behind || c.env() != "B=2\nC=1\n" {
		t.Errorf("%q, %q", diff, c.env())
	}
}

// A mudança que tiraria do cofre tudo o que o item tem pergunta, no destino e no
// editor, mesmo com chave nova no lugar.
func TestCapturaTiraTudo(t *testing.T) {
	for _, dir := range []string{project, ""} {
		c := newCell(t, kindEnv)
		c.vault("item", kindEnv, ".env", "A=1\nB=1\n")
		c.ok(c.apply(c.r))
		if dir != "" {
			c.put(project+"/.env", "C=1\n")
		}
		for _, answer := range []string{"n", "s"} {
			c.edit = func(call host.Call) error { return c.FS.WriteFile(call.Argv[1], []byte("C=1\n"), 0o600) }
			d, _ := c.begin(c.person(answer), dir)
			_, err := d.Edit(t.Context())
			c.ok(err)
			err = d.Seal(t.Context())
			if want := map[string]string{"n": "A=1\nB=1\n", "s": "C=1\n"}[answer]; (err == nil) != (answer == "s") || c.env() != want {
				t.Errorf("%q com %s: cofre = %q, %v", dir, answer, c.env(), err)
			}
		}
	}
}

// O arquivo do glob que saiu do cofre fica no registro depois do adopt, e não volta.
func TestCapturaGlobRetirado(t *testing.T) {
	c := newCell(t, kindGlob)
	c.there("v1")
	c.ok(c.apply(c.r))
	c.there("")
	for range 2 {
		if _, diff := c.begin(c.person(), project); diff != "certs/k.pem: "+provider.OnlyHere {
			t.Errorf("%q", diff)
		}
		// Sem mudança no cofre, o edit adota o que há.
		c.begin(c.person("s"), "")
	}
	b, err := (reader{fs: c, data: data}).readBook()
	c.ok(err)
	if rec := b.Targets[c.dest()]; rec.Known() || rec.Gone["certs/k.pem"] == "" {
		t.Errorf("registro = %+v", rec)
	}
	c.want(c.r, "ok") // o que é só da pessoa não conta como aplicado
}

// O que o cofre tem de ruim não trava o edit, que é o conserto; os outros verbos
// dizem onde ele está.
func TestValorRuimNoCofre(t *testing.T) {
	for bad, want := range map[string]string{"RANDOM=a[" + sentinel + "]\nB=1\n": "RANDOM: mudou", "RANDOM = " + sentinel + "\n": ".env: mudou"} {
		c := newCell(t, kindEnv)
		c.vault("item", kindEnv, ".env", bad)
		c.put(project+"/.env", "B=1\n")
		for name, verb := range map[string]func() error{
			"apply":   func() error { return c.apply(c.r) },
			"capture": func() error { _, _, err := c.person().Capture(t.Context(), ref(project, c.r)); return err },
			"status":  func() error { _, _, err := c.person().Status(t.Context(), ref(project, c.r)); return err },
		} {
			t.Log(name)
			refused(t, verb(), "vault edit")
		}
		c.edit = func(call host.Call) error {
			return c.FS.WriteFile(call.Argv[1], []byte("RANDOM=1\nB=1\n"), 0o600)
		}
		p := &asks{} // conserto não é dúvida: não pergunta nada além da lista
		_, err := c.person("s").(*vault).recipients(t.Context(), c.clone())
		c.ok(err)
		d, diff := c.begin(c.asking(p), "")
		if diff != "" {
			t.Errorf("antes do editor: %q", diff)
		}
		edits, err := d.Edit(t.Context())
		if c.ok(err); seen(edits) != want {
			t.Errorf("diferença = %q", seen(edits))
		}
		c.ok(d.Seal(t.Context()))
		if c.env() != "RANDOM=1\nB=1\n" || len(p.text) != 0 {
			t.Errorf("cofre = %q, perguntou %q", c.env(), p.text)
		}
	}
}

// A lista de pessoas é conferida antes de abrir o editor e de novo antes de cifrar.
func TestPessoasAntesDoEditor(t *testing.T) {
	c := newCell(t, kindEnv)
	c.there("v1")
	_, public, err := seal.NewIdentity()
	c.ok(err)
	list := c.text(c.clone() + "/recipients.toml")
	more := list + "[[recipient]]\nname = 'bia'\nkey = '" + public + "'\nrecovery = false\n"
	c.put(c.clone()+"/recipients.toml", more)
	opened := 0
	c.edit = func(call host.Call) error {
		opened++
		return c.FS.WriteFile(call.Argv[1], []byte("K=v2\n"), 0o600)
	}
	d, _ := c.begin(c.person("n"), "")
	if _, err := d.Edit(t.Context()); err == nil || !strings.Contains(err.Error(), "bia") || opened != 0 {
		t.Errorf("abriu %d vezes: %v", opened, err)
	}
	c.put(c.clone()+"/recipients.toml", "estragada")
	d, _ = c.begin(c.person("s"), "")
	if _, err := d.Edit(t.Context()); err == nil || opened != 0 {
		t.Errorf("lista estragada: abriu %d vezes: %v", opened, err)
	}
	c.put(c.clone()+"/recipients.toml", list)
	sealed := c.text(c.clone() + "/fixture-a.age")
	c.edit = func(call host.Call) error {
		c.put(c.clone()+"/recipients.toml", more)
		return c.FS.WriteFile(call.Argv[1], []byte("Z=0\nK=v2\n"), 0o600)
	}
	d, _ = c.begin(c.person("n"), "")
	_, err = d.Edit(t.Context())
	c.ok(err)
	if err := d.Seal(t.Context()); err == nil || !strings.Contains(err.Error(), "bia") || c.text(c.clone()+"/fixture-a.age") != sealed {
		t.Errorf("a pessoa que chegou durante a edição: %v", err)
	}
}

// A pergunta diz que quem sai, ou entra, é a chave de recuperação.
func TestPerguntaDaRecuperacao(t *testing.T) {
	c := newCell(t, kindEnv)
	c.there("v1")
	_, public, err := seal.NewIdentity()
	c.ok(err)
	raw, err := seal.FormatRecipients([]seal.Recipient{{Name: "bia", Key: public, Recovery: true}})
	c.ok(err)
	p := &asks{yes: true}
	_, err = c.asking(p).(*vault).recipients(t.Context(), c.clone())
	c.ok(err)
	c.put(c.clone()+"/recipients.toml", string(raw))
	_, err = c.asking(p).(*vault).recipients(t.Context(), c.clone())
	c.ok(err)
	if len(p.text) != 2 {
		t.Fatalf("perguntas = %q", p.text)
	}
	for _, q := range p.text {
		if !strings.Contains(q, "chave de recuperação") {
			t.Errorf("pergunta = %q", q)
		}
	}
}

// Quem sai da lista, e a chave de recuperação que troca de mãos, também pede o sim.
func TestPessoaQueSai(t *testing.T) {
	c := newCell(t, kindEnv)
	c.there("v1")
	_, public, err := seal.NewIdentity()
	c.ok(err)
	both := func(recovery int) string {
		list := []seal.Recipient{{Name: "ana", Key: c.to[0].Key}, {Name: "bia", Key: public}}
		list[recovery].Recovery = true
		raw, err := seal.FormatRecipients(list)
		c.ok(err)
		return string(raw)
	}
	only, err := seal.FormatRecipients(c.to)
	c.ok(err)
	name := c.clone() + "/recipients.toml"
	for _, step := range []struct {
		list, says string
		answers    []string
	}{
		{both(0), "bia, chave", []string{"s"}},
		{both(1), "deixou de ser a chave de recuperação", []string{"s", "s"}},
		{both(0), "passou a ser a chave de recuperação", []string{"s", "s"}},
		{string(only), "saiu da lista", []string{"s"}},
		{both(0), "é novo para esta máquina", []string{"s"}}, // quem saiu volta como novo
	} {
		c.put(name, step.list)
		_, err := c.person().(*vault).recipients(t.Context(), c.clone())
		if !errors.Is(err, domain.ErrNeedsUser) || !strings.Contains(err.Error(), step.says) {
			t.Errorf("sem terminal: %v, quer %q", err, step.says)
		}
		if _, err := c.person("n").(*vault).recipients(t.Context(), c.clone()); err == nil || errors.Is(err, domain.ErrNeedsUser) {
			t.Errorf("com um não: %v", err)
		}
		if _, err := c.person(step.answers...).(*vault).recipients(t.Context(), c.clone()); err != nil {
			t.Error(err)
		}
		if _, err := c.person().(*vault).recipients(t.Context(), c.clone()); err != nil {
			t.Errorf("já aceita: %v", err)
		}
	}
}

// O que não é texto não abre no editor, e o arquivo do rascunho que virou link não é
// lido.
func TestEditorSoTexto(t *testing.T) {
	c := newCell(t, kindGlob)
	c.vault("item", kindGlob, "certs/k.pem", "a\x00b", "certs/x.pem", "\xff", "certs/z.pem", "0")
	var argv []string
	c.edit = func(call host.Call) error {
		argv = slices.Clone(call.Argv)
		return nil
	}
	d, _ := c.begin(c.person("x"), "")
	diff, err := d.Edit(t.Context())
	if err != nil || len(diff) != 0 || len(argv) != 2 || !strings.HasSuffix(argv[1], "/z.pem") {
		t.Errorf("%q, %q, %v", argv, seen(diff), err)
	}
	c.put(home+"/alvo", sentinel)
	c.edit = func(call host.Call) error {
		c.ok(c.Remove(call.Argv[1]))
		c.Symlink(home+"/alvo", call.Argv[1])
		return nil
	}
	d, _ = c.begin(c.person("n"), "")
	_, err = d.Edit(t.Context())
	refused(t, err, "não é mais um arquivo comum")
	c.edit = func(host.Call) error { return errors.New("não achei o programa") }
	d, _ = c.begin(c.person("x"), "")
	_, err = d.Edit(t.Context())
	refused(t, err, "EDITOR")
}

// stopper é a pessoa que responde sim e manda o sinal.
type stopper struct {
	*testkit.Prompt
	stop context.CancelFunc
}

func (s stopper) Confirm(ctx context.Context, text string) (bool, error) {
	yes, err := s.Prompt.Confirm(ctx, text)
	s.stop()
	return yes, err
}

// O sinal que chega durante o Seal não deixa nada no clone.
func TestSinalNoSeal(t *testing.T) {
	c := newCell(t, kindEnv)
	c.there("v1")
	c.here("meu")
	before := c.text(c.clone() + "/fixture-a.age")
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	d, diff := c.begin(c.asking(stopper{testkit.NewPrompt("s"), stop}), project)
	if err := d.Seal(ctx); !errors.Is(err, context.Canceled) || diff != "K: mudou" || c.text(c.clone()+"/fixture-a.age") != before {
		t.Errorf("%q, %v", diff, err)
	}
}

// O destino que outros podem ler é regravado em 0600, igual ou não ao cofre; o que a
// pessoa editou fica, com aviso.
func TestDestinoAberto(t *testing.T) {
	for _, kind := range []string{kindEnv, kindFile, kindGlob, kindJSON} {
		for _, applied := range []bool{true, false} {
			c := newCell(t, kind)
			c.there("v1")
			c.ok(c.apply(c.r))
			if !applied {
				c.ok(c.Remove(data + "/vault/applied.json"))
			}
			text := c.text(c.dest())
			c.ok(c.FS.WriteFile(c.dest(), []byte(text), 0o644))
			c.want(c.r, "rewrite")
			c.ok(c.apply(c.r))
			if info, err := c.Lstat(c.dest()); err != nil || info.Mode() != 0o600 || c.text(c.dest()) != text {
				t.Errorf("%s: %v, %v, %q", kind, info.Mode(), err, c.text(c.dest()))
			}
			c.want(c.r, "ok")
			c.here("meu")
			text = c.text(c.dest())
			c.ok(c.FS.WriteFile(c.dest(), []byte(text), 0o644))
			if got := c.see(c.r); !strings.Contains(got, "chmod 600") {
				t.Errorf("%s editado: %q", kind, got)
			}
			if info, _ := c.Lstat(c.dest()); info.Mode() != fs.FileMode(0o644) || c.text(c.dest()) != text {
				t.Errorf("%s: mexeu no editado", kind)
			}
		}
	}
}
