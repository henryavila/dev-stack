package vault

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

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
		if _, err := p.write(ctx, a); err != nil {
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
	rec   vaultdisk.Record
	marks map[string]string
	keep  map[string]string  // as de marks em que fica o valor da pessoa
	edits []vaultdisk.Change // o que a pessoa mudou; com force, vai ser trocado
}

// write confere todos os destinos antes de gravar o primeiro, e devolve o que a
// pessoa editou neles.
func (p applier) write(ctx context.Context, a ask) ([]vaultdisk.Change, error) {
	// Antes de qualquer recusa: o temporário de um processo morto tem segredo.
	if err := vaultdisk.Sweep(p.rw, a.base, path.Dir(a.rel)); err != nil {
		return nil, err
	}
	src, files, b, err := p.load(a)
	if err != nil {
		return nil, err
	}
	var jobs []job
	var edits []vaultdisk.Change
	var edited []string // arquivos do glob que ficam como estão
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "~/")
		j, err := p.prepare(a, b, rel, f)
		edits = append(edits, j.edits...)
		if errors.Is(err, errEdited) && a.kind == kindGlob {
			edited = append(edited, rel)
		} else if err != nil {
			return edits, err
		}
		if j.write {
			if err := p.ignored(ctx, a, rel); err != nil {
				return edits, err
			}
		}
		jobs = append(jobs, j)
	}
	if err := p.backup(a, jobs); err != nil {
		return edits, fmt.Errorf("nada foi gravado: a cópia do que você editou falhou: %w", err)
	}
	return edits, p.commit(ctx, a, b, src.Sum, jobs, edited)
}

// load abre o item e o registro, com a chave das impressões pronta.
func (p applier) load(a ask) (vaultgit.Source, []seal.File, *book, error) {
	src, err := p.source(a)
	if err != nil {
		return src, nil, nil, err
	}
	files, err := p.open(a, src)
	if err != nil {
		return src, nil, nil, err
	}
	b, err := p.readBook()
	if err == nil {
		err = cmp.Or(vaultdisk.Sweep(p.rw, b.dir, "."), b.ensureKey(p.rw))
	}
	return src, files, b, err
}

// backup copia o que a pessoa editou e o force vai trocar, antes da primeira
// gravação. Nunca grava por cima de outra cópia.
func (p applier) backup(a ask, jobs []job) error {
	jobs = slices.DeleteFunc(slices.Clone(jobs), func(j job) bool { return !a.force || !j.write || len(j.edits) == 0 })
	if len(jobs) == 0 {
		return nil
	}
	folder := path.Join(p.data, "vault", "backup")
	if err := vaultdisk.Sweep(p.rw, p.data, "vault/backup"); err != nil {
		return err
	}
	stamp := path.Join(folder, p.clock.Now().Format("20060102-150405")+"-"+a.item)
	name := stamp
	for n := 2; ; n++ {
		if _, err := p.fs.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return err
		}
		name = fmt.Sprintf("%s-%d", stamp, n)
	}
	for _, j := range jobs {
		file := name
		if a.kind == kindGlob { // são vários arquivos: a cópia é uma pasta
			file = path.Join(name, path.Base(j.rel))
		}
		if err := errors.Join(p.rw.MkdirAll(path.Dir(file), 0o700), p.rw.WriteFile(file, j.old.data.Reveal(), 0o600)); err != nil {
			return err
		}
	}
	return nil
}

const errEdited vaultdisk.Refusal = "o destino foi editado à mão, e nada foi gravado nele"

// prepare calcula o destino novo. O editado volta com errEdited e as impressões
// do que o cofre pede.
func (p applier) prepare(a ask, b *book, rel string, f seal.File) (job, error) {
	j := job{rel: rel, rec: b.Targets[a.id(rel)]}
	var err error
	if j.old, err = p.read(a, rel); err != nil {
		return j, err
	}
	if j.marks, err = a.kept(b.mac, f.Data, rel); err != nil {
		return j, err
	}
	var keep []string
	if j.old.present {
		var done bool
		keep, done, err = j.compare(a, b.mac)
		if a.force && (err == nil || errors.Is(err, errEdited)) {
			keep, err = nil, nil
		}
		if done { // só a permissão pode faltar
			j.next, j.write = j.old.data, j.old.open
		}
		if done || err != nil {
			return j, err
		}
	}
	if j.next, err = a.merge(j.old, f.Data, keep); err != nil {
		return j, err
	}
	// As impressões são do que vai para o disco, que o merge pode ter escrito de
	// outra forma. As de keep ficam com as do cofre, à parte: até a pessoa pôr o mesmo
	// valor, o destino conta como editado, e a captura não as dá por aplicadas.
	written, err := a.marks(b.mac, j.next, rel, keysOf(j.marks))
	j.keep = map[string]string{}
	for k, m := range written {
		if slices.Contains(keep, k) {
			j.keep[k] = j.marks[k]
			delete(j.marks, k)
			continue
		}
		j.marks[k] = m
	}
	j.write = !j.old.exists || j.old.open || !bytes.Equal(j.old.data.Reveal(), j.next.Reveal())
	return j, err
}

