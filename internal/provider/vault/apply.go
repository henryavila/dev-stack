package vault

import (
	"bytes"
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
	// As impressões do que o cofre pede, do destino como estava e de como fica.
	want, was, have map[string]string
	held            bool               // o destino inteiro é da pessoa, e o registro já sabia
	edits           []vaultdisk.Change // o que a pessoa mudou; com force, vai ser trocado
}

// write confere todos os destinos antes de gravar o primeiro, e devolve o que a
// pessoa editou neles.
func (p applier) write(ctx context.Context, a ask) ([]vaultdisk.Change, error) {
	// Antes de qualquer recusa: o temporário de um processo morto tem segredo.
	if err := vaultdisk.Sweep(p.rw, a.base, path.Dir(a.rel)); err != nil {
		return nil, err
	}
	src, err := p.source(a)
	if err != nil {
		return nil, err
	}
	files, b, err := p.load(ctx, a, src)
	if err != nil {
		return nil, err
	}
	var jobs []job
	var edits []vaultdisk.Change
	var edited []string // arquivos que ficam como estão
	var refused error
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "~/")
		j, err := p.prepare(a, b, rel, f)
		edits = append(edits, j.edits...)
		if errors.Is(err, errEdited) && a.kind != kindEnv {
			edited = append(edited, rel)
			if a.kind != kindGlob && !j.held {
				refused = err
			}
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
	return edits, cmp.Or(p.commit(ctx, a, b, src, jobs, edited), refused)
}

// load abre o item e o registro, com a chave das impressões pronta.
func (p applier) load(ctx context.Context, a ask, src vaultgit.Source) ([]seal.File, *book, error) {
	files, err := p.open(a, src)
	if err != nil {
		return nil, nil, err
	}
	b, err := p.readBook()
	if err == nil {
		err = cmp.Or(vaultdisk.Sweep(p.rw, b.dir, "."), b.ensureKey(p.rw))
	}
	if err == nil {
		b.sealed = src.Sum
		b.blob, err = vaultgit.Unsent(ctx, p.run, src, a.scope+".age")
	}
	return files, b, err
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
	j := job{rel: rel, rec: b.at(a, rel)}
	var err error
	if j.old, err = p.read(a, rel); err != nil {
		return j, err
	}
	if j.want, err = a.kept(b.mac, f.Data, rel); err != nil {
		return j, err
	}
	var keep []string
	if j.old.present {
		if j.was, err = a.marks(b.mac, j.old.data, rel, append(j.rec.Keys(), keysOf(j.want)...)); err != nil {
			return j, err
		}
		j.have = j.was
		var done bool
		keep, done, err = j.compare(a)
		if a.force && (err == nil || errors.Is(err, errEdited)) {
			keep, err = nil, nil
		}
		if done { // só a permissão pode faltar
			j.next, j.write = j.old.data, j.old.open(j.rec)
		}
		if done || err != nil {
			return j, err
		}
	}
	if j.next, err = a.merge(j.old, f.Data, keep); err != nil {
		return j, err
	}
	// As impressões são do que vai para o disco, que o merge pode ter escrito de outra
	// forma. As de keep ficam com as do cofre: até a pessoa pôr o mesmo valor, o destino
	// conta como editado, e a captura não as dá por aplicadas.
	j.have, err = a.marks(b.mac, j.next, rel, keysOf(j.want))
	for k, m := range j.have {
		if !slices.Contains(keep, k) {
			j.want[k] = m
		}
	}
	j.write = !j.old.exists || j.old.open(j.rec) || !bytes.Equal(j.old.data.Reveal(), j.next.Reveal())
	return j, err
}

// compare confere o destino que existe com o que foi aplicado nele. keep são as
// chaves que a pessoa pôs e o cofre passou a ter com outro valor; done diz que o
// destino já é igual ao cofre.
func (j *job) compare(a ask) (keep []string, done bool, err error) {
	have := maps.Clone(j.was)
	maps.DeleteFunc(have, func(k, _ string) bool { return j.want[k] == "" })
	diff := vaultdisk.Compare(j.want, have)
	if len(diff) == 0 { // já é igual ao cofre, também o que a pessoa editou até ficar
		return nil, true, nil
	}
	// A chave que saiu do cofre é da pessoa: apagá-la não é editar o destino.
	j.rec = j.rec.Retire(a.from, j.want)
	base, edits := j.rec.Match(j.was, a.except)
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
		if have[d.Key] != "" && base.Marks[d.Key] != have[d.Key] {
			keep, j.edits = append(keep, d.Key), append(j.edits, d)
		}
	}
	if a.kind != kindEnv && len(keep) != 0 { // o destino inteiro é da pessoa
		j.held = true
		return nil, false, j.edited()
	}
	return keep, false, nil
}

