package vault

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/testkit"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const (
	home     = "/home/pessoa"
	data     = home + "/.local/share/devstack"
	project  = home + "/projeto"
	project2 = home + "/projeto2"
	repo     = "https://github.com/dono/nome.git"
	sentinel = "valor-sentinela-7f3a"
)

var errDead = errors.New("o processo morreu")

// box é o host de mentira: o FS do testkit, com um git que responde ignore. dead é
// o número da mudança em que o processo morre; before roda antes de cada mudança.
type box struct {
	*testkit.FS
	t       *testing.T
	ignore  int
	n, dead int
	before  func(name string)
	edit    func(c host.Call) error         // o editor
	fake    func(argv []string) host.Result // o git do clone
	mode    fs.FileMode                     // o que o disco sem permissão dá a tudo
	names   []string                        // o que cada mudança mudou
	ahead   string                          // a linha do git status que diz o que falta enviar
	theirs  string                          // o <escopo>.age do remoto, com commit por enviar
	sent    []string                        // os blobs que o remoto já teve
	id      domain.Secret
	to      []seal.Recipient
}

func newBox(t *testing.T) *box {
	t.Helper()
	id, public, err := seal.NewIdentity()
	if err != nil {
		t.Fatal(err)
	}
	b := &box{FS: testkit.NewFS(), t: t, ahead: "# branch.ab +0 -0\n", id: id, before: func(string) {}, to: []seal.Recipient{{Name: "ana", Key: public, Recovery: true}}}
	dir, _ := vaultgit.Dir(data, repo)
	b.ok(errors.Join(b.MkdirAll(project+"/.git", 0o755), b.MkdirAll(dir, 0o700)))
	b.put(data+"/identity.txt", string(id.Reveal()))
	return b
}

func (b *box) ok(err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *box) put(name, text string) {
	b.t.Helper()
	b.ok(b.FS.WriteFile(name, []byte(text), 0o600))
}

func (b *box) text(name string) string {
	got, err := b.ReadFile(name)
	if err != nil {
		return "<" + path.Base(name) + " ausente>"
	}
	return string(got)
}

// vault põe no clone um item com os pares caminho e conteúdo.
func (b *box) vault(item, kind string, pairs ...string) {
	b.t.Helper()
	it := seal.Item{ID: item, Kind: kind}
	for i := 0; i < len(pairs); i += 2 {
		it.Files = append(it.Files, seal.File{Path: pairs[i], Mode: 0o600, Data: domain.NewSecret([]byte(pairs[i+1]))})
	}
	sealed, err := seal.Encrypt("fixture-a", []seal.Item{it}, b.to)
	b.ok(err)
	dir, _ := vaultgit.Dir(data, repo)
	b.ok(b.FS.WriteFile(dir+"/fixture-a.age", sealed, 0o600))
}

// wrote diz se name mudou depois da mudança n.
func (b *box) wrote(n int, name string) bool { return slices.Contains(b.names[n:], name) }

func (b *box) change(name string, do func() error) error {
	b.before(name)
	b.names = append(b.names, name)
	if b.n++; b.dead != 0 && b.n >= b.dead {
		return errDead
	}
	return do()
}

func (b *box) WriteFile(name string, text []byte, m fs.FileMode) error {
	if b.mode != 0 {
		m = b.mode
	}
	return b.change(name, func() error { return b.FS.WriteFile(name, text, m) })
}

func (b *box) MkdirAll(name string, m fs.FileMode) error {
	return b.change(name, func() error { return b.FS.MkdirAll(name, m) })
}

func (b *box) Remove(name string) error {
	return b.change(name, func() error { return b.FS.Remove(name) })
}

func (b *box) Run(ctx context.Context, c host.Call) (host.Result, error) {
	if b.edit != nil && c.TTY {
		return host.Result{}, b.edit(c)
	}
	if !slices.Contains(c.Argv, "check-ignore") {
		return b.git(c), ctx.Err()
	}
	return host.Result{Code: b.ignore}, nil
}

func (b *box) Observe(ctx context.Context, c host.Call) (host.Result, error) { return b.Run(ctx, c) }

func ask4(kind, dest string, more ...string) domain.Resource {
	r := domain.Resource{Kind: domain.KindVaultItem, ID: "fixture-a/item", Spec: map[string]string{
		"kind": kind, "path": dest, "repo": repo, "scope": "fixture-a",
	}}
	if strings.HasPrefix(dest, "~/") {
		r.Spec["item"] = "item"
	} else {
		r.Spec["dir"] = project
	}
	for i := 0; i < len(more); i += 2 {
		r.Spec[more[i]] = more[i+1]
	}
	return r
}

// see resume o Observe: "create", "rewrite", "ok" ou "ok, nota".
func (b *box) see(r domain.Resource) string {
	b.t.Helper()
	n := b.n
	st, err := NewObserver(host.ReadPorts{FS: b, Exec: b, Data: data, Home: home}).Observe(context.Background(), r)
	b.ok(err)
	if b.n != n {
		b.t.Error("o Observe gravou")
	}
	switch {
	case !st.Exists:
		return "create"
	case st.Spec["path"] != r.Spec["path"]:
		return "rewrite"
	case st.Spec[domain.SpecNote] != "":
		return "ok, " + st.Spec[domain.SpecNote]
	}
	return "ok"
}

func (b *box) apply(r domain.Resource) error {
	return NewApplier(host.Ports{FS: b, Exec: b, Data: data, Home: home}).Apply(
		context.Background(), domain.Action{Effect: domain.EffectCreate, Resource: r})
}

func (b *box) want(r domain.Resource, want string) {
	b.t.Helper()
	if got := b.see(r); got != want && (!strings.HasSuffix(want, "…") || !strings.HasPrefix(got, strings.TrimSuffix(want, "…"))) {
		b.t.Errorf("Observe = %q, quer %q", got, want)
	}
}

func (b *box) wantText(name, want string) {
	b.t.Helper()
	if got := b.text(name); got != want {
		b.t.Errorf("%s = %q, quer %q", name, got, want)
	}
}

func refused(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), sentinel) {
		t.Errorf("erro = %v, quer %q sem o valor", err, want)
	}
}
