package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// Capture junta, em três vias, os destinos, o cofre e o que foi aplicado aqui.
func (v *vault) Capture(ctx context.Context, ref provider.VaultRef) (provider.Draft, []provider.VaultDiff, error) {
	v.items, v.wrote = ref.Items, nil
	d, err := v.gather(ctx, ref)
	if err != nil {
		return nil, nil, err
	}
	var diff []provider.VaultDiff
	if ref.Dir != "" { // o edit ainda não mudou nada, e é o conserto do que o cofre tem de ruim
		diff, err = d.diff()
	}
	if err == nil && len(diff) == 0 {
		err = v.adopt(ctx) // o cofre daqui é o do remoto: o gather conferiu
	}
	if err == nil {
		err = d.spread()
	}
	if err != nil {
		return nil, nil, errors.Join(err, d.Discard())
	}
	return d, append(diff, d.left()...), nil
}

func (v *vault) gather(ctx context.Context, ref provider.VaultRef) (*draft, error) {
	clone, err := vaultgit.Dir(v.data, ref.Repo)
	if err != nil {
		return nil, err
	}
	d := &draft{v: v, clone: clone, vault: ask{repo: ref.Repo, scope: ref.Scope}}
	if d.first, err = v.git.Ready(ctx, clone, ref.Scope+".age", recipientsFile); err != nil {
		return nil, err
	}
	if d.src, err = v.source(d.vault); err == nil && !d.src.None {
		d.items, err = v.unlock(ref.Scope, d.src)
	}
	if err != nil {
		return nil, err
	}
	b, err := v.readBook()
	if err != nil {
		return nil, err
	}
	for _, r := range ref.Items {
		p := part{mac: b.mac}
		if p.ask, err = v.parse(r); err == nil {
			err = d.renamed(p, b, ref.Items)
		}
		if err == nil {
			err = d.fill(ctx, &p, b, ref.Dir != "")
		}
		if err == nil && len(p.gone) != 0 && v.prompt.Interactive() {
			var yes bool
			yes, err = v.prompt.Confirm(ctx, fmt.Sprintf("%s: %s: outra pessoa tirou do cofre o que ainda está aqui. Pôr de volta no cofre?",
				p.item, strings.Join(p.gone, ", ")))
			if err == nil && yes {
				p = part{ask: p.ask, mac: b.mac, back: true}
				err = d.fill(ctx, &p, b, true)
			}
		}
		if err != nil {
			return nil, err
		}
		d.parts = append(d.parts, p)
	}
	return d, nil
}

// renamed recusa o destino que esta máquina aplicou com outro nome, que o cofre ainda
// tem: a captura faria um segundo item, e o valor de um deles ficaria velho.
func (d *draft) renamed(p part, b *book, all []domain.Resource) error {
	for _, rel := range b.files(p.ask) {
		rec := b.Targets[p.id(rel)].In(p.from)
		for _, was := range []*vaultdisk.Version{rec.Applied, rec.Next} {
			if was == nil || was.Item == p.item || slices.ContainsFunc(all, func(r domain.Resource) bool {
				other, err := d.v.parse(r)
				return err == nil && other.item == was.Item
			}) || !slices.ContainsFunc(d.items, func(it seal.Item) bool { return it.ID == was.Item && p.declared(it) == nil }) {
				continue
			}
			return fmt.Errorf("%s: esta máquina aplicou este destino com o nome %q, que o cofre tem e o devstack.toml não declara: volte a esse nome no devstack.toml", p.ref, was.Item)
		}
	}
	return nil
}

// fill põe em p o que o cofre tem do item e o que vai ter; sem look, os dois são
// iguais.
func (d *draft) fill(ctx context.Context, p *part, b *book, look bool) error {
	if i := slices.IndexFunc(d.items, func(it seal.Item) bool { return it.ID == p.item }); i >= 0 {
		p.old = d.items[i].Files
		if err := p.declared(d.items[i]); err != nil {
			return fmt.Errorf("%w: para trocar o tipo ou o caminho, dê outro nome ao item", err)
		}
	}
	p.now, p.doubt = p.old, map[string]string{}
	if look {
		if err := d.v.collect(ctx, p, b); err != nil {
			return fmt.Errorf("%s: %w", p.ref, err)
		}
	}
	// escolha do executor: o seal não guarda um caminho duas vezes, e o erro dele viria
	// depois do editor, sem dizer o que fazer.
	for _, it := range d.items {
		for _, f := range it.Files {
			if it.ID != p.item && p.kind != kindJSON && slices.ContainsFunc(p.now, func(n seal.File) bool { return n.Path == f.Path }) {
				return fmt.Errorf("%s: o escopo %q já tem %q no item %q: se é outro projeto, ponha outro scope no [vault] do devstack.toml", p.ref, p.scope, f.Path, it.ID)
			}
		}
	}
	if len(p.now) == 0 && len(p.gone) == 0 {
		return fmt.Errorf("o item %q não está no cofre nem no destino: crie %q e rode devstack vault capture, ou tire-o do devstack.toml",
			p.item, p.path())
	}
	return nil
}

