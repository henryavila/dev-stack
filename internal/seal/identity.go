package seal

import (
	"bytes"
	"errors"

	"filippo.io/age"

	"github.com/henryavila/dev-stack/internal/domain"
)

// workFactor é o expoente do scrypt (cerca de 1 s e 256 MiB) e o máximo que se
// aceita: o padrão do age deixaria um arquivo hostil gastar 4 GiB.
const workFactor = 18

// oldKey recusa a chave X25519, que não é pós-quântica (ADR 0031, item 1).
const oldKey = "chave de um tipo antigo: crie outra com devstack identity new"

// NewIdentity cria uma identidade e devolve também a chave pública dela.
func NewIdentity() (domain.Secret, string, error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return domain.Secret{}, "", errors.New("identidade: não consegui criar")
	}
	return domain.NewSecret([]byte(id.String())), id.Recipient().String(), nil
}

// PublicKey é a chave pública da identidade.
func PublicKey(identity domain.Secret) (string, error) {
	id, err := parseIdentity(identity.Reveal())
	if err != nil {
		return "", err
	}
	return id.Recipient().String(), nil
}

// LockIdentity cifra a identidade com a senha.
func LockIdentity(identity, pass domain.Secret) ([]byte, error) {
	id, err := parseIdentity(identity.Reveal())
	if err != nil {
		return nil, err
	}
	to, err := age.NewScryptRecipient(string(pass.Reveal()))
	if err != nil {
		return nil, errors.New("identidade: senha vazia")
	}
	to.SetWorkFactor(workFactor)
	return sealAge("identidade", []byte(id.String()), to)
}

// UnlockIdentity abre o arquivo do LockIdentity e devolve só a identidade:
// comentário e quebra de linha não passam.
func UnlockIdentity(b []byte, pass domain.Secret) (domain.Secret, error) {
	from, err := age.NewScryptIdentity(string(pass.Reveal()))
	if err != nil {
		return domain.Secret{}, errors.New("identidade: senha vazia")
	}
	from.SetMaxWorkFactor(workFactor)
	plain, err := openAge("identidade", b, from, "senha errada ou arquivo que não é cifrado por senha")
	if err != nil {
		return domain.Secret{}, err
	}
	id, err := parseIdentity(plain)
	if err != nil {
		return domain.Secret{}, err
	}
	return domain.NewSecret([]byte(id.String())), nil
}

// parseIdentity aceita os comentários do age-keygen, mas uma identidade só.
func parseIdentity(b []byte) (*age.HybridIdentity, error) {
	ids, err := age.ParseIdentities(bytes.NewReader(b))
	if err == nil && len(ids) == 1 {
		switch id := ids[0].(type) {
		case *age.HybridIdentity:
			return id, nil
		case *age.X25519Identity:
			return nil, errors.New("identidade: " + oldKey)
		}
	}
	return nil, errors.New("identidade: tem de haver uma só, da forma AGE-SECRET-KEY-PQ-1…")
}
