package vault

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

// personal diz que chave privada de uma pessoa data tem; "" é nenhuma. As de aplicação
// (BEGIN PRIVATE KEY, RSA e EC) passam, salvo num arquivo com nome de pessoa.
func personal(data domain.Secret, named bool) string {
	marks := [][2]string{{"BEGIN OPENSSH PRIVATE KEY", "SSH"}, {"BEGIN PGP PRIVATE KEY BLOCK", "gpg"}, {"AGE-SECRET-KEY-", "age"}}
	if named {
		marks = append(marks, [2]string{"PRIVATE KEY", "SSH"}, [2]string{"PuTTY-User-Key-File", "SSH"})
	}
	for _, mark := range marks {
		if bytes.Contains(data.Reveal(), []byte(mark[0])) {
			return mark[1]
		}
	}
	return ""
}

// privateName é a regra de mesmo nome do config, que num glob só vê o padrão.
func privateName(name string) bool {
	return !strings.HasSuffix(name, ".pub") && regexp.MustCompile(`(?s)^id_([^.]*|(rsa|dsa|ecdsa|ed25519|xmss).*)$`).MatchString(name)
}

// private recusa a chave privada de uma pessoa, com o item e a chave, nunca o valor, e nada
// a desliga (ADR 0031, item 7). No edit, passa o que já estava no cofre e não mudou.
func (p part) private() error {
	for _, f := range p.now {
		if p.here == nil && slices.ContainsFunc(p.old, func(o seal.File) bool { return o.Path == f.Path && bytes.Equal(o.Data.Reveal(), f.Data.Reveal()) }) {
			continue
		}
		name, glob := fold(path.Base(f.Path)), p.kind == kindGlob
		key, what := f.Path, personal(f.Data, glob && strings.HasPrefix(name, "id_") && !strings.HasSuffix(name, ".pub"))
		switch {
		case what == "" && glob && privateName(name):
			return fmt.Errorf("%s: %s foi recusado só pelo nome, que é o de uma chave privada SSH: se é outra coisa, basta dar outro nome", p.item, key)
		case what == "":
			continue
		case p.kind == kindJSON:
			key = p.key
		case p.kind == kindEnv: // num comentário, ou num .env que não se lê, fica o nome do arquivo
			env, _ := seal.ParseEnv(f.Data)
			if i := slices.IndexFunc(env.Keys(), func(k string) bool { v, _ := env.Get(k); return personal(v, false) != "" }); i >= 0 {
				key = env.Keys()[i]
			}
		}
		return fmt.Errorf("%s: %s tem a chave privada de uma pessoa (%s), que nunca entra no cofre: tire-a do destino e, "+
			"se ela já está no cofre, também de lá, com devstack vault edit, e troque-a por outra", p.item, key, what)
	}
	return nil
}
