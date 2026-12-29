package linux

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/henryavila/dev-stack/internal/host"
)

// webUser é o usuário, e o grupo, do nginx no Ubuntu.
const webUser = "www-data"

func aclCall(dir string) host.Call { return query(queryLimit, "getfacl", "-cp", dir) }

// checkDir aceita só caminho absoluto, que também não é lido como opção.
func checkDir(dir string) error {
	if !path.IsAbs(dir) {
		return fmt.Errorf("a pasta não é um caminho absoluto: %q", dir)
	}
	return nil
}

func (r *reader) CanTraverse(ctx context.Context, dir string) (bool, error) {
	if err := cmp.Or(ctx.Err(), checkDir(dir)); err != nil {
		return false, err
	}
	dir = path.Clean(dir)
	what, c := "ler a ACL de "+dir+" com o getfacl, do pacote acl", aclCall(dir)
	res, err := r.observe(ctx, c)
	if err != nil && !errors.Is(err, host.ErrLimit) {
		// O getfacl não rodou. Sem o pacote dele, a resposta é "ainda não": um erro
		// aqui pararia o install antes de ele pôr o pacote (ADR 0028, item 2).
		if st, err := r.Package(ctx, "acl"); err == nil && !st.Installed {
			return false, nil
		}
	}
	if err := failure(what, c, res, err); err != nil {
		return false, err
	}
	open, err := parseACL(string(res.Stdout))
	if err != nil {
		return false, fmt.Errorf("%s: %w", what, err)
	}
	return open, nil
}

// parseACL diz se o webUser atravessa a pasta. Como no kernel, vale a primeira
// entrada que casa: a do usuário, a do grupo e a dos outros. O getfacl -c não
// diz o dono nem o grupo da pasta: quando um deles é o webUser, a resposta é a
// das outras entradas.
func parseACL(out string) (bool, error) {
	perms := map[string]string{}
	for line := range strings.Lines(out) {
		entry, note, _ := strings.Cut(strings.TrimSpace(line), "#")
		entry = strings.TrimSpace(entry)
		i := strings.LastIndex(entry, ":")
		if i < 0 {
			continue
		}
		perm := entry[i+1:]
		// A máscara corta a permissão escrita; a que vale vem no comentário.
		if effective, ok := strings.CutPrefix(note, "effective:"); ok {
			perm = effective
		}
		perms[entry[:i]] = perm
	}
	if _, ok := perms["other:"]; !ok {
		return false, errors.New("o getfacl não disse a permissão dos outros")
	}
	for _, key := range []string{"user:" + webUser, "group:" + webUser, "other:"} {
		if perm, ok := perms[key]; ok {
			return strings.HasSuffix(perm, "x"), nil
		}
	}
	return false, nil
}

// AllowTraverse não faz nada com a pasta que o webUser já atravessa. O link é
// recusado: o setfacl de root o seguiria, e um link do repositório abriria uma
// pasta que não é dele.
// escolha do executor: o ADR 0028 não fala de link.
func (p *platform) AllowTraverse(ctx context.Context, dir string) error {
	open, err := p.CanTraverse(ctx, dir)
	if err != nil || open {
		return err
	}
	dir = path.Clean(dir)
	what := "deixar o " + webUser + " atravessar " + dir
	link, err := p.isLink(dir)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if link {
		return fmt.Errorf("%s: é um link: use o caminho verdadeiro da pasta", what)
	}
	_, err = p.run(ctx, what, root(fileLimit, "setfacl", "-m", "u:"+webUser+":x", dir))
	return err
}

// isLink olha o último nome do caminho; o Stat da porta segue os links.
func (r *reader) isLink(name string) (bool, error) {
	entries, err := r.files.ReadDir(path.Dir(name))
	i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == path.Base(name) })
	return i >= 0 && entries[i].Type()&fs.ModeSymlink != 0, err
}
