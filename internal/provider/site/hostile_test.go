package site_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
)

// hostile são valores que mudariam o .conf. Os três primeiros passam na
// conferência do adaptador (cartão M1-22).
func hostile() []string {
	return []string{
		`a"; } server { listen 80; root "/`,
		`a"; include /etc/shadow; add_header X "b`,
		`a"; location /x { proxy_pass http://127.0.0.1:9; } add_header X "b`,
		`a"; } x {`, "$host", "${host}", `a\`, `a\"`, "a'b", "a;b", "a{b", "a}b", "a#b", "a`b", "a*b",
		"a\nb", "a\rb", "a\tb", "a\x00b", "a\x1bb", "a\u0085b", "a\u2028b", "a\u200bb", "a\u202eb", "a\xffb", "a\"b",
	}
}

// Em root, domain e aliases, o valor hostil é erro no Observe e em todo efeito,
// sem tocar no host.
func TestSiteHostil(t *testing.T) {
	for _, bad := range hostile() {
		for what, r := range map[string]domain.Resource{
			"root":           ask("root", home+"/"+bad+"/public"),
			"domain":         ask("domain", bad),
			"domain .test":   ask("domain", bad+".test"),
			"aliases":        ask("aliases", bad),
			"aliases .test":  ask("aliases", www+" "+bad+".test"),
			"root relativo":  ask("root", bad),
			"domínio do pai": {Kind: domain.KindSite, ID: id, Spec: ask("domain", bad).Spec},
		} {
			b := newBox(t)
			m := &mortal{Platform: b.p}
			b.rw.Platform = m
			if _, err := b.observe(r); err == nil {
				t.Errorf("%s %q: o Observe aceitou", what, bad)
			}
			effects := []domain.Effect{domain.EffectRead, domain.EffectCreate, domain.EffectRewrite}
			if !strings.HasPrefix(what, "root") {
				effects = append(effects, domain.EffectDestructive)
			}
			for _, e := range effects {
				if err := b.apply(e, r); err == nil || strings.ContainsAny(err.Error(), "\n\r\x00\x1b") {
					t.Errorf("%s %q: %s: %v", what, bad, e, err)
				}
			}
			if len(m.calls) != 0 {
				t.Errorf("%s %q: mudou o host: %v", what, bad, m.calls)
			}
		}
	}
}

// O pedido fora da forma é erro que diz a chave.
func TestSitePedido(t *testing.T) {
	missing := ask()
	delete(missing.Spec, "https")
	long := strings.Repeat("a", 64) + ".test"
	for _, c := range []struct {
		r   domain.Resource
		why string
	}{
		{ask("porta", "1"), "porta"}, {missing, "https"}, {ask("https", "on"), "https"}, {ask("https", ""), "https"},
		{ask("template", "php"), "template"}, {ask("domain", "exemplo.com"), "exemplo.com"}, {ask("domain", "test"), "test"},
		{ask("domain", "../a.test"), "../a.test"}, {ask("domain", "*.a.test"), "*.a.test"}, {ask("domain", "A.test"), "A.test"},
		{ask("domain", long), long}, {ask("domain", strings.Repeat("a.", 125)+"test"), ".test"},
		{ask("aliases", "x.test  y.test"), "aliases"}, {ask("aliases", " x.test"), "aliases"}, {ask("aliases", "exemplo.com"), "aliases"},
		{ask("root", ""), "root"}, {ask("root", "public"), "root"}, {ask("root", home+"/../outro"), "root"}, {ask("root", home+"//p"), "root"},
	} {
		b := newBox(t)
		_, errSee := b.observe(c.r)
		for what, err := range map[string]error{"Observe": errSee, "create": b.apply(domain.EffectCreate, c.r)} {
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Errorf("%s com %v: %v", what, c.r.Spec, err)
			}
		}
	}
	b := newBox(t)
	for _, e := range []domain.Effect{domain.EffectStart, *new(domain.Effect)} {
		if err := b.apply(e, ask()); err == nil {
			t.Errorf("efeito %q sem erro", e)
		}
	}
}

