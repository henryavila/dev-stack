package vault

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/seal"
)

// marks são as impressões do conteúdo: uma por chave de only num env-file, a da
// key num json e uma só, com o nome do arquivo, nos outros.
func (a ask) marks(mac, data domain.Secret, rel string, only []string) (map[string]string, error) {
	switch a.kind {
	case kindEnv:
		env, err := seal.ParseEnv(data)
		if err != nil {
			return nil, err
		}
		return envMarks(mac, env, only)
	case kindJSON:
		value, ok, err := seal.SubtreeJSON(data, a.key)
		if err != nil || !ok {
			return nil, err
		}
		return map[string]string{a.key: seal.Fingerprint(mac, value)}, nil
	}
	return map[string]string{rel: seal.Fingerprint(mac, data)}, nil
}

// envMarks usa o valor, para uma troca de aspas não contar como edição. Num valor
// com ${ elas contam: "${X}" a aplicação expande, e '${X}' é texto. O valor que o
// Get devolve é igual nos dois, e a impressão é a do que está escrito.
func envMarks(mac domain.Secret, env seal.Env, only []string) (map[string]string, error) {
	wanted, out, others, written := map[string]bool{}, map[string]string{}, []string(nil), false
	for _, k := range only {
		wanted[k] = true
	}
	for _, k := range env.Keys() {
		value, _ := env.Get(k)
		switch {
		case wanted[k] && bytes.Contains(value.Reveal(), []byte("${")):
			written = true
			continue
		case wanted[k]:
			out[k] = seal.Fingerprint(mac, value)
		}
		others = append(others, k)
	}
	if !written {
		return out, nil
	}
	// Só as chaves com ${, sem comentário entre elas.
	few, err := seal.MergeEnv(seal.Env{}, env, others)
	if err != nil {
		return nil, err
	}
	rest := string(few.Bytes().Reveal())
	for _, k := range few.Keys() {
		_, rest, _ = strings.Cut(rest, k+"=")
		end := rawEnd(rest)
		out[k] = seal.Fingerprint(mac, domain.NewSecret([]byte(rest[:end])))
		rest = rest[end:]
	}
	return out, nil
}

// rawEnd é onde acaba o valor escrito no começo de s, que o seal já conferiu.
func rawEnd(s string) int {
	if s == "" || s[0] != '"' && s[0] != '\'' {
		return len(s) - len(strings.TrimLeftFunc(s, func(r rune) bool { return !strings.ContainsRune(" \t\r\n", r) }))
	}
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == s[0]:
			return i + 1
		case s[i] == '\\' && s[0] == '"':
			i++
		}
	}
	return len(s)
}

// wanted são as impressões do que o cofre pede: sem as chaves de except, e com o
// valor que o bash executaria já escrito como texto.
func (a ask) wanted(mac, src domain.Secret, rel string) (map[string]string, error) {
	if a.kind == kindJSON {
		// O item guarda só o valor da key.
		doc, err := seal.MergeJSON(domain.Secret{}, a.key, src)
		if err != nil {
			return nil, err
		}
		return a.marks(mac, doc, rel, nil)
	}
	if a.kind != kindEnv {
		return a.marks(mac, src, rel, nil)
	}
	env, err := inert(src)
	if err != nil {
		return nil, err
	}
	return envMarks(mac, env, a.managed(env))
}

// kept é o wanted do que está no cofre: o erro diz onde consertar.
func (a ask) kept(mac, src domain.Secret, rel string) (map[string]string, error) {
	marks, err := a.wanted(mac, src, rel)
	if err != nil {
		err = fmt.Errorf("o que está no cofre não serve: %w; rode devstack vault edit para consertar", err)
	}
	return marks, err
}

func inert(src domain.Secret) (seal.Env, error) {
	env, err := seal.ParseEnv(src)
	if err != nil {
		return seal.Env{}, err
	}
	return env.Inert()
}

func (a ask) managed(env seal.Env) []string {
	return slices.DeleteFunc(env.Keys(), func(k string) bool { return slices.Contains(a.except, k) })
}

// merge é o destino novo. As chaves de keep ficam como a pessoa as pôs.
func (a ask) merge(old dest, src domain.Secret, keep []string) (domain.Secret, error) {
	switch {
	case a.kind == kindJSON:
		return seal.MergeJSON(old.data, a.key, src)
	case a.kind != kindEnv:
		return src, nil
	}
	env, err := inert(src)
	if err == nil && old.exists {
		var now seal.Env
		if now, err = seal.ParseEnv(old.data); err == nil {
			env, err = seal.MergeEnv(now, env, slices.Concat(a.except, keep))
		}
	}
	return env.Bytes(), err
}

// warnings são os avisos sobre as chaves que o cofre pôs num .env, com o nome
// delas.
func (a ask) warnings(data domain.Secret, marks map[string]string) []string {
	if a.kind != kindEnv {
		return nil
	}
	env, err := seal.ParseEnv(data)
	if err != nil {
		return nil // quem comparou já disse
	}
	shell := []string{"BASH_ENV", "ENV", "PATH", "LD_PRELOAD", "PROMPT_COMMAND", "NODE_OPTIONS", "PS0", "PS1"}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(marks)) {
		if slices.Contains(shell, k) {
			out = append(out, k+" vem do cofre e muda o próprio shell ou o Node")
		}
		value, _ := env.Get(k)
		if v := value.Reveal(); bytes.ContainsRune(v, '\'') && bytes.ContainsAny(v, "$\"\\") {
			out = append(out, k+": o dotenv do Node pode ler este valor com barras a mais")
		}
	}
	return out
}

func keysOf(marks map[string]string) []string { return slices.Collect(maps.Keys(marks)) }
