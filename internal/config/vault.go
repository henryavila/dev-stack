package config

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/henryavila/dev-stack/internal/domain"
)

const (
	kindEnv  = "env-file"
	kindGlob = "glob"
	kindJSON = "json"
	homeDir  = "~/"

	// repoPattern são as três formas do ADR 0031, item 2. Segmento só de
	// pontos, usuário, consulta e % ficam de fora.
	repoSegment = `\.?[A-Za-z0-9_-][A-Za-z0-9._-]*`
	repoPattern = `^([A-Za-z0-9][A-Za-z0-9_-]*/` + repoSegment +
		`|https://[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?(/` + repoSegment + `)+` +
		`|file://(/` + repoSegment + `)+)$`

	// O config não importa o seal (ADR 0002): estas são cópias das regras
	// dele, e o TestLoadVaultLikeSeal repete os casos do teste de lá.
	envKeyPattern = `^[A-Za-z_][A-Za-z0-9_]*$`
	maxVaultName  = 128
	maxVaultPath  = 1024
	badLabel      = "vazio, longo, com espaço na ponta ou com caractere invisível"
)

// VaultConfig é o cofre do projeto: a URL do repositório, na forma canônica, e
// o escopo, que é o project.id quando o TOML não diz.
type VaultConfig struct{ Repo, Scope string }

type vaultTable struct {
	Repo  *string                   `toml:"repo"`
	Scope *string                   `toml:"scope"`
	Items map[string]vaultItemTable `toml:"items"`
}

type vaultItemTable struct {
	Kind   *string  `toml:"kind"`
	Path   *string  `toml:"path"`
	Key    *string  `toml:"key"`
	Except []string `toml:"except"`
}

// vaultItem é um item conferido; path já vem limpo, e folded é ele sem a caixa.
type vaultItem struct {
	name, kind, path, key string
	folded                string
	except                []string
	exceptAt              place // a chave except ou, se ela falta, o item
}

func vaultKinds() []string      { return []string{kindEnv, "file", kindGlob, kindJSON} }
func laterVaultKinds() []string { return []string{"env-token", "login", "machines"} }

// vault confere a seção e devolve um pedido por item (ADR 0031, itens 3 e 5).
func (c *checker) vault(v *vaultTable, id, dir string) (VaultConfig, []domain.Requirement) {
	if v == nil {
		return VaultConfig{}, nil
	}
	out := VaultConfig{Scope: id}
	repoKey, scopeKey := []string{"vault", "repo"}, []string{"vault", "scope"}
	if repo, ok := c.need(v.Repo, repoKey); ok {
		// O valor não sai na mensagem: uma URL recusada pode trazer um token.
		if !regexp.MustCompile(repoPattern).MatchString(repo) ||
			!strings.Contains(repo, "://") && strings.HasSuffix(repo, ".git") {
			c.add(repoKey, "o repositório tem de ser dono/nome, sem .git, https://servidor/caminho ou file:///caminho, "+
				"sem usuário, senha nem caractere especial")
		}
		out.Repo = canonicalRepo(repo)
	}
	if v.Scope != nil {
		out.Scope = *v.Scope
		if !segment(out.Scope) {
			c.add(scopeKey, "%s não vale: com barra ou %s", shown(out.Scope), badLabel)
		}
	}
	var items []vaultItem
	var reqs []domain.Requirement
	for _, name := range slices.Sorted(maps.Keys(v.Items)) {
		it, ok := c.vaultItem(name, v.Items[name])
		if !ok {
			continue
		}
		key := []string{"vault", "items", name}
		// Só o primeiro choque: um por par seria o quadrado dos itens.
		if i := slices.IndexFunc(items, it.clashes); i >= 0 {
			c.add(sub(key, "path"), "%s se sobrepõe ao destino do item %s, %s: cada destino tem um item só",
				shown(it.path), shown(items[i].name), shown(items[i].path))
		}
		items = append(items, it)
		reqs = append(reqs, it.request(c.where(key), out, id, dir))
	}
	// Nenhuma seção escreve no .env ainda: services e workers chegam depois.
	c.problems = append(c.problems, exceptProblems(map[string]string{}, items)...)
	return out, reqs
}

