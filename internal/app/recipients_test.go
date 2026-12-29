package app_test

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/app"
	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func (w world) people(d app.Deps, c domain.Command, in app.VaultPeople) []domain.Item {
	in.Dir = dir
	return items(func(emit func(domain.Event)) { app.VaultSetRecipients(w.t.Context(), d, c, in, emit) })
}

// Cada verbo pede a lista inteira que quer, depois de uma pergunta com a impressão, e o que
// não pode ser pedido para antes dela.
func TestVaultSetRecipients(t *testing.T) {
	const set = ",set,publish true false,publish true true"
	ana, bia := provider.Recipient{Name: "ana", Key: "age1ana", Recovery: true}, provider.Recipient{Name: "bia", Key: "age1bia"}
	for name, c := range map[string]struct {
		verb      domain.Command
		who, key  string
		answers   string
		want      []provider.Recipient
		steps     string
		state     domain.ItemState
		says      string
		questions int
	}{
		"add": {domain.CommandVaultRecipientsAdd, "leo", "age1leo", "s s",
			[]provider.Recipient{ana, bia, {Name: "leo", Key: "age1leo"}}, set, domain.ItemOK, "", 2},
		"remove": {domain.CommandVaultRecipientsRemove, "bia", "", "s s", []provider.Recipient{ana}, set, domain.ItemOK, "histórico do git", 2},
		"replace": {domain.CommandVaultRecipientsReplace, "ana", "age1nova", "s s",
			[]provider.Recipient{{Name: "ana", Key: "age1nova", Recovery: true}, bia}, set, domain.ItemOK, "se ela vazou", 2},
		"não":           {domain.CommandVaultRecipientsRemove, "bia", "", "n", nil, "", domain.ItemAction, "nada foi gravado", 1},
		"não existe":    {domain.CommandVaultRecipientsReplace, "leo", "age1leo", "s s", nil, "", domain.ItemFail, "recipients list", 0},
		"a recuperação": {domain.CommandVaultRecipientsRemove, "ana", "", "s s", nil, "", domain.ItemFail, "recipients replace", 0},
		"sem terminal":  {domain.CommandVaultRecipientsRemove, "bia", "", "", nil, "-", domain.ItemAction, "--commit", 0},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
			var text []string
			d, r := w.verbs(questions{testkit.NewPrompt(strings.Fields(c.answers)...), &text}, nil)
			got := w.people(d, c.verb, app.VaultPeople{Name: c.who, Key: c.key})
			steps := "refresh,ready,recipients" + c.steps
			if c.steps != "" && c.verb != domain.CommandVaultRecipientsAdd {
				steps += ",proposals"
			}
			if c.steps == "-" {
				steps = ""
			}
			last := got[len(got)-1]
			if last.ID != string(c.verb) || last.State != c.state || !strings.Contains(last.Detail+last.Hint, c.says) {
				t.Errorf("item = %+v", last)
			}
			if strings.Join(*r.steps, ",") != steps || !slices.Equal(*r.want, c.want) || len(text) != c.questions {
				t.Errorf("passos %q, lista %+v, perguntas %q", *r.steps, *r.want, text)
			}
			if len(text) != 0 && (!strings.Contains(text[0], "impressão") || strings.Contains(text[0], "age1")) {
				t.Errorf("pergunta = %q", text[0])
			}
			if owes := byID(got, "rotation/fixture-a/env/A"); (owes.State == domain.ItemWarn) != (c.want != nil) {
				t.Errorf("rotação = %+v", owes)
			}
		})
	}
}

