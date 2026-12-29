package vault

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// crew é um cofre de dois escopos com ana, que tem a chave de recuperação e é esta máquina,
// e bia, as duas já aceitas aqui.
type crew struct {
	*box
	list []provider.Recipient
	bia  domain.Secret
}

func (b *box) member(name string) (provider.Recipient, domain.Secret) {
	b.t.Helper()
	id, public, err := seal.NewIdentity()
	b.ok(err)
	return provider.Recipient{Name: name, Key: public}, id
}

func newCrew(t *testing.T) crew {
	t.Helper()
	c := crew{box: newBox(t)}
	bia, id := c.member("bia")
	c.bia, c.list = id, []provider.Recipient{provider.Recipient(c.to[0]), bia}
	c.to = append(c.to, seal.Recipient(bia))
	c.scope("fixture-a", c.to, seal.Item{ID: "env", Kind: kindEnv, Files: []seal.File{sealedFileOf(".env", "A="+sentinel+"\nB=2\n")}},
		seal.Item{ID: "certs", Kind: kindGlob, Files: []seal.File{sealedFileOf("certs/a.pem", "x")}})
	c.scope("fixture-b", c.to, seal.Item{ID: "chave", Kind: kindFile, Files: []seal.File{sealedFileOf("k.pem", "y")}})
	raw, err := seal.FormatRecipients(c.to)
	c.ok(err)
	c.put(c.clone()+"/recipients.toml", string(raw))
	_, err = c.person("s", "s").(*vault).recipients(t.Context(), c.clone())
	c.ok(err)
	return c
}

func sealedFileOf(path, text string) seal.File {
	return seal.File{Path: path, Mode: 0o600, Data: domain.NewSecret([]byte(text))}
}

func (b *box) scope(name string, to []seal.Recipient, items ...seal.Item) {
	b.t.Helper()
	raw, err := seal.Encrypt(name, items, to)
	b.ok(err)
	b.put(b.clone()+"/"+name+".age", string(raw))
}

// disk é cada arquivo do clone.
func (c crew) disk() map[string]string {
	c.t.Helper()
	out := map[string]string{}
	entries, err := c.ReadDir(c.clone())
	c.ok(err)
	for _, e := range entries {
		out[e.Name()] = c.text(c.clone() + "/" + e.Name())
	}
	return out
}

func (c crew) set(want []provider.Recipient) ([]provider.Pending, error) {
	v := c.person()
	owed, err := v.SetRecipients(c.t.Context(), repo, want, domain.Secret{}, domain.Secret{})
	if err != nil {
		return nil, err
	}
	return owed, v.Publish(c.t.Context(), repo, "cofre", false)
}

func (c crew) opens(id domain.Secret, scope string) bool {
	_, err := seal.Decrypt([]byte(c.text(c.clone()+"/"+scope+".age")), scope, id)
	return err == nil
}

// Quem sai não abre nenhum arquivo novo, e cada chave que podia ler sai uma vez. Quem
// entra abre todos.
func TestSetRecipients(t *testing.T) {
	c := newCrew(t)
	leo, id := c.member("leo")
	owed, err := c.set([]provider.Recipient{c.list[0], leo})
	c.ok(err)
	var ids []string
	for _, p := range owed {
		ids = append(ids, p.ID)
		if p.Member != "bia" || p.Since != "2026-12-29" {
			t.Errorf("rotação = %+v", p)
		}
	}
	if want := []string{"fixture-a/certs/certs/a.pem", "fixture-a/env/A", "fixture-a/env/B", "fixture-b/chave/k.pem"}; !slices.Equal(ids, want) {
		t.Errorf("rotações = %q", ids)
	}
	for _, scope := range []string{"fixture-a", "fixture-b"} {
		if c.opens(c.bia, scope) || !c.opens(id, scope) || !c.opens(c.id, scope) {
			t.Errorf("%s: bia %v, leo %v, ana %v", scope, c.opens(c.bia, scope), c.opens(id, scope), c.opens(c.id, scope))
		}
	}
	got, _, err := c.person().Recipients(t.Context(), repo)
	if err != nil || !slices.Equal(got, []provider.Recipient{c.list[0], leo}) {
		t.Errorf("lista = %+v, %v", got, err)
	}
	// A lista que a pessoa pediu já está aceita, e voltar e sair de novo não repete a rotação.
	_, err = c.set([]provider.Recipient{c.list[0], c.list[1]})
	c.ok(err)
	_, err = c.set(c.list[:1])
	c.ok(err)
	_, rows, err := c.person().Status(t.Context(), provider.VaultRef{Repo: repo})
	if err != nil || len(rows) != 8 { // 4 de bia e 4 de leo
		t.Errorf("%d rotações, %v", len(rows), err)
	}
}

