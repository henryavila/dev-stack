package vault

import (
	"bytes"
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
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const (
	draftPrefix = "vault-"
	editorLimit = 4 * time.Hour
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
	fresh    []string // os destinos nunca aplicados aqui que o cofre já tem
}

// file é o nome, no rascunho, do arquivo j do item i. O número vem antes porque o
// nome do item pode ser "..".
func (d *draft) file(i, j int) string {
	name := path.Join(d.dir, fmt.Sprintf("%d-%s", i+1, d.parts[i].item))
	if d.parts[i].kind == kindGlob {
		return path.Join(name, path.Base(d.parts[i].now[j].Path))
	}
	return name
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

// diff é o que muda no cofre, só com nome de chave.
func (d *draft) diff() ([]provider.VaultDiff, error) {
	var out []provider.VaultDiff
	for _, p := range d.parts {
		p.except = nil // o que entra no cofre aparece, também o que o Apply não toca
		var marks [2]map[string]string
		for side, files := range [][]seal.File{p.old, p.now} {
			marks[side] = map[string]string{}
			for _, f := range files {
				got, err := p.wanted(domain.Secret{}, f.Data, strings.TrimPrefix(f.Path, "~/"))
				if err != nil {
					return nil, fmt.Errorf("%s: %w", p.ref, err)
				}
				maps.Copy(marks[side], got)
			}
		}
		out = append(out, compare(p.item, marks[0], marks[1])...)
	}
	return out, nil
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
		return d.diff()
	}
	for {
		res, err := d.v.exec.Run(ctx, host.Call{Argv: argv, Dir: d.dir, Limit: editorLimit, TTY: true})
		if err == nil && res.Code != 0 {
			err = fmt.Errorf("saiu com código %d", res.Code)
		}
		if err != nil {
			return nil, fmt.Errorf("o editor: %w; nada foi gravado", err)
		}
		diff, err := d.reload()
		if err == nil {
			return diff, nil
		}
		again, asked := d.v.prompt.Confirm(ctx, err.Error()+": abrir o editor de novo?")
		if asked != nil || !again {
			return nil, errors.Join(err, asked)
		}
	}
}

// reload lê o rascunho de volta.
func (d *draft) reload() ([]provider.VaultDiff, error) {
	for i := range d.parts {
		now := slices.Clone(d.parts[i].now) // o old pode ser o mesmo slice
		for j := range now {
			data, err := vaultgit.File(d.v.fs, d.file(i, j))
			if err != nil {
				return nil, err
			}
			now[j].Data = domain.NewSecret(data)
		}
		d.parts[i].now = now
	}
	return d.diff()
}

// settle confirma o que trocaria ou tiraria um valor do cofre a partir de um destino
// nunca aplicado aqui: sem base, não se sabe qual dos dois é o novo.
func (d *draft) settle(ctx context.Context, diff []provider.VaultDiff) error {
	var keys []string
	for _, p := range d.parts {
		for _, c := range diff {
			if c.Item == p.item && c.Change != "nova" && len(p.fresh) != 0 && (p.kind != kindGlob || slices.Contains(p.fresh, c.Key)) {
				keys = append(keys, c.Key)
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	what := strings.Join(keys, ", ") + ": o cofre já tem outro valor, e este destino nunca foi aplicado nesta máquina"
	return d.v.agree(ctx, what+". Trocar no cofre pelo daqui?",
		fmt.Errorf("%w: %s: rode devstack vault apply --force para ficar com o do cofre, com cópia, ou repita num terminal", domain.ErrNeedsUser, what),
		fmt.Errorf("%s: não foi trocado, e nada foi gravado", what))
}

func (d *draft) Seal(ctx context.Context) error {
	diff, err := d.diff()
	if err == nil {
		err = d.settle(ctx, diff)
	}
	if err != nil {
		return err
	}
	to, err := d.v.recipients(ctx, d.clone)
	if err != nil {
		return err
	}
	items := slices.Clone(d.items)
	for _, p := range d.parts {
		items = slices.DeleteFunc(items, func(it seal.Item) bool { return it.ID == p.item })
		items = append(items, seal.Item{ID: p.item, Kind: p.kind, Files: p.now})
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
	return d.v.rw.WriteFile(path.Join(d.clone, name), sealed, 0o600)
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

// purge apaga name e o que há dentro, sem seguir link.
func purge(fsys host.FS, name string) error {
	info, err := fsys.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil && info.IsDir() {
		var entries []fs.DirEntry
		entries, err = fsys.ReadDir(name)
		for _, e := range entries {
			err = errors.Join(err, purge(fsys, path.Join(name, e.Name())))
		}
	}
	if err != nil {
		return err
	}
	return fsys.Remove(name)
}