// Todo passo que falha para o comando, e a trava é solta.
func TestVaultRecipientsParaNoErro(t *testing.T) {
	broken := errors.New("quebrou")
	w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
	save := app.VaultSave{Dir: dir, Commit: true, Push: true}
	for _, at := range []string{"refresh", "ready", "recipients", "set", "publish true false", "publish true true"} {
		d, r := w.verbs(testkit.NewPrompt(), map[string]error{at: broken})
		got := w.people(d, domain.CommandVaultRecipientsRemove, app.VaultPeople{VaultSave: save, Name: "bia"})
		if last := got[len(got)-1]; last.State != domain.ItemFail || (*r.steps)[len(*r.steps)-1] != at && (*r.steps)[len(*r.steps)-2] != at {
			t.Errorf("%s: %+v, %q", at, last, *r.steps)
		}
	}
	for at, c := range map[string]struct {
		answers string
		in      app.VaultSave
		state   domain.ItemState
		steps   string
	}{
		"":                   {"", save, domain.ItemOK, "refresh,ready,rotated a/b/ c/d/e,publish true false,publish true true"},
		"refresh":            {"", save, domain.ItemFail, "refresh"},
		"rotated a/b/ c/d/e": {"s", app.VaultSave{Dir: dir}, domain.ItemFail, "refresh,ready,rotated a/b/ c/d/e"},
		"não":                {"n", app.VaultSave{Dir: dir}, domain.ItemAction, "refresh,ready"},
		"sem resposta":       {"", app.VaultSave{Dir: dir}, domain.ItemAction, ""},
	} {
		d, r := w.verbs(testkit.NewPrompt(strings.Fields(c.answers)...), map[string]error{at: broken})
		got := items(func(emit func(domain.Event)) { app.VaultRotated(t.Context(), d, c.in, []string{"a/b/", "c/d/e"}, emit) })
		if len(got) != 1 || got[0].State != c.state || strings.Join(*r.steps, ",") != c.steps {
			t.Errorf("%q: %+v, %q", at, got, *r.steps)
		}
	}
}

// A lista diz a impressão, e a chave inteira só vai nos dados. Sem clone, sai incompleta.
func TestVaultRecipientsLista(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
	for name, c := range map[string]struct {
		err  error
		n    int
		code domain.ExitCode
	}{"há": {nil, 2, domain.ExitOK}, "sem clone": {fs.ErrNotExist, 1, domain.ExitIncomplete}, "estragada": {errors.New("x"), 1, domain.ExitFail}} {
		d, r := w.verbs(testkit.NewPrompt(), map[string]error{"recipients": c.err})
		got := items(func(emit func(domain.Event)) { app.VaultRecipients(t.Context(), d, dir, emit) })
		if len(got) != c.n || exit(got) != c.code || strings.Join(*r.steps, ",") != "recipients" {
			t.Errorf("%s: %+v, %q", name, got, *r.steps)
		}
		ana := byID(got, "recipient/ana")
		if c.err == nil && (ana.Data["key"] != "age1ana" || ana.Data["recovery"] != "true" || !strings.Contains(ana.Detail, "recuperação") ||
			!strings.Contains(ana.Detail, ana.Data["fingerprint"]) || strings.Contains(ana.Detail, "age1")) {
			t.Errorf("ana = %+v", ana)
		}
	}
	w = newWorld(t, map[string]string{mainFile: plainTOML})
	d, _ := w.verbs(testkit.NewPrompt(), nil)
	if got := items(func(emit func(domain.Event)) { app.VaultRecipients(t.Context(), d, dir, emit) }); len(got) != 1 || got[0].State != domain.ItemFail {
		t.Errorf("sem cofre: %+v", got)
	}
}

// O arquivo do --identity é da pessoa e fechado aos outros; a senha vem do terminal ou do
// arquivo dela. Nada disso roda depois de um erro.
func TestVaultRecipientsIdentidade(t *testing.T) {
	for name, c := range map[string]struct {
		mode    fs.FileMode
		answers []string
		state   domain.ItemState
		steps   int
	}{
		"certo":     {0o600, []string{"senha"}, domain.ItemOK, 7},
		"aberto":    {0o644, []string{"senha"}, domain.ItemFail, 0},
		"sem senha": {0o600, nil, domain.ItemAction, 0},
	} {
		w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
		if err := w.disk.WriteFile("/chave.age", []byte("fechada"), c.mode); err != nil {
			t.Fatal(err)
		}
		d, r := w.verbs(testkit.NewPrompt(c.answers...), nil)
		got := w.people(d, domain.CommandVaultRecipientsRemove,
			app.VaultPeople{VaultSave: app.VaultSave{Commit: true, Push: true}, Name: "bia", Identity: "/chave.age"})
		if last := got[len(got)-1]; last.State != c.state || len(*r.steps) != c.steps {
			t.Errorf("%s: %+v, %q", name, last, *r.steps)
		}
	}
}

