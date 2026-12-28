package linux

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

const site = "a.test"

func siteConf(word string) []byte { return []byte("server { listen 443 ssl; " + word + " x; }\n") }

func tlsSite(t *testing.T, word string) host.SiteFiles {
	t.Helper()
	cert, key := testPair(t)
	return host.SiteFiles{Conf: siteConf(word), CertPEM: cert, KeyPEM: key}
}

func plainSite(word string) host.SiteFiles {
	return host.SiteFiles{Conf: []byte("server { listen 80; " + word + " x; }\n")}
}

// checkSite confere o que está no disco e o que o nginx serve.
func checkSite(t *testing.T, b *box, f host.SiteFiles) {
	t.Helper()
	s, ctx := pathsOf(site), context.Background()
	st, err := b.platform().Site(ctx, site)
	checkErr(t, err)
	if !st.Exists || !bytes.Equal(st.Conf, f.Conf) || !bytes.Equal(st.CertPEM, f.CertPEM) || b.read(s.key) != string(f.KeyPEM) {
		t.Errorf("no disco: %+v; quer o .conf %q", st, f.Conf)
	}
	if got := b.serving["zz-devstack-"+site+".conf"]; got != string(f.Conf) {
		t.Errorf("o nginx serve %q, quer %q", got, f.Conf)
	}
	checkClean(t, b)
}

// checkClean confere que não sobrou cópia, temporário nem marca.
func checkClean(t *testing.T, b *box) {
	t.Helper()
	for name := range b.tree() {
		if strings.HasPrefix(name, newDir) || strings.HasPrefix(name, testData) || strings.HasSuffix(name, ".pendente") {
			t.Errorf("sobrou %s", name)
		}
	}
}

func TestWriteSite(t *testing.T) {
	ctx := context.Background()
	p, b := newBox(t)
	for i, f := range []host.SiteFiles{tlsSite(t, "um"), tlsSite(t, "dois"), plainSite("tres"), tlsSite(t, "quatro")} {
		b.calls = nil
		checkErr(t, p.WriteSite(ctx, site, f))
		checkSite(t, b, f)
		if got := strings.Join(b.calls, "\n"); strings.Contains(got, "PRIVATE") {
			t.Errorf("passo %d: a chave está em %q", i, got)
		}
		// O reload vem logo depois do nginx -t, e só uma vez.
		if at := slices.Index(b.calls, "nginx -t"); b.calls[at+1] != "systemctl reload nginx" || len(b.ran("systemctl reload")) != 1 {
			t.Errorf("passo %d: %q", i, b.calls)
		}
	}
	s := pathsOf(site)
	for name, want := range map[string]string{s.conf: "-rw-r--r--", s.cert: "-rw-r--r--", s.key: "-rw-------"} {
		if got := b.tree()[name]; !strings.HasPrefix(got, want+" ") {
			t.Errorf("%s = %.10s, quer %s", name, got, want)
		}
	}
}

// TestWriteSiteRetomaReprovado: o conjunto que ficou pela metade não volta; o
// disco fica sem o site, e ele continua pendente.
func TestWriteSiteRetomaReprovado(t *testing.T) {
	old := tlsSite(t, "velho")
	b, s := startSite(t, &old), pathsOf(site)
	checkErr(t, b.disk.WriteFile(s.conf, siteConf("ruim"), 0o644))
	checkErr(t, b.disk.WriteFile(s.pending, nil, 0o644))
	err := b.platform().WriteSite(context.Background(), site, tlsSite(t, "ruim"))
	checkErr(t, err, "pela metade", "diretiva ruim", "não há conjunto bom")
	if why := b.broken(); why != "" || b.has(s.conf) || !b.has(s.pending) {
		t.Errorf("disco = %q; %s", b.tree(), why)
	}
	checkErr(t, b.platform().WriteSite(context.Background(), site, old))
	checkSite(t, b, old)
}

