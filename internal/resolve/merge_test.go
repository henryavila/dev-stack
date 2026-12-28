package resolve_test

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
	"github.com/henryavila/dev-stack/internal/resolve"
)

type spec = map[string]string

func req(by, key string, kind domain.ResourceKind, id string, s spec) domain.Requirement {
	return domain.Requirement{
		By: by, Key: key,
		Resource: domain.Resource{Kind: kind, ID: id, Spec: s},
	}
}

func redis(by string, s spec) domain.Requirement {
	return req(by, "services.redis", domain.KindService, "redis", s)
}

func site(by, key, name, aliases string) domain.Requirement {
	return req(by, key, domain.KindSite, name, spec{"domain": name, "aliases": aliases})
}

func span(min, below string) spec {
	s := spec{}
	if min != "" {
		s[domain.SpecMin] = min
	}
	if below != "" {
		s[domain.SpecBelow] = below
	}
	return s
}

func TestMergeRanges(t *testing.T) {
	ref := domain.Ref{Kind: domain.KindService, ID: "redis"}
	clash := func(a, b string) []resolve.Conflict {
		return []resolve.Conflict{{Ref: ref, Attr: domain.SpecMin, Asks: []resolve.Ask{
			{By: "fixture-a", Key: "services.redis", Value: a},
			{By: "fixture-b", Key: "services.redis", Value: b},
		}}}
	}
	for name, c := range map[string]struct {
		a, b      spec
		want      spec
		conflicts []resolve.Conflict
	}{
		"cruzam":            {a: span("7", "9"), b: span("8", "10"), want: span("8", "9")},
		"uma dentro":        {a: span("7", "10"), b: span("8", "9"), want: span("8", "9")},
		"lados abertos":     {a: span("7", ""), b: span("", "9"), want: span("7", "9")},
		"mesmo lado aberto": {a: span("7", ""), b: span("8", ""), want: span("8", "")},
		"um só pede":        {a: span("", ""), b: span("", "9"), want: span("", "9")},
		"empate de escrita": {a: span("8.0", "9"), b: span("8", "9.0"), want: span("8", "9")},
		"encostam":          {a: span("7", "8"), b: span("8", "9"), conflicts: clash(">=7 <8", ">=8 <9")},
		"não cruzam":        {a: span("", "7"), b: span("8", ""), conflicts: clash("<7", ">=8")},
		"versão inválida":   {a: span("x", ""), b: span("8", ""), conflicts: clash(">=x", ">=8")},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := redis("fixture-a", c.a), redis("fixture-b", c.b)
			var want []domain.Resource
			if c.want != nil {
				want = []domain.Resource{{Kind: ref.Kind, ID: ref.ID, Spec: c.want}}
			}
			for _, in := range [][]domain.Requirement{{a, b}, {b, a}} {
				got, conflicts := resolve.Merge(in)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("recursos = %v, quero %v", got, want)
				}
				if !reflect.DeepEqual(conflicts, c.conflicts) {
					t.Errorf("conflitos = %v, quero %v", conflicts, c.conflicts)
				}
			}
		})
	}
}

func TestMergeAttributes(t *testing.T) {
	in := []domain.Requirement{
		redis("fixture-b", spec{domain.SpecRun: "started", "port": "1"}),
		redis("fixture-a", spec{domain.SpecRun: "started", "extra": "x"}),
		req("fixture-a", "apt", domain.KindPackage, "acl", nil),
	}
	got, conflicts := resolve.Merge(in)
	want := []domain.Resource{
		{Kind: domain.KindPackage, ID: "acl", Spec: spec{}},
		{Kind: domain.KindService, ID: "redis", Spec: spec{domain.SpecRun: "started", "port": "1", "extra": "x"}},
	}
	if !reflect.DeepEqual(got, want) || conflicts != nil {
		t.Errorf("Merge = %v, %v; quero %v sem conflito", got, conflicts, want)
	}
}

// Os pedidos de um conflito saem sem repetição e na mesma ordem, qualquer que
// seja a ordem deles dentro do projeto: por chave e, na mesma chave, por valor.
func TestMergeAsks(t *testing.T) {
	port := func(key, value string) domain.Requirement {
		return req("fixture-a", key, domain.KindService, "redis", spec{"port": value})
	}
	ask := func(key, value string) resolve.Ask { return resolve.Ask{By: "fixture-a", Key: key, Value: value} }
	for name, c := range map[string]struct {
		a, b domain.Requirement
		want []resolve.Ask
	}{
		"por chave": {port("k.a", "2"), port("k.b", "1"), []resolve.Ask{ask("k.a", "2"), ask("k.b", "1")}},
		"por valor": {port("k", "1"), port("k", "2"), []resolve.Ask{ask("k", "1"), ask("k", "2")}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, in := range [][]domain.Requirement{{c.a, c.b}, {c.b, c.a}, {c.a, c.b, c.a}} {
				_, got := resolve.Merge(in)
				if len(got) != 1 || !slices.Equal(got[0].Asks, c.want) {
					t.Errorf("conflitos = %v, quero os pedidos %v", got, c.want)
				}
			}
		})
	}
}

