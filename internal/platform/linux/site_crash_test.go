package linux

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/host"
)

// siteStarts são os começos possíveis: sem o site, com um igual em forma e com
// um só na 80.
func siteStarts(t *testing.T) map[string]*host.SiteFiles {
	withTLS, plain := tlsSite(t, "velho"), plainSite("velho")
	return map[string]*host.SiteFiles{"sem_site": nil, "com_site": &withTLS, "so_na_80": &plain}
}

func startSite(t *testing.T, old *host.SiteFiles) *box {
	t.Helper()
	p, b := newBox(t)
	checkErr(t, b.disk.WriteFile(enabledDir+"/default", []byte("server { listen 80; }\n"), 0o644))
	if old != nil {
		checkErr(t, p.WriteSite(context.Background(), site, *old))
	}
	b.calls = nil
	return b
}

// TestWriteSiteReprovado: o conjunto anterior volta inteiro, ou nada fica
// quando não havia, e o nginx não recarrega.
func TestWriteSiteReprovado(t *testing.T) {
	for name, old := range siteStarts(t) {
		t.Run(name, func(t *testing.T) {
			b := startSite(t, old)
			before := b.tree()
			err := b.platform().WriteSite(context.Background(), site, tlsSite(t, "ruim"))
			checkErr(t, err, "não mudou", "diretiva ruim em zz-devstack-a.test.conf")
			if after := b.tree(); !sameTree(before, after) {
				t.Errorf("o disco mudou:\n%q\n%q", before, after)
			}
			if got := b.ran("systemctl reload"); len(got) != 0 {
				t.Errorf("rodou %q", got)
			}
		})
	}
}

// TestWriteSiteFalha falha em cada comando, de quatro jeitos. O disco sempre
// tem um conjunto com que o nginx sobe, e ErrNoRoot só sai com ele intacto.
func TestWriteSiteFalha(t *testing.T) {
	kinds := map[string]func(at int, cancel func()) func(int, host.Call) (bool, error){
		"codigo": func(at int, _ func()) func(int, host.Call) (bool, error) {
			return func(n int, _ host.Call) (bool, error) { return n == at, nil }
		},
		"limite": func(at int, _ func()) func(int, host.Call) (bool, error) {
			return func(n int, _ host.Call) (bool, error) {
				if n == at {
					return true, host.ErrLimit
				}
				return false, nil
			}
		},
		"sudo_vence": func(at int, _ func()) func(int, host.Call) (bool, error) {
			return func(n int, c host.Call) (bool, error) {
				if n >= at && c.Root {
					return true, host.ErrNoRoot
				}
				return false, nil
			}
		},
		"cancela": func(at int, cancel func()) func(int, host.Call) (bool, error) {
			return func(n int, _ host.Call) (bool, error) {
				if n == at {
					cancel()
				}
				return false, nil
			}
		},
	}
	for start, old := range siteStarts(t) {
		for kind, hook := range kinds {
			t.Run(start+"/"+kind, func(t *testing.T) {
				next := tlsSite(t, "novo")
				for at := 0; ; at++ {
					b := startSite(t, old)
					before := b.tree()
					ctx, cancel := context.WithCancel(context.Background())
					b.hook = hook(at, cancel)
					err := b.platform().WriteSite(ctx, site, next)
					cancel()
					if len(b.calls) <= at || (err == nil && kind == "sudo_vence") {
						break
					}
					checkFailed(t, b, at, before, err)
					if kind != "sudo_vence" {
						checkRestored(t, b, at, before)
					}
					b.hook = nil
					checkErr(t, b.platform().WriteSite(context.Background(), site, next))
					checkSite(t, b, next)
				}
			})
		}
	}
}