func TestWriteSiteRecusa(t *testing.T) {
	good, other := tlsSite(t, "um"), tlsSite(t, "dois")
	cases := []struct {
		name string
		id   string
		f    host.SiteFiles
		set  func(b *box)
		err  []string
	}{
		{"nginx_parado", site, good, func(b *box) { b.down = true }, []string{"não está de pé"}},
		{"porta_de_outro", site, good, func(b *box) { b.port = caddy }, []string{"443", `"caddy"`}},
		{"sobe_pasta", "../x", good, nil, []string{"não é um domínio"}},
		{"injecao_no_id", `a"; } x {`, good, nil, []string{"não é um domínio"}},
		{"variavel_no_id", "$host", good, nil, []string{"não é um domínio"}},
		{"sem_conf", site, host.SiteFiles{}, nil, []string{"sem .conf"}},
		{"conf_aberto", site, host.SiteFiles{Conf: []byte("server {")}, nil, []string{"acaba no meio"}},
		{"so_o_certificado", site, host.SiteFiles{Conf: good.Conf, CertPEM: good.CertPEM}, nil, []string{"a chave do site"}},
		{"so_a_chave", site, host.SiteFiles{Conf: good.Conf, KeyPEM: good.KeyPEM}, nil, []string{"o certificado do site"}},
		{"chave_de_outro", site, host.SiteFiles{Conf: good.Conf, CertPEM: good.CertPEM, KeyPEM: other.KeyPEM}, nil, []string{"não é a do certificado"}},
		{"chave_no_certificado", site, host.SiteFiles{Conf: good.Conf, CertPEM: slices.Concat(good.CertPEM, good.KeyPEM), KeyPEM: good.KeyPEM},
			nil, []string{"certificado do site"}},
		{"texto_no_certificado", site, host.SiteFiles{Conf: good.Conf, CertPEM: slices.Concat([]byte("nota\n"), good.CertPEM), KeyPEM: good.KeyPEM},
			nil, []string{"certificado do site"}},
		{"chave_quebrada_no_certificado", site, host.SiteFiles{Conf: good.Conf, KeyPEM: good.KeyPEM,
			CertPEM: slices.Concat(good.CertPEM, good.KeyPEM[:80], []byte("\n"), good.CertPEM)}, nil, []string{"certificado do site"}},
		{"texto_no_fim_da_chave", site, host.SiteFiles{Conf: good.Conf, CertPEM: good.CertPEM, KeyPEM: slices.Concat(good.KeyPEM, []byte("x"))},
			nil, []string{"chave do site"}},
		{"duas_chaves", site, host.SiteFiles{Conf: good.Conf, CertPEM: good.CertPEM, KeyPEM: slices.Concat(good.KeyPEM, other.KeyPEM)},
			nil, []string{"chave do site"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := startSite(t, nil)
			before := b.tree()
			if c.set != nil {
				c.set(b)
			}
			err := b.platform().WriteSite(context.Background(), c.id, c.f)
			checkErr(t, err, c.err...)
			if !sameTree(before, b.tree()) || strings.Contains(err.Error(), "PRIVATE") {
				t.Errorf("disco %q, erro %v", b.tree(), err)
			}
		})
	}
	// O site só na 80 não depende de quem está na 443.
	b := startSite(t, nil)
	b.port = caddy
	checkErr(t, b.platform().WriteSite(context.Background(), site, plainSite("um")))
}

// TestWriteSiteNormaliza: o que vai ao disco é reescrito do que foi lido.
func TestWriteSiteNormaliza(t *testing.T) {
	good := tlsSite(t, "um")
	dos := func(b []byte) []byte { return []byte("\n\n" + strings.ReplaceAll(string(b), "\n", "\r\n") + " \n") }
	b := startSite(t, nil)
	checkErr(t, b.platform().WriteSite(context.Background(), site, host.SiteFiles{Conf: good.Conf, CertPEM: dos(good.CertPEM), KeyPEM: dos(good.KeyPEM)}))
	checkSite(t, b, good)
	chain := good
	chain.CertPEM = slices.Concat(good.CertPEM, tlsSite(t, "x").CertPEM)
	checkErr(t, b.platform().WriteSite(context.Background(), site, chain))
	checkSite(t, b, chain)
}

func TestCheckConf(t *testing.T) {
	const quoted = `server { root "/p/%s/public"; index index.html; }`
	for conf, good := range map[string]bool{
		fmt.Sprintf(quoted, "a b"):                                                 true,
		fmt.Sprintf(quoted, `a"; } x {`):                                           false,
		fmt.Sprintf(quoted, `a\"; } x {`):                                          true, // com escape é só um nome feio
		fmt.Sprintf(quoted, `a"`):                                                  false,
		fmt.Sprintf(quoted, "a\n"):                                                 true,
		"server { return 301 https://$host; }":                                     true,
		"server { return 301 /${host}/x; }\n\n":                                    true,
		"# } server\nserver { listen 80; }":                                        true,
		"server { location ~ /\\. { deny all; } if ($a = \"b\") { return 404; } }": true,
		"server { listen 80; }\r\nserver {\r\n\tlisten 443 ssl; # x {\r\n}":        true,
		"server { listen 80; } }":                                                  false,
		"server { listen 80 }":                                                     false,
		"server { ; }":                                                             false,
		"server { listen 80; ":                                                     false,
		"server":                                                                   false,
		"server x { }":                                                             false,
		"listen 80;":                                                               false,
		"x { }":                                                                    false,
		"{ }":                                                                      false,
		"server { root 'a; }":                                                      false,
	} {
		if err := checkConf(conf); (err == nil) != good {
			t.Errorf("checkConf(%q) = %v", conf, err)
		}
	}
}