// O que não dá para fazer inteiro não muda um byte do clone.
func TestSetRecipientsNadaMuda(t *testing.T) {
	ana := func(c crew) []provider.Recipient { return c.list[:1] }
	for name, row := range map[string]struct {
		do   func(c crew)
		want func(c crew) []provider.Recipient
		says string
	}{
		"um escopo que não abre": {func(c crew) {
			other, _ := c.member("outra")
			other.Recovery = true
			c.scope("fixture-b", []seal.Recipient{seal.Recipient(other)}, seal.Item{ID: "chave", Kind: kindFile, Files: []seal.File{sealedFileOf("k.pem", sentinel)}})
		}, ana, `escopo "fixture-b"`},
		"um escopo que é link": {func(c crew) { c.Symlink("/fora", c.clone()+"/fixture-c.age") }, ana, `escopo "fixture-c"`},
		"rotação estragada":    {func(c crew) { c.put(c.clone()+"/rotation.toml", "x") }, ana, "rotation.toml"},
		"nome repetido": {func(crew) {}, func(c crew) []provider.Recipient {
			leo, _ := c.member("bia")
			return append(slices.Clone(c.list), leo)
		}, "name repetido"},
		"chave repetida": {func(crew) {}, func(c crew) []provider.Recipient {
			return append(slices.Clone(c.list), provider.Recipient{Name: "leo", Key: c.list[1].Key})
		}, "repetid"},
		"sem recuperação":     {func(crew) {}, func(c crew) []provider.Recipient { return c.list[1:] }, "recovery"},
		"sem identidade":      {func(c crew) { c.ok(c.FS.Remove(data + "/identity.txt")) }, ana, "identity import"},
		"lista não conferida": {func(c crew) { c.ok(c.FS.Remove(data + "/vault/applied.json")) }, ana, "novo para esta máquina"},
	} {
		c := newCrew(t)
		row.do(c)
		before := c.disk()
		_, err := c.set(row.want(c))
		refused(t, err, row.says)
		if !maps.Equal(before, c.disk()) {
			t.Errorf("%s: mexeu no clone", name)
		}
	}
}

// A identidade de fora abre o cofre que a desta máquina não abre, e não fica nela.
func TestSetRecipientsOutraIdentidade(t *testing.T) {
	c := newCrew(t)
	raw, err := seal.LockIdentity(c.id, pass("senha comprida de teste"))
	c.ok(err)
	other, _ := c.member("outra")
	_, stranger := c.member("daqui")
	c.put(data+"/identity.txt", string(stranger.Reveal()))
	want := append(slices.Clone(c.list), other)
	if _, err := c.set(want); err == nil {
		t.Fatal("abriu com a identidade errada")
	}
	before := c.disk()
	if _, err := c.person().SetRecipients(t.Context(), repo, want, domain.NewSecret(raw), pass("errada")); err == nil || !maps.Equal(before, c.disk()) {
		t.Errorf("senha errada: %v", err)
	}
	_, err = c.person().SetRecipients(t.Context(), repo, want, domain.NewSecret(raw), pass("senha comprida de teste"))
	c.ok(err)
	if c.text(data+"/identity.txt") != string(stranger.Reveal()) || c.opens(stranger, "fixture-a") {
		t.Error("a identidade da máquina mudou")
	}
}

func (c crew) rotates(ids []string) error {
	_, err := c.person().Rotated(c.t.Context(), repo, ids)
	return err
}