// directives lê o texto como o nginx (ngx_conf_read_token): uma palavra por
// entrada, sem as aspas e com o escape desfeito, e o que fecha a diretiva. As
// aspas só valem no começo da palavra; vars são os cifrões que ele expandiria.
func directives(conf string) (words []string, vars int, err error) {
	for i := 0; i < len(conf); {
		switch c := conf[i]; {
		case strings.IndexByte(" \t\r\n", c) >= 0:
			i++
		case c == '#':
			i += strings.IndexByte(conf[i:]+"\n", '\n')
		case strings.IndexByte(";{}", c) >= 0:
			words = append(words, string(c))
			i++
		default:
			quote, word := byte(0), ""
			if c == '"' || c == '\'' {
				quote = c
				i++
			}
			for ; ; i++ {
				if i == len(conf) {
					return nil, 0, errors.New("a palavra não fecha")
				}
				c := conf[i]
				if quote != 0 && c == quote {
					i++
					break
				}
				if quote == 0 && strings.IndexByte(" \t\r\n;{", c) >= 0 {
					break
				}
				if c == '\\' && i+1 < len(conf) {
					i++
					c = conf[i]
				} else if c == '$' {
					vars++
				}
				word += string([]byte{c})
			}
			words = append(words, word)
		}
	}
	return words, vars, nil
}

// O caractere que o provider aceita na raiz chega inteiro ao nginx, dentro da
// mesma diretiva, sem mudar mais nada; os outros são recusados.
func TestSiteTodoCaractere(t *testing.T) {
	b := newBox(t)
	b.ok(b.apply(domain.EffectCreate, ask("https", "off")))
	plain, plainVars, err := directives(string(b.site().Conf))
	b.ok(err)
	at := slices.Index(plain, root)
	if at < 1 || plain[at-1] != "root" {
		t.Fatalf("a raiz não está no .conf: %q", plain)
	}
	accepted := 0
	// Todos até as línguas europeias, e uma amostra do resto.
	for c := rune(0); c <= unicode.MaxRune; c += map[bool]rune{true: 1, false: 257}[c < 0x600] {
		dir := home + "/x" + string(c) + "y"
		p := &capture{Platform: b.p}
		b.rw.Platform = p
		b.ok(b.fs.MkdirAll(dir, 0o755))
		err := b.apply(domain.EffectCreate, ask("https", "off", "root", dir))
		b.ok(b.fs.Remove(dir))
		if err != nil {
			continue
		}
		accepted++
		got, vars, err := directives(p.conf)
		if err != nil || vars != plainVars || len(got) != len(plain) || got[at] != dir {
			t.Fatalf("%U: %v, %d variáveis, raiz %q", c, err, vars, got[at])
		}
		if c < 0x80 && !unicode.IsLetter(c) && !unicode.IsDigit(c) && !strings.ContainsRune(" /._-+@,=~()", c) {
			t.Errorf("aceitou %q", c)
		}
	}
	if accepted < 1000 {
		t.Errorf("só %d caracteres aceitos: o caso não prova nada", accepted)
	}
}

// capture guarda o .conf e aceita qualquer pasta.
type capture struct {
	host.Platform
	conf string
}

func (p *capture) WriteSite(_ context.Context, _ string, f host.SiteFiles) error {
	p.conf = string(f.Conf)
	return nil
}

func (p *capture) CanTraverse(context.Context, string) (bool, error) { return true, nil }

// A escuta é em todos os endereços, para não tirar da porta os sites da pessoa. Por
// isso o servidor que entrega arquivo só atende a própria máquina: a regra dele
// vale nos location, que a trocariam inteira se liberassem alguém.
func TestSiteAcesso(t *testing.T) {
	for https, want := range map[string][]string{"redirect": {"80", "443"}, "both": {"80", "443"}, "off": {"80"}} {
		b := newBox(t)
		b.ok(b.apply(domain.EffectCreate, ask("https", https)))
		words, _, err := directives(string(b.site().Conf))
		b.ok(err)
		var listen []string
		rules, depth := map[int]string{}, 0 // as regras de acesso de cada nível, na ordem
		for i, w := range words {
			switch w {
			case "{":
				depth++
			case "}":
				if depth--; depth == 0 {
					if rules[1] != "allow 127.0.0.1;deny all;" && rules[1] != "return 301;" {
						t.Errorf("%s: o servidor tem as regras %q", https, rules[1])
					}
					clear(rules)
				}
			case "listen":
				listen = append(listen, words[i+1])
			case "return":
				rules[depth] += "return " + words[i+1] + ";"
			case "allow", "deny":
				rules[depth] += w + " " + words[i+1] + ";"
			}
		}
		if !slices.Equal(listen, want) {
			t.Errorf("%s: escuta em %q, quer %q", https, listen, want)
		}
		if strings.Count(string(b.site().Conf), "allow ") != 1 {
			t.Errorf("%s: um location libera alguém", https)
		}
	}
}