func TestRemoveSite(t *testing.T) {
	ctx := context.Background()
	old := tlsSite(t, "velho")
	t.Run("de_pe", func(t *testing.T) {
		b := startSite(t, &old)
		checkErr(t, b.platform().RemoveSite(ctx, site))
		checkGone(t, b)
		b.calls = nil
		checkErr(t, b.platform().RemoveSite(ctx, site))
		if len(b.calls) != 0 {
			t.Errorf("sem o site, rodou %q", b.calls)
		}
	})
	t.Run("parado", func(t *testing.T) {
		b := startSite(t, &old)
		b.down, b.serving = true, nil
		checkErr(t, b.platform().RemoveSite(ctx, site))
		checkGone(t, b)
		if got := append(b.ran("nginx"), b.ran("systemctl reload")...); len(got) != 0 {
			t.Errorf("rodou %q", got)
		}
	})
	t.Run("outro_site_quebrado", func(t *testing.T) {
		b := startSite(t, &old)
		checkErr(t, b.disk.WriteFile(enabledDir+"/pessoa", []byte("ruim"), 0o644))
		checkErr(t, b.platform().RemoveSite(ctx, site), "não terminou", "ruim em pessoa")
		if s := pathsOf(site); b.has(s.conf) || !b.has(s.cert) || len(b.ran("systemctl reload")) != 0 {
			t.Errorf("disco = %q", b.tree())
		}
		checkErr(t, b.disk.Remove(enabledDir+"/pessoa"))
		checkErr(t, b.platform().RemoveSite(ctx, site))
		checkGone(t, b)
	})
	t.Run("sudo_vence", func(t *testing.T) {
		b := startSite(t, &old)
		before := b.tree()
		b.hook = func(_ int, c host.Call) (bool, error) { return c.Root, host.ErrNoRoot }
		if err := b.platform().RemoveSite(ctx, site); !errors.Is(err, host.ErrNoRoot) || !sameTree(before, b.tree()) {
			t.Errorf("erro = %v", err)
		}
		b.calls = nil
		b.hook = func(_ int, c host.Call) (bool, error) {
			if len(b.ran("rm")) > 1 {
				return true, host.ErrNoRoot
			}
			return false, nil
		}
		if err := b.platform().RemoveSite(ctx, site); err == nil || errors.Is(err, host.ErrNoRoot) {
			t.Errorf("no meio, erro = %v", err)
		}
	})
}

// TestSiteSemVer: o arquivo que não se consegue ler não é o que falta.
func TestSiteSemVer(t *testing.T) {
	s := pathsOf(site)
	for _, name := range []string{s.pending, s.conf, s.key} {
		b := startSite(t, nil)
		p := b.platform()
		blind := brokenFS{FS: b.disk, blind: name}
		p.fs, p.files = blind, blind
		err := errors.Join(p.WriteSite(context.Background(), site, plainSite("um")))
		checkErr(t, err, "permission denied")
		checkErr(t, p.RemoveSite(context.Background(), site), "permission denied")
	}
}

// TestSiteLidoPorUltimo: sem default_server, o nginx dá esse papel ao primeiro
// arquivo que lê, em ordem de nome. O do devstack não o tira do site da pessoa.
func TestSiteLidoPorUltimo(t *testing.T) {
	b := startSite(t, nil)
	for _, name := range []string{"exemplo.conf", "meu-site", "www.conf"} {
		checkErr(t, b.disk.WriteFile(enabledDir+"/"+name, []byte("server { listen 80; }\n"), 0o644))
	}
	checkErr(t, b.platform().WriteSite(context.Background(), site, tlsSite(t, "um")))
	entries, err := b.disk.ReadDir(enabledDir)
	checkErr(t, err)
	if last := entries[len(entries)-1].Name(); len(entries) != 5 || last != "zz-devstack-a.test.conf" {
		t.Errorf("o último de %d arquivos é %s", len(entries), last)
	}
}

func TestSitePaths(t *testing.T) {
	p, _ := newBox(t)
	cert, key := p.SitePaths(site)
	if cert != "/etc/devstack/sites/a.test.crt" || key != "/etc/devstack/sites/a.test.key" {
		t.Errorf("= %q, %q", cert, key)
	}
	for _, id := range []string{"../x", "$host", `a"; } x {`, ""} {
		if cert, key := p.SitePaths(id); cert != "" || key != "" {
			t.Errorf("SitePaths(%q) = %q, %q", id, cert, key)
		}
	}
}