func checkFailed(t *testing.T, b *box, at int, before map[string]string, err error) {
	t.Helper()
	where := fmt.Sprintf("falha no comando %d, %q", at, b.calls[at])
	if err == nil {
		t.Errorf("%s: sem erro", where)
		return
	}
	if why := b.broken(); why != "" {
		t.Errorf("%s: o nginx não sobe: %s", where, why)
	}
	if strings.Contains(err.Error(), "PRIVATE") {
		t.Errorf("%s: o erro traz a chave", where)
	}
	if errors.Is(err, host.ErrNoRoot) && !sameTree(before, b.tree()) {
		t.Errorf("%s: ErrNoRoot com o disco mudado", where)
	}
	if strings.Contains(err.Error(), "não mudou") && !sameTree(before, b.tree()) {
		t.Errorf("%s: disse que não mudou, e mudou:\n%q\n%q", where, before, b.tree())
	}
}

// checkRestored: antes do reload, com o sudo valendo, a falha repõe tudo.
func checkRestored(t *testing.T, b *box, at int, before map[string]string) {
	t.Helper()
	reload := slices.Index(b.calls, "systemctl reload nginx")
	if (reload < 0 || at < reload) && !sameTree(before, b.tree()) {
		t.Errorf("falha no comando %d, %q: o disco mudou:\n%q\n%q", at, b.calls[at], before, b.tree())
	}
}

// TestSiteMorre mata o processo depois de cada comando. O disco fica com um
// conjunto que sobe, o site pela metade não passa por pronto, e repetir conclui.
func TestSiteMorre(t *testing.T) {
	ctx := context.Background()
	next := tlsSite(t, "novo")
	ops := map[string]func(p *platform) error{
		"grava": func(p *platform) error { return p.WriteSite(ctx, site, next) },
		"tira":  func(p *platform) error { return p.RemoveSite(ctx, site) },
	}
	for start, old := range siteStarts(t) {
		for name, do := range ops {
			t.Run(start+"/"+name, func(t *testing.T) {
				for at := 0; ; at++ {
					b := startSite(t, old)
					begun, served := b.tree(), b.serving
					if !b.dies(at, do) {
						break
					}
					where := fmt.Sprintf("morte depois de %q", b.calls[at])
					if why := b.broken(); why != "" {
						t.Errorf("%s: o nginx não sobe: %s", where, why)
					}
					st, err := b.platform().Site(ctx, site)
					checkErr(t, err)
					done := len(b.calls) > 1 && strings.HasPrefix(b.calls[at], "rm -f") && strings.HasSuffix(b.calls[at], ".pendente")
					touched := slices.ContainsFunc(b.calls, func(c string) bool { return strings.HasPrefix(c, "touch") })
					if touched && !done && (!st.Exists || st.Conf != nil) {
						t.Errorf("%s: o site passa por pronto: %+v", where, st)
					}
					if !touched && (old != nil) != st.Exists {
						t.Errorf("%s: %+v, com %d arquivos e %v no ar", where, st, len(begun), served)
					}
					checkErr(t, do(b.platform()))
					if name == "grava" {
						checkSite(t, b, next)
					} else {
						checkGone(t, b)
					}
				}
			})
		}
	}
}

func checkGone(t *testing.T, b *box) {
	t.Helper()
	for name := range b.tree() {
		if strings.Contains(name, site) {
			t.Errorf("sobrou %s", name)
		}
	}
	if _, ok := b.serving["zz-devstack-"+site+".conf"]; ok {
		t.Error("o nginx ainda serve o site")
	}
	checkClean(t, b)
}

// TestSiteMorreNaVolta mata o processo numa gravação que o nginx reprova. O
// disco só fica com o .conf reprovado entre a entrada dele e a saída: é o tempo
// do nginx -t. Repetir conclui sempre.
func TestSiteMorreNaVolta(t *testing.T) {
	ctx, next := context.Background(), tlsSite(t, "novo")
	conf := pathsOf(site).conf
	for start, old := range siteStarts(t) {
		t.Run(start, func(t *testing.T) {
			window := 0
			for at := 0; ; at++ {
				b := startSite(t, old)
				if !b.dies(at, func(p *platform) error {
					if p.WriteSite(ctx, site, tlsSite(t, "ruim")) == nil {
						t.Error("aceitou o .conf ruim")
					}
					return nil
				}) {
					break
				}
				last := b.calls[at]
				untested := last == "nginx -t" || last == "mv -fT -- "+newDir+"/"+stageName(conf)+" "+conf
				if untested {
					window++
				}
				if why := b.broken(); (why != "") != untested {
					t.Errorf("morte depois de %q: %q", last, why)
				}
				checkErr(t, b.platform().WriteSite(ctx, site, next))
				checkSite(t, b, next)
			}
			if window != 2 {
				t.Errorf("%d passos com o .conf reprovado no disco, quer 2", window)
			}
		})
	}
}