// compare confere o destino que existe com o que foi aplicado nele. keep são as
// chaves que a pessoa pôs e o cofre passou a ter com outro valor; done diz que o
// destino já é igual ao cofre.
func (j *job) compare(a ask, mac domain.Secret) (keep []string, done bool, err error) {
	have, err := a.marks(mac, j.old.data, j.rel, keysOf(j.marks))
	if err != nil {
		return nil, false, err
	}
	diff := vaultdisk.Compare(j.marks, have)
	if len(diff) == 0 { // já é igual ao cofre, também o que a pessoa editou até ficar
		return nil, true, nil
	}
	base, edits, err := a.matched(mac, j.rec, j.rel, j.old.data)
	if err != nil {
		return nil, false, err
	}
	if !j.rec.Known() {
		edits = diff
	}
	if base == nil {
		j.edits = edits
		return nil, false, j.edited()
	}
	// O Next seguinte toma o lugar deste, que é o que está no disco.
	j.rec.Applied = base
	for _, d := range diff {
		if _, ours := base.Marks[d.Key]; !ours && have[d.Key] != "" {
			keep, j.edits = append(keep, d.Key), append(j.edits, d)
		}
	}
	if a.kind != kindEnv && len(keep) != 0 { // o destino inteiro é da pessoa
		return nil, false, j.edited()
	}
	return keep, false, nil
}

func (j *job) edited() error {
	return fmt.Errorf("%w: %s: %s", errEdited, j.rel, vaultdisk.Text(j.edits))
}

// version é o que o registro guarda de j. No editado que nunca foi aplicado aqui, nada
// foi gravado: o que o cofre tem é só para comparar.
func (j *job) version(a ask, sum string, edited bool) vaultdisk.Version {
	v := vaultdisk.Version{From: a.from(), Sealed: sum, Except: strings.Join(a.except, " "), Marks: j.marks, Keep: j.keep}
	if edited {
		v.Marks, v.Keep = map[string]string{}, j.marks
	}
	return v
}

// commit grava o registro com o que vai ser aplicado, os destinos e o registro de
// novo. Uma queda em qualquer ponto deixa cada destino numa das duas versões que o
// registro conhece, e o Observe seguinte pede para terminar.
func (p applier) commit(ctx context.Context, a ask, b *book, sum string, jobs []job, edited []string) error {
	for _, j := range jobs {
		if j.write {
			next := j.version(a, sum, false)
			j.rec.Next = &next
			b.Targets[a.id(j.rel)] = j.rec
		}
	}
	if err := b.Save(p.rw); err != nil {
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
		mine := slices.Contains(edited, j.rel)
		if mine && j.rec.Known() { // fica com o registro dele e com o cofre que já foi visto
			j.rec.Seen = sum
			b.Targets[a.id(j.rel)] = j.rec
			continue
		}
		b.Targets[a.id(j.rel)] = j.rec.Done(j.version(a, sum, mine))
	}
	for _, rel := range gone { // saiu do cofre: o arquivo passa a ser da pessoa
		b.Targets[a.id(rel)] = b.Targets[a.id(rel)].Left()
	}
	return b.Save(p.rw)
}

// replace confere o destino de novo, com o caminho inteiro, e só então o troca.
// O WriteFile grava num temporário 0600 da mesma pasta e renomeia.
func (p applier) replace(ctx context.Context, a ask, j job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := vaultdisk.Walk(p.fs, a.base, path.Dir(j.rel), true)
	if err == nil {
		err = p.rw.MkdirAll(path.Dir(path.Join(a.base, j.rel)), 0o700)
	}
	if err != nil {
		return err
	}
	now, err := p.read(a, j.rel)
	if err != nil {
		return err
	}
	if now.exists != j.old.exists || !bytes.Equal(now.data.Reveal(), j.old.data.Reveal()) {
		return fmt.Errorf("%s mudou enquanto o devstack o lia, e não foi gravado: repita", j.rel)
	}
	return p.rw.WriteFile(path.Join(a.base, j.rel), j.next.Reveal(), 0o600)
}
