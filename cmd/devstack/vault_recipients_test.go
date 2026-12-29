package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/host/real"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/provider/vault"
	"github.com/henryavila/dev-stack/internal/testkit"
)

func newPerson(t *testing.T) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// second é o segundo escopo do cofre, que o projeto não usa.
func (c captor) second(t *testing.T, to *age.HybridIdentity) {
	t.Helper()
	raw, err := sealScope(to, "fixture-b", "chave", "file", "k.pem", valueSentinel)
	if err != nil {
		t.Fatal(err)
	}
	c.git(t, c.work, "pull", "-q", "--ff-only", "origin", "main")
	putFile(t, c.work+"/fixture-b.age", string(raw))
	c.git(t, c.work, "add", "-A")
	c.git(t, c.work, "commit", "-qm", "escopo")
	c.git(t, c.work, "push", "-q", "origin", "HEAD")
}

// adds põe name na lista e recifra, com o envio.
func (c captor) adds(t *testing.T, v provider.Vault, name string, id *age.HybridIdentity) error {
	t.Helper()
	if err := v.Refresh(t.Context(), c.repo); err != nil {
		return err
	}
	list, err := v.Recipients(t.Context(), c.repo)
	if err != nil {
		return err
	}
	list = append(list, provider.Recipient{Name: name, Key: id.Recipient().String()})
	if _, err := v.SetRecipients(t.Context(), c.repo, list, domain.Secret{}, domain.Secret{}); err != nil {
		return err
	}
	return v.Publish(t.Context(), c.repo, "cofre", true)
}

// Recifrar troca todos os blobs e valor nenhum: nem a máquina que recifrou nem a outra vê
// edição, e a edição que há continua sendo só ela.
func TestRecifraNaoEEdicao(t *testing.T) {
	for _, kind := range []string{"env-file", "file", "glob", "json"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			a := newTarget(t, kind)
			a.second(t, a.id)
			a.put(t, "1")
			a.sends(t, a.key+": nova")
			b := a
			b.vaultMachine = a.other()
			if kind != "json" { // o destino do json é da home, que é uma só
				b.dir = b.ignoredProject(t, "outra-maquina", ".env\ncerts/\n")
				b.ref.Dir, b.ref.Items = b.dir, slices.Clone(a.ref.Items)
				for i, r := range b.ref.Items {
					r.Spec = maps.Clone(r.Spec)
					r.Spec["dir"] = b.dir
					b.ref.Items[i] = r
				}
			}
			putFile(t, b.data+"/identity.txt", b.id.String())
			b.applies(t)
			before := a.output(t, a.clone(t), "rev-parse", "HEAD:"+sealedFile, "HEAD:fixture-b.age")
			if err := a.adds(t, a.vault(testkit.NewPrompt()), "leo", newPerson(t)); err != nil {
				t.Fatal(err)
			}
			for i, blob := range strings.Fields(a.output(t, a.clone(t), "rev-parse", "HEAD:"+sealedFile, "HEAD:fixture-b.age")) {
				if blob == strings.Fields(before)[i] {
					t.Errorf("o arquivo %d não foi recifrado", i)
				}
			}
			for name, m := range map[string]target{"quem recifrou": a, "a outra": b} {
				m.says(t, "")
				m.applies(t)
				m.says(t, "")
				if t.Failed() {
					t.Fatal(name)
				}
			}
			b.put(t, "2")
			b.says(t, b.key+": mudou")
		})
	}
}

// A recifragem no ramo do cofre não promove nem perde a captura que espera, e ela ainda
// pode chegar.
func TestRecifraNaoMexeNaPendencia(t *testing.T) {
	for name, c := range map[string]struct {
		do   []string
		then []string
		last string
	}{
		"num commit daqui": {nil, []string{"fetch -q", "reset -q --hard origin/main"}, fateLost},
		"numa proposta": {[]string{"push -q origin HEAD:refs/heads/proposta", back},
			[]string{"push -q -f origin origin/proposta:main", "fetch -q", back}, fateArrived},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFate(t)
			f.git(c.do...)
			other := f.captor
			other.vaultMachine = f.other()
			putFile(t, other.data+"/identity.txt", f.id.String())
			if err := other.adds(t, other.vault(testkit.NewPrompt("s")), "leo", newPerson(t)); err != nil {
				t.Fatal(err)
			}
			if got := f.state(); got != fateWaits {
				t.Errorf("depois da recifragem: %s, quer %s", got, fateWaits)
			}
			f.git(c.then...)
			if got := f.state(); got != c.last {
				t.Errorf("no fim: %s, quer %s", got, c.last)
			}
		})
	}
}

// A máquina que tem uma pendência numa proposta também pode recifrar, sem mexer nela.
func TestRecifraComPropostaAberta(t *testing.T) {
	f := newFate(t)
	if err := f.adds(t, f.vault(testkit.NewPrompt()), "leo", newPerson(t)); !errors.Is(err, domain.ErrNeedsUser) {
		t.Errorf("com commit por enviar: %v", err)
	} else {
		fails(t, err, "git push", f.clone)
	}
	if f.output(t, f.clone, "status", "--porcelain") != "" || fileText(t, f.clone+"/"+sealedFile) != f.sealed {
		t.Error("recifrou por cima do que não foi enviado")
	}
	f.git("push -q origin HEAD:refs/heads/proposta", back)
	if err := f.adds(t, f.vault(testkit.NewPrompt()), "leo", newPerson(t)); err != nil {
		t.Fatal(err)
	}
	if got := f.state(); got != fateWaits {
		t.Errorf("a proposta %s, quer %s", got, fateWaits)
	}
	f.says(t, "K: nova")
}

