package config

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	idPattern     = `^[a-z][a-z0-9-]{0,39}$`
	domainPattern = `^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.test$`
	aptPattern    = `^[a-z0-9][a-z0-9+.-]*[a-z0-9+]$`
	runStarted    = "started"
	httpsDefault  = "redirect"
	rootRefused   = ";{}$\"'\\#`" // têm sentido na configuração do nginx
)

// As listas fechadas do ADR 0026: quem valida e o schema leem daqui.
func runtimeNames() []string { return []string{"node"} }
func serviceNames() []string { return []string{"redis"} }
func startModes() []string   { return []string{"boot"} }
func templates() []string    { return []string{"static"} }
func httpsModes() []string   { return []string{httpsDefault, "both", "off"} }

// project valida o documento inteiro e monta o projeto. O resultado só vale se
// nada foi registrado em c.problems.
func (c *checker) project(doc document, in Input) Project {
	p := Project{Dir: in.Dir}
	idKey := []string{"project", "id"}
	if id, ok := c.need(doc.Project.ID, idKey); ok {
		c.match(regexp.MustCompile(idPattern), id, idKey)
		p.ID = id
	}
	if d := doc.Project.Devstack; d != nil {
		p.Devstack = c.parseRange(*d, []string{"project", "devstack"})
	}
	s := c.withProfile(doc, in.Profile)
	vault, items := c.vault(s.Vault, p.ID, in.Dir)
	p.Vault = vault
	p.Requirements = slices.Concat(
		c.apt(), c.runtimes(s.Runtimes, in.Files), c.services(s.Services), c.sites(s.Sites, in.Dir), items,
	)
	for i := range p.Requirements {
		p.Requirements[i].By = p.ID
	}
	return p
}

func (c *checker) apt() []domain.Requirement {
	valid := regexp.MustCompile(aptPattern)
	items := c.list([]string{"apt"}, c.base.Apt, c.over.Apt)
	var names []string
	for _, it := range items {
		// escolha do executor: a regra de nome do Debian, sem "-" nem "." no
		// fim. O nome vira argumento do apt: "-y" seria opção, "x=1" versão e
		// "x-" remover o pacote (ADR 0007).
		if !valid.MatchString(it.value) {
			c.badItem(it, "%s não é um nome de pacote", shown(it.value))
		}
		names = append(names, it.value)
	}
	var out []domain.Requirement
	for _, n := range sorted(names) {
		first := items[slices.Index(names, n)].path
		out = append(out, request(first[:len(first)-1], domain.KindPackage, n, nil))
	}
	return out
}

func (c *checker) runtimes(table map[string]string, files map[string][]byte) []domain.Requirement {
	var out []domain.Requirement
	var sources []source
	if !c.noSources {
		sources = readSources(files)
	}
	for _, name := range slices.Sorted(maps.Keys(table)) {
		key := []string{"runtimes", name}
		// escolha do executor: o M1 só tem fonte e pedido para o node.
		if !slices.Contains(runtimeNames(), name) {
			c.add(key, "a seção runtimes só aceita node nesta versão")
			continue
		}
		before := len(c.problems)
		r := c.parseRange(table[name], key)
		if len(c.problems) == before {
			c.againstTOML(sources, mainFile, table[name], r)
		}
		out = append(out, request(c.where(key), domain.KindTool, name, rangeSpec(r)))
	}
	if _, ok := table["node"]; ok {
		return out
	}
	if s, ok := c.fromSources(sources); ok {
		out = append(out, domain.Requirement{
			Resource: domain.Resource{Kind: domain.KindTool, ID: "node", Spec: rangeSpec(s.span)}, Key: s.file,
		})
	}
	return out
}

func (c *checker) services(table map[string]serviceTable) []domain.Requirement {
	var out []domain.Requirement
	for _, name := range slices.Sorted(maps.Keys(table)) {
		key := []string{"services", name}
		if !slices.Contains(serviceNames(), name) {
			c.add(key, "a seção services só aceita redis nesta versão")
			continue
		}
		spec := rangeSpec(c.serviceRange(table[name], key))
		spec[domain.SpecRun] = runStarted
		c.start(table[name].Start, sub(key, "start"))
		out = append(out, request(c.where(key), domain.KindService, name, spec))
	}
	return out
}

// serviceRange monta [min, below): max inclui tudo que começa por ele.
func (c *checker) serviceRange(s serviceTable, key []string) domain.Range {
	minKey, maxKey := sub(key, "min"), sub(key, "max")
	// escolha do executor: min é obrigatório; o ADR 0007 só chama max de
	// opcional.
	low, ok := c.need(s.Min, minKey)
	if ok {
		ok = c.version(low, minKey)
	}
	if s.Max == nil {
		if !ok {
			return domain.Range{}
		}
		r, _ := domain.NewRange(low, "") // low já passou no ParseVersion
		return r
	}
	if !c.version(*s.Max, maxKey) {
		return domain.Range{}
	}
	top, err := domain.ParseRange(*s.Max)
	if err != nil {
		c.add(maxKey, "%v", err)
		return domain.Range{}
	}
	if !ok {
		return domain.Range{}
	}
	_, below := top.Bounds()
	r, err := domain.NewRange(low, below)
	if err != nil {
		c.add(maxKey, "%v", err)
	}
	return r
}