// collect lê os destinos do item.
func (v *vault) collect(ctx context.Context, p *part, b *book) error {
	here, err := observer{v.reader}.onDisk(p.ask)
	if err != nil {
		return err
	}
	kept := map[string]*domain.Secret{}
	for _, rel := range here {
		kept[rel] = nil
	}
	for i, f := range p.old {
		kept[strings.TrimPrefix(f.Path, "~/")] = &p.old[i].Data
	}
	p.now, p.here = nil, map[string]string{}
	for _, rel := range slices.Sorted(maps.Keys(kept)) {
		now, err := v.read(p.ask, rel)
		if err == nil && now.present {
			err = v.ignored(ctx, p.ask, rel)
		}
		if err != nil {
			return err
		}
		data, err := kept[rel], error(nil)
		if now.present {
			data, err = p.pick(b, rel, now, data)
		} else if data != nil && len(here) != 0 {
			data, err = p.missing(b, rel, data)
		}
		if err != nil {
			return err
		}
		if data != nil {
			p.now = append(p.now, seal.File{Path: path.Join(path.Dir(p.path()), path.Base(rel)), Mode: 0o600, Data: *data})
		}
	}
	if len(p.now) == 0 { // um item não fica sem arquivo nenhum
		p.now = p.old
	}
	return nil
}

// pick escolhe, para um arquivo, entre o destino e o cofre, que é nil quando não o
// tem. Vale o que a pessoa mudou desde o que foi aplicado aqui; o resto é do cofre,
// que outra pessoa pode ter mudado. A chave que os dois mudaram é erro, e a que esta
// máquina não aplicou vai para o doubt, que o settle confirma.
func (p *part) pick(b *book, rel string, now dest, kept *domain.Secret) (*domain.Secret, error) {
	full := p.ask
	full.except = nil
	mine, want, err := now.data, map[string]string{}, error(nil)
	if p.kind == kindJSON {
		if mine, _, err = seal.SubtreeJSON(mine, p.key); err != nil {
			return nil, err
		}
	}
	have, err := full.wanted(b.mac, mine, rel)
	if err == nil && kept != nil {
		want, err = full.kept(b.mac, *kept, rel)
	}
	if err != nil {
		return nil, err
	}
	rec := b.Targets[p.id(rel)].In(p.from)
	c := rec.Choose(have, want, p.except)
	maps.Copy(p.here, have)
	if p.back { // a pessoa já respondeu que volta
		c.Gone = nil
	}
	if len(c.Clash) != 0 {
		return nil, fmt.Errorf("%s mudou aqui e também no cofre: rode devstack vault edit para pôr o valor certo no cofre, "+
			"ou devstack vault apply --force para ficar com o de lá", strings.Join(c.Clash, ", "))
	}
	p.gone = append(p.gone, c.Gone...)
	p.unsure(rec, c.Doubt, want)
	p.note(c.Back, removed)
	if len(have) == 0 {
		p.note(c.Out, "o destino ficou vazio, e a chave sairia do cofre")
	}
	switch {
	case p.kind == kindEnv:
		return full.join(mine, kept, c)
	case len(c.Theirs)+len(c.Gone) != 0:
		return kept, nil
	}
	return &mine, nil
}

// removed é a dúvida que o apply --force não resolve: o cofre não tem o que gravar.
const removed = "foi retirada do cofre, e o valor daqui é outro"

func (p *part) note(keys []string, why string) {
	for _, k := range keys {
		p.doubt[k] = why
	}
}

// unsure são as dúvidas em que o cofre tem outro valor.
func (p *part) unsure(rec vaultdisk.Record, keys []string, want map[string]string) {
	for _, k := range keys {
		p.doubt[k] = "o cofre já tem outro valor, e não é certo que esta máquina o tenha aplicado"
		if rec.Had(k, want[k]) {
			p.doubt[k] = "mudou depois que esta máquina aplicou o valor do cofre"
		}
	}
}