// vaultItem confere um item; falso se ele teve algum problema.
func (c *checker) vaultItem(name string, t vaultItemTable) (vaultItem, bool) {
	before := len(c.problems)
	key := []string{"vault", "items", name}
	if !segment(name) {
		c.add(key, "nome de item com barra ou %s", badLabel)
	}
	it := vaultItem{name: name}
	kind, hasKind := c.need(t.Kind, sub(key, "kind"))
	it.kind = kind
	switch {
	case !hasKind:
	case slices.Contains(laterVaultKinds(), kind):
		c.add(sub(key, "kind"), "%q ainda não suportado nesta versão; só aceita %s", kind, strings.Join(vaultKinds(), ", "))
	case !slices.Contains(vaultKinds(), kind):
		c.add(sub(key, "kind"), "%s não vale: só aceita %s", shown(kind), strings.Join(vaultKinds(), ", "))
	}
	p, ok := c.need(t.Path, sub(key, "path"))
	known := slices.Contains(vaultKinds(), kind) // sem o tipo, as regras dele não valem
	if ok && known {
		clean, bad := vaultPath(kind, p)
		if bad != "" {
			c.add(sub(key, "path"), "%s %s", shown(p), bad)
		}
		it.path, it.folded = clean, foldPath(clean)
	}
	if known {
		c.vaultKey(&it, t.Key, sub(key, "key"))
		c.vaultExcept(&it, sub(key, "except"))
	}
	return it, len(c.problems) == before
}

func (c *checker) vaultKey(it *vaultItem, v *string, key []string) {
	switch {
	case it.kind != kindJSON && v != nil:
		c.add(key, "key só vale em json")
	case it.kind == kindJSON:
		k, ok := c.need(v, key)
		if ok && !label(k, maxVaultName) {
			c.add(key, "%s não vale: %s", shown(k), badLabel)
		}
		it.key = k
	}
}

func (c *checker) vaultExcept(it *vaultItem, key []string) {
	lists := [2][]string{}
	for i, v := range []*vaultTable{c.base.Vault, c.over.Vault} {
		if v != nil {
			lists[i] = v.Items[it.name].Except
		}
	}
	at := c.where(key)
	it.exceptAt = place{c.idx.line(at), at}
	if it.kind != kindEnv {
		if lists[0] != nil || lists[1] != nil { // a lista vazia também
			c.add(key, "except só vale em env-file")
		}
		return
	}
	valid := regexp.MustCompile(envKeyPattern)
	for _, e := range c.list(key, lists[0], lists[1]) {
		if !valid.MatchString(e.value) {
			// O elemento não sai na mensagem: pode ser um CHAVE=valor colado.
			i, _ := strconv.Atoi(e.path[len(e.path)-1])
			c.badItem(e, "o elemento %d da lista não é um nome de chave do .env", i+1)
		}
		it.except = append(it.except, e.value)
	}
}

