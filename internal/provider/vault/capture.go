package vault

import (
	"cmp"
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
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// Capture junta, em três vias, os destinos, o cofre e o que foi aplicado aqui.
func (v *vault) Capture(ctx context.Context, ref provider.VaultRef) (provider.Draft, []provider.VaultDiff, error) {
	v.items, v.wrote = ref.Items, nil
	d, err := v.gather(ctx, ref)
	if err != nil {
		return nil, nil, err
	}
	diff, err := d.diff()
	if err == nil && len(diff) == 0 {
		err = v.adopt() // o cofre daqui é o do remoto: o gather conferiu
	}
	if err == nil {
		err = d.spread()
	}
	if err != nil {
		return nil, nil, errors.Join(err, d.Discard())
	}
	return d, diff, nil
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
		p := part{}
		if p.ask, err = v.parse(r); err == nil {
			err = d.fill(ctx, &p, b, ref.Dir != "")
		}
		if err != nil {
			return nil, err
		}
		d.parts = append(d.parts, p)
	}
	return d, nil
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
	p.now = p.old
	if look {
		if err := d.v.collect(ctx, p, b); err != nil {
			return fmt.Errorf("%s: %w", p.ref, err)
		}
	}
	if len(p.now) == 0 {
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
	p.now = nil
	for _, rel := range slices.Sorted(maps.Keys(kept)) {
		now, err := v.read(p.ask, rel)
		if err == nil && now.present {
			err = v.ignored(ctx, p.ask, rel)
		}
		if err != nil {
			return err
		}
		rec := b.Targets[p.id(rel)]
		if now.present && kept[rel] != nil && rec.Applied == nil && rec.Next == nil {
			p.fresh = append(p.fresh, rel)
		}
		data, err := p.pick(b, rel, now, kept[rel], len(here) != 0)
		if err != nil {
			return err
		}
		if data != nil {
			p.now = append(p.now, seal.File{Path: path.Join(path.Dir(p.path()), path.Base(rel)), Mode: 0o600, Data: *data})
		}
	}
	return nil
}

// pick escolhe, para um arquivo, entre o destino e o cofre, que é nil quando não o
// tem. Vale o que a pessoa mudou desde o que foi aplicado aqui; o resto é do cofre,
// que outra pessoa pode ter mudado. A chave que os dois mudaram é erro.
func (a ask) pick(b *book, rel string, now dest, kept *domain.Secret, others bool) (*domain.Secret, error) {
	rec := b.Targets[a.id(rel)]
	if !now.present {
		return a.missing(b, rel, rec, kept, others)
	}
	mine, err := now.data, error(nil)
	if a.kind == kindJSON {
		mine, _, err = seal.SubtreeJSON(mine, a.key)
	}
	if err != nil {
		return nil, err
	}
	have, err := a.wanted(b.mac, mine, rel)
	if err != nil || kept == nil {
		return &mine, err
	}
	want, err := a.wanted(b.mac, *kept, rel)
	if err != nil {
		return nil, err
	}
	base, _, err := a.matched(b.mac, rec, rel, now.data)
	if err != nil {
		return nil, err
	}
	theirs, clash := split(have, want, cmp.Or(base, rec.Applied, rec.Next))
	switch {
	case len(clash) != 0:
		return nil, fmt.Errorf("%s mudou aqui e também no cofre: rode devstack vault edit para pôr o valor certo no cofre, "+
			"ou devstack vault apply --force para ficar com o de lá", strings.Join(clash, ", "))
	case a.kind == kindEnv && len(theirs)+len(a.except) != 0:
		// A chave que outro dono escreve aqui não é notícia para o cofre: vale a de lá.
		a.except = nil
		mine, err = a.merge(now, *kept, slices.DeleteFunc(keysOf(want), func(k string) bool { return slices.Contains(theirs, k) }))
		return &mine, err
	case len(theirs) != 0:
		return kept, nil
	}
	return &mine, nil
}

// missing é o destino ausente. Não tira nada do cofre, salvo num glob em que os
// outros ficaram: ali a pessoa apagou o que tinha sido aplicado.
func (a ask) missing(b *book, rel string, rec record, kept *domain.Secret, others bool) (*domain.Secret, error) {
	if kept == nil || a.kind != kindGlob || !others || rec.Applied == nil {
		return kept, nil
	}
	want, err := a.wanted(b.mac, *kept, rel)
	if err != nil || len(compare(a.item, rec.Applied.Marks, want)) != 0 {
		return kept, err
	}
	return nil, nil
}

// split diz, das chaves do cofre, quais a pessoa não tocou e quais os dois mudaram.
// Sem base vale o destino, menos no que ele não tem; quem confirma é o settle.
func split(have, want map[string]string, base *version) (theirs, clash []string) {
	var was map[string]string
	if base != nil {
		was = base.Marks
	}
	for _, k := range slices.Sorted(maps.Keys(want)) {
		switch {
		case have[k] == want[k]:
		case have[k] == was[k]:
			theirs = append(theirs, k)
		case base != nil && want[k] != was[k]:
			clash = append(clash, k)
		}
	}
	return theirs, clash
}

// adopt registra como aplicado o destino igual ao cofre publicado. Antes do push não
// vale: descartado o commit local, a edição da pessoa pareceria versão velha.
func (v *vault) adopt() error {
	for _, r := range v.items {
		a, err := v.parse(r)
		if err != nil {
			return err
		}
		src, files, b, err := v.load(a)
		if err != nil {
			return err
		}
		gone := b.files(a)
		for _, f := range files {
			rel := strings.TrimPrefix(f.Path, "~/")
			gone = slices.DeleteFunc(gone, func(name string) bool { return name == rel })
			j, err := v.prepare(a, b, rel, f)
			if err == nil && j.old.present && !j.write {
				b.Targets[a.id(rel)] = j.rec.done(version{src.Sum, strings.Join(a.except, " "), j.marks})
			}
		}
		for _, rel := range gone {
			delete(b.Targets, a.id(rel))
		}
		if err := b.save(v.rw); err != nil {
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
		out = append(out, edits...)
		if err != nil && !errors.Is(err, errEdited) {
			return out, fmt.Errorf("%s: %w", a.ref, err)
		}
	}
	return out, nil
}

// Status não atualiza o clone nem grava nada.
func (v *vault) Status(_ context.Context, ref provider.VaultRef) ([]provider.VaultDiff, []provider.Pending, error) {
	clone, err := vaultgit.Dir(v.data, ref.Repo)
	if err != nil {
		return nil, nil, err
	}
	pending, err := v.pending(path.Join(clone, "rotation.toml"))
	if err != nil {
		return nil, nil, err
	}
	var out []provider.VaultDiff
	for _, r := range ref.Items {
		a, err := v.parse(r)
		if err != nil {
			return nil, pending, err
		}
		got, err := observer{v.reader}.see(a)
		out = append(out, got.edits...)
		if err := errors.Join(err, got.unsure); err != nil {
			return out, pending, fmt.Errorf("%s: %w", a.ref, err)
		}
	}
	return out, pending, nil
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
