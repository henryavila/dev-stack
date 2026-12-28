package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/provider"
	"github.com/henryavila/dev-stack/internal/seal"
)

const (
	appliedSchema = 1
	keySize       = 32
	maxPast       = 50 // escolha do executor: versões antigas do cofre lembradas
)

// version é o que uma gravação deixou num destino: o SHA-256 do cofre, as chaves
// de except e uma impressão por chave.
type version struct {
	Sealed string            `json:"sealed"`
	Except string            `json:"except,omitempty"`
	Marks  map[string]string `json:"marks"`
}

// record é um destino. Next é gravado antes da renomeação e vira Applied depois:
// quem morre entre as duas deixa um destino que ainda se reconhece, e que não
// passa por edição da pessoa.
type record struct {
	Applied *version `json:"applied,omitempty"`
	Next    *version `json:"next,omitempty"`
	Past    []string `json:"past,omitempty"` // SHA-256 dos cofres que Applied já teve
	Seen    string   `json:"seen,omitempty"` // o cofre em que um arquivo do glob foi achado editado
}

type ledger struct {
	Schema  int               `json:"schema"`
	Targets map[string]record `json:"targets"`
	// As pessoas já aceitas nesta máquina: por clone, o SHA-256 de cada chave.
	Recipients map[string][]string `json:"recipients,omitempty"`
}

// book é o applied.json e a chave das impressões.
type book struct {
	ledger
	dir string
	mac domain.Secret // vazia: nada foi aplicado ainda
	raw []byte        // o arquivo como está no disco
}

// readBook só lê. Arquivo ausente é "nunca aplicado"; ilegível é erro.
func (r reader) readBook() (*book, error) {
	b := &book{ledger: ledger{Schema: appliedSchema, Targets: map[string]record{}}, dir: path.Join(r.data, "vault")}
	raw, err := r.fs.ReadFile(b.dir + "/applied.json")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		b.raw = raw
		var head struct {
			Schema int `json:"schema"`
		}
		if json.Unmarshal(raw, &head) == nil && head.Schema > appliedSchema {
			return nil, fmt.Errorf("%s/applied.json é de uma versão mais nova: atualize o devstack", b.dir)
		}
		var l ledger
		if err := json.Unmarshal(raw, &l, json.RejectUnknownMembers(true)); err != nil || l.Schema != appliedSchema || l.Targets == nil {
			return nil, fmt.Errorf("%s/applied.json está ilegível: apague-o, e o devstack volta a comparar com o cofre", b.dir)
		}
		b.ledger = l
	}
	key, err := r.fs.ReadFile(b.dir + "/hmac.key")
	if errors.Is(err, fs.ErrNotExist) {
		b.Targets = map[string]record{} // sem a chave, as impressões não dizem nada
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
	if err := b.save(fsys); err != nil {
		return err
	}
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	b.mac = domain.NewSecret(key)
	return fsys.WriteFile(b.dir+"/hmac.key", key, 0o600)
}

func (b *book) save(fsys host.FS) error {
	raw, err := json.Marshal(b.ledger, json.Deterministic(true))
	if err != nil || bytes.Equal(raw, b.raw) {
		return err
	}
	if err := fsys.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	if err := fsys.WriteFile(b.dir+"/applied.json", raw, 0o600); err != nil {
		return err
	}
	b.raw = raw
	return nil
}

// done troca o Applied pela versão que acabou de ser gravada.
func (r record) done(v version) record {
	if old := r.Applied; old != nil && old.Sealed != v.Sealed && !slices.Contains(r.Past, old.Sealed) {
		r.Past = append(slices.Clone(r.Past), old.Sealed)
		r.Past = r.Past[max(0, len(r.Past)-maxPast):]
	}
	return record{Applied: &v, Past: r.Past}
}

// matched é a versão que o destino ainda tem; nil é que ele foi editado, e a
// diferença diz em que chaves. Next vem antes: num .env que só ganhou chaves, o
// que está no disco também casa com Applied, e a chave nova pareceria da pessoa.
func (a ask) matched(mac domain.Secret, rec record, rel string, now domain.Secret) (*version, []provider.VaultDiff, error) {
	var first []provider.VaultDiff
	for _, v := range []*version{rec.Next, rec.Applied} {
		if v == nil {
			continue
		}
		want := maps.Clone(v.Marks)
		maps.DeleteFunc(want, func(k, _ string) bool { return slices.Contains(a.except, k) })
		have, err := a.marks(mac, now, rel, keysOf(want))
		if err != nil {
			return nil, nil, err
		}
		diff := compare(a.item, want, have)
		if len(diff) == 0 {
			return v, nil, nil
		}
		if first == nil || len(diff) < len(first) {
			first = diff
		}
	}
	return nil, first, nil
}

// compare diz as chaves que mudaram de old para now, em ordem. É pura e nunca
// mostra valor.
func compare(item string, old, now map[string]string) []provider.VaultDiff {
	all := maps.Clone(old)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, now)
	var out []provider.VaultDiff
	for _, k := range slices.Sorted(maps.Keys(all)) {
		before, had := old[k]
		after, has := now[k]
		change := "mudou"
		switch {
		case !had:
			change = "nova"
		case !has:
			change = "saiu"
		case seal.SameFingerprint(before, after):
			continue
		}
		out = append(out, provider.VaultDiff{Item: item, Key: k, Change: change})
	}
	return out
}

func diffText(diff []provider.VaultDiff) string {
	parts := make([]string, 0, len(diff))
	for _, d := range diff {
		parts = append(parts, d.Key+": "+d.Change)
	}
	return strings.Join(parts, ", ")
}
