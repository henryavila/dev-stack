package vault

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

// attrSource vai no lugar dos atributos, para o plano dizer o motivo do rewrite.
const (
	attrSource = "source"
	changed    = "mudou"
	opened     = "aberto" // o conteúdo é o do cofre, e só a permissão está errada
)

// view junta o que se viu dos arquivos de um item.
type view struct {
	present []string // caminhos
	absent  int
	stale   bool // há conteúdo a gravar
	open    bool // há permissão a fechar
	clean   bool // algum destino não foi editado
	blocked bool // algum destino é recusado, e o Apply só daria erro
	notes   []string
	edits   []vaultdisk.Change
	unsure  error // por que algum destino não foi comparado
}

func (v *view) note(format string, args ...any) {
	if text := fmt.Sprintf(format, args...); !slices.Contains(v.notes, text) {
		v.notes = append(v.notes, text)
	}
}

// exposed é o destino que outros usuários podem ler: o Apply o regrava em 0600, menos
// o que a pessoa editou. same diz que o conteúdo é o do cofre de agora.
func (v *view) exposed(rel string, now dest, rec vaultdisk.Record, ours, same bool) {
	switch {
	case now.open(rec) && ours:
		v.open = true
		what := rel + ": "
		if same {
			what = rel + " tem o mesmo conteúdo do cofre, mas "
		}
		v.note("%soutros usuários podem ler: rode devstack vault apply ou chmod 600", what)
	case now.open(rec):
		v.note("%s pode ser lido por outros usuários: rode chmod 600", rel)
	case now.mode&0o077 != 0:
		v.note("o disco de %s não guarda permissão: outros usuários podem ler o segredo", rel)
	}
}

// refused põe na nota a recusa do destino; falso é que err é outra coisa.
func (v *view) refused(rel string, err error) bool {
	var why vaultdisk.Refusal
	if !errors.As(err, &why) {
		return false
	}
	v.present, v.blocked, v.unsure = append(v.present, rel), true, why
	v.note("nada foi gravado: %v", why)
	return true
}

// Observe segue a tabela do ADR 0031, item 5. Só lê: não atualiza o clone, não
// cria a chave das impressões e não pede senha.
func (o observer) Observe(ctx context.Context, r domain.Resource) (domain.State, error) {
	a, err := o.parse(r)
	if err != nil {
		return domain.State{}, err
	}
	v, err := o.see(a)
	if err != nil {
		return domain.State{}, fmt.Errorf("%s: %w", a.ref, err)
	}
	if len(v.present) == 0 {
		return domain.State{}, nil
	}
	spec, late := map[string]string{attrSource: changed}, v.stale || v.absent != 0
	if !late {
		spec[attrSource] = opened
	}
	if v.blocked || !late && !v.open {
		spec = maps.Clone(r.Spec)
		for _, rel := range v.present {
			if a.home || v.blocked {
				break
			}
			why, _, err := vaultdisk.Exposed(ctx, o.fs, o.run, a.base, rel)
			if err != nil {
				return domain.State{}, fmt.Errorf("%s: %w", a.ref, err)
			}
			if why != "" {
				v.note("%s", why)
			}
		}
	}
	if len(v.notes) != 0 {
		spec[domain.SpecNote] = strings.Join(v.notes, "; ")
	}
	return domain.State{Exists: true, Spec: spec}, nil
}

func (o observer) see(a ask) (view, error) {
	b, err := o.readBook()
	if err != nil {
		return view{}, err
	}
	src, err := o.source(a)
	if err != nil {
		return view{}, err
	}
	b.sealed = src.Sum
	var v view
	known := b.files(a)
	for _, rel := range known {
		now, err := o.read(a, rel)
		if v.refused(rel, err) {
			continue
		}
		if err != nil {
			return view{}, err
		}
		if !now.present {
			v.absent++
			continue
		}
		v.present = append(v.present, rel)
		v.judge(a, b, src, rel, now)
	}
	if len(known) == 0 {
		err = o.first(a, b, src, &v)
	} else if src.Why != "" {
		v.note("%s", src.Why)
	}
	if err != nil || len(v.present) == 0 {
		return v, err
	}
	left, err := vaultdisk.Leftovers(o.fs, a.base, path.Dir(a.rel))
	if v.blocked {
		err = nil // a recusa da pasta já está na nota
	}
	v.stale = v.stale || len(left) != 0 && v.clean
	for _, name := range left {
		if !v.clean || v.blocked {
			v.note("sobrou o temporário %s, que tem segredo: apague-o", name)
		}
	}
	return v, err
}

// files são os arquivos do item que o devstack já aplicou. Os do glob saem do
// registro: o disco tem os da pessoa, e o cofre só abre com a identidade.
func (b *book) files(a ask) []string {
	if a.kind != kindGlob {
		if b.at(a, a.rel).Known() {
			return []string{a.rel}
		}
		return nil
	}
	folder, _ := path.Split(a.rel)
	var out []string
	for _, id := range slices.Sorted(maps.Keys(b.Targets)) {
		name, ok := strings.CutPrefix(id, a.id(folder)+"/")
		if ok && a.matches(name) && b.Targets[id].At(b.sealed).Known() {
			out = append(out, folder+name)
		}
	}
	return out
}