// vaultPath devolve o caminho limpo e, se ele não vale, o motivo. É só texto:
// link, arquivo que o glob casa e git check-ignore são do provider.
func vaultPath(kind, p string) (clean, bad string) {
	rel, home := strings.CutPrefix(p, homeDir)
	last := rel[strings.LastIndex(rel, "/")+1:]
	clean = path.Clean(rel)
	parts := strings.Split(clean, "/")
	folder, name := path.Split(clean)
	is := func(want string) func(string) bool {
		// O disco do Windows e o do Mac não diferenciam a caixa.
		return func(part string) bool { return strings.EqualFold(part, want) }
	}
	switch {
	case home && kind != kindJSON:
		bad = "começa por ~/, que só vale em json"
	case path.IsAbs(rel):
		bad = "tem de ser relativo"
	case clean == ".." || strings.HasPrefix(clean, "../"):
		bad = "sai da pasta do projeto ou da pessoal"
	case clean == "." || last == "" || last == "." || last == "..":
		bad = "é uma pasta; escreva o arquivo"
	case !label(clean, maxVaultPath-len(p)+len(rel)): // o ~/ conta no limite
		bad = "não vale: " + badLabel
	case strings.ContainsAny(rel, `~\`):
		// escolha do executor: o ~ só vale no ~/ do começo.
		bad = `tem ~ fora do começo ou \`
	case slices.ContainsFunc(parts, is(".git")):
		// escolha do executor: um hook ou um config do git executa comando.
		bad = "passa pela pasta .git"
	case !home && is(".devstack")(parts[0]):
		// escolha do executor: a pasta inteira, e não só o devstack.toml e o
		// lock; os steps que o install roda moram nela.
		bad = "passa pela pasta .devstack, que é do devstack"
	case kind == kindJSON && strings.Contains(clean, "#"):
		bad = "tem #, que no ID do pedido separa o caminho da key"
	case kind != kindGlob && strings.Contains(clean, "*"):
		bad = "tem *, que só vale em glob"
	case kind == kindGlob && (strings.Contains(folder, "*") || !strings.Contains(name, "*")):
		bad = "tem de ter * no último segmento, e só nele"
	case kind == kindGlob && strings.ContainsAny(clean, "?[]"):
		bad = "tem ?, [ ou ]: glob só aceita *"
	default:
		bad = personal(clean)
	}
	if home {
		clean = homeDir + clean
	}
	return clean, bad
}

// personal diz por que o arquivo é a chave ou a credencial de uma pessoa, ou a CA desta
// máquina: nada disso entra no cofre (ADR 0031, item 3). O que tem outro nome o provider
// confere pelo conteúdo.
func personal(clean string) string {
	const only = ", que é só de uma pessoa e nunca entra no cofre: tire o item e, se ela já está lá, troque-a por outra e refaça o arquivo do escopo (ADR 0031, item 3)"
	parts := strings.Split(foldPath(clean), "/")
	name := parts[len(parts)-1]
	has := func(want string) bool { return slices.Contains(parts, want) }
	switch {
	case has(".ssh"), has(".gnupg"), has(".claude"):
		return "passa por .ssh, .gnupg ou .claude, onde fica chave ou credencial" + only
	case strings.HasPrefix(name, ".") && shareName(name, ".credentials.json"): // como no shell, o * não casa nome oculto
		return "é, ou pode casar com, a credencial do Claude (.credentials.json)" + only
	case privateName(name):
		return "tem nome de chave privada SSH" + only + ", ou, se o arquivo é outra coisa, dê outro nome a ele"
	case strings.HasSuffix("/"+path.Dir(foldPath(clean)), "/devstack/ca") && (shareName(name, "*.key") || shareName(name, "*.pem")):
		return "é a chave da CA do devstack, que é só desta máquina e nunca entra no cofre: tire o item, e cada máquina cria a sua"
	}
	return ""
}

// privateName diz se name, sem a caixa, é o de uma chave privada SSH. O provider/vault não
// pode importar daqui e tem a mesma regra: o TestNomeDeChaveNosDois confere as duas.
func privateName(name string) bool {
	return !strings.HasSuffix(name, ".pub") && regexp.MustCompile(`(?s)^id_([^.]*|(rsa|dsa|ecdsa|ed25519|xmss).*)$`).MatchString(name)
}

// foldPath tira a caixa. O ToUpper antes junta o que só ele iguala, como o ſ e o s.
func foldPath(p string) string { return strings.ToLower(strings.ToUpper(p)) }

// clashes diz se os dois itens escrevem no mesmo destino, ou um dentro do
// outro, num disco que não diferencia a caixa. Dois json dividem o arquivo, cada
// um com a sua chave.
func (it vaultItem) clashes(other vaultItem) bool {
	a, b := it.folded, other.folded
	if a == b {
		return it.kind != kindJSON || other.kind != kindJSON || it.key == other.key
	}
	if strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") {
		return true
	}
	dirA, nameA := path.Split(a)
	dirB, nameB := path.Split(b)
	return dirA == dirB && shareName(nameA, nameB)
}

// shareName diz se um nome casa com a e com b, em que só * é curinga. Com * nos
// dois, basta que os começos e os fins combinem: o meio cabe nos *.
func shareName(a, b string) bool {
	i, j := strings.Index(a, "*"), strings.Index(b, "*")
	switch {
	case i < 0 && j < 0:
		return a == b
	case i < 0:
		return shareName(b, a)
	case j < 0:
		ok, err := path.Match(a, b)
		return ok && err == nil
	}
	endA, endB := a[strings.LastIndex(a, "*")+1:], b[strings.LastIndex(b, "*")+1:]
	return (strings.HasPrefix(a[:i], b[:j]) || strings.HasPrefix(b[:j], a[:i])) &&
		(strings.HasSuffix(endA, endB) || strings.HasSuffix(endB, endA))
}

// request monta o pedido. O destino fora do projeto é o mesmo para todos: o ID
// é o do ADR 0031, item 5, e dir não entra, para dois projetos com a mesma
// fonte não entrarem em conflito.
func (it vaultItem) request(at []string, v VaultConfig, id, dir string) domain.Requirement {
	spec := map[string]string{"kind": it.kind, "path": it.path, "repo": v.Repo, "scope": v.Scope}
	switch it.kind {
	case kindEnv:
		// except vai mesmo vazio, como os aliases do site.
		spec["except"] = strings.Join(sorted(it.except), " ")
	case kindJSON:
		spec["key"] = it.key
	}
	ref := id + "/" + it.name
	if strings.HasPrefix(it.path, homeDir) {
		ref = it.path + "#" + it.key
		// escolha do executor: o ID não diz o item, e sem ele o provider não
		// acha o conteúdo no cofre.
		spec["item"] = it.name
	} else {
		spec["dir"] = dir
	}
	return request(at, domain.KindVaultItem, ref, spec)
}

// exceptProblems acha as chaves com dois donos: written é cada chave do .env
// que outra seção escreve e o nome da seção. As seções só escrevem no .env da
// pasta do projeto; os outros env-file não contam.
func exceptProblems(written map[string]string, items []vaultItem) []Problem {
	var out []Problem
	for _, it := range items {
		if it.kind != kindEnv || it.path != ".env" {
			continue
		}
		for _, k := range slices.Sorted(maps.Keys(written)) {
			if !slices.Contains(it.except, k) {
				out = append(out, Problem{File: mainFile, Key: keyName(it.exceptAt.path), Line: it.exceptAt.line,
					Message: fmt.Sprintf("a seção %s também escreve a chave %s; ponha-a em except", written[k], k)})
			}
		}
	}
	return out
}

// canonicalRepo dá um texto só a cada repositório: dois projetos com a mesma
// fonte não podem entrar em conflito pela forma. repo já casou com repoPattern.
func canonicalRepo(repo string) string {
	const github = "github.com"
	if !strings.Contains(repo, "://") {
		repo = "https://" + github + "/" + repo
	}
	rest, web := strings.CutPrefix(repo, "https://")
	if !web {
		return repo
	}
	server, name, _ := strings.Cut(rest, "/")
	if server = strings.ToLower(server); server == github {
		name = strings.TrimSuffix(name, ".git") + ".git"
	}
	return "https://" + server + "/" + name
}

func mergeVault(base, over *vaultTable) *vaultTable {
	if base == nil || over == nil {
		return cmp.Or(over, base)
	}
	out := &vaultTable{
		Repo: cmp.Or(over.Repo, base.Repo), Scope: cmp.Or(over.Scope, base.Scope), Items: map[string]vaultItemTable{},
	}
	maps.Copy(out.Items, base.Items)
	for k, o := range over.Items {
		b := out.Items[k]
		out.Items[k] = vaultItemTable{Kind: cmp.Or(o.Kind, b.Kind), Path: cmp.Or(o.Path, b.Path), Key: cmp.Or(o.Key, b.Key)}
	}
	return out
}

// segment e label são as regras de mesmo nome do seal: um nome que cabe entre
// barras, e um texto que pode ir para o terminal.
func segment(s string) bool { return label(s, maxVaultName) && !strings.Contains(s, "/") }

func label(s string, limit int) bool {
	return s != "" && len(s) <= limit && utf8.ValidString(s) && strings.TrimSpace(s) == s &&
		!strings.ContainsFunc(s, func(r rune) bool {
			return !unicode.IsPrint(r) || unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
		})
}
