package vault

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/seal"
)

const leftover = ".devstack-" // o começo do nome do temporário do FS real

// Apply grava os destinos do item; repetir não muda nada.
func (p applier) Apply(ctx context.Context, act domain.Action) error {
	a, err := p.parse(act.Resource)
	if err != nil {
		return err
	}
	switch act.Effect {
	case domain.EffectRead:
		return nil
	case domain.EffectCreate, domain.EffectRewrite:
		if err := p.write(ctx, a); err != nil {
			return fmt.Errorf("%s: %w", a.ref, err)
		}
		return nil
	}
	return fmt.Errorf("o provider vault não aplica o efeito %q", act.Effect)
}

// job é um destino conferido e o que ele vai ter.
type job struct {
	rel   string
	old   dest
	next  domain.Secret
	write bool // falso: o destino já está certo, e só o registro muda
	rec   record
	marks map[string]string
}

// write confere todos os destinos antes de gravar o primeiro.
func (p applier) write(ctx context.Context, a ask) error {
	src, err := p.source(a)
	if err != nil {
		return err
	}
	files, err := p.open(a, src)
	if err != nil {
		return err
	}
	b, err := p.readBook()
	if err != nil {
		return err
	}
	if err := sweep(p.rw, b.dir); err != nil {
		return err
	}
	if err := b.ensureKey(p.rw); err != nil {
		return err
	}
	var jobs []job
	var edited []string // arquivos do glob que ficam como estão
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "~/")
		j, err := p.prepare(a, b, rel, f)
		if errors.Is(err, errEdited) && a.kind == kindGlob {
			edited = append(edited, rel)
		} else if err != nil {
			return err
		}
		if j.write && !a.home {
			yes, inGit, err := p.ignored(ctx, a, rel)
			if err != nil {
				return err
			}
			if inGit && !yes {
				return fmt.Errorf("o git não ignora %s, e o segredo iria para um commit: ponha-o no .gitignore", rel)
			}
		}
		jobs = append(jobs, j)
	}
	return p.commit(ctx, a, b, src.sum, jobs, edited)
}

// refusal é uma recusa que o errors.Is reconhece.
type refusal string

func (r refusal) Error() string { return string(r) }

const errEdited refusal = "o destino foi editado à mão, e nada foi gravado nele"

// prepare calcula o destino novo. O editado volta com errEdited e as impressões
// do que o cofre pede.
func (p applier) prepare(a ask, b *book, rel string, f seal.File) (job, error) {
	j := job{rel: rel, rec: b.Targets[a.id(rel)]}
	var err error
	if j.old, err = p.read(a, rel); err != nil {
		return j, err
	}
	if j.marks, err = a.wanted(b.mac, f.Data, rel); err != nil {
		return j, err
	}
	var keep []string
	if j.old.present {
		var done bool
		if keep, done, err = j.compare(a, b.mac); done || err != nil {
			return j, err
		}
	}
	if j.next, err = a.merge(j.old, f.Data, keep); err != nil {
		return j, err
	}
	// As impressões são do que vai para o disco, que o merge pode ter escrito de
	// outra forma. As de keep são as do cofre: até a pessoa pôr o mesmo valor, o
	// destino conta como editado.
	written, err := a.marks(b.mac, j.next, rel, keysOf(j.marks))
	for k, m := range written {
		if !slices.Contains(keep, k) {
			j.marks[k] = m
		}
	}
	j.write = !j.old.exists || !bytes.Equal(j.old.data.Reveal(), j.next.Reveal())
	return j, err
}

// compare confere o destino que existe com o que foi aplicado nele. keep são as
// chaves que a pessoa pôs e o cofre passou a ter com outro valor; done diz que o
// destino nunca aplicado já é igual ao cofre.
func (j *job) compare(a ask, mac domain.Secret) (keep []string, done bool, err error) {
	have, err := a.marks(mac, j.old.data, j.rel, keysOf(j.marks))
	if err != nil {
		return nil, false, err
	}
	diff := compare(a.item, j.marks, have)
	if j.rec.Applied == nil && j.rec.Next == nil {
		if len(diff) != 0 {
			return nil, false, fmt.Errorf("%w: %s: %s", errEdited, j.rel, diffText(diff))
		}
		return nil, true, nil
	}
	base, edits, err := a.matched(mac, j.rec, j.rel, j.old.data)
	if err != nil {
		return nil, false, err
	}
	if base == nil {
		return nil, false, fmt.Errorf("%w: %s: %s", errEdited, j.rel, diffText(edits))
	}
	// O Next seguinte toma o lugar deste, que é o que está no disco.
	j.rec.Applied = base
	for _, d := range diff {
		if _, ours := base.Marks[d.Key]; !ours && have[d.Key] != "" {
			keep = append(keep, d.Key)
		}
	}
	return keep, false, nil
}

// commit grava o registro com o que vai ser aplicado, os destinos e o registro de
// novo. Uma queda em qualquer ponto deixa cada destino numa das duas versões que o
// registro conhece, e o Observe seguinte pede para terminar.
func (p applier) commit(ctx context.Context, a ask, b *book, sum string, jobs []job, edited []string) error {
	version := func(j job) version { return version{sum, strings.Join(a.except, " "), j.marks} }
	for _, j := range jobs {
		if j.write {
			next := version(j)
			j.rec.Next = &next
			b.Targets[a.id(j.rel)] = j.rec
		}
	}
	if err := b.save(p.rw); err != nil {
		return err
	}
	for _, j := range jobs {
		if j.write {
			if err := p.replace(ctx, a, j); err != nil {
				return err
			}
		}
	}
	gone := b.files(a)
	for _, j := range jobs {
		gone = slices.DeleteFunc(gone, func(rel string) bool { return rel == j.rel })
		// O editado que já tem registro fica com ele.
		if !slices.Contains(edited, j.rel) || j.rec.Applied == nil && j.rec.Next == nil {
			b.Targets[a.id(j.rel)] = j.rec.done(version(j))
		}
	}
	for _, rel := range gone { // saiu do cofre: o arquivo passa a ser da pessoa
		delete(b.Targets, a.id(rel))
	}
	return b.save(p.rw)
}

// replace confere o destino de novo, com o caminho inteiro, e só então o troca.
// O WriteFile grava num temporário 0600 da mesma pasta e renomeia.
func (p applier) replace(ctx context.Context, a ask, j job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := path.Join(a.base, j.rel)
	if err := p.rw.MkdirAll(path.Dir(name), 0o700); err != nil {
		return err
	}
	if err := sweep(p.rw, path.Dir(name)); err != nil {
		return err
	}
	now, err := p.read(a, j.rel)
	if err != nil {
		return err
	}
	if now.exists != j.old.exists || !bytes.Equal(now.data.Reveal(), j.old.data.Reveal()) {
		return fmt.Errorf("%s mudou enquanto o devstack o lia, e não foi gravado: repita", j.rel)
	}
	return p.rw.WriteFile(name, j.next.Reveal(), 0o600)
}

// sweep apaga os temporários que um processo morto deixou: têm segredo, e o
// .gitignore do projeto não os conhece. Só ele cria esse nome, com 0600.
func sweep(fsys host.FS, dir string) error {
	entries, err := fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		number, ours := strings.CutPrefix(e.Name(), leftover)
		if !ours || number == "" || strings.Trim(number, "0123456789") != "" {
			continue
		}
		name := path.Join(dir, e.Name())
		if info, err := fsys.Lstat(name); err != nil || info.Mode() != 0o600 {
			continue
		}
		if err := fsys.Remove(name); err != nil {
			return err
		}
	}
	return err
}