// judge compara um destino com o que foi aplicado nele. O que não se consegue ler
// foi mexido pela pessoa: é nota, e não erro, que pararia o install inteiro.
func (v *view) judge(a ask, b *book, src vaultgit.Source, rel string, now dest) {
	rec := b.at(a, rel)
	base, diff, err := a.matched(b.mac, rec, rel, now.data)
	// O que nunca foi aplicado com certeza é da pessoa: o cofre novo não o troca.
	held := a.kind != kindEnv && base != nil && len(base.Keep) != 0 && src.Why == "" && base.Sealed != src.Sum
	if held {
		base, diff = nil, []vaultdisk.Change{{Key: cmp.Or(a.key, rel), What: "mudou"}}
	}
	if (held || a.kind == kindGlob && base == nil) && src.Why == "" {
		// O cofre novo pode ter outro arquivo: uma vez por versão, o Apply olha.
		v.stale = v.stale || rec.Seen != src.Sum && (rec.Applied == nil || rec.Applied.Sealed != src.Sum)
	}
	late := base != nil && (rec.Next != nil || src.Why == "" && base.Sealed != src.Sum || base.Except != strings.Join(a.except, " "))
	v.exposed(rel, now, rec, base != nil, base != nil && !late && src.Why == "" && len(base.Keep) == 0)
	switch {
	case err != nil:
		v.unsure = err
		v.note("editado à mão: %v", err)
		return
	case base == nil:
		v.edits = append(v.edits, diff...)
		v.note("editado à mão: %s", vaultdisk.Text(diff))
		return
	}
	v.clean = true
	v.stale = v.stale || late
	if b.waits(a, rel) && src.Why == "" && base.Sealed == src.Sum {
		v.note("o commit do cofre com o valor daqui não tinha sido enviado, e ainda não conta como aplicado: rode git push em %q e devstack vault apply", src.Dir)
	} else if len(base.Keep) != 0 {
		v.note("%s: o destino não acompanha o cofre: rode devstack vault apply", strings.Join(slices.Sorted(maps.Keys(base.Keep)), ", "))
	}
	if src.Why == "" && slices.Contains(rec.Past, src.Sum) {
		v.note("o cofre voltou a uma versão antiga, que já tinha sido trocada nesta máquina")
	}
	for _, w := range a.warnings(now.data, base.Marks) {
		v.note("%s", w)
	}
}

// first é o destino que o devstack nunca aplicou: compara com o cofre, se dá para
// abrir. A chave das impressões só serve a esta comparação.
func (o observer) first(a ask, b *book, src vaultgit.Source, v *view) error {
	here, err := o.onDisk(a)
	if v.refused(a.rel, err) {
		return nil
	}
	if err != nil || len(here) == 0 {
		return err
	}
	files, err := o.open(a, src)
	if err != nil {
		v.present, v.unsure = here, err
		switch {
		case errors.Is(err, domain.ErrNeedsUser):
			v.note("não comparado: falta a identidade")
		case src.Why != "":
			v.note("%s", src.Why)
		default:
			v.note("não comparado: %v", err)
		}
		return nil
	}
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "~/")
		now, err := o.read(a, rel)
		if v.refused(rel, err) {
			continue
		}
		if err != nil {
			return err
		}
		if !now.present {
			v.absent++
			continue
		}
		v.present = append(v.present, rel)
		want, err := a.kept(domain.Secret{}, f.Data, rel)
		if err != nil {
			v.unsure = err
			v.note("não comparado: %v", err)
			continue
		}
		have, err := a.marks(domain.Secret{}, now.data, rel, keysOf(want))
		if err != nil {
			v.unsure = err
			v.note("não comparado: %v", err)
		} else if diff := vaultdisk.Compare(want, have); len(diff) != 0 {
			v.exposed(rel, now, b.Targets[a.id(rel)], false, false)
			v.edits = append(v.edits, diff...)
			v.note("diferente do cofre, e nunca aplicado: %s", vaultdisk.Text(diff))
		} else {
			v.clean = true
			v.exposed(rel, now, b.Targets[a.id(rel)], true, true)
		}
	}
	return nil
}

// onDisk são os arquivos que já existem onde o item grava.
func (o observer) onDisk(a ask) ([]string, error) {
	if a.kind != kindGlob {
		now, err := o.read(a, a.rel)
		if err != nil || !now.present {
			return nil, err
		}
		return []string{a.rel}, nil
	}
	folder, _ := path.Split(a.rel)
	if ok, err := vaultdisk.Walk(o.fs, a.base, path.Clean(folder), true); !ok {
		return nil, err
	}
	entries, err := o.fs.ReadDir(path.Join(a.base, folder))
	var out []string
	for _, e := range entries {
		if a.matches(e.Name()) {
			out = append(out, folder+e.Name())
		}
	}
	return out, err
}
