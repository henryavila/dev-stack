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
	// escolha do executor: enquanto o perfil não se aplica, pedir um é erro;
	// devolver a base no lugar dele seria errado em silêncio.
	if in.Profile != "" {
		c.add([]string{"profiles", in.Profile}, "o perfil de projeto ainda não é suportado nesta versão")
	}
	p.Requirements = slices.Concat(
		c.apt(doc.Apt), c.runtimes(doc.Runtimes), c.services(doc.Services), c.sites(doc.Sites, in.Dir),
	)
	for i := range p.Requirements {
		p.Requirements[i].By = p.ID
	}
	return p
}

func (c *checker) apt(names []string) []domain.Requirement {
	key := []string{"apt"}
	valid := regexp.MustCompile(aptPattern)
	for i, n := range names {
		// escolha do executor: a regra de nome do Debian, sem "-" nem "." no
		// fim. O nome vira argumento do apt: "-y" seria opção, "x=1" versão e
		// "x-" remover o pacote (ADR 0007).
		if !valid.MatchString(n) {
			c.addAt(c.idx.line(element(key, i)), key, "%q não é um nome de pacote", n)
		}
	}
	var out []domain.Requirement
	for _, n := range sorted(names) {
		out = append(out, request(key, domain.KindPackage, n, nil))
	}
	return out
}

func (c *checker) runtimes(table map[string]string) []domain.Requirement {
	var out []domain.Requirement
	for _, name := range slices.Sorted(maps.Keys(table)) {
		key := []string{"runtimes", name}
		// escolha do executor: o M1 só tem fonte e pedido para o node.
		if name != "node" {
			c.add(key, "a seção runtimes só aceita node nesta versão")
			continue
		}
		out = append(out, request(key, domain.KindTool, name, rangeSpec(c.parseRange(table[name], key))))
	}
	return out
}

func (c *checker) services(table map[string]serviceTable) []domain.Requirement {
	var out []domain.Requirement
	for _, name := range slices.Sorted(maps.Keys(table)) {
		key := []string{"services", name}
		if name != "redis" {
			c.add(key, "a seção services só aceita redis nesta versão")
			continue
		}
		spec := rangeSpec(c.serviceRange(table[name], key))
		spec[domain.SpecRun] = runStarted
		c.start(table[name].Start, sub(key, "start"))
		out = append(out, request(key, domain.KindService, name, spec))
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
	switch *start {
	case "boot":
	case "demand", "manual":
		c.add(key, "%q ainda não suportado nesta versão; só aceita boot", *start)
	default:
		c.add(key, "%q não vale: só aceita boot", *start)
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
		aliases := sub(key, "aliases")
		for i, a := range s.Aliases {
			if !valid.MatchString(a) {
				c.addAt(c.idx.line(element(aliases, i)), aliases, "%q não casa com %s", a, domainPattern)
			}
		}
		root, ok := c.need(s.Root, sub(key, "root"))
		if ok {
			c.root(root, sub(key, "root"))
		}
		template, ok := c.need(s.Template, sub(key, "template"))
		if ok && template != "static" {
			c.add(sub(key, "template"), "%q não vale: só aceita static", template)
		}
		https := httpsDefault // escopo v2: o padrão é redirect
		if s.HTTPS != nil {
			https = *s.HTTPS
		}
		if !slices.Contains([]string{httpsDefault, "both", "off"}, https) {
			c.add(sub(key, "https"), "%q não vale: só aceita redirect, both ou off", https)
		}
		out = append(out,
			request(key, domain.KindService, "nginx", map[string]string{domain.SpecRun: runStarted}),
			request(key, domain.KindCA, "local", nil),
			// aliases vai mesmo vazio: sem a chave, o plano ignoraria um alias
			// que saiu do TOML e ficou no host.
			request(key, domain.KindSite, host, map[string]string{
				"domain": host, "aliases": strings.Join(sorted(s.Aliases), " "),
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
		c.add(key, "%q tem de ser relativo à pasta do projeto", root)
	case clean == ".." || strings.HasPrefix(clean, "../"):
		c.add(key, "%q sai do projeto", root)
	case strings.ContainsFunc(root, unicode.IsControl):
		// escolha do executor: quebra de linha e NUL não chegam ao nginx.
		c.add(key, "%q tem caractere de controle", root)
	case strings.ContainsAny(root, rootRefused):
		c.add(key, "%q tem caractere que não vale aqui: nenhum de %s", root, rootRefused)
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
		c.add(key, "%q não casa com %s", v, re)
	}
}

func (c *checker) version(v string, key []string) bool {
	_, err := domain.ParseVersion(v)
	if err != nil {
		c.add(key, "%v", err)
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
		c.add(key, "%v", err)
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
