package vault

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
)

// attrSource vai no lugar dos atributos, para o plano dizer o motivo do rewrite.
const (
	attrSource = "source"
	changed    = "mudou"
)

// view junta o que se viu dos arquivos de um item.
type view struct {
	present []string // caminhos
	absent  int
	stale   bool // há o que gravar
	notes   []string
}

func (v *view) note(format string, args ...any) {
	if text := fmt.Sprintf(format, args...); !slices.Contains(v.notes, text) {
		v.notes = append(v.notes, text)
	}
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
	spec := map[string]string{attrSource: changed}
	if !v.stale && v.absent == 0 {
		spec = maps.Clone(r.Spec)
		if err := o.exposed(ctx, a, &v); err != nil {
			return domain.State{}, fmt.Errorf("%s: %w", a.ref, err)
		}
	}
	if len(v.notes) != 0 {
		spec[domain.SpecNote] = strings.Join(v.notes, "; ")
	}
	return domain.State{Exists: true, Spec: spec}, nil
}

// exposed avisa do destino que pode ir para o git.
func (o observer) exposed(ctx context.Context, a ask, v *view) error {
	for _, rel := range v.present {
		if a.home {
			return nil
		}
		yes, inGit, err := o.ignored(ctx, a, rel)
		switch {
		case err != nil:
			return err
		case !inGit:
			v.note("o projeto está fora do git")
		case !yes:
			v.note("o git não ignora %s: ponha-o no .gitignore", rel)
		}
	}
	return nil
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
	var v view
	known := b.files(a)
	for _, rel := range known {
		now, err := o.read(a, rel)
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
		err = o.first(a, src, &v)
	} else if src.why != "" {
		v.note("%s", src.why)
	}
	return v, err
}

// files são os arquivos do item que o devstack já aplicou. Os do glob saem do
// registro: o disco tem os da pessoa, e o cofre só abre com a identidade.
func (b *book) files(a ask) []string {
	if a.kind != kindGlob {
		if _, ok := b.Targets[a.id(a.rel)]; ok {
			return []string{a.rel}
		}
		return nil
	}
	folder, _ := path.Split(a.rel)
	var out []string
	for _, id := range slices.Sorted(maps.Keys(b.Targets)) {
		name, ok := strings.CutPrefix(id, a.id(folder)+"/")
		if ok && a.matches(name) {
			out = append(out, folder+name)
		}
	}
	return out
}

// judge compara um destino com o que foi aplicado nele. O que não se consegue ler
// foi mexido pela pessoa: é nota, e não erro, que pararia o install inteiro.
func (v *view) judge(a ask, b *book, src source, rel string, now dest) {
	rec := b.Targets[a.id(rel)]
	base, diff, err := a.matched(b.mac, rec, rel, now.data)
	switch {
	case err != nil:
		v.note("editado à mão: %v", err)
		return
	case base == nil:
		v.note("editado à mão: %s", diffText(diff))
		return
	}
	if rec.Next != nil || src.why == "" && base.Sealed != src.sum || base.Except != strings.Join(a.except, " ") {
		v.stale = true
	}
	if src.why == "" && slices.Contains(rec.Past, src.sum) {
		v.note("o cofre voltou a uma versão antiga, que já tinha sido trocada nesta máquina")
	}
	for _, w := range a.warnings(now.data, base.Marks) {
		v.note("%s", w)
	}
}

// first é o destino que o devstack nunca aplicou: compara com o cofre, se dá para
// abrir. A chave das impressões só serve a esta comparação.
func (o observer) first(a ask, src source, v *view) error {
	here, err := o.onDisk(a)
	if err != nil || len(here) == 0 {
		return err
	}
	files, err := o.open(a, src)
	if err != nil {
		v.present = here
		switch {
		case errors.Is(err, domain.ErrNeedsUser):
			v.note("não comparado: falta a identidade")
		case src.why != "":
			v.note("%s", src.why)
		default:
			v.note("não comparado: %v", err)
		}
		return nil
	}
	for _, f := range files {
		rel := strings.TrimPrefix(f.Path, "~/")
		now, err := o.read(a, rel)
		if err != nil {
			return err
		}
		if !now.present {
			v.absent++
			continue
		}
		v.present = append(v.present, rel)
		want, err := a.wanted(domain.Secret{}, f.Data, rel)
		if err != nil {
			v.note("não comparado: %v", err)
			continue
		}
		have, err := a.marks(domain.Secret{}, now.data, rel, keysOf(want))
		if err != nil {
			v.note("não comparado: %v", err)
		} else if diff := compare(a.item, want, have); len(diff) != 0 {
			v.note("diferente do cofre, e nunca aplicado: %s", diffText(diff))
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
	if folder != "" {
		if ok, err := walk(o.fs, a.base, path.Clean(folder), true); !ok {
			return nil, err
		}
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
