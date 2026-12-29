package config

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// prodProfile nunca herda (D05-57).
const prodProfile = "prod"

// layers é a base que o perfil pedido vê e o que ele escreve por cima. Sem
// perfil, over é vazio.
type layers struct {
	base, over sections
	profile    string // "" é a base
	inherits   bool
	noSources  bool // o perfil não lê as fontes de versão
}

// item é um elemento de lista e o caminho dele onde está escrito.
type item struct {
	value string
	path  []string
}

// baseSections são as seções que esta versão lê, na base ou num perfil.
func baseSections() []string {
	return []string{"apt", "runtimes", "services", "sites", "vault"}
}

// knownSections são as que o disable aceita.
func knownSections() []string { return slices.Concat(baseSections(), futureSections()) }

// withProfile confere a forma de todos os perfis e devolve as seções do
// pedido, já fundidas, para serem validadas uma vez só.
func (c *checker) withProfile(doc document, name string) sections {
	c.profileForm(doc.Profiles)
	c.layers = layers{base: doc.sections, inherits: true}
	if name == "" {
		return doc.sections
	}
	prof, ok := doc.Profiles[name]
	if !ok {
		have := "não há nenhum"
		if len(doc.Profiles) > 0 {
			names := slices.Sorted(maps.Keys(doc.Profiles))
			for i := range names {
				names[i] = keyName(names[i : i+1]) // entre aspas e escapado, se preciso
			}
			have = "existem: " + strings.Join(names, ", ")
		}
		c.add([]string{"profiles", name}, "o perfil de projeto %q não existe; %s", name, have)
		return doc.sections
	}
	c.profile, c.over = name, prof.sections
	c.inherits = name != prodProfile && (prof.Inherit == nil || *prof.Inherit)
	c.noSources = !c.inherits || slices.Contains(prof.Disable, "runtimes")
	if !c.inherits {
		c.base = sections{}
	}
	for _, s := range prof.Disable {
		c.base.drop(s)
	}
	return merge(c.base, c.over)
}

// profileForm confere o que não depende do perfil pedido: prod com inherit
// (D05-57) e o disable (D05-56).
func (c *checker) profileForm(profiles map[string]profileTable) {
	known := knownSections()
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		key, prof := []string{"profiles", name}, profiles[name]
		if name == prodProfile && prof.Inherit != nil && *prof.Inherit {
			c.add(sub(key, "inherit"), "o perfil prod nunca herda da base; tire a chave ou use false")
		}
		disable := sub(key, "disable")
		for i, s := range prof.Disable {
			line := c.idx.line(element(disable, i))
			switch {
			case s == "project":
				c.addAt(line, disable, "project não se desliga")
			case !slices.Contains(known, s):
				c.addAt(line, disable, "%s não é uma seção; são: %s", shown(s), strings.Join(known, ", "))
			case c.written(sub(key, s)):
				c.addAt(line, disable, "o perfil desliga %q e também declara a seção", s)
			}
		}
	}
}

func (s *sections) drop(name string) {
	switch name {
	case "apt":
		s.Apt = nil
	case "runtimes":
		s.Runtimes = nil
	case "services":
		s.Services = nil
	case "sites":
		s.Sites = nil
	case "vault":
		s.Vault = nil
	}
}

// merge funde os mapas por chave, e o que o perfil escreve vence. As listas
// ficam de fora: saem do list, que guarda onde cada elemento está.
func merge(base, over sections) sections {
	out := sections{
		Runtimes: map[string]string{}, Services: map[string]serviceTable{}, Sites: map[string]siteTable{},
		Vault: mergeVault(base.Vault, over.Vault),
	}
	maps.Copy(out.Runtimes, base.Runtimes)
	maps.Copy(out.Runtimes, over.Runtimes)
	maps.Copy(out.Services, base.Services)
	for k, o := range over.Services {
		b := out.Services[k]
		out.Services[k] = serviceTable{
			Min: cmp.Or(o.Min, b.Min), Max: cmp.Or(o.Max, b.Max), Start: cmp.Or(o.Start, b.Start),
		}
	}
	maps.Copy(out.Sites, base.Sites)
	for k, o := range over.Sites {
		b := out.Sites[k]
		out.Sites[k] = siteTable{
			Domain: cmp.Or(o.Domain, b.Domain), Root: cmp.Or(o.Root, b.Root),
			Template: cmp.Or(o.Template, b.Template), HTTPS: cmp.Or(o.HTTPS, b.HTTPS),
		}
	}
	return out
}

// list une a lista da base com a do perfil, sem repetir o que a base já tem.
func (c *checker) list(key, base, over []string) []item {
	var out []item
	for i, v := range base {
		out = append(out, item{v, element(key, i)})
	}
	written := append([]string{"profiles", c.profile}, key...)
	for i, v := range over {
		if !slices.Contains(base, v) {
			out = append(out, item{v, element(written, i)})
		}
	}
	return out
}

// badItem registra o problema no elemento it, com a chave da lista.
func (c *checker) badItem(it item, format string, args ...any) {
	c.addAt(c.idx.line(it.path), it.path[:len(it.path)-1], format, args...)
}

// where devolve onde a chave path está escrita: no perfil pedido ou na base.
// Se ela falta, vale a tabela mais próxima que a devia ter.
func (c *checker) where(path []string) []string {
	if c.profile == "" || len(path) == 0 || !slices.Contains(baseSections(), path[0]) {
		return path
	}
	written := append([]string{"profiles", c.profile}, path...)
	for n := len(path); n > 0; n-- {
		if c.written(written[:n+2]) {
			return written
		}
		if c.inherits && c.written(path[:n]) {
			return path
		}
	}
	if c.inherits {
		return path
	}
	return written
}

// written diz se a chave está no arquivo.
func (c *checker) written(path []string) bool {
	_, ok := c.idx.lines[keyName(path)]
	return ok
}