// join é o .env que vai para o cofre: o daqui, com as chaves que são de lá. Com
// chave que não pode voltar, parte do texto do cofre, que não a tem.
func (a ask) join(mine domain.Secret, kept *domain.Secret, c vaultdisk.Choice) (*domain.Secret, error) {
	if len(c.Theirs)+len(c.Gone) == 0 {
		return &mine, nil
	}
	var theirs seal.Env
	if kept != nil {
		var err error
		if theirs, err = inert(*kept); err != nil {
			return nil, err
		}
	}
	ours, err := seal.ParseEnv(mine)
	if err != nil {
		return nil, err
	}
	if len(c.Gone) == 0 {
		ours, err = seal.MergeEnv(ours, theirs, slices.DeleteFunc(theirs.Keys(), func(k string) bool { return slices.Contains(c.Theirs, k) }))
	} else {
		if len(c.Out) != 0 { // escolha do executor: aqui o cofre perde os comentários
			theirs, err = seal.MergeEnv(seal.Env{}, theirs, c.Out)
		}
		if err == nil {
			ours, err = seal.MergeEnv(theirs, ours, slices.Concat(c.Theirs, c.Gone))
		}
	}
	if err != nil || len(ours.Keys()) == 0 && kept == nil {
		return nil, err
	}
	out := ours.Bytes()
	return &out, nil
}

// missing é o destino ausente de um item que tem outros: num glob, a pessoa apagou o
// que tinha sido aplicado. Nos outros tipos, nada sai do cofre.
func (p *part) missing(b *book, rel string, kept *domain.Secret) (*domain.Secret, error) {
	want, err := p.kept(b.mac, *kept, rel)
	if err != nil {
		return kept, err
	}
	rec := b.Targets[p.id(rel)].In(p.from)
	c := rec.Choose(nil, want, nil)
	p.unsure(rec, c.Doubt, want)
	if len(c.Out)+len(c.Doubt) == 0 {
		return kept, nil
	}
	return nil, nil
}

// adopt anota no registro o que o destino tem igual ao cofre daqui. Antes do push, só
// como visto: descartado o commit local, a edição da pessoa pareceria versão velha.
func (v *vault) adopt(ctx context.Context) error {
	for _, r := range v.items {
		a, err := v.parse(r)
		if err != nil {
			return err
		}
		src, files, b, err := v.load(a)
		if src.None || errors.Is(err, errNoItem) {
			continue // tudo o que há no destino foi retirado do cofre
		}
		if err != nil {
			return err
		}
		sent, err := vaultgit.Sent(ctx, v.run, src.Dir, a.scope+".age")
		if err != nil {
			return err
		}
		left := b.files(a)
		for _, f := range files {
			rel := strings.TrimPrefix(f.Path, "~/")
			left = slices.DeleteFunc(left, func(name string) bool { return name == rel })
			j, err := v.prepare(a, b, rel, f)
			if (err == nil || errors.Is(err, errEdited)) && j.old.present {
				b.Targets[a.id(rel)] = b.Targets[a.id(rel)].Learn(a.version(src.Sum), j.was, j.want, sent)
			}
		}
		for _, rel := range left {
			b.Targets[a.id(rel)] = b.Targets[a.id(rel)].Left(a.from)
		}
		if err := b.Save(v.rw); err != nil {
			return err
		}
	}
	return nil
}

// Apply grava os destinos de um item, ou de todos.
func (v *vault) Apply(ctx context.Context, ref provider.VaultRef, item string, force bool) ([]provider.VaultDiff, error) {
	var out []provider.VaultDiff
	for _, r := range ref.Items {
		a, err := v.parse(r)
		if err != nil {
			return out, err
		}
		if item != "" && a.item != item {
			continue
		}
		a.force = force
		edits, err := v.write(ctx, a)
		out = append(out, a.diffs(edits)...)
		if err != nil && !errors.Is(err, errEdited) {
			return out, fmt.Errorf("%s: %w", a.ref, err)
		}
	}
	return out, nil
}

// Status não atualiza o clone nem grava nada. As rotações são do repositório, e só
// saem sem item nenhum: a lista ilegível não esconde o estado dos itens.
func (v *vault) Status(_ context.Context, ref provider.VaultRef) ([]provider.VaultDiff, []provider.Pending, error) {
	if len(ref.Items) == 0 {
		clone, err := vaultgit.Dir(v.data, ref.Repo)
		if err != nil {
			return nil, nil, err
		}
		pending, err := v.pending(path.Join(clone, "rotation.toml"))
		return nil, pending, err
	}
	var out []provider.VaultDiff
	for _, r := range ref.Items {
		a, err := v.parse(r)
		if err != nil {
			return nil, nil, err
		}
		got, err := observer{v.reader}.see(a)
		out = append(out, a.diffs(got.edits)...)
		if err := errors.Join(err, got.unsure); err != nil {
			return out, nil, fmt.Errorf("%s: %w", a.ref, err)
		}
	}
	return out, nil, nil
}

// pending são as rotações por fazer do repositório inteiro.
func (v *vault) pending(name string) ([]provider.Pending, error) {
	raw, err := vaultgit.File(v.fs, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	list, err := seal.ParseRotation(raw)
	if err != nil {
		return nil, err
	}
	var out []provider.Pending
	for _, p := range list {
		if p.Rotated == "" {
			out = append(out, provider.Pending{ID: p.ID, Member: p.Member, Since: p.Since})
		}
	}
	return out, nil
}