func TestMergeSharedNames(t *testing.T) {
	ask := func(by, key, value string) resolve.Ask { return resolve.Ask{By: by, Key: key, Value: value} }
	siteRef := func(id string) domain.Ref { return domain.Ref{Kind: domain.KindSite, ID: id} }
	in := []domain.Requirement{
		site("fixture-c", "sites.c", "c.test", "a.test x.test"),
		site("fixture-b", "sites.b", "b.test", "x.test"),
		site("fixture-a", "sites.a", "a.test", ""),
		site("fixture-a", "sites.ok", "ok.test", "ok.test"),
		req("fixture-a", "apt", domain.KindPackage, "a.test", spec{"domain": "a.test"}),
	}
	got, conflicts := resolve.Merge(in)
	want := []resolve.Conflict{
		{Ref: siteRef("a.test"), Attr: "domain", Asks: []resolve.Ask{
			ask("fixture-a", "sites.a", "a.test"), ask("fixture-c", "sites.c", "a.test"),
		}},
		{Ref: siteRef("b.test"), Attr: "domain", Asks: []resolve.Ask{
			ask("fixture-b", "sites.b", "x.test"), ask("fixture-c", "sites.c", "x.test"),
		}},
	}
	if !reflect.DeepEqual(conflicts, want) {
		t.Errorf("conflitos = %v, quero %v", conflicts, want)
	}
	var refs []string
	for _, r := range got {
		refs = append(refs, r.Ref().String())
	}
	// Nenhum site que divide nome sai; o resto sai.
	if !slices.Equal(refs, []string{"package/a.test", "site/ok.test"}) {
		t.Errorf("recursos = %v", refs)
	}
}

// permutations gera todas as ordens dos índices 0..n-1.
func permutations(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}
	var out [][]int
	for _, p := range permutations(n - 1) {
		for i := range n {
			out = append(out, slices.Insert(slices.Clone(p), i, n-1))
		}
	}
	return out
}

// three são três projetos que se cruzam em tudo o que tem ordem: vários
// recursos, atributos em conflito, faixas vazias e nomes divididos.
func three() [][]domain.Requirement {
	var out [][]domain.Requirement
	for _, p := range []struct{ by, port, min, below, shared string }{
		{"fixture-a", "1", "7", "8", "x.test y.test"},
		{"fixture-b", "2", "8", "9", "y.test z.test"},
		{"fixture-c", "3", "9", "", "z.test x.test"},
	} {
		s := span(p.min, p.below)
		s["port"], s["extra"] = p.port, p.port
		out = append(out, []domain.Requirement{
			redis(p.by, s),
			req(p.by, "services.nginx", domain.KindService, "nginx", spec{"port": p.port, p.by: "sim"}),
			req(p.by, "runtimes.node", domain.KindTool, "node", span(p.port, "")),
			req(p.by, "apt", domain.KindPackage, "acl", nil),
			req(p.by, "apt", domain.KindPackage, p.by, nil),
			site(p.by, "sites.app", p.by+".test", p.shared),
			site(p.by, "sites.api", "api."+p.by+".test", p.shared),
		})
	}
	return out
}

func TestMergeIgnoresInputOrder(t *testing.T) {
	projects := three()
	first, firstConflicts := resolve.Merge(slices.Concat(projects...))
	orders := permutations(len(projects))
	if len(orders) != 6 || len(first) == 0 || len(firstConflicts) < 6 {
		t.Fatalf("cenário fraco: %d ordens, %v, %v", len(orders), first, firstConflicts)
	}
	for _, order := range orders {
		var in []domain.Requirement
		for _, i := range order {
			in = append(in, projects[i]...)
		}
		// repete: a ordem de um mapa muda a cada volta.
		for range 20 {
			got, conflicts := resolve.Merge(in)
			if !reflect.DeepEqual(got, first) || !reflect.DeepEqual(conflicts, firstConflicts) {
				t.Fatalf("ordem %v: %v, %v; quero %v, %v", order, got, conflicts, first, firstConflicts)
			}
		}
	}
}

func TestMergeKeepsInput(t *testing.T) {
	in := slices.Concat(three()...)
	in = append(in, req("fixture-a", "files.f", domain.KindFile, "f", spec{"mode": "1"}))
	before := slices.Clone(in)
	for i := range before {
		before[i].Resource.Spec = maps.Clone(in[i].Resource.Spec)
	}
	got, _ := resolve.Merge(in)
	for _, r := range got {
		r.Spec["mudado"] = "sim"
	}
	if !reflect.DeepEqual(in, before) {
		t.Errorf("entrada mudou: %v, era %v", in, before)
	}
}

// TestMergeVault: a chave de um json fora do projeto é um recurso só. Fontes
// diferentes são conflito; a mesma, não.
func TestMergeVault(t *testing.T) {
	const id = "~/.config/composer/auth.json#http-basic"
	ask := func(by, repo, scope string) domain.Requirement {
		return req(by, "vault.items.composer", domain.KindVaultItem, id, spec{
			"kind": "json", "path": "~/.config/composer/auth.json", "key": "http-basic",
			"item": "composer", "repo": repo, "scope": scope,
		})
	}
	a := ask("fixture-a", "d/n", "time")
	for name, c := range map[string]struct {
		b    domain.Requirement
		attr string
	}{
		"mesma fonte":       {ask("fixture-b", "d/n", "time"), ""},
		"outro repositório": {ask("fixture-b", "d/m", "time"), "repo"},
		"outro escopo":      {ask("fixture-b", "d/n", "b"), "scope"},
	} {
		got, conflicts := resolve.Merge([]domain.Requirement{a, c.b})
		if c.attr == "" {
			if len(conflicts) != 0 || !reflect.DeepEqual(got, []domain.Resource{a.Resource}) {
				t.Errorf("%s: recursos = %v, conflitos = %v", name, got, conflicts)
			}
			continue
		}
		if len(got) != 0 || len(conflicts) != 1 || conflicts[0].Attr != c.attr || len(conflicts[0].Asks) != 2 {
			t.Errorf("%s: recursos = %v, conflitos = %v; quero só %q", name, got, conflicts, c.attr)
		}
	}
}