// cutFS é o disco de um processo que morre na gravação at do clone: antes dela, ou, com
// half, deixando o temporário que o real grava antes de trocar o nome.
type cutFS struct {
	host.FS
	clone string
	at    int
	half  bool
	n     int
}

func (f *cutFS) WriteFile(name string, data []byte, mode fs.FileMode) error {
	if filepath.Dir(name) != f.clone {
		return f.FS.WriteFile(name, data, mode)
	}
	if f.n++; f.n < f.at {
		return f.FS.WriteFile(name, data, mode)
	}
	if f.half && f.n == f.at {
		_ = f.FS.WriteFile(f.clone+"/.devstack-7", data[:len(data)/2], mode)
	}
	return errDying
}

// follow roda o comando de git que a mensagem manda rodar.
func (c captor) follow(t *testing.T, err error) {
	t.Helper()
	fails(t, err, "rode git -C ")
	if err == nil {
		t.FailNow()
	}
	_, line, _ := strings.Cut(err.Error(), "rode git -C ")
	line, _, _ = strings.Cut(line, " e repita")
	dir, args, _ := strings.Cut(line, " ")
	c.git(t, strings.Trim(dir, `"`), strings.Fields(args)...)
}

// Queda em cada gravação e em cada passo do git: o comando seguinte reconhece o clone, a
// instrução dele funciona, e a repetição termina o trabalho.
func TestRecifraQueda(t *testing.T) {
	cut := func(at int, half bool) func(t *testing.T, c captor, p *host.Ports) {
		return func(t *testing.T, c captor, p *host.Ports) {
			t.Helper()
			p.FS = &cutFS{FS: p.FS, clone: c.clone(t), at: at, half: half}
		}
	}
	git := func(at string) func(*testing.T, captor, *host.Ports) {
		return func(_ *testing.T, _ captor, p *host.Ports) { p.Exec = dying{p.Exec, at} }
	}
	for name, dies := range map[string]func(*testing.T, captor, *host.Ports){
		"no primeiro .age": cut(1, true), "no segundo .age": cut(2, false), "nas rotações": cut(3, false), "na lista": cut(4, true),
		"no git add": git("add"), "no git commit": git("commit"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newTarget(t, "env-file")
			c.second(t, c.id)
			bia := newPerson(t)
			if err := c.adds(t, c.vault(testkit.NewPrompt()), "bia", bia); err != nil {
				t.Fatal(err)
			}
			ports := c.ports()
			ports.Prompt, ports.Clock = testkit.NewPrompt(), real.NewClock()
			dies(t, c.captor, &ports)
			if err := c.removes(t, vault.NewVault(ports, nil), "bia"); err == nil {
				t.Fatal("não morreu")
			}
			again := c.vault(testkit.NewPrompt())
			if err := c.removes(t, again, "bia"); !errors.Is(err, domain.ErrNeedsUser) {
				t.Errorf("a metade passou: %v", err)
			} else {
				c.follow(t, err)
			}
			if err := c.removes(t, again, "bia"); err != nil {
				t.Fatal(err)
			}
			if got := c.published(t); got != "A=1\n" {
				t.Errorf("publicado = %q", got)
			}
			_, rows, err := again.Status(t.Context(), provider.VaultRef{Repo: c.repo})
			if err != nil || len(rows) != 2 {
				t.Errorf("rotações = %+v, %v", rows, err)
			}
			c.says(t, "")
		})
	}
}

func (c captor) removes(t *testing.T, v provider.Vault, name string) error {
	t.Helper()
	if err := v.Refresh(t.Context(), c.repo); err != nil {
		return err
	}
	list, err := v.Recipients(t.Context(), c.repo)
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(list, func(r provider.Recipient) bool { return r.Name == name })
	if _, err := v.SetRecipients(t.Context(), c.repo, list, domain.Secret{}, domain.Secret{}); err != nil {
		return err
	}
	return v.Publish(t.Context(), c.repo, "cofre", true)
}

// O .age que alguém apagou do clone ficaria cifrado para a lista velha.
func TestRecifraArquivoApagado(t *testing.T) {
	c := newTarget(t, "env-file")
	c.second(t, c.id)
	c.mustRefresh(t)
	if err := os.Remove(c.clone(t) + "/fixture-b.age"); err != nil {
		t.Fatal(err)
	}
	c.follow(t, c.adds(t, c.vault(testkit.NewPrompt()), "leo", newPerson(t)))
	if err := c.adds(t, c.vault(testkit.NewPrompt()), "leo", newPerson(t)); err != nil {
		t.Error(err)
	}
}

// O remoto que andou durante a recifragem recusa o envio, e a instrução leva a outra vez.
func TestRecifraRemotoAndou(t *testing.T) {
	c := newTarget(t, "env-file")
	leo := newPerson(t)
	ports := c.ports()
	ports.Prompt, ports.Clock = testkit.NewPrompt(), real.NewClock()
	ports.Exec = racing{ports.Exec, func() { c.second(t, c.id) }}
	fails(t, c.adds(t, vault.NewVault(ports, nil), "leo", leo), "mova essa pasta", "recipients")
	if err := os.Rename(c.clone(t), c.root+"/guardado"); err != nil {
		t.Fatal(err)
	}
	// O commit que ficou na pasta guardada já tinha posto leo entre as aceitas.
	var text []string
	if err := c.adds(t, c.vault(asked{testkit.NewPrompt("s"), &text}), "leo", leo); err != nil || len(text) != 1 || !strings.Contains(text[0], "leo") {
		t.Fatalf("%v, perguntas %q", err, text)
	}
	c.says(t, "")
}

// racing é outra pessoa que envia logo antes do nosso push.
type racing struct {
	host.Exec
	first func()
}

func (r racing) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if slices.Contains(c.Argv, "push") {
		r.first()
	}
	return r.Exec.Run(ctx, c)
}
