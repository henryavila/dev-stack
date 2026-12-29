package vault

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const (
	draftPrefix = "vault-"
	editorLimit = 4 * time.Hour
	maxDraft    = 8 << 20 // o do seal
)

// draft tem os valores em claro em dir, uma pasta 0700 só dele: o que o editor
// deixar ali sai junto.
type draft struct {
	v     *vault
	vault ask // só o repositório e o escopo
	clone string
	dir   string
	first bool // o repositório ainda não tem commit
	src   vaultgit.Source
	items []seal.Item // tudo o que o cofre tem, também o que o projeto não declara
	parts []part
}

// part é um item do projeto: o que o cofre tem e o que vai ter.
type part struct {
	ask
	old, now []seal.File
	doubt    map[string]string // chave que só vai com o sim da pessoa, e por quê
	gone     []string          // só no destino, com o valor que o cofre deixou de ter
	mac      domain.Secret     // a chave das impressões
	here     map[string]string // as do destino; nil no edit, que não o olha
	back     bool              // a pessoa mandou pôr de volta as de gone
}

// file é o nome, no rascunho, do arquivo j do item i. O número vem antes porque o
// nome do item pode ser "..".
func (d *draft) file(i, j int) string {
	if d.parts[i].kind == kindGlob {
		return path.Join(d.place(i), path.Base(d.parts[i].now[j].Path))
	}
	return d.place(i)
}

// place é o arquivo do item i no rascunho, ou a pasta, num glob.
func (d *draft) place(i int) string {
	return path.Join(d.dir, fmt.Sprintf("%d-%s", i+1, d.parts[i].item))
}

// spread grava um arquivo por item; o glob tem uma pasta.
func (d *draft) spread() error {
	d.dir = path.Join(d.v.data, "tmp", draftPrefix+rand.Text())
	for i, p := range d.parts {
		for j, f := range p.now {
			name := d.file(i, j)
			if err := errors.Join(d.v.rw.MkdirAll(path.Dir(name), 0o700), d.v.rw.WriteFile(name, f.Data.Reveal(), 0o600)); err != nil {
				return err
			}
		}
	}
	return nil
}

// sides são as impressões de um item no cofre e no rascunho.
func (p part) sides() (old, now map[string]string, err error) {
	p.except = nil // o que entra no cofre aparece, também o que o Apply não toca
	old, now = map[string]string{}, map[string]string{}
	broken := map[string]bool{} // o .env sem chaves que se leiam é comparado inteiro
	for _, f := range p.old {
		rel := strings.TrimPrefix(f.Path, "~/")
		got, err := p.wanted(p.mac, f.Data, rel)
		if err != nil && p.kind == kindEnv { // o valor ruim que já está lá não impede o conserto
			var env seal.Env
			if env, err = seal.ParseEnv(f.Data); err == nil {
				got, err = envMarks(p.mac, env, env.Keys())
			}
		}
		if err != nil {
			got, broken[f.Path] = map[string]string{rel: seal.Fingerprint(p.mac, f.Data)}, true
		}
		maps.Copy(old, got)
	}
	for _, f := range p.now {
		rel := strings.TrimPrefix(f.Path, "~/")
		got, err := p.wanted(p.mac, f.Data, rel)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", p.ref, err)
		}
		if broken[f.Path] {
			got = map[string]string{rel: seal.Fingerprint(p.mac, f.Data)}
		}
		maps.Copy(now, got)
	}
	return old, now, nil
}

// diff é o que muda no cofre, só com nome de chave. Todo conteúdo que vai para lá passa
// por aqui, antes de qualquer gravação: é onde a chave privada de uma pessoa é recusada.
func (d *draft) diff() ([]provider.VaultDiff, error) {
	var out []provider.VaultDiff
	for _, p := range d.parts {
		if err := p.private(); err != nil {
			return nil, err
		}
		old, now, err := p.sides()
		if err != nil {
			return nil, err
		}
		out = append(out, p.diffs(vaultdisk.Compare(old, now))...)
	}
	return out, nil
}

// left são as chaves que não mudam o cofre e em que o destino difere dele: as que o
// cofre deixou de ter, e aquelas em que vale o dele.
func (d *draft) left() []provider.VaultDiff {
	var out []provider.VaultDiff
	for _, p := range d.parts {
		old, now, _ := p.sides()
		for _, k := range p.gone {
			if now[k] == "" { // no editor, a pessoa pode tê-la posto de volta
				out = append(out, provider.VaultDiff{Item: p.item, Key: k, Change: provider.OnlyHere})
			}
		}
		for _, k := range slices.Sorted(maps.Keys(old)) {
			if p.here != nil && old[k] == now[k] && p.here[k] != old[k] && !slices.Contains(p.except, k) {
				out = append(out, provider.VaultDiff{Item: p.item, Key: k, Change: provider.Behind})
			}
		}
	}
	return out
}

