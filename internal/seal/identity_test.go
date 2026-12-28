package seal_test

import (
	"bytes"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

func secret(s string) domain.Secret { return domain.NewSecret([]byte(s)) }

func same(a, b domain.Secret) bool { return bytes.Equal(a.Reveal(), b.Reveal()) }

func TestPublicKey(t *testing.T) {
	p := people(t, "ana")[0]
	text := string(p.id.Reveal())
	// O age-keygen grava comentário e quebra final.
	for _, s := range []string{text, text + "\n", "# criada hoje\n" + text + "\r\n"} {
		if got, err := seal.PublicKey(secret(s)); err != nil || got != p.row.Key {
			t.Fatalf("obtido %q (erro %v), esperado %q", got, err, p.row.Key)
		}
	}
	const other = "tem de haver uma só"
	for name, tc := range map[string]struct{ text, want string }{
		"vazia": {"", other}, "outro texto": {sentinel, other}, "duas": {text + "\n" + text, other},
		"cortada": {text[:len(text)-1], other}, "chave pública": {p.row.Key, other},
		"tipo antigo": {classicIdentity, classicError}, "tipo antigo e novo": {classicIdentity + "\n" + text, other},
	} {
		t.Run(name, func(t *testing.T) {
			s := tc.text
			_, err := seal.PublicKey(secret(s))
			wantErr(t, err, tc.want)
			_, err = seal.LockIdentity(secret(s), secret("x"))
			wantErr(t, err, tc.want)
			_, err = seal.Decrypt(nil, scope, secret(s))
			wantErr(t, err, tc.want)
		})
	}
}

// Cada scrypt custa cerca de 1 s: um arquivo só, e os casos sobre ele.
func TestLockIdentity(t *testing.T) {
	p, pass := people(t, "ana")[0], secret(sentinel)
	b, err := seal.LockIdentity(p.id, pass)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, p.id.Reveal()) {
		t.Fatal("a identidade saiu em texto puro")
	}
	got, err := seal.UnlockIdentity(b, pass)
	if err != nil || !same(got, p.id) {
		t.Fatalf("a identidade não voltou igual (erro %v)", err)
	}
	_, err = seal.UnlockIdentity(b, secret(sentinel+"x"))
	wantErr(t, err, "senha errada")

	raw := unarmored(t, b)
	// Um expoente acima do que o devstack grava é recusado antes da conta.
	costly := bytes.Replace(raw, []byte(" 18\n"), []byte(" 19\n"), 1)
	if bytes.Equal(costly, raw) {
		t.Fatal("o fator de trabalho do arquivo não é 18")
	}
	_, err = seal.UnlockIdentity(armored(t, costly), pass)
	wantErr(t, err, "fora do formato")
}

func TestLockIdentityEmptyPass(t *testing.T) {
	_, err := seal.LockIdentity(people(t, "ana")[0].id, domain.Secret{})
	wantErr(t, err, "senha vazia")
	_, err = seal.UnlockIdentity(nil, domain.Secret{})
	wantErr(t, err, "senha vazia")
}

// O arquivo aberto tem de ser uma identidade só, e volta sem comentário.
func TestUnlockIdentityContent(t *testing.T) {
	p := people(t, "ana")[0]
	text := string(p.id.Reveal())
	r, err := age.NewScryptRecipient("x")
	if err != nil {
		t.Fatal(err)
	}
	r.SetWorkFactor(4)
	got, err := seal.UnlockIdentity(envelope(t, []byte("# \x1b[2J\n"+text+"\n"), r), secret("x"))
	if err != nil || !same(got, p.id) {
		t.Fatalf("a identidade não voltou igual (erro %v)", err)
	}
	_, err = seal.UnlockIdentity(envelope(t, []byte(classicIdentity), r), secret("x"))
	wantErr(t, err, classicError)
	for _, s := range []string{"", sentinel, text + "\n" + text, text + "\n" + sentinel} {
		_, err := seal.UnlockIdentity(envelope(t, []byte(s), r), secret("x"))
		wantErr(t, err, "identidade")
	}
	id, err := age.ParseHybridRecipient(p.row.Key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = seal.UnlockIdentity(envelope(t, []byte(strings.TrimSpace(text)), id), secret("x"))
	wantErr(t, err, "senha errada")
}