// siteLeft é tudo que uma gravação interrompida pode deixar do site.
func siteLeft() []string {
	var out []string
	s := pathsOf(site)
	for _, f := range []string{s.conf, s.cert, s.key} {
		name := stageName(f)
		out = append(out, testData+"/tmp/"+name, newDir+"/"+name, newDir+"/"+name+".antes")
	}
	return out
}

// TestSiteMorreEMudaDePlano: depois da morte em cada passo de uma gravação com
// chave, outra operação, que não grava nenhuma, também não deixa sobra dela.
func TestSiteMorreEMudaDePlano(t *testing.T) {
	ctx, plain := context.Background(), plainSite("outro")
	next := map[string]func(t *testing.T, b *box){
		"tira": func(t *testing.T, b *box) {
			checkErr(t, b.platform().RemoveSite(ctx, site))
			checkGone(t, b)
		},
		"so_na_80": func(t *testing.T, b *box) {
			checkErr(t, b.platform().WriteSite(ctx, site, plain))
			checkSite(t, b, plain)
		},
		"reprovado": func(t *testing.T, b *box) {
			if b.platform().WriteSite(ctx, site, plainSite("ruim")) == nil {
				t.Error("aceitou o .conf ruim")
			}
			checkNoLeft(t, b)
		},
		"nginx_parado": func(t *testing.T, b *box) {
			b.down = true
			checkErr(t, b.platform().WriteSite(ctx, site, plain), "não está de pé")
			checkNoLeft(t, b)
		},
	}
	for start, old := range siteStarts(t) {
		for name, then := range next {
			t.Run(start+"/"+name, func(t *testing.T) {
				for at := 0; ; at++ {
					b := startSite(t, old)
					if !b.dies(at, func(p *platform) error { return p.WriteSite(ctx, site, tlsSite(t, "novo")) }) {
						break
					}
					b.calls = nil
					then(t, b)
				}
			})
		}
	}
}

func checkNoLeft(t *testing.T, b *box) {
	t.Helper()
	for _, name := range siteLeft() {
		if b.has(name) {
			t.Errorf("sobrou %s; rodou %q", name, b.calls)
		}
	}
}

// TestSiteSoSobra: sem nenhum arquivo do site, a sobra sai do mesmo jeito.
func TestSiteSoSobra(t *testing.T) {
	b := startSite(t, nil)
	withDirs(t, b.disk, testData+"/tmp", newDir)
	for _, name := range siteLeft() {
		checkErr(t, b.disk.WriteFile(name, []byte("chave"), 0o600))
	}
	checkErr(t, b.platform().RemoveSite(context.Background(), site))
	checkGone(t, b)
	checkNoLeft(t, b)
}

// TestSiteSobraPresa: a sobra que não dá para apagar é erro, e a marca fica.
func TestSiteSobraPresa(t *testing.T) {
	b, s := startSite(t, nil), pathsOf(site)
	withDirs(t, b.disk, testData+"/tmp", sitesDir)
	checkErr(t, b.disk.WriteFile(s.pending, nil, 0o644))
	b.hook = func(n int, _ host.Call) (bool, error) { return strings.HasPrefix(b.calls[n], "rm"), nil }
	if err := b.platform().RemoveSite(context.Background(), site); err == nil || !b.has(s.pending) {
		t.Errorf("erro = %v; marca = %v", err, b.has(s.pending))
	}
}