// Edit abre os arquivos de texto num editor só. O que não se lê volta ao editor, se
// a pessoa quiser: sair ali perderia o que ela digitou.
func (d *draft) Edit(ctx context.Context) ([]provider.VaultDiff, error) {
	argv := slices.Clone(d.v.editor)
	for i, p := range d.parts {
		for j, f := range p.now {
			// Um editor estragaria o que não é texto.
			if data := f.Data.Reveal(); utf8.Valid(data) && !bytes.Contains(data, []byte{0}) {
				argv = append(argv, d.file(i, j))
			}
		}
	}
	if len(argv) == len(d.v.editor) {
		diff, err := d.diff()
		return append(diff, d.left()...), err
	}
	// Antes do editor: um não aqui, depois dele, jogaria fora o que a pessoa digitou.
	if _, err := d.v.recipients(ctx, d.clone); err != nil {
		return nil, err
	}
	for start := d.parts; ; {
		d.parts = slices.Clone(start) // o arquivo tirado numa volta pode estar de novo na outra
		res, err := d.v.exec.Run(ctx, host.Call{Argv: argv, Dir: d.dir, Limit: editorLimit, TTY: true})
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("saiu com código %d", res.Code)
		}
		if err != nil {
			return nil, fmt.Errorf("o editor %q: %w; nada foi gravado, e o rascunho é apagado; a variável EDITOR escolhe outro", d.v.editor[0], err)
		}
		diff, err := d.reload()
		if err == nil {
			return append(diff, d.left()...), nil
		}
		again, asked := d.v.prompt.Confirm(ctx, err.Error()+". Sem isso, o rascunho é apagado, com o que há nele: abrir o editor de novo?")
		if asked != nil || !again {
			return nil, errors.Join(fmt.Errorf("%w; nada foi gravado, e o rascunho é apagado, com o que há nele", err), asked)
		}
	}
}

// reload lê o rascunho de volta. Num glob, o arquivo apagado sai do cofre, e também o
// esvaziado que tem nome de chave: é a saída de quem já a tem lá. O arquivo novo entra.
func (d *draft) reload() ([]provider.VaultDiff, error) {
	added, err := d.added()
	if err != nil {
		return nil, err
	}
	for i := range d.parts {
		var now []seal.File
		for j, f := range d.parts[i].now {
			var err error
			f.Data, err = d.read(d.file(i, j))
			if d.parts[i].kind == kindGlob && (errors.Is(err, fs.ErrNotExist) || err == nil && len(f.Data.Reveal()) == 0 && privateName(fold(path.Base(f.Path)))) {
				continue
			}
			if err != nil {
				return nil, err
			}
			now = append(now, f)
		}
		d.parts[i].now = append(now, added[i]...)
		if len(added[i]) != 0 { // o que a captura confere no destino
			p := d.parts[i]
			if err := cmp.Or(p.declared(seal.Item{Kind: p.kind, Files: p.now}), d.taken(p)); err != nil {
				return nil, err
			}
		}
	}
	return d.diff()
}

// read lê um arquivo do rascunho. Ele está em claro: não passa pelo vaultgit.
func (d *draft) read(name string) (domain.Secret, error) {
	info, err := d.v.fs.Lstat(name)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > maxDraft) {
		err = fmt.Errorf("%q não é mais um arquivo comum de até %d bytes", name, maxDraft)
	}
	if err != nil {
		return domain.Secret{}, err
	}
	data, err := d.v.fs.ReadFile(name)
	return domain.NewSecret(data), err
}

// doubts são as mudanças do item que só vão com o sim da pessoa, e as que não: as do
// pick que ainda valem e as que esvaziariam o que o cofre tem. fix é a outra saída.
func (p part) doubts() (all string, why, fix []string, err error) {
	old, now, err := p.sides()
	changes := vaultdisk.Compare(old, now)
	kept := 0
	for k := range old {
		if _, stays := now[k]; stays {
			kept++
		}
	}
	for _, c := range changes {
		_, had := old[c.Key]
		empty := slices.ContainsFunc(p.now, func(f seal.File) bool { return f.Path == c.Key && len(f.Data.Reveal()) == 0 })
		text := p.doubt[c.Key]
		switch {
		case text != "":
		case now[c.Key] == "" && kept == 0:
			text = "nada do que o item tem no cofre ficaria"
		case had && empty:
			text = "o arquivo ficou vazio"
		default:
			continue
		}
		way := "para ficar com o do cofre, com cópia do daqui, rode devstack vault apply --force --item " + p.item
		if text == removed {
			way = fmt.Sprintf("para aceitar a retirada, tire %s de %q", c.Key, p.path())
		}
		why = append(why, p.item+": "+c.Key+": "+text)
		if !slices.Contains(fix, way) {
			fix = append(fix, way)
		}
	}
	if len(changes) != 0 {
		all = p.item + ": " + vaultdisk.Text(changes)
	}
	return all, why, fix, err
}

