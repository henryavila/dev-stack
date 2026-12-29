package vault

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/vaultdisk"
	"github.com/henryavila/dev-stack/internal/vaultgit"
)

const keySize = 32

// book é o registro e a chave das impressões, que o vaultdisk não vê.
type book struct {
	*vaultdisk.Book
	dir string
	mac domain.Secret // vazia: nada foi aplicado ainda
	// O SHA-256 do <escopo>.age e, se o remoto não o tem, o que o git sabe dele.
	sealed string
	blob   vaultgit.Blob
}

// at é o registro de um destino visto do cofre daqui, e put grava o que veio dele.
func (b *book) at(a ask, rel string) vaultdisk.Record { return b.Targets[a.id(rel)].At(b.sealed) }

// waits diz se há pendência com o cofre daqui.
func (b *book) waits(a ask, rel string) bool {
	return place(b.Targets[a.id(rel)], b.sealed) >= 0
}

func (b *book) put(a ask, rel string, next vaultdisk.Record) {
	rec := b.Targets[a.id(rel)]
	if b.blob.ID == "" { // o remoto o tem: se esperava, chegou
		rec = since(rec, b.sealed)
	}
	b.Targets[a.id(rel)] = rec.Put(vaultdisk.Pending{From: a.from, Sealed: b.sealed,
		Blob: b.blob.ID, Base: b.blob.Base, Record: next})
}

// shows diz às pendências o que o destino tem igual ao cofre do remoto: é o aplicado por
// último, e a proposta que ainda entrar não o faz parecer edição. A chave que ela não conhece
// só conta se é do mesmo cofre: o dela nunca teve a de outro.
func (b *book) shows(a ask, rel string, have, want map[string]string) {
	for _, p := range b.Targets[a.id(rel)].Pending {
		for k, m := range want {
			if v := p.Record.Applied; b.blob.ID == "" && v != nil && (v.Marks[k] != "" || p.From == a.from) && have[k] == m {
				v.Marks[k] = m
			}
		}
	}
}

func place(rec vaultdisk.Record, sealed string) int {
	return slices.IndexFunc(rec.Pending, func(p vaultdisk.Pending) bool { return p.Sealed == sealed })
}

// since descarta as pendências mais velhas que a de sealed, que chegou: o que elas dizem do
// destino é de antes dela, também se o remoto as recebe depois.
func since(rec vaultdisk.Record, sealed string) vaultdisk.Record {
	rec.Pending = rec.Pending[max(place(rec, sealed), 0):]
	return rec
}

func (r reader) readBook() (*book, error) {
	b := &book{dir: path.Join(r.data, "vault")}
	var err error
	if b.Book, err = vaultdisk.Read(r.fs, b.dir); err != nil {
		return nil, err
	}
	key, err := r.fs.ReadFile(b.dir + "/hmac.key")
	if errors.Is(err, fs.ErrNotExist) {
		b.Targets = map[string]vaultdisk.Record{} // sem a chave, as impressões não dizem nada
		return b, nil
	}
	if err == nil && len(key) != keySize {
		err = fmt.Errorf("%s/hmac.key não tem %d bytes: apague-a, e o devstack volta a comparar com o cofre", b.dir, keySize)
	}
	b.mac = domain.NewSecret(key)
	return b, err
}

// ensureKey cria a chave. O applied.json de uma chave perdida é esvaziado antes:
// com a chave nova, todo destino pareceria editado.
func (b *book) ensureKey(fsys host.FS) error {
	if len(b.mac.Reveal()) != 0 {
		return nil
	}
	if err := b.Save(fsys); err != nil {
		return err
	}
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	b.mac = domain.NewSecret(key)
	return fsys.WriteFile(b.dir+"/hmac.key", key, 0o600)
}

// matched é o Match do que está no disco.
func (a ask) matched(mac domain.Secret, rec vaultdisk.Record, rel string, now domain.Secret) (*vaultdisk.Version, []vaultdisk.Change, error) {
	have, err := a.marks(mac, now, rel, rec.Keys())
	if err != nil {
		return nil, nil, err
	}
	base, diff := rec.Match(have, a.except)
	return base, diff, nil
}

func (a ask) diffs(changes []vaultdisk.Change) []provider.VaultDiff {
	var out []provider.VaultDiff
	for _, c := range changes {
		out = append(out, provider.VaultDiff{Item: a.item, Key: c.Key, Change: c.What})
	}
	return out
}
