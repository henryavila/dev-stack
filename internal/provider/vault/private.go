package vault

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

// personal diz que chave privada de uma pessoa data tem; "" é nenhuma. As de aplicação
// (BEGIN PRIVATE KEY, RSA e EC) passam: não há como saber de quem são.
func personal(data domain.Secret) string {
	for _, mark := range [][2]string{
		{"BEGIN OPENSSH PRIVATE KEY", "SSH"},
		{"BEGIN PGP PRIVATE KEY BLOCK", "gpg"},
		{"AGE-SECRET-KEY-", "age"},
	} {
		if bytes.Contains(data.Reveal(), []byte(mark[0])) {
			return mark[1]
		}
	}
	return ""
}

// private recusa o item que levaria ao cofre a chave privada de uma pessoa. Diz o item e
// a chave, nunca o valor, e nada a desliga (ADR 0031, item 7).
func (p part) private() error {
	for _, f := range p.now {
		key, what := f.Path, personal(f.Data)
		// escolha do executor: o validate só vê o padrão do glob, e o nome de cada arquivo
		// aparece aqui.
		if name := fold(path.Base(f.Path)); what == "" && strings.HasPrefix(name, "id_") && !strings.HasSuffix(name, ".pub") {
			what = "SSH, pelo nome id_*"
		}
		if what == "" {
			continue
		}
		switch p.kind {
		case kindJSON:
			key = p.key
		case kindEnv: // num comentário, ou num .env que não se lê, fica o nome do arquivo
			env, _ := seal.ParseEnv(f.Data)
			if i := slices.IndexFunc(env.Keys(), func(k string) bool { v, _ := env.Get(k); return personal(v) != "" }); i >= 0 {
				key = env.Keys()[i]
			}
		}
		return fmt.Errorf("%s: %s tem a chave privada de uma pessoa (%s), que nunca entra no cofre: tire-a do destino e, "+
			"se ela já está no cofre, também de lá, com devstack vault edit, e troque-a por outra", p.item, key, what)
	}
	return nil
}