// settle pergunta uma vez por todas as dúvidas, com a mudança inteira na pergunta: com
// --json, é só ali que a pessoa a vê.
func (d *draft) settle(ctx context.Context) error {
	var changes, doubts, fixes []string
	for _, p := range d.parts {
		all, why, fix, err := p.doubts()
		if err != nil {
			return err
		}
		if all != "" {
			changes = append(changes, all)
		}
		doubts, fixes = append(doubts, why...), append(fixes, fix...)
	}
	if len(doubts) == 0 {
		return nil
	}
	what, ways := strings.Join(doubts, "; "), strings.Join(fixes, "; ")
	return d.v.agree(ctx, "Muda no cofre: "+strings.Join(changes, "; ")+". "+what+". Trocar no cofre pelo daqui?",
		fmt.Errorf("%w: %s: para trocar no cofre, repita num terminal; %s", domain.ErrNeedsUser, what, ways),
		fmt.Errorf("%s: não foi trocado, e nada foi gravado: %s", what, ways))
}

func (d *draft) Seal(ctx context.Context) error {
	if err := d.settle(ctx); err != nil {
		return err
	}
	to, err := d.v.recipients(ctx, d.clone)
	if err != nil {
		return err
	}
	items := slices.Clone(d.items)
	for _, p := range d.parts {
		items = slices.DeleteFunc(items, func(it seal.Item) bool { return it.ID == p.item })
		if len(p.now) != 0 {
			items = append(items, seal.Item{ID: p.item, Kind: p.kind, Files: p.now})
		}
	}
	sealed, err := seal.Encrypt(d.vault.scope, items, to)
	if err != nil {
		return err
	}
	now, err := d.v.source(d.vault)
	if err != nil {
		return err
	}
	if now.Sum != d.src.Sum || now.None != d.src.None {
		return fmt.Errorf("o cofre em %q mudou durante a edição, e nada foi gravado nele: repita", d.clone)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	name := d.vault.scope + ".age"
	if err := d.waits(ctx, vaultgit.Seen(sealed, d.clone, path.Join(d.dir, "cifrado"))); err != nil {
		return fmt.Errorf("o registro desta máquina não foi gravado, e o cofre não mudou: %w", err)
	}
	d.v.wrote = []string{name}
	if d.first { // a lista que a pessoa escreveu entra no primeiro commit
		list, err := seal.FormatRecipients(to)
		if err == nil {
			err = d.v.rw.WriteFile(path.Join(d.clone, recipientsFile), list, 0o600)
		}
		if err != nil {
			return err
		}
		d.v.wrote = append(d.v.wrote, recipientsFile)
	}
	d.v.sealed = vaultgit.Seen(sealed, d.clone, path.Join(d.clone, name))
	return d.v.rw.WriteFile(d.v.sealed.File, sealed, 0o600)
}

// waits põe a pendência no registro antes de o cofre existir no clone: quem morre depois,
// ou recusa o commit, e o faz à mão, não perde o que o cofre teve. Sem a identidade não há
// como comparar, e o envio não depende disso.
func (d *draft) waits(ctx context.Context, src vaultgit.Source) error {
	err := d.v.rw.WriteFile(src.File, src.Sealed, 0o600)
	if err == nil {
		err = d.v.adopt(ctx, src)
	}
	if errors.Is(err, domain.ErrNeedsUser) {
		return nil
	}
	return err
}

func (d *draft) Discard() error {
	if d.dir == "" {
		return nil
	}
	if err := purge(d.v.rw, d.dir); err != nil {
		return fmt.Errorf("o rascunho tem segredo e não foi apagado: apague %q: %w", d.dir, err)
	}
	return nil
}

// sweepDrafts apaga o que um processo morto deixou. A trava do devstack garante que
// nenhum rascunho dali está em uso.
func (v *vault) sweepDrafts() error {
	folder := path.Join(v.data, "tmp")
	entries, err := v.fs.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), draftPrefix) {
			err = errors.Join(err, purge(v.rw, path.Join(folder, e.Name())))
		}
	}
	if err != nil {
		return fmt.Errorf("sobrou um rascunho com segredo em %q: %w", folder, err)
	}
	return nil
}