// Os ramos com arquivos da lista velha são avisos do remove e do replace, e não do add; não
// conseguir vê-los também é só aviso.
func TestVaultRecipientsPropostas(t *testing.T) {
	save := app.VaultSave{Commit: true, Push: true}
	for _, c := range []struct {
		verb domain.Command
		err  error
		id   string
	}{
		{domain.CommandVaultRecipientsAdd, nil, ""},
		{domain.CommandVaultRecipientsRemove, nil, "proposal/proposta"},
		{domain.CommandVaultRecipientsReplace, nil, "proposal/proposta"},
		{domain.CommandVaultRecipientsRemove, errors.New("sem rede"), "proposal"},
	} {
		w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
		d, _ := w.verbs(testkit.NewPrompt(), map[string]error{"proposals": c.err})
		got := w.people(d, c.verb, app.VaultPeople{VaultSave: save, Name: "bia", Key: "age1x"})
		it := byID(got, c.id)
		if exit(got) != domain.ExitOK || c.id != "" && (it.State != domain.ItemWarn || !strings.Contains(it.Hint, "recipients replace")) ||
			c.id == "" && byID(got, "proposal/proposta").ID != "" {
			t.Errorf("%s, %v: %+v", c.verb, c.err, got)
		}
	}
}

// Tirar a chave desta máquina pergunta à parte, também com --commit.
func TestVaultRecipientsEuMesmo(t *testing.T) {
	for name, c := range map[string]struct {
		verb    domain.Command
		key     string
		answers []string
		state   domain.ItemState
		asks    int
	}{
		"sim":            {domain.CommandVaultRecipientsRemove, "", []string{"s"}, domain.ItemOK, 1},
		"não":            {domain.CommandVaultRecipientsRemove, "", []string{"n"}, domain.ItemAction, 1},
		"sem terminal":   {domain.CommandVaultRecipientsRemove, "", nil, domain.ItemAction, 0},
		"troca de chave": {domain.CommandVaultRecipientsReplace, "age1nova", []string{"n"}, domain.ItemAction, 1},
		"sem a chave":    {domain.CommandVaultRecipientsReplace, "", nil, domain.ItemOK, 0},
		"a mesma chave":  {domain.CommandVaultRecipientsReplace, "age1bia", nil, domain.ItemOK, 0},
	} {
		w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
		var text []string
		d, r := w.verbs(questions{testkit.NewPrompt(c.answers...), &text}, nil)
		d.Identity = known{key: "bia"}
		got := w.people(d, c.verb, app.VaultPeople{VaultSave: app.VaultSave{Commit: true, Push: true}, Name: "bia", Key: c.key})
		if last := got[len(got)-1]; last.State != c.state && byID(got, string(c.verb)).State != c.state || len(text) != c.asks {
			t.Errorf("%s: %+v, %q", name, got, text)
		}
		if saved := slices.Contains(*r.steps, "set"); saved != (c.state == domain.ItemOK) {
			t.Errorf("%s: gravou = %v", name, saved)
		}
		if c.asks != 0 && !strings.Contains(text[0], "deixa de abrir o cofre") {
			t.Errorf("%s: %q", name, text)
		}
	}
}

// A lista que o remoto não tem sai com o aviso, e o rotated que não tem o que marcar não
// chama o commit.
func TestVaultRecipientsJaFeito(t *testing.T) {
	w := newWorld(t, map[string]string{mainFile: fmt.Sprintf(vaultTOML, "fixture-a")})
	d, r := w.verbs(testkit.NewPrompt(), nil)
	r.old = true
	d.Vault = r
	got := items(func(emit func(domain.Event)) { app.VaultRecipients(t.Context(), d, dir, emit) })
	if len(got) != 3 || got[2].State != domain.ItemWarn || !strings.Contains(got[2].Detail, "não foi enviada") {
		t.Errorf("list: %+v", got)
	}
	*r.steps = nil
	got = items(func(emit func(domain.Event)) {
		app.VaultRotated(t.Context(), d, app.VaultSave{Dir: dir, Commit: true, Push: true}, []string{"a/b/c"}, emit)
	})
	if len(got) != 1 || got[0].State != domain.ItemOK || !strings.Contains(got[0].Detail, "não havia o que marcar") ||
		strings.Join(*r.steps, ",") != "refresh,ready,rotated a/b/c" {
		t.Errorf("rotated: %+v, %q", got, *r.steps)
	}
}