// Um id que não existe não deixa marcar os outros.
func TestRotated(t *testing.T) {
	c := newCrew(t)
	refused(t, c.rotates([]string{"fixture-a/env/A"}), "nenhuma foi marcada")
	_, err := c.set(c.list[:1])
	c.ok(err)
	before := c.disk()
	refused(t, c.rotates([]string{"fixture-a/env/A", "fixture-a/env/X"}), "fixture-a/env/X")
	refused(t, c.rotates([]string{"fixture-a/env"}), "nenhuma foi marcada")
	if !maps.Equal(before, c.disk()) {
		t.Error("marcou alguma")
	}
	for _, step := range []struct {
		id   string
		left int
	}{{"fixture-b/chave/k.pem", 3}, {"fixture-a/env/", 1}, {"fixture-a/env/", 1}} {
		c.ok(c.rotates([]string{step.id}))
		if _, rows, err := c.person().Status(t.Context(), provider.VaultRef{Repo: repo}); err != nil || len(rows) != step.left {
			t.Errorf("%s: faltam %+v, %v", step.id, rows, err)
		}
	}
	before = c.disk()
	if marked, err := c.person().Rotated(t.Context(), repo, []string{"fixture-a/env/"}); marked || err != nil || !maps.Equal(before, c.disk()) {
		t.Errorf("já feitas: marcou %v, %v", marked, err)
	}
	if !strings.Contains(c.text(c.clone()+"/rotation.toml"), "2026-12-29") {
		t.Error("sem a data")
	}
}

// Sem clone, a lista diz que ele não existe.
func TestRecipientsSemClone(t *testing.T) {
	c := newBox(t)
	c.ok(c.FS.Remove(c.clone()))
	if _, _, err := c.person().Recipients(t.Context(), repo); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("erro = %v", err)
	}
	if _, _, err := c.person().Recipients(t.Context(), "x"); err == nil {
		t.Error("repositório ruim passou")
	}
}

// A pessoa continua na lista com outra chave: o replace não deve rotação nenhuma. Só deve a
// de quem já saiu e podia ler um arquivo que voltou (TestPropostaVelhaDepoisDoRemove).
func TestReplaceNaoCriaRotacao(t *testing.T) {
	c := newCrew(t)
	bia, _ := c.member("bia")
	owed, err := c.set([]provider.Recipient{c.list[0], bia})
	if err != nil || len(owed) != 0 || strings.Contains(c.text(c.clone()+"/rotation.toml"), "pending") {
		t.Errorf("rotações = %+v, %v", owed, err)
	}
	if c.opens(c.bia, "fixture-a") {
		t.Error("a chave velha ainda abre")
	}
}

// blind não consegue listar a pasta do clone inteira.
type blind struct{ *box }

func (b blind) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := b.box.ReadDir(name)
	return entries[:0], errors.Join(err, errors.New("pasta ilegível"))
}

func TestSetRecipientsSemListarEscopos(t *testing.T) {
	c := newCrew(t)
	before := c.disk()
	v := NewVault(host.Ports{FS: blind{c.box}, Exec: c.box, Clock: ticking{}, Prompt: testkit.NewPrompt(), Data: data, Home: home}, nil)
	_, err := v.SetRecipients(t.Context(), repo, c.list[:1], domain.Secret{}, domain.Secret{})
	refused(t, err, "pasta ilegível")
	if !maps.Equal(before, c.disk()) {
		t.Error("mudou a lista sem recifrar")
	}
}

// Quem a pessoa está tirando não é perguntado como novo; outro que apareceu, sim, e a
// resposta que faltou não o deixa aceito.
func TestNaoPerguntaPorQuemSai(t *testing.T) {
	c := newCrew(t)
	leo, _ := c.member("leo")
	c.ok(c.person().(*vault).accept(c.clone(), c.to[:1])) // o remove que se perdeu tinha aceito só ana
	_, err := c.person().SetRecipients(t.Context(), repo, c.list[:1], domain.Secret{}, domain.Secret{})
	c.ok(err)
	raw, err := seal.FormatRecipients(append(slices.Clone(c.to), seal.Recipient(leo)))
	c.ok(err)
	c.put(c.clone()+"/recipients.toml", string(raw))
	_, err = c.person().SetRecipients(t.Context(), repo, []provider.Recipient{c.list[0], leo}, domain.Secret{}, domain.Secret{})
	refused(t, err, "leo")
	if err != nil && strings.Contains(err.Error(), "bia") {
		t.Errorf("perguntou por quem sai: %v", err)
	}
	_, err = c.person().(*vault).recipients(t.Context(), c.clone())
	refused(t, err, "bia")
}