func (c *checker) start(start *string, key []string) {
	if start == nil {
		return
	}
	switch {
	case slices.Contains(startModes(), *start):
	case *start == "demand" || *start == "manual":
		c.add(key, "%q ainda não suportado nesta versão; só aceita boot", *start)
	default:
		c.add(key, "%s não vale: só aceita boot", shown(*start))
	}
}

func (c *checker) sites(table map[string]siteTable, dir string) []domain.Requirement {
	var out []domain.Requirement
	valid := regexp.MustCompile(domainPattern)
	for _, name := range slices.Sorted(maps.Keys(table)) {
		key, s := []string{"sites", name}, table[name]
		host, ok := c.need(s.Domain, sub(key, "domain"))
		if ok {
			c.match(valid, host, sub(key, "domain"))
		}
		var aliases []string
		for _, it := range c.list(sub(key, "aliases"), c.base.Sites[name].Aliases, c.over.Sites[name].Aliases) {
			if !valid.MatchString(it.value) {
				c.badItem(it, "%s não casa com %s", shown(it.value), domainPattern)
			}
			aliases = append(aliases, it.value)
		}
		root, ok := c.need(s.Root, sub(key, "root"))
		if ok {
			c.root(root, sub(key, "root"))
		}
		template, ok := c.need(s.Template, sub(key, "template"))
		if ok && !slices.Contains(templates(), template) {
			c.add(sub(key, "template"), "%s não vale: só aceita static", shown(template))
		}
		https := httpsDefault // escopo v2: o padrão é redirect
		if s.HTTPS != nil {
			https = *s.HTTPS
		}
		if !slices.Contains(httpsModes(), https) {
			c.add(sub(key, "https"), "%s não vale: só aceita redirect, both ou off", shown(https))
		}
		at := c.where(key)
		out = append(out,
			// O getfacl e o setfacl, que abrem a pasta do site ao servidor web, não
			// vêm no Ubuntu (ADR 0028, item 3).
			request(at, domain.KindPackage, "acl", nil),
			request(at, domain.KindService, "nginx", map[string]string{domain.SpecRun: runStarted}),
			request(at, domain.KindCA, "local", nil),
			// aliases vai mesmo vazio: sem a chave, o plano ignoraria um alias
			// que saiu do TOML e ficou no host.
			request(at, domain.KindSite, host, map[string]string{
				"domain": host, "aliases": strings.Join(sorted(aliases), " "),
				"root": path.Join(dir, root), "template": template, "https": https,
			}))
	}
	return out
}

// root recusa o que não é uma pasta de dentro do projeto.
func (c *checker) root(root string, key []string) {
	clean := path.Clean(root)
	switch {
	case root == "":
		c.add(key, "caminho vazio; use \".\" para a pasta do projeto")
	case path.IsAbs(root):
		c.add(key, "%s tem de ser relativo à pasta do projeto", shown(root))
	case clean == ".." || strings.HasPrefix(clean, "../"):
		c.add(key, "%s sai do projeto", shown(root))
	case strings.ContainsFunc(root, unicode.IsControl):
		// escolha do executor: quebra de linha e NUL não chegam ao nginx.
		c.add(key, "%s tem caractere de controle", shown(root))
	case strings.ContainsAny(root, rootRefused):
		c.add(key, "%s tem caractere que não vale aqui: nenhum de %s", shown(root), rootRefused)
	case slices.ContainsFunc(strings.Split(root, "/"), func(part string) bool {
		// escolha do executor: "." e ".." são caminho, não nome de pasta.
		return strings.HasPrefix(part, ".") && part != "." && part != ".."
	}):
		c.add(key, "%s passa por uma pasta oculta: nenhuma parte pode começar por ponto", shown(root))
	}
}

// need devolve o valor de uma chave obrigatória; falso quando ela falta.
func (c *checker) need(v *string, key []string) (string, bool) {
	if v == nil {
		c.add(key, "falta a chave")
		return "", false
	}
	return *v, true
}

func (c *checker) match(re *regexp.Regexp, v string, key []string) {
	if !re.MatchString(v) {
		c.add(key, "%s não casa com %s", shown(v), re)
	}
}

func (c *checker) version(v string, key []string) bool {
	_, err := domain.ParseVersion(v)
	if err != nil {
		c.add(key, "%s", reason(err))
	}
	return err == nil
}

// parseRange recusa "", que o ParseRange lê como "qualquer versão".
func (c *checker) parseRange(v string, key []string) domain.Range {
	if v == "" {
		c.add(key, "faixa vazia; escreva a faixa ou tire a chave")
		return domain.Range{}
	}
	r, err := domain.ParseRange(v)
	if err != nil {
		c.add(key, "%s", reason(err))
	}
	return r
}

// rangeSpec traduz a faixa; o lado aberto não entra.
func rangeSpec(r domain.Range) map[string]string {
	low, below := r.Bounds()
	spec := map[string]string{domain.SpecMin: low, domain.SpecBelow: below}
	maps.DeleteFunc(spec, func(_, v string) bool { return v == "" })
	return spec
}

func request(key []string, kind domain.ResourceKind, id string, spec map[string]string) domain.Requirement {
	return domain.Requirement{Resource: domain.Resource{Kind: kind, ID: id, Spec: spec}, Key: keyName(key)}
}

// sub é o caminho da chave name dentro de key.
func sub(key []string, name string) []string {
	return append(key[:len(key):len(key)], name)
}

// sorted devolve uma cópia ordenada e sem repetição.
func sorted(in []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(in)))
}