func (j *job) edited() error {
	return fmt.Errorf("%w: %s: %s", errEdited, j.rel, vaultdisk.Text(j.edits))
}

// version é a do cofre daqui, ainda sem as impressões.
func (a ask) version(sum string) vaultdisk.Version {
	return vaultdisk.Version{Item: a.item, From: a.from, Sealed: sum, Except: strings.Join(a.except, " ")}
}

// commit grava o registro com o que vai ser aplicado, os destinos e o registro de
// novo. Uma queda em qualquer ponto deixa cada destino numa das duas versões que o
// registro conhece, e o Observe seguinte pede para terminar.
func (p applier) commit(ctx context.Context, a ask, b *book, src vaultgit.Source, jobs []job, edited []string) error {
	v := a.version(src.Sum)
	had := p.theirs(ctx, a, b, src)
	for _, j := range jobs {
		if j.write {
			next := j.rec.Version(v, j.was, j.have, j.want)
			j.rec.Next = &next
			b.note(had, a, j, j.was)
			b.put(a, j.rel, j.rec)
		}
	}
	if err := b.Save(p.rw); err != nil {
		return err
	}
	for i, j := range jobs {
		if !j.write {
			continue
		}
		if err := p.replace(ctx, a, j); err != nil {
			return err
		}
		now, err := p.fs.Lstat(path.Join(a.base, j.rel))
		if err != nil {
			return err
		}
		jobs[i].rec.Mode = 0
		if mode := now.Mode().Perm(); mode&0o077 != 0 { // regravar daria no mesmo
			jobs[i].rec.Mode = mode
		}
	}
	gone := b.files(a)
	for _, j := range jobs {
		gone = slices.DeleteFunc(gone, func(rel string) bool { return rel == j.rel })
		mine := slices.Contains(edited, j.rel)
		b.note(had, a, j, j.have)
		b.shows(a, j.rel, j.have, j.want)
		if mine && j.rec.Known() { // fica com o registro dele e com o cofre que já foi visto
			j.rec.Seen = v.Sealed
			b.put(a, j.rel, j.rec)
		} else {
			b.put(a, j.rel, j.rec.Done(j.rec.Version(v, j.was, j.have, j.want)))
		}
	}
	for _, rel := range gone { // saiu do cofre: o arquivo passa a ser da pessoa
		b.put(a, rel, b.at(a, rel).Left(a.from))
	}
	return b.Save(p.rw)
}

// theirs é um cofre que o remoto tem, ou já teve: want são as impressões do item, por arquivo.
type theirs struct {
	v    vaultdisk.Version
	want map[string]map[string]string
}

// theirs não falha: o que não se lê de lá fica no registro como estava.
func (p applier) theirs(ctx context.Context, a ask, b *book, here vaultgit.Source) (out []theirs) {
	had := []vaultgit.Source{here}
	if b.blob.ID != "" {
		had, _ = vaultgit.Upstream(ctx, p.run, here.Dir, a.scope)
		old, _ := vaultgit.Fate(ctx, p.run, p.fs, here.Dir, a.scope+".age", vaultgit.Blob{ID: b.blob.ID})
		if old == vaultgit.Arrived { // o clone voltou a ele: os valores são do remoto
			had = append(had, here)
		}
	}
	for _, src := range had {
		t := theirs{a.version(src.Sum), map[string]map[string]string{}}
		files, _ := p.open(a, src)
		for _, f := range files {
			rel := strings.TrimPrefix(f.Path, "~/")
			t.want[rel], _ = a.kept(b.mac, f.Data, rel)
		}
		out = append(out, t)
	}
	return out
}

// note anota fora da pendência o que o destino vai ter, ou ficou tendo, igual ao cofre do
// remoto: isso foi aplicado, chegue ou não o que espera. O resto continua como estava.
// disk é o que ele tem agora, que diz também o que deu na intenção de antes.
func (b *book) note(all []theirs, a ask, j job, disk map[string]string) {
	rec, marks := b.Targets[a.id(j.rel)].Found(disk), map[string]string{}
	v := *cmp.Or(rec.Applied, &vaultdisk.Version{})
	for k := range v.Marks { // o arquivo volta sem o que esta versão não tem: não foi a pessoa que tirou
		if !j.old.present && j.have[k] == "" {
			marks[k] = ""
		}
	}
	for _, t := range all {
		for k, m := range j.have {
			if t.want[j.rel][k] == m {
				v, marks[k] = t.v, m
			}
		}
	}
	v.Marks = marks
	switch {
	case len(marks) == 0:
	case maps.Equal(disk, j.have):
		rec.Applied = rec.Over(v)
	default: // ainda é só a intenção
		rec = rec.Will(v)
	}
	b.Targets[a.id(j.rel)] = rec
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
