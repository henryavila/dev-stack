package linux

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/host"
	"github.com/henryavila/dev-stack/internal/testkit"
)

// TestContratoAreas roda a mesma sequência no fake e no adaptador e compara o
// que cada um devolve, passo a passo.
func TestContratoAreas(t *testing.T) {
	ctx := context.Background()
	one, two := tlsSite(t, "um"), tlsSite(t, "dois")
	caOne, _ := testCA(t)
	caTwo, _ := testCA(t)
	real, _ := newBox(t)
	fake := testkit.NewPlatform(domain.PlatformLinux)
	checkErr(t, fake.InstallService(ctx, "nginx"))
	look := func(p host.Platform) string {
		st, err := p.Site(ctx, site)
		a, errA := p.CATrusted(ctx, caOne)
		b, errB := p.CATrusted(ctx, caTwo)
		names, errH := p.Hosts(ctx)
		open, errT := p.CanTraverse(ctx, "/")
		return fmt.Sprintf("%v %q %q %v %v %#v %v %v", st.Exists, st.Conf, st.CertPEM, a, b, names, open,
			errors.Join(err, errA, errB, errH, errT))
	}
	steps := map[string]func(p host.Platform) error{}
	var order []string
	add := func(name string, do func(p host.Platform) error) { steps[name] = do; order = append(order, name) }
	add("nada", func(host.Platform) error { return nil })
	for _, c := range []struct {
		name string
		f    host.SiteFiles
	}{{"site_um", one}, {"site_dois", two}, {"site_80", plainSite("x")}, {"site_sem_conf", host.SiteFiles{}},
		{"site_par_trocado", host.SiteFiles{Conf: one.Conf, CertPEM: one.CertPEM, KeyPEM: two.KeyPEM}}} {
		add(c.name, func(p host.Platform) error { return p.WriteSite(ctx, site, c.f) })
	}
	add("tira", func(p host.Platform) error { return p.RemoveSite(ctx, site) })
	add("tira_de_novo", func(p host.Platform) error { return p.RemoveSite(ctx, site) })
	add("ca_um", func(p host.Platform) error { return p.TrustCA(ctx, caOne) })
	add("ca_dois", func(p host.Platform) error { return p.TrustCA(ctx, caTwo) })
	add("ca_tira_outra", func(p host.Platform) error { return p.UntrustCA(ctx, caOne) })
	add("ca_tira", func(p host.Platform) error { return p.UntrustCA(ctx, caTwo) })
	add("ca_tira_de_novo", func(p host.Platform) error { return p.UntrustCA(ctx, caTwo) })
	add("ca_chave", func(p host.Platform) error { return p.TrustCA(ctx, one.KeyPEM) })
	for _, c := range []struct{ name, add, remove string }{{"soma", "b.test a.test b.test", ""}, {"troca", "c.test", "a.test nunca.test"},
		{"dos_dois_lados", "b.test", "b.test"}, {"fora", "a.com", ""}, {"tira_fora", "", "a.com"}, {"esvazia", "", "b.test c.test"}} {
		add("hosts_"+c.name, func(p host.Platform) error {
			return p.EditHosts(ctx, strings.Fields(c.add), strings.Fields(c.remove))
		})
	}
	add("atravessa_relativo", func(p host.Platform) error { return p.AllowTraverse(ctx, "casa") })
	add("atravessa", func(p host.Platform) error { return p.AllowTraverse(ctx, "/") })
	for _, name := range order {
		errFake, errReal := steps[name](fake), steps[name](real)
		if (errFake == nil) != (errReal == nil) {
			t.Errorf("%s: fake %v, real %v", name, errFake, errReal)
		}
		if a, b := look(fake), look(real); a != b {
			t.Errorf("%s:\nfake %s\nreal %s", name, a, b)
		}
	}
}
